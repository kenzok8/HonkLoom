package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"honkloom/internal/daemon"
	"honkloom/internal/model"
)

const handWritten = `global { log_level: info }
subscription {
    'https://a.invalid/sub' {
        interval: 1h
    }
    air: 'https-file://b.invalid/sub'
    local: 'file://sub.txt'
}
node {
    hk: 'trojan://pw@192.0.2.1:443'
    'trojan://pw@192.0.2.2:443#JP-1'
    old: 'ssr://abc'
}
group { proxy { policy: min } }
routing { fallback: proxy }
`

type fixture struct {
	t    *testing.T
	dir  string
	cfg  string
	mgr  *daemon.Manager
	srv  *Server
	h    http.Handler
	mock bool
}

func newFixture(t *testing.T, engine string, mock bool) *fixture {
	t.Helper()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "etc", "config.dae")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "dae")
	script := "#!/bin/sh\n[ \"$1\" = run ] && exec sleep 60\nexit 0\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if engine == model.EngineHonk {
		bin = filepath.Join(dir, "no-honk")
	}
	f := &fixture{t: t, dir: dir, cfg: cfg, mock: mock}
	f.write(handWritten)
	f.restart(engine, bin)
	return f
}

func (f *fixture) restart(engine, bin string) {
	f.t.Helper()
	f.mgr = daemon.NewManager(bin, f.cfg, f.mock)
	f.mgr.SetStateDir(f.dir)
	srv, err := NewServer(filepath.Join(f.dir, "state.json"), bin, 2027, f.mock, f.mgr, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	f.mgr.ConfigureEngine(engine)
	f.srv, f.h = srv, srv.Routes()
}

func (f *fixture) write(s string) {
	f.t.Helper()
	if err := os.WriteFile(f.cfg, []byte(s), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) read() string {
	raw, _ := os.ReadFile(f.cfg)
	return string(raw)
}

func (f *fixture) backups() []string {
	list, _ := filepath.Glob(filepath.Join(filepath.Dir(f.cfg), "backup", "honkloom-*.dae"))
	return list
}

func (f *fixture) post(path, body string, want int) map[string]any {
	f.t.Helper()
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body)))
	if rec.Code != want {
		f.t.Fatalf("%s %s: got %d, want %d: %s", path, body, rec.Code, want, rec.Body)
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (f *fixture) foreignInfo() map[string]any {
	f.t.Helper()
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap", nil))
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		f.t.Fatal(err)
	}
	info, _ := out["foreignConfig"].(map[string]any)
	return info
}

func TestImportExistingConfig(t *testing.T) {
	f := newFixture(t, model.EngineHonk, true)
	info := f.foreignInfo()
	if info["subs"] != 3.0 || info["nodes"] != 3.0 || info["groups"] != 1.0 || info["rules"] != 1.0 || info["importable"] != true {
		t.Fatalf("unexpected info %v", info)
	}
	before := len(f.srv.state.Nodes)
	res := f.post("/api/v1/config/import", `{"kind":"existing"}`, 200)
	want := "已导入 2 个订阅、2 个节点，2 个无效或不支持已跳过；分组、规则未导入"
	if res["summary"] != want || len(res["addedSubIds"].([]any)) != 2 {
		t.Fatalf("got %v", res["summary"])
	}
	subs := f.srv.state.Subscriptions
	subs = subs[len(subs)-2:]
	if subs[0].Tag != "a.invalid" || subs[0].URL != "https://a.invalid/sub" || subs[1].Tag != "air" || subs[1].URL != "https://b.invalid/sub" {
		t.Fatalf("subs %+v", subs)
	}
	if n := f.srv.state.Nodes[before:]; n[0].Name != "hk" || n[1].Name != "JP-1" {
		t.Fatalf("nodes %+v", n)
	}
	if f.read() != handWritten {
		t.Fatal("import must not touch the config file")
	}
	if f.foreignInfo()["importable"] != false {
		t.Fatal("nothing left to import")
	}
	res = f.post("/api/v1/config/import", `{"kind":"existing"}`, 200)
	if !strings.HasPrefix(res["summary"].(string), "已导入 0 个订阅、0 个节点，4 个已存在") {
		t.Fatalf("got %v", res["summary"])
	}
	f.post("/api/v1/config/import", `{"content":"global { log_level: info }"}`, 400)
}

func TestForeignConfigIsProtected(t *testing.T) {
	f := newFixture(t, model.EngineDAE, false)
	defer func() { _ = f.mgr.Stop() }()
	if err := f.mgr.Start(); err != nil {
		t.Skipf("cannot supervise a core here: %v", err)
	}

	// Without nodes in the panel the config stays, even when confirmed.
	f.post("/api/v1/apply", `{"overwriteForeign":true}`, 400)
	f.post("/api/v1/config/import", `{"kind":"existing"}`, 200)
	state, _ := os.ReadFile(filepath.Join(f.dir, "state.json"))
	group := f.srv.state.Groups[0]
	for path, body := range map[string]string{
		"/api/v1/apply":          `{}`,
		"/api/v1/runtime/mode":   `{"mode":"global"}`,
		"/api/v1/runtime/select": `{"groupId":"` + group.ID + `","nodeName":"hk"}`,
	} {
		if res := f.post(path, body, 409); res["code"] != "foreign_config" || res["path"] != f.cfg {
			t.Fatalf("%s: %v", path, res)
		}
	}
	after, _ := os.ReadFile(filepath.Join(f.dir, "state.json"))
	if f.read() != handWritten || !bytes.Equal(state, after) || f.mgr.Mode() != "rule" || len(f.backups()) != 0 {
		t.Fatal("a refused request must change nothing")
	}

	// Confirmed: replaced, with a backup, and the rollback gives it back.
	f.post("/api/v1/apply", `{"overwriteForeign":true,"guardSeconds":1}`, 200)
	if b := f.backups(); len(b) != 1 {
		t.Fatalf("backups %v", b)
	} else if raw, _ := os.ReadFile(b[0]); string(raw) != handWritten {
		t.Fatal("backup differs")
	}
	if f.foreignInfo() != nil || f.read() == handWritten {
		t.Fatal("config should be ours now")
	}
	for i := 0; i < 100 && f.read() != handWritten; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if f.read() != handWritten || f.foreignInfo() == nil {
		t.Fatal("rolled back config should be foreign again")
	}

	// Once applied for good, nothing asks any more, not even after a restart.
	f.post("/api/v1/apply", `{"overwriteForeign":true}`, 200)
	f.post("/api/v1/apply", `{}`, 200)
	f.post("/api/v1/runtime/mode", `{"mode":"global"}`, 200)
	f.post("/api/v1/runtime/mode", `{"mode":"rule"}`, 200)
	f.post("/api/v1/runtime/select", `{"groupId":"`+group.ID+`","nodeName":"hk"}`, 200)
	if len(f.backups()) != 1 {
		t.Fatalf("our own config needs no backup: %v", f.backups())
	}
	_ = f.mgr.Stop()
	f.restart(model.EngineDAE, filepath.Join(f.dir, "dae"))
	f.post("/api/v1/apply", `{}`, 200)

	// A manual edit of our file counts as foreign.
	f.write(f.read() + "# mine\n")
	f.post("/api/v1/apply", `{}`, 409)
}

func TestHonkSwitchingIsNotBlocked(t *testing.T) {
	f := newFixture(t, model.EngineHonk, true)
	f.post("/api/v1/runtime/mode", `{"mode":"global"}`, 200)
	f.post("/api/v1/runtime/select", `{"groupId":"`+f.srv.state.Groups[0].ID+`","nodeName":"n-hk1"}`, 200)
	if f.read() != handWritten {
		t.Fatal("honk switches through its API only")
	}
}
