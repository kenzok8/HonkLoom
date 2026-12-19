package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"honkloom/internal/compiler"
	"honkloom/internal/model"
)

func TestDoonaUIOnlyKeptWhenInstalled(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(filepath.Join(dir, "missing-core"), filepath.Join(dir, "config.dae"), true)
	m.doonaDir = filepath.Join(dir, "doona")
	out := compiler.Render(model.DefaultState(), 2027)
	if !strings.Contains(out.ConfigDAE, "ui: '"+compiler.DoonaUIDir+"'") {
		t.Fatalf("expected rendered config to reference Doona:\n%s", out.ConfigDAE)
	}
	read := func() string {
		t.Helper()
		raw, err := os.ReadFile(m.configPath)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}

	// Not installed: only the ui line goes, the native API stays.
	if err := m.ValidateAndWrite(out); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(out.ConfigDAE, "        ui: '"+compiler.DoonaUIDir+"'\n", "", 1)
	if got := read(); got != want || !strings.Contains(got, "native_api {") {
		t.Fatalf("unexpected config without Doona:\n%s", got)
	}

	// A config left by an older panel is repaired before start.
	if err := os.WriteFile(m.configPath, []byte(out.ConfigDAE), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.dropMissingUIOnDiskLocked(); err != nil {
		t.Fatal(err)
	}
	if read() != want {
		t.Fatalf("old config was not repaired:\n%s", read())
	}
	if st, _ := os.Stat(m.configPath); st.Mode().Perm() != 0o600 {
		t.Fatalf("unexpected mode %v", st.Mode())
	}

	// Installed: the config is left alone.
	if err := os.MkdirAll(m.doonaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.doonaDir, "index.html"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.ValidateAndWrite(out); err != nil {
		t.Fatal(err)
	}
	if err := m.dropMissingUIOnDiskLocked(); err != nil {
		t.Fatal(err)
	}
	if read() != out.ConfigDAE {
		t.Fatalf("config changed although Doona is installed:\n%s", read())
	}
}
