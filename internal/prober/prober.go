package prober

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"honkloom/internal/model"
)

type SiteCheck struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	OK      bool   `json:"ok"`
	Code    int    `json:"code"`
	Ms      int64  `json:"ms"`
	Checked string `json:"checked"`
}

type CoreProbeOptions struct {
	Engine       string
	CoreRunning  bool
	ClashListen  string
	ClashSecret  string
	NativeListen string
	NativeSecret string
	TestURL      string
	TagByID      map[string]string
}

func ProbeNodesViaCore(ctx context.Context, nodes []model.Node, opts CoreProbeOptions, concurrency int) ([]model.Node, string) {
	if concurrency <= 0 {
		concurrency = 8
	}
	if opts.CoreRunning {
		if opts.Engine == model.EngineDAE && strings.TrimSpace(opts.NativeListen) != "" {
			if probed, ok := probeViaDAENative(ctx, nodes, opts, concurrency); ok {
				return probed, "proxy"
			}
		} else if opts.Engine != model.EngineDAE && strings.TrimSpace(opts.ClashListen) != "" {
			if probed, ok := probeViaHonkClash(ctx, nodes, opts, concurrency); ok {
				return probed, "proxy"
			}
		}
	}
	return ProbeNodes(ctx, nodes, max(concurrency, 12)), "tcp"
}

func probeViaHonkClash(ctx context.Context, nodes []model.Node, opts CoreProbeOptions, concurrency int) ([]model.Node, bool) {
	client := &http.Client{Timeout: 6 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+opts.ClashListen+"/proxies", nil)
	if err != nil {
		return nil, false
	}
	if opts.ClashSecret != "" {
		req.Header.Set("Authorization", "Bearer "+opts.ClashSecret)
	}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return nil, false
	}
	var body struct {
		Proxies map[string]any `json:"proxies"`
	}
	decErr := json.NewDecoder(resp.Body).Decode(&body)
	_ = resp.Body.Close()
	if decErr != nil || len(body.Proxies) == 0 {
		return nil, false
	}

	testURL := strings.TrimSpace(opts.TestURL)
	if testURL == "" {
		testURL = "http://www.gstatic.com/generate_204"
	}

	out := make([]model.Node, len(nodes))
	copy(out, nodes)
	now := time.Now().UTC().Format(time.RFC3339)

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	probedAny := false
	var mu sync.Mutex

	for i := range out {
		if !out[i].Enabled {
			continue
		}
		tag := opts.TagByID[out[i].ID]
		if tag == "" {
			tag = out[i].Tag
		}
		if _, exists := body.Proxies[tag]; !exists {
			if _, existsByName := body.Proxies[out[i].Name]; existsByName {
				tag = out[i].Name
			} else {
				continue
			}
		}
		mu.Lock()
		probedAny = true
		mu.Unlock()
		wg.Add(1)
		go func(idx int, proxyName string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			q := url.Values{}
			q.Set("timeout", "5000")
			q.Set("url", testURL)
			u := fmt.Sprintf("http://%s/proxies/%s/delay?%s", opts.ClashListen, url.PathEscape(proxyName), q.Encode())
			r, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			if err != nil {
				return
			}
			if opts.ClashSecret != "" {
				r.Header.Set("Authorization", "Bearer "+opts.ClashSecret)
			}
			res, err := client.Do(r)
			out[idx].CheckedAt = now
			out[idx].ProbeMode = "proxy"
			out[idx].UDPOnly = false
			if err != nil {
				out[idx].Alive = false
				out[idx].LatencyMs = 0
				return
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				out[idx].Alive = false
				out[idx].LatencyMs = 0
				return
			}
			var dr struct {
				Delay int `json:"delay"`
			}
			if err := json.NewDecoder(res.Body).Decode(&dr); err == nil && dr.Delay > 0 {
				out[idx].Alive = true
				out[idx].LatencyMs = dr.Delay
			} else {
				out[idx].Alive = false
				out[idx].LatencyMs = 0
			}
		}(i, tag)
	}
	wg.Wait()
	return out, probedAny
}

func probeViaDAENative(ctx context.Context, nodes []model.Node, opts CoreProbeOptions, concurrency int) ([]model.Node, bool) {
	client := &http.Client{Timeout: 6 * time.Second}
	doReq := func(method, path string, payload []byte) (*http.Response, error) {
		var body *bytes.Reader
		if payload != nil {
			body = bytes.NewReader(payload)
		} else {
			body = bytes.NewReader(nil)
		}
		req, err := http.NewRequestWithContext(ctx, method, "http://"+opts.NativeListen+path, body)
		if err != nil {
			return nil, err
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if opts.NativeSecret != "" {
			req.Header.Set("Authorization", "Bearer "+opts.NativeSecret)
		}
		return client.Do(req)
	}

	resp, err := doReq(http.MethodGet, "/api/v1/nodes?limit=500", nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return nil, false
	}
	var list struct {
		Nodes []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"nodes"`
	}
	decErr := json.NewDecoder(resp.Body).Decode(&list)
	_ = resp.Body.Close()
	if decErr != nil || len(list.Nodes) == 0 {
		return nil, false
	}
	daeIDByName := make(map[string]string, len(list.Nodes))
	for _, dn := range list.Nodes {
		daeIDByName[dn.Name] = dn.ID
	}

	out := make([]model.Node, len(nodes))
	copy(out, nodes)
	now := time.Now().UTC().Format(time.RFC3339)

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	probedAny := false
	var mu sync.Mutex

	for i := range out {
		if !out[i].Enabled {
			continue
		}
		tag := opts.TagByID[out[i].ID]
		if tag == "" {
			tag = out[i].Tag
		}
		daeNodeID := daeIDByName[tag]
		if daeNodeID == "" {
			daeNodeID = daeIDByName[out[i].Name]
		}
		if daeNodeID == "" {
			continue
		}
		mu.Lock()
		probedAny = true
		mu.Unlock()
		wg.Add(1)
		go func(idx int, nodeID string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			reqPayload, _ := json.Marshal(map[string]any{
				"target":     map[string]string{"type": "node", "node_id": nodeID},
				"kind":       "http",
				"transport":  []string{"tcp"},
				"ip_version": "any",
				"warmth":     "cold",
			})
			res, err := doReq(http.MethodPost, "/api/v1/probes", reqPayload)
			out[idx].CheckedAt = now
			out[idx].ProbeMode = "proxy"
			out[idx].UDPOnly = false
			if err != nil {
				out[idx].Alive = false
				out[idx].LatencyMs = 0
				return
			}
			var acc struct {
				Href string `json:"href"`
			}
			_ = json.NewDecoder(res.Body).Decode(&acc)
			_ = res.Body.Close()
			if (res.StatusCode != http.StatusAccepted && res.StatusCode != http.StatusOK) || acc.Href == "" {
				out[idx].Alive = false
				out[idx].LatencyMs = 0
				return
			}

			deadline := time.Now().Add(6 * time.Second)
			for time.Now().Before(deadline) {
				if ctx.Err() != nil {
					return
				}
				opResp, err := doReq(http.MethodGet, acc.Href, nil)
				if err != nil {
					time.Sleep(150 * time.Millisecond)
					continue
				}
				var op struct {
					Status string `json:"status"`
					Result struct {
						Items []struct {
							State     string   `json:"state"`
							LatencyMs *float64 `json:"latency_ms"`
						} `json:"items"`
					} `json:"result"`
				}
				_ = json.NewDecoder(opResp.Body).Decode(&op)
				_ = opResp.Body.Close()
				if op.Status == "succeeded" || op.Status == "failed" {
					if op.Status == "succeeded" && len(op.Result.Items) > 0 {
						it := op.Result.Items[0]
						if it.LatencyMs != nil && *it.LatencyMs > 0 {
							out[idx].Alive = true
							out[idx].LatencyMs = max(1, int(math.Round(*it.LatencyMs)))
							return
						}
					}
					out[idx].Alive = false
					out[idx].LatencyMs = 0
					return
				}
				time.Sleep(150 * time.Millisecond)
			}
			out[idx].Alive = false
			out[idx].LatencyMs = 0
		}(i, daeNodeID)
	}
	wg.Wait()
	return out, probedAny
}

func ProbeNodes(ctx context.Context, nodes []model.Node, concurrency int) []model.Node {
	if concurrency <= 0 {
		concurrency = 12
	}
	out := make([]model.Node, len(nodes))
	copy(out, nodes)

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	now := time.Now().UTC().Format(time.RFC3339)

	for i := range out {
		if !out[i].Enabled || out[i].Address == "" || out[i].Port <= 0 {
			continue
		}
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			target := net.JoinHostPort(out[idx].Address, fmt.Sprintf("%d", out[idx].Port))
			dialer := net.Dialer{Timeout: 2500 * time.Millisecond}
			t0 := time.Now()
			conn, err := dialer.DialContext(ctx, "tcp", target)
			out[idx].CheckedAt = now
			out[idx].ProbeMode = "tcp"
			if err == nil {
				_ = conn.Close()
				ms := int(time.Since(t0).Milliseconds())
				if ms < 1 {
					ms = 1
				}
				out[idx].Alive = true
				out[idx].LatencyMs = ms
				out[idx].UDPOnly = false
			} else {
				out[idx].Alive = false
				out[idx].LatencyMs = 0
				p := out[idx].Protocol
				out[idx].UDPOnly = p == "hysteria2" || p == "tuic" || p == "juicity"
			}
		}(i)
	}
	wg.Wait()
	return out
}

// HelperName is the argv[0] of the connectivity helper; it must not match any pname rule.
const HelperName = "hl-probe"

var connectivityTargets = []struct {
	ID   string
	Name string
	URL  string
}{
	{"bytedance", "字节跳动", "https://www.bytedance.com"},
	{"cloudflare", "Cloudflare", "https://cp.cloudflare.com/generate_204"},
	{"youtube", "YouTube", "https://www.youtube.com/generate_204"},
	{"claude", "Claude", "https://api.anthropic.com"},
}

func CheckConnectivity(ctx context.Context, mock bool) []SiteCheck {
	targets := connectivityTargets
	if mock {
		now := time.Now().UTC().Format(time.RFC3339)
		results := make([]SiteCheck, len(targets))
		mockMs := []int64{18, 54, 86, 132}
		for i, t := range targets {
			results[i] = SiteCheck{
				ID: t.ID, Name: t.Name, URL: t.URL,
				OK: true, Code: 204, Ms: mockMs[i], Checked: now,
			}
		}
		return results
	}

	if sites, err := checkConnectivityViaHelper(ctx); err == nil && len(sites) == len(targets) {
		return sites
	}
	return checkSites(ctx)
}

// checkConnectivityViaHelper re-executes the panel under another process name:
// pname(honkloom) is pinned to direct(must), so in-process probes never reach the proxy.
func checkConnectivityViaHelper(ctx context.Context) ([]SiteCheck, error) {
	cmd := exec.CommandContext(ctx, "/proc/self/exe")
	cmd.Args = []string{HelperName}
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var sites []SiteCheck
	err = json.Unmarshal(out, &sites)
	return sites, err
}

// RunHelper serves the re-executed process and prints the results as JSON.
func RunHelper(w io.Writer) error {
	return json.NewEncoder(w).Encode(checkSites(context.Background()))
}

func checkSites(ctx context.Context) []SiteCheck {
	now := time.Now().UTC().Format(time.RFC3339)
	targets := connectivityTargets
	results := make([]SiteCheck, len(targets))
	client := &http.Client{Timeout: 3 * time.Second}
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(idx int, id, name, rawURL string) {
			defer wg.Done()
			t0 := time.Now()
			req, _ := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
			req.Header.Set("User-Agent", "Mozilla/5.0")
			resp, err := client.Do(req)
			sc := SiteCheck{ID: id, Name: name, URL: rawURL, Checked: now}
			if err == nil {
				_ = resp.Body.Close()
				sc.Code = resp.StatusCode
				// Any non-5xx HTTP response proves TLS+HTTP reachability (e.g. Claude API 404/405).
				sc.OK = resp.StatusCode >= 200 && resp.StatusCode < 500
				sc.Ms = max(int64(1), time.Since(t0).Milliseconds())
			}
			results[idx] = sc
		}(i, t.ID, t.Name, t.URL)
	}
	wg.Wait()
	sort.SliceStable(results, func(i, j int) bool { return i < j })
	return results
}
