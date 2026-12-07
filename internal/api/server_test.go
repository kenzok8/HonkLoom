package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"honkloom/internal/daemon"
)

func TestAPIImportRejectsSSRAndRevisionConflict(t *testing.T) {
	dir := t.TempDir()
	mgr := daemon.NewManager("/usr/bin/honk-core", filepath.Join(dir, "config.dae"), true)
	srv, err := NewServer(filepath.Join(dir, "state.json"), "/usr/bin/honk-core", 2027, true, mgr, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Routes()

	// 1. Import raw text with SSR + info + valid VLESS
	body := `{"name":"test","rawText":"ssr://abc\nvless://11111111-1111-1111-1111-111111111111@1.1.1.1:443#HK-Valid\ntrojan://pw@2.2.2.2:443#剩余流量88G"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subs/import", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if int(resp["added"].(float64)) != 1 || int(resp["skippedUnsupported"].(float64)) != 1 || int(resp["skippedInfo"].(float64)) != 1 {
		t.Fatalf("unexpected import counts: %+v", resp)
	}

	// 2. Optimistic revision conflict returns 409
	req2 := httptest.NewRequest(http.MethodPut, "/api/v1/state", bytes.NewBufferString(`{"revision":"stale-rev"}`))
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict on stale revision, got %d", rec2.Code)
	}
}

func TestPBKDF2PasswordHash(t *testing.T) {
	h, err := HashPassword("honk2027!")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("honk2027!", h) {
		t.Fatalf("expected password verify to succeed")
	}
	if VerifyPassword("wrong", h) {
		t.Fatalf("expected wrong password to fail")
	}
}

func TestAPISaveStateValidatesDeviceRouting(t *testing.T) {
	dir := t.TempDir()
	mgr := daemon.NewManager("/usr/bin/honk-core", filepath.Join(dir, "config.dae"), true)
	srv, err := NewServer(filepath.Join(dir, "state.json"), "/usr/bin/honk-core", 2027, true, mgr, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Routes()

	// Reject invalid IP/CIDR
	badBody := `{"revision":"rev-1","routing":{"deviceDefaultPolicy":"route","deviceRules":[{"id":"d1","enabled":true,"target":"not-an-ip","policy":"direct"}]}}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/state", bytes.NewBufferString(badBody))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid device target, got %d: %s", rec.Code, rec.Body.String())
	}

	// Accept valid IP + CIDR + default direct
	goodBody := `{"revision":"rev-1","routing":{"deviceDefaultPolicy":"direct","deviceRules":[{"id":"d1","enabled":true,"target":"192.168.1.10","policy":"route","note":"PC"}]}}`
	req2 := httptest.NewRequest(http.MethodPut, "/api/v1/state", bytes.NewBufferString(goodBody))
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid device routing, got %d: %s", rec2.Code, rec2.Body.String())
	}
}

func TestAPIEngineSwitchToDAEAndPreview(t *testing.T) {
	dir := t.TempDir()
	mgr := daemon.NewManager("/usr/bin/honk-core", filepath.Join(dir, "config.dae"), true)
	srv, err := NewServer(filepath.Join(dir, "state.json"), "/usr/bin/honk-core", 2027, true, mgr, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Routes()

	saveBody := `{"revision":"rev-1","global":{"engine":"dae","wanInterface":"auto","lanInterfaces":["br-lan"],"nativeApiEnabled":true,"nativeApiListen":"127.0.0.1:9527"},"groups":[{"id":"g1","name":"proxy","policy":"score"}]}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/state", bytes.NewBufferString(saveBody))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 switching engine to dae, got %d: %s", rec.Code, rec.Body.String())
	}
	var saveResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &saveResp)
	rt := saveResp["runtime"].(map[string]any)
	if rt["engine"] != "dae" {
		t.Fatalf("expected runtime engine=dae, got %v", rt["engine"])
	}

	reqPrev := httptest.NewRequest(http.MethodGet, "/api/v1/preview-dae", nil)
	recPrev := httptest.NewRecorder()
	h.ServeHTTP(recPrev, reqPrev)
	if recPrev.Code != http.StatusOK {
		t.Fatalf("expected 200 on preview-dae, got %d", recPrev.Code)
	}
	var prevResp map[string]any
	_ = json.Unmarshal(recPrev.Body.Bytes(), &prevResp)
	cfg, _ := prevResp["configDae"].(string)
	if !bytes.Contains([]byte(cfg), []byte("tproxy_port: 12345")) || !bytes.Contains([]byte(cfg), []byte("must_direct")) {
		t.Fatalf("expected dae syntax in preview-dae, got:\n%s", cfg)
	}
}

func TestAPIApplyPreservesStoppedStateAndSubUpdate(t *testing.T) {
	dir := t.TempDir()
	mgr := daemon.NewManager("/usr/bin/honk-core", filepath.Join(dir, "config.dae"), true)
	srv, err := NewServer(filepath.Join(dir, "state.json"), "/usr/bin/honk-core", 2027, true, mgr, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Routes()

	// Stop core first, then apply: core must remain stopped.
	_ = mgr.Stop()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/apply", bytes.NewBufferString(`{"reason":"stopped apply","guardSeconds":60}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on apply while stopped, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if restarted, _ := resp["restarted"].(bool); restarted {
		t.Fatalf("expected restarted=false when core was stopped")
	}
	rt := resp["runtime"].(map[string]any)
	if running, _ := rt["running"].(bool); running {
		t.Fatalf("core must stay stopped after apply when it was stopped")
	}

	// Edit existing seeded subscription (sub-demo-1) UA & name.
	updBody := `{"id":"sub-demo-1","name":"机场新名","url":"https://sub.example.invalid/new","userAgent":"honk/0.1.0-beta.7"}`
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/subs/update", bytes.NewBufferString(updBody))
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 on subs/update, got %d: %s", rec2.Code, rec2.Body.String())
	}
	var updResp map[string]any
	_ = json.Unmarshal(rec2.Body.Bytes(), &updResp)
	st := updResp["state"].(map[string]any)
	subs := st["subscriptions"].([]any)
	first := subs[0].(map[string]any)
	if first["name"] != "机场新名" || first["userAgent"] != "honk/0.1.0-beta.7" {
		t.Fatalf("subscription not updated: %+v", first)
	}

	// Edit seeded node name, region, and URI (detaching from subscription).
	nodeUpd := `{"id":"n-hk1","name":"香港专线自改","region":"家宽","uri":"vless://11111111-1111-1111-1111-111111111111@hk-new.example.invalid:8443?security=tls#HK-New","detachFromSub":true}`
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/nodes/update", bytes.NewBufferString(nodeUpd))
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 on nodes/update, got %d: %s", rec3.Code, rec3.Body.String())
	}
	var nodeResp map[string]any
	_ = json.Unmarshal(rec3.Body.Bytes(), &nodeResp)
	nd := nodeResp["node"].(map[string]any)
	if nd["name"] != "香港专线自改" || nd["region"] != "家宽" || nd["address"] != "hk-new.example.invalid" || int(nd["port"].(float64)) != 8443 || nd["subId"] != nil {
		t.Fatalf("unexpected updated node: %+v", nd)
	}
}

func TestAPIApplyRefusesBlankStateOverwritingExistingDAENodes(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.dae")
	origCfg := "node {\n    hk1: 'vless://11111111-1111-1111-1111-111111111111@hk.example.invalid:443#HK'\n}\n"
	if err := os.WriteFile(cfgPath, []byte(origCfg), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := daemon.NewManager("/usr/bin/honk-core", cfgPath, true)
	srv, err := NewServer(filepath.Join(dir, "state.json"), "/usr/bin/honk-core", 2027, false, mgr, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Routes()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/apply", bytes.NewBufferString(`{"reason":"accidental empty apply"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when blank state tries to overwrite existing config.dae nodes, got %d: %s", rec.Code, rec.Body.String())
	}
	after, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != origCfg {
		t.Fatalf("existing config.dae must remain untouched on refused blank apply")
	}
}
