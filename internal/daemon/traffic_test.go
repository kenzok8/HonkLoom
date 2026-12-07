package daemon

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"honkloom/internal/model"
)

func TestPollDAENativeTraffic(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/runtime/traffic/history", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"observed_at":"2026-12-06T15:00:00Z",
			"window_seconds":1800,
			"sampled_every_seconds":5,
			"samples":[
				{"sampled_at":"2026-12-06T14:59:00Z","upload_bytes_per_second":"1024","download_bytes_per_second":"4096","connections":5},
				{"sampled_at":"2026-12-06T15:00:00Z","upload_bytes_per_second":"2048","download_bytes_per_second":"8192","connections":7}
			]
		}`))
	})
	mux.HandleFunc("/api/v1/connections", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"total_tcp":2,"total_udp":1,
			"tcp":[
				{"id":"1","dst":"1.1.1.1:443","domain":"github.com","outbound":"hk_01","chain":["proxy","hk_01"],"upload_bytes":"500","download_bytes":"5000"},
				{"id":"2","dst":"8.8.8.8:443","domain":"api.openai.com","outbound":"us_01","chain":["ai","us_01"],"upload_bytes":"1000","download_bytes":"2000"}
			],
			"udp":[
				{"id":"3","dst":"223.5.5.5:53","outbound":"direct","chain":["direct"]}
			]
		}`))
	})
	mux.HandleFunc("/api/v1/runtime/outbounds", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"outbounds":[
				{"name":"direct","kind":"builtin","active_connections":0,"upload_bytes":"300","download_bytes":"3000"},
				{"name":"hk_01","kind":"node","active_connections":1,"upload_bytes":"500","download_bytes":"5000"},
				{"name":"us_01","kind":"node","active_connections":1,"upload_bytes":"1000","download_bytes":"2000"}
			]
		}`))
	})
	mux.HandleFunc("/api/v1/runtime/direct-stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"enabled":true,"attached":true,"up_bytes":"300","down_bytes":"3000"}`))
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()

	mgr := NewManager("/usr/bin/dae", "/tmp/dae.dae", false)
	mgr.mockMode = false
	mgr.engine = model.EngineDAE
	mgr.SetNativeEndpoint(strings.TrimPrefix(ts.URL, "http://"), "")
	mgr.traffic = newTrafficRing(false)

	snap := mgr.TrafficStats("30m")
	if snap.ActiveConns != 3 {
		t.Fatalf("expected activeConns=3, got %d", snap.ActiveConns)
	}
	if len(snap.Samples) != 2 || snap.Samples[1].Down != 8192 || snap.Samples[1].Up != 2048 {
		t.Fatalf("unexpected traffic samples: %+v", snap.Samples)
	}
	if snap.TotalDownload != 10000 || snap.TotalUpload != 1800 {
		t.Fatalf("expected totals down=10000 up=1800, got down=%d up=%d", snap.TotalDownload, snap.TotalUpload)
	}
	if len(snap.TopDomains) < 2 || snap.TopDomains[0].Name != "github.com" {
		t.Fatalf("unexpected topDomains: %+v", snap.TopDomains)
	}
	if len(snap.TopProxies) < 2 || snap.TopProxies[0].Name != "hk_01" {
		t.Fatalf("unexpected topProxies: %+v", snap.TopProxies)
	}
}
