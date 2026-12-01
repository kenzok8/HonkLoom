package compiler

import (
	"strings"
	"testing"

	"honkloom/internal/model"
)

func TestRenderIsolatesSecretsAndUsesHonkSyntax(t *testing.T) {
	st := model.DefaultState()
	st.Global.ClashAPISecret = "super-secret-2027"
	st.Nodes = []model.Node{
		{ID: "n1", Tag: "hk1", Name: "HK 01", Protocol: "vless", URI: "vless://1111@1.1.1.1:443#HK", Region: "HK", Enabled: true},
		{ID: "n2", Tag: "ssr1", Name: "Old SSR", Protocol: "ssr", URI: "ssr://abc", Region: "HK", Enabled: true},
	}

	out := Render(st, 2027)
	if !strings.Contains(out.ConfigDAE, "include {\n    secrets.dae\n}") {
		t.Fatalf("missing include secrets.dae")
	}
	if strings.Contains(out.ConfigDAE, "secret:") {
		t.Fatalf("config.dae must never contain secret field")
	}
	if !strings.Contains(out.SecretsDAE, "secret: 'super-secret-2027'") {
		t.Fatalf("secrets.dae missing clash api secret")
	}
	if strings.Contains(out.ConfigDAE, "ssr://") {
		t.Fatalf("SSR node must be excluded from rendered config.dae")
	}
	if !strings.Contains(out.ConfigDAE, "policy: score") {
		t.Fatalf("expected Honk score policy")
	}
	if !strings.Contains(out.ConfigDAE, "tolerance: 50\n") {
		t.Fatalf("expected plain integer tolerance without ms suffix")
	}
	if !strings.Contains(out.ConfigDAE, "sport(2027, 22) -> direct(must)") {
		t.Fatalf("expected anti-lockout guard for panel port 2027 and SSH")
	}
}
