package prober

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sort"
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

func CheckConnectivity(ctx context.Context, mock bool) []SiteCheck {
	targets := []struct {
		ID   string
		Name string
		URL  string
	}{
		{"baidu", "国内直连 · 百度", "https://www.baidu.com"},
		{"cloudflare", "海外连通 · Cloudflare", "https://cp.cloudflare.com/generate_204"},
		{"google", "Google", "https://www.gstatic.com/generate_204"},
		{"github", "GitHub", "https://github.com/robots.txt"},
	}

	now := time.Now().UTC().Format(time.RFC3339)
	results := make([]SiteCheck, len(targets))
	if mock {
		mockMs := []int64{18, 64, 112, 148}
		for i, t := range targets {
			results[i] = SiteCheck{
				ID: t.ID, Name: t.Name, URL: t.URL,
				OK: true, Code: 204, Ms: mockMs[i], Checked: now,
			}
		}
		return results
	}

	client := &http.Client{Timeout: 5 * time.Second}
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(idx int, id, name, rawURL string) {
			defer wg.Done()
			t0 := time.Now()
			req, _ := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
			resp, err := client.Do(req)
			sc := SiteCheck{ID: id, Name: name, URL: rawURL, Checked: now}
			if err == nil {
				_ = resp.Body.Close()
				sc.Code = resp.StatusCode
				sc.OK = resp.StatusCode >= 200 && resp.StatusCode < 400
				sc.Ms = max(int64(1), time.Since(t0).Milliseconds())
			}
			results[idx] = sc
		}(i, t.ID, t.Name, t.URL)
	}
	wg.Wait()
	sort.SliceStable(results, func(i, j int) bool { return i < j })
	return results
}
