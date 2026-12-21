package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"honkloom/internal/compiler"
)

func TestReplacedConfigIsBackedUp(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.dae")
	secrets := filepath.Join(dir, "secrets.dae")
	m := NewManager(filepath.Join(dir, "missing-core"), cfg, true)
	m.SetStateDir(dir)
	put := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list := func(ext string) []string {
		l, _ := filepath.Glob(filepath.Join(dir, "backup", "honkloom-*"+ext))
		return l
	}
	out := compiler.RenderOutput{ConfigDAE: generatedMark + ".\nnative_api {\n    listen: '127.0.0.1:9527'\n}\n", SecretsDAE: "new"}
	write := func() {
		t.Helper()
		if err := m.ValidateAndWrite(out); err != nil {
			t.Fatal(err)
		}
	}

	// Nothing to keep for a missing or empty file.
	write()
	put(cfg, "\n")
	write()
	if len(list("")) != 0 {
		t.Fatalf("unexpected backups %v", list(""))
	}

	// The service changing its own lines does not make the config foreign.
	put(cfg, strings.Replace(out.ConfigDAE, "127.0.0.1", "192.168.1.1", 1))
	if _, _, foreign := m.ForeignConfig(); foreign {
		t.Fatal("listen rewrite must not count as a manual edit")
	}

	// Other tools' files in the same folder stay; ours are limited.
	if err := os.MkdirAll(filepath.Join(dir, "backup"), 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "backup", "daede-20260101-000000.dae")
	put(other, "x")
	for _, s := range []string{"a", "b", "c", "d", "e"} {
		put(cfg, "mine "+s)
		put(secrets, "secret "+s)
		if _, _, foreign := m.ForeignConfig(); !foreign {
			t.Fatal("hand-written config not recognised")
		}
		write()
		time.Sleep(2 * time.Millisecond)
	}
	put(cfg, "mine e")
	put(secrets, "secret e")
	write()
	got := list(".dae")
	if len(got) != backupKeep || len(list(".secrets")) != backupKeep {
		t.Fatalf("backups %v", list(""))
	}
	last, _ := os.ReadFile(got[2])
	lastSecrets, _ := os.ReadFile(strings.TrimSuffix(got[2], ".dae") + ".secrets")
	if string(last) != "mine e" || string(lastSecrets) != "secret e" {
		t.Fatalf("last backup %q %q", last, lastSecrets)
	}
	if st, _ := os.Stat(got[2]); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal(err)
	}

	// An older panel left no record: its own config is not foreign but is kept once.
	old := NewManager(filepath.Join(dir, "missing-core"), cfg, true)
	if _, _, foreign := old.ForeignConfig(); foreign {
		t.Fatal("generated config treated as foreign")
	}

	// No backup, no write.
	if err := os.RemoveAll(filepath.Join(dir, "backup")); err != nil {
		t.Fatal(err)
	}
	put(filepath.Join(dir, "backup"), "in the way")
	put(cfg, "mine")
	put(secrets, "keep")
	if err := m.ValidateAndWrite(out); err == nil {
		t.Fatal("expected a backup error")
	}
	c, _ := os.ReadFile(cfg)
	s, _ := os.ReadFile(secrets)
	if string(c) != "mine" || string(s) != "keep" {
		t.Fatalf("files changed: %q %q", c, s)
	}
	if tmp, _ := filepath.Glob(filepath.Join(dir, "*.tmp.*")); len(tmp) != 0 {
		t.Fatalf("leftovers %v", tmp)
	}
}
