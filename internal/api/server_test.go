package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
