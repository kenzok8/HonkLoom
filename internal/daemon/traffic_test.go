package daemon

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"honkloom/internal/model"
)

func TestPollClashConnectionsMonotonicAcrossClose(t *testing.T) {
	var step atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" {
			http.NotFound(w, r)
			return
		}
		switch step.Add(1) {
		case 1:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"downloadTotal": 500_000,
				"uploadTotal":   2_000,
				"connections": []map[string]any{
					{
						"id":          "c-1",
						"download":    500_000,
						"upload":      2_000,
						"chains":      []string{"SGShadowsocks", "proxy"},
						"rule":        "Fallback",
						"rulePayload": "",
						"metadata": map[string]string{
							"host":          "github.com",
							"destinationIP": "140.82.121.4",
							"sourceIP":      "192.168.3.129",
						},
					},
				},
			})
		case 2:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"downloadTotal": 800_000,
				"uploadTotal":   3_500,
				"connections": []map[string]any{
					{
						"id":          "c-1",
						"download":    800_000,
						"upload":      3_500,
						"chains":      []string{"SGShadowsocks", "proxy"},
						"rule":        "Fallback",
						"rulePayload": "",
						"metadata": map[string]string{
							"host":          "github.com",
							"destinationIP": "140.82.121.4",
							"sourceIP":      "192.168.3.129",
						},
					},
				},
			})
		default:
			// Simulate honk-core resetting downloadTotal/uploadTotal to 0 once connections close.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"downloadTotal": 0,
				"uploadTotal":   0,
				"connections":   []any{},
			})
		}
	}))
	defer srv.Close()

	mgr := &Manager{
		engine:      model.EngineHonk,
		clashListen: strings.TrimPrefix(srv.URL, "http://"),
		traffic:     newTrafficRing(false),
		nodeMeta: map[string]NodeDisplayMeta{
			"SGShadowsocks": {Name: "SG-Shadowsocks", Region: "SG"},
		},
	}

	mgr.pollClashConnections()
	mgr.pollClashConnections()
	snap := mgr.TrafficStats("5m") // triggers step 3 (closed connection, 0 active)

	if snap.TotalDownload != 800_000 {
		t.Fatalf("expected monotonic TotalDownload=800000 after conn close, got %d", snap.TotalDownload)
	}
	if snap.TotalUpload != 3_500 {
		t.Fatalf("expected monotonic TotalUpload=3500 after conn close, got %d", snap.TotalUpload)
	}
	if snap.ActiveConns != 0 || snap.TotalConns != 1 {
		t.Fatalf("expected active=0 totalConns=1, got active=%d total=%d", snap.ActiveConns, snap.TotalConns)
	}
	if len(snap.Proxies) != 1 || snap.Proxies[0].Name != "SG-Shadowsocks" || snap.Proxies[0].Region != "SG" {
		t.Fatalf("unexpected proxies: %+v", snap.Proxies)
	}
	if len(snap.ChainEdges) != 1 || snap.ChainEdges[0].Rule != "默认代理" || snap.ChainEdges[0].Group != "proxy" || snap.ChainEdges[0].Proxy != "SG-Shadowsocks" {
		t.Fatalf("unexpected chainEdges: %+v", snap.ChainEdges)
	}
	if len(snap.Devices) != 1 || snap.Devices[0].Name != "192.168.3.129" {
		t.Fatalf("unexpected devices: %+v", snap.Devices)
	}
	if len(snap.Domains) != 1 || snap.Domains[0].Domain != "github.com" {
		t.Fatalf("unexpected domains: %+v", snap.Domains)
	}
	if len(snap.Samples) == 0 || snap.Samples[len(snap.Samples)-1].TS == 0 {
		t.Fatalf("expected unix timestamp on samples: %+v", snap.Samples)
	}
}

func TestPollDAENativeTrafficDeduplicatesDirectAndBuildsChains(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/runtime/traffic/history":
			_ = json.NewEncoder(w).Encode(map[string]any{"samples": []any{}})
		case "/api/v1/nodes":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"nodes": []map[string]any{
					{"id": "n_5a029a7457c2", "name": "SGRealityVision"},
				},
			})
		case "/api/v1/connections":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_tcp": 1,
				"total_udp": 0,
				"tcp": []map[string]any{
					{
						"id":              "d-1",
						"src":             "192.168.3.129:54321",
						"dst":             "142.250.72.206:443",
						"domain":          "youtube.com",
						"outbound":        "streaming",
						"chain":           []string{"g_1241936d4dd3", "n_5a029a7457c2"},
						"rule_expression": "domain(geosite: youtube) -> streaming",
						"upload_bytes":    "4096",
						"download_bytes":  "1048576",
					},
				},
				"udp": []any{},
			})
		case "/api/v1/runtime/outbounds":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"outbounds": []map[string]any{
					{"name": "direct", "kind": "builtin", "upload_bytes": "1000", "download_bytes": "200000"},
					{"name": "streaming", "kind": "group", "upload_bytes": "4096", "download_bytes": "1048576"},
				},
			})
		case "/api/v1/runtime/direct-stats":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"enabled":    true,
				"attached":   true,
				"up_bytes":   "1000",
				"down_bytes": "200000",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	mgr := &Manager{
		engine:       model.EngineDAE,
		nativeListen: strings.TrimPrefix(srv.URL, "http://"),
		traffic:      newTrafficRing(false),
		nodeMeta: map[string]NodeDisplayMeta{
			"SGRealityVision": {Name: "SG-Reality-Vision", Region: "SG"},
		},
	}

	snap := mgr.TrafficStats("30m")
	// direct (200000) + SGRealityVision (1048576) without doubling direct.
	if snap.TotalDownload != 1_248_576 {
		t.Fatalf("expected TotalDownload=1248576 (no direct double-count), got %d", snap.TotalDownload)
	}
	if snap.TotalUpload != 5_096 {
		t.Fatalf("expected TotalUpload=5096, got %d", snap.TotalUpload)
	}
	if len(snap.Proxies) != 2 || snap.Proxies[0].Name != "SG-Reality-Vision" || snap.Proxies[1].Name != "直连" {
		t.Fatalf("expected proxies=[SG-Reality-Vision, 直连] without duplicating group, got %+v", snap.Proxies)
	}
	if len(snap.ChainEdges) != 1 || snap.ChainEdges[0].Rule != "流媒体" || snap.ChainEdges[0].Group != "streaming" || snap.ChainEdges[0].Proxy != "SG-Reality-Vision" {
		t.Fatalf("unexpected DAE chainEdges: %+v", snap.ChainEdges)
	}
}

func TestManagerStatusAndTrafficConcurrentNoDeadlock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"downloadTotal": 1024,
			"uploadTotal":   256,
			"connections": []map[string]any{
				{
					"id": "c1", "download": 1024, "upload": 256,
					"chains": []string{"SG1", "proxy"}, "rule": "Fallback",
					"metadata": map[string]string{"host": "example.com", "sourceIP": "192.168.3.10"},
				},
			},
		})
	}))
	defer srv.Close()

	mgr := &Manager{
		engine:      model.EngineHonk,
		mockMode:    false,
		running:     true,
		clashListen: strings.TrimPrefix(srv.URL, "http://"),
		traffic:     newTrafficRing(false),
		nodeMeta:    map[string]NodeDisplayMeta{"SG1": {Name: "SG-01", Region: "SG"}},
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 40; i++ {
			mgr.pollClashConnections()
		}
	}()
	for i := 0; i < 40; i++ {
		mgr.SetNodeMeta(map[string]NodeDisplayMeta{"SG1": {Name: "SG-01", Region: "SG"}})
		_ = mgr.Status()
		mgr.traffic.Reset(false)
	}
	<-done

	// Also verify selectReleaseAsset rejects traversal and wrong OpenWrt arch fallback.
	badSums := "deadbeef  ../evil.apk\ndeadbeef  honkloom_0.3.1_openwrt-25.12_x86_64.apk\n"
	if name, _, _ := selectReleaseAsset(badSums, "openwrt-apk", "arm"); name != "" {
		t.Fatalf("expected no match for arm against x86_64/traversal sums, got %q", name)
	}
}
