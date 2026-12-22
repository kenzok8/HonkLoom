package prober

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"honkloom/internal/model"
)

// TestMain answers the re-executed helper with its own process name instead of real probes.
func TestMain(m *testing.M) {
	if os.Args[0] == HelperName {
		comm, _ := os.ReadFile("/proc/self/comm")
		sites := make([]SiteCheck, len(connectivityTargets))
		for i := range sites {
			sites[i] = SiteCheck{ID: os.Args[0], Name: strings.TrimSpace(string(comm))}
		}
		_ = json.NewEncoder(os.Stdout).Encode(sites)
		return
	}
	os.Exit(m.Run())
}

func TestCheckConnectivityUsesHelperProcess(t *testing.T) {
	if _, err := os.Stat("/proc/self/exe"); err != nil {
		t.Skip("requires procfs")
	}
	for _, s := range CheckConnectivity(context.Background(), false) {
		if s.ID != HelperName || strings.Contains(s.Name, "honkloom") {
			t.Fatalf("probe ran as argv0=%q comm=%q", s.ID, s.Name)
		}
	}
}

func TestProbeNodesViaHonkClashAndDAENative(t *testing.T) {
	// 1. Honk Clash API mock
	clashMux := http.NewServeMux()
	clashMux.HandleFunc("/proxies", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"proxies":{"sg_hy2":{"type":"Hysteria2"},"us_dead":{"type":"VLESS"}}}`))
	})
	clashMux.HandleFunc("/proxies/sg_hy2/delay", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"delay":128}`))
	})
	clashMux.HandleFunc("/proxies/us_dead/delay", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGatewayTimeout)
	})
	clashSrv := httptest.NewServer(clashMux)
	defer clashSrv.Close()

	nodes := []model.Node{
		{ID: "n1", Tag: "sg_hy2", Name: "SG Hy2", Protocol: "hysteria2", Enabled: true},
		{ID: "n2", Tag: "us_dead", Name: "US Dead", Protocol: "vless", Enabled: true},
	}
	res, mode := ProbeNodesViaCore(context.Background(), nodes, CoreProbeOptions{
		Engine:      model.EngineHonk,
		CoreRunning: true,
		ClashListen: strings.TrimPrefix(clashSrv.URL, "http://"),
		TagByID:     map[string]string{"n1": "sg_hy2", "n2": "us_dead"},
	}, 4)
	if mode != "proxy" {
		t.Fatalf("expected proxy mode, got %s", mode)
	}
	if !res[0].Alive || res[0].LatencyMs != 128 || res[0].UDPOnly || res[0].ProbeMode != "proxy" {
		t.Fatalf("unexpected hysteria2 proxy probe result: %+v", res[0])
	}
	if res[1].Alive || res[1].LatencyMs != 0 {
		t.Fatalf("expected dead node to fail proxy probe: %+v", res[1])
	}

	// 2. DAE Native API mock
	daeMux := http.NewServeMux()
	daeMux.HandleFunc("/api/v1/nodes", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"nodes":[{"id":"node-1","name":"sg_hy2"}]}`))
	})
	daeMux.HandleFunc("/api/v1/probes", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"href":"/api/v1/operations/op-1"}`))
	})
	daeMux.HandleFunc("/api/v1/operations/op-1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"succeeded","result":{"items":[{"state":"ok","latency_ms":96.4}]}}`))
	})
	daeSrv := httptest.NewServer(daeMux)
	defer daeSrv.Close()

	res2, mode2 := ProbeNodesViaCore(context.Background(), nodes[:1], CoreProbeOptions{
		Engine:       model.EngineDAE,
		CoreRunning:  true,
		NativeListen: strings.TrimPrefix(daeSrv.URL, "http://"),
		TagByID:      map[string]string{"n1": "sg_hy2"},
	}, 4)
	if mode2 != "proxy" || !res2[0].Alive || res2[0].LatencyMs != 96 {
		t.Fatalf("unexpected dae native probe result: mode=%s node=%+v", mode2, res2[0])
	}
}
