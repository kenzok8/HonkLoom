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

func TestRenderHonorsScenarioOrderAndRawSnippet(t *testing.T) {
	st := model.DefaultState()
	st.Routing.ScenarioOrder = []string{"china", "ai", "media", "private", "steam", "quic", "ads"}
	st.Routing.RawRoutingSnippet = "domain(suffix: example.org) -> direct"

	out := Render(st, 2027)
	idxSnippet := strings.Index(out.ConfigDAE, "domain(suffix: example.org) -> direct")
	idxChina := strings.Index(out.ConfigDAE, "domain(geosite: cn) -> direct")
	idxAI := strings.Index(out.ConfigDAE, "geosite: openai")
	if idxSnippet < 0 || idxChina < 0 || idxAI < 0 {
		t.Fatalf("expected snippet, china, and ai rules in config.dae")
	}
	if !(idxSnippet < idxChina && idxChina < idxAI) {
		t.Fatalf("expected order snippet(%d) < china(%d) < ai(%d)", idxSnippet, idxChina, idxAI)
	}
}

func TestRenderScenarioOverrides(t *testing.T) {
	st := model.DefaultState()
	st.Routing.ScenarioOverrides = map[string]model.ScenarioOverride{
		"ai": {
			Domains:  []string{"openai.com", "claude.ai", "grok.com", "geosite:anthropic"},
			Outbound: "ai_service",
		},
		"quic": {
			RawLines: []string{"l4proto(udp) && dport(443) -> block"},
		},
	}

	out := Render(st, 2027)
	wantAI := "domain(suffix: openai.com, suffix: claude.ai, suffix: grok.com, geosite: anthropic) -> ai_service"
	if !strings.Contains(out.ConfigDAE, wantAI) {
		t.Fatalf("expected custom AI override %q in config.dae:\n%s", wantAI, out.ConfigDAE)
	}
	if !strings.Contains(out.ConfigDAE, "l4proto(udp) && dport(443) -> block") {
		t.Fatalf("expected custom QUIC raw line in config.dae")
	}
}

func TestRenderLocalModeOmitsLanInterface(t *testing.T) {
	st := model.DefaultState()
	st.Global.DeployRole = "local"
	st.Global.LanInterfaces = []string{"eth0"}
	out := Render(st, 2027)
	if strings.Contains(out.ConfigDAE, "lan_interface:") {
		t.Fatalf("expected local deploy role to omit lan_interface:\n%s", out.ConfigDAE)
	}

	st.Global.DeployRole = "gateway"
	st.Global.LanInterfaces = []string{"br-lan", "eth1"}
	out2 := Render(st, 2027)
	if !strings.Contains(out2.ConfigDAE, "lan_interface: 'br-lan,eth1'") {
		t.Fatalf("expected gateway deploy role to emit multi lan_interface:\n%s", out2.ConfigDAE)
	}
}

func TestRenderDeduplicatesCanonicalNodesAndSupportsCustomRegionGroups(t *testing.T) {
	st := model.DefaultState()
	st.Nodes = []model.Node{
		{ID: "n1", Tag: "HK_2", Name: "HK Main", Protocol: "vless", URI: "vless://1111@1.1.1.1:443?encryption=none&sni=a.com#HK-Main", Region: "HK", Enabled: true},
		// Same underlying endpoint with different fragment and swapped query order: must be deduplicated!
		{ID: "n2", Tag: "HK_Dup", Name: "HK Alias", Protocol: "vless", URI: "vless://1111@1.1.1.1:443?sni=a.com&encryption=none#HK-Alias", Region: "HK", Enabled: true},
		// Tag collision test: HK + HK should not collide with HK_2
		{ID: "n3", Tag: "HK", Name: "Custom Home", Protocol: "vless", URI: "vless://2222@2.2.2.2:443?encryption=none#Home-1", Region: "家宽", RegionCustom: true, Enabled: true},
		{ID: "n4", Tag: "HK", Name: "Canada Relay", Protocol: "vless", URI: "vless://3333@3.3.3.3:443?encryption=none#CA-1", Region: "CA", Enabled: true},
	}
	st.Groups = []model.Group{
		{ID: "g-home", Name: "home_line", Policy: "score", Filter: model.GroupFilter{Regions: []string{"家宽", "CA"}}},
	}

	out := Render(st, 2027)
	if strings.Contains(out.ConfigDAE, "HK-Alias") {
		t.Fatalf("duplicate canonical endpoint must be omitted from config.dae:\n%s", out.ConfigDAE)
	}
	if !strings.Contains(out.ConfigDAE, "HK_3:") {
		t.Fatalf("expected non-colliding tag HK_3 when HK_2 already taken:\n%s", out.ConfigDAE)
	}
	if !strings.Contains(out.ConfigDAE, "filter: name('HK', 'HK_3')") {
		t.Fatalf("expected custom region group to emit exact matched node tags:\n%s", out.ConfigDAE)
	}
}
