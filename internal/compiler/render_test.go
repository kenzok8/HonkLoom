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

func TestRenderDAEPrefixesDigitLeadingTagsAndGroupNames(t *testing.T) {
	st := model.DefaultState()
	st.Global.Engine = "dae"
	st.Nodes = []model.Node{
		{ID: "n1", Tag: "1HK", Name: "1HK", Protocol: "vless", URI: "vless://1111@1.1.1.1:443#1HK", Region: "HK", Enabled: true},
		{ID: "n2", Tag: "01", Name: "01 香港", Protocol: "vless", URI: "vless://2222@2.2.2.2:443#01", Region: "HK", Enabled: true},
	}
	st.Groups = []model.Group{
		{ID: "g1", Name: "1grp", Policy: "fixed"},
	}

	out := Render(st, 2027)
	if strings.Contains(out.ConfigDAE, "\n    1HK:") || strings.Contains(out.ConfigDAE, "\n    01:") {
		t.Fatalf("digit-leading node keys must not be emitted verbatim:\n%s", out.ConfigDAE)
	}
	if !strings.Contains(out.ConfigDAE, "n_1HK:") || !strings.Contains(out.ConfigDAE, "n_01:") {
		t.Fatalf("expected prefixed node keys in config.dae:\n%s", out.ConfigDAE)
	}
	if !strings.Contains(out.ConfigDAE, "    n_1grp {") {
		t.Fatalf("expected prefixed group key in config.dae:\n%s", out.ConfigDAE)
	}

	// Honk's parser accepts non-blank keys as-is, so its output must stay unchanged.
	honk := model.DefaultState()
	honk.Nodes = []model.Node{
		{ID: "n1", Tag: "1HK", Name: "1HK", Protocol: "vless", URI: "vless://1111@1.1.1.1:443#1HK", Region: "HK", Enabled: true},
	}
	honkOut := Render(honk, 2027)
	if !strings.Contains(honkOut.ConfigDAE, "\n    1HK:") {
		t.Fatalf("honk engine must keep raw digit-leading keys:\n%s", honkOut.ConfigDAE)
	}
	if strings.Contains(honkOut.ConfigDAE, "n_1HK:") {
		t.Fatalf("honk engine must not prefix digit-leading keys:\n%s", honkOut.ConfigDAE)
	}
}

func TestRenderDeviceRoutingCompatAndPolicies(t *testing.T) {
	// 1. Backward compatibility: legacy state without device fields produces no device block.
	base := model.DefaultState()
	baseOut := Render(base, 2027)
	if strings.Contains(baseOut.ConfigDAE, "device-routing") || strings.Contains(baseOut.ConfigDAE, "sip(") {
		t.Fatalf("legacy state must not emit device routing rules:\n%s", baseOut.ConfigDAE)
	}

	// 2. Default follow-routing + specific direct devices (blacklist mode).
	st := model.DefaultState()
	st.Routing.DeviceDefaultPolicy = "route"
	st.Routing.DeviceRules = []model.DeviceRule{
		{ID: "d1", Enabled: true, Target: "192.168.1.23", Policy: "direct", Note: "TV"},
		{ID: "d2", Enabled: true, Target: "192.168.1.34/32", Policy: "direct"},
		{ID: "d3", Enabled: false, Target: "192.168.1.99", Policy: "direct"},
		{ID: "d4", Enabled: true, Target: "fd00::10", Policy: "direct"},
	}
	out := Render(st, 2027)
	wantDirect := "sip(192.168.1.23/32, 192.168.1.34/32, 'fd00::10/128') && !dport(53) -> direct(must)"
	if !strings.Contains(out.ConfigDAE, wantDirect) {
		t.Fatalf("expected %q in config.dae:\n%s", wantDirect, out.ConfigDAE)
	}
	if strings.Contains(out.ConfigDAE, "192.168.1.99") {
		t.Fatalf("disabled device rule must not be rendered")
	}
	idxDev := strings.Index(out.ConfigDAE, wantDirect)
	idxCN := strings.Index(out.ConfigDAE, "domain(geosite: cn) -> direct")
	if !(idxDev > 0 && idxCN > idxDev) {
		t.Fatalf("device routing rules must appear before domain rules (dev=%d, cn=%d)", idxDev, idxCN)
	}

	// 3. Default direct + single device allowed to follow routing (whitelist mode).
	st2 := model.DefaultState()
	st2.Routing.DeviceDefaultPolicy = "direct"
	st2.Routing.DeviceRules = []model.DeviceRule{
		{ID: "d1", Enabled: true, Target: "192.168.1.10", Policy: "route", Note: "Workstation"},
	}
	out2 := Render(st2, 2027)
	wantWL := "sip(10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 'fc00::/7', 'fe80::/10') && !sip(192.168.1.10/32) && !dport(53) -> direct(must)"
	if !strings.Contains(out2.ConfigDAE, wantWL) {
		t.Fatalf("expected whitelist catch-all %q in config.dae:\n%s", wantWL, out2.ConfigDAE)
	}

	// 4. Overlapping top-down order: specific direct before subnet route, with default direct.
	st3 := model.DefaultState()
	st3.Routing.DeviceDefaultPolicy = "direct"
	st3.Routing.DeviceRules = []model.DeviceRule{
		{ID: "d1", Enabled: true, Target: "192.168.1.23", Policy: "direct"},
		{ID: "d2", Enabled: true, Target: "192.168.1.5/24", Policy: "route"},
	}
	out3 := Render(st3, 2027)
	wantFirst := "sip(192.168.1.23/32) && !dport(53) -> direct(must)"
	wantSecond := "sip(10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 'fc00::/7', 'fe80::/10') && !sip(192.168.1.0/24) && !dport(53) -> direct(must)"
	idx1 := strings.Index(out3.ConfigDAE, wantFirst)
	idx2 := strings.Index(out3.ConfigDAE, wantSecond)
	if !(idx1 > 0 && idx2 > idx1) {
		t.Fatalf("expected ordered overlap rules:\n%s", out3.ConfigDAE)
	}

	// 5. Reverse overlap: specific route before subnet direct, with default route.
	st4 := model.DefaultState()
	st4.Routing.DeviceDefaultPolicy = "route"
	st4.Routing.DeviceRules = []model.DeviceRule{
		{ID: "d1", Enabled: true, Target: "192.168.1.10", Policy: "route"},
		{ID: "d2", Enabled: true, Target: "192.168.1.0/24", Policy: "direct"},
	}
	out4 := Render(st4, 2027)
	wantRev := "sip(192.168.1.0/24) && !sip(192.168.1.10/32) && !dport(53) -> direct(must)"
	if !strings.Contains(out4.ConfigDAE, wantRev) {
		t.Fatalf("expected reverse overlap rule %q:\n%s", wantRev, out4.ConfigDAE)
	}
}

func TestRenderDAEEngineSyntaxAndModes(t *testing.T) {
	st := model.DefaultState()
	st.Global.Engine = model.EngineDAE
	st.Global.LanInterfaces = []string{"br-lan"}
	st.Global.NativeAPIEnabled = true
	st.Global.NativeAPIListen = "127.0.0.1:9527"
	st.Nodes = []model.Node{
		{ID: "n1", Tag: "hk1", Name: "HK 01", Protocol: "vless", URI: "vless://1111@1.1.1.1:443#HK", Region: "HK", Enabled: true},
		{ID: "n2", Tag: "ssr1", Name: "Legacy SSR", Protocol: "ssr", URI: "ssr://abc", Region: "HK", Enabled: true},
		{ID: "n3", Tag: "snell1", Name: "Snell", Protocol: "snell", URI: "snell://xyz", Region: "HK", Enabled: true},
	}
	st.Groups = []model.Group{
		{ID: "g1", Name: "proxy", Policy: "selector", SelectedNode: "n1"},
		{ID: "g2", Name: "ai_service", Policy: "score", Tolerance: 60},
	}
	st.Routing.DeviceRules = []model.DeviceRule{
		{ID: "d1", Enabled: true, Target: "192.168.3.10", Policy: "direct"},
	}

	out := RenderWithOptions(st, RenderOptions{Engine: model.EngineDAE, PanelPort: 2027, Mode: "rule"})
	if out.SecretsDAE != "" {
		t.Fatalf("dae engine should not emit secrets.dae")
	}
	for _, want := range []string{
		"tproxy_port: 12345",
		"check_tolerance: 60ms",
		"api {\n    enabled: true\n    listen: '127.0.0.1:9527'\n    allow_anonymous_loopback: true\n    direct_stats: true\n}",
		"ssr1: 'ssr://abc'",
		"filter: name('hk1')\n        policy: fixed(0)",
		"policy: min_moving_avg",
		"cndns: 'https://dns.alidns.com/dns-query'",
		"fallbackdns: 'https://dns.google/dns-query'",
		"sport(2027, 22) -> must_direct",
		"sip(192.168.3.10/32) && !dport(53) -> must_direct",
	} {
		if !strings.Contains(out.ConfigDAE, want) {
			t.Fatalf("dae rule output missing %q:\n%s", want, out.ConfigDAE)
		}
	}
	for _, forbid := range []string{"snell://", "direct(must)", "experimental {", "include {", "nfqueue_enable", "-> direct\n        remote:"} {
		if strings.Contains(out.ConfigDAE, forbid) {
			t.Fatalf("dae output must not contain %q:\n%s", forbid, out.ConfigDAE)
		}
	}

	// Non-loopback API listener without secret must safely fall back to 127.0.0.1:9527.
	st.Global.NativeAPIListen = "0.0.0.0:9527"
	st.Global.ClashAPISecret = ""
	outFallback := RenderWithOptions(st, RenderOptions{Engine: model.EngineDAE, PanelPort: 2027, Mode: "rule"})
	if !strings.Contains(outFallback.ConfigDAE, "listen: '127.0.0.1:9527'") {
		t.Fatalf("expected non-loopback without secret to fall back to loopback:\n%s", outFallback.ConfigDAE)
	}

	// Global & direct modes.
	outGlobal := RenderWithOptions(st, RenderOptions{Engine: model.EngineDAE, PanelPort: 2027, Mode: "global"})
	if !strings.Contains(outGlobal.ConfigDAE, "# honkloom:mode=global") || strings.Contains(outGlobal.ConfigDAE, "domain(geosite: cn) -> direct") {
		t.Fatalf("unexpected dae global mode output:\n%s", outGlobal.ConfigDAE)
	}
	outDirect := RenderWithOptions(st, RenderOptions{Engine: model.EngineDAE, PanelPort: 2027, Mode: "direct"})
	if !strings.Contains(outDirect.ConfigDAE, "# honkloom:mode=direct") || !strings.Contains(outDirect.ConfigDAE, "fallback: direct") {
		t.Fatalf("unexpected dae direct mode output:\n%s", outDirect.ConfigDAE)
	}
}

func TestRenderGeositeServiceCustomRulesHonkAndDAE(t *testing.T) {
	st := model.DefaultState()
	st.Nodes = []model.Node{
		{ID: "n1", Tag: "hk1", Name: "HK 01", Protocol: "vless", URI: "vless://uuid@hk.example.com:443#HK", Region: "HK", Enabled: true},
	}
	st.Routing.CustomRules = []model.CustomRule{
		{ID: "r1", Enabled: true, Match: "geosite", Value: "github", Outbound: "proxy", Note: "GitHub"},
		{ID: "r2", Enabled: true, Match: "geosite", Value: "geosite:docker", Outbound: "direct", Note: "Docker"},
	}

	honkOut := RenderWithOptions(st, RenderOptions{Engine: model.EngineHonk, PanelPort: 2027, Mode: "rule"})
	if !strings.Contains(honkOut.ConfigDAE, "domain(geosite: github) -> proxy") || !strings.Contains(honkOut.ConfigDAE, "domain(geosite: docker) -> direct") {
		t.Fatalf("missing geosite rules in honk config:\n%s", honkOut.ConfigDAE)
	}
	daeOut := RenderWithOptions(st, RenderOptions{Engine: model.EngineDAE, PanelPort: 2027, Mode: "rule"})
	if !strings.Contains(daeOut.ConfigDAE, "domain(geosite:github) -> proxy") || !strings.Contains(daeOut.ConfigDAE, "domain(geosite:docker) -> direct") {
		t.Fatalf("missing geosite rules in dae config:\n%s", daeOut.ConfigDAE)
	}
}

func TestRenderDirectFallbackKeepsOverseasDNSProxied(t *testing.T) {
	st := model.DefaultState()
	st.Nodes = []model.Node{{ID: "n1", Tag: "hk1", Name: "HK 01", Protocol: "vless", URI: "vless://1111@1.1.1.1:443#HK", Region: "HK", Enabled: true}}
	st.Routing.Fallback = "direct"
	st.Routing.CustomRules = []model.CustomRule{{ID: "c1", Enabled: true, Match: "domain", Value: "example.com", Outbound: "removed_group"}}

	honk := Render(st, 2027).ConfigDAE
	for _, want := range []string{"    fallback: direct\n", "-> proxy\n        local:", "domain(example.com) -> proxy"} {
		if !strings.Contains(honk, want) {
			t.Fatalf("honk output missing %q:\n%s", want, honk)
		}
	}

	dae := func(mode string) string {
		return RenderWithOptions(st, RenderOptions{Engine: model.EngineDAE, PanelPort: 2027, Mode: mode}).ConfigDAE
	}
	rule := dae("rule")
	for _, want := range []string{"    fallback: direct\n", "    domain(full: dns.google) -> proxy\n", "domain(example.com) -> proxy"} {
		if !strings.Contains(rule, want) {
			t.Fatalf("dae output missing %q:\n%s", want, rule)
		}
	}
	if global := dae("global"); !strings.Contains(global, "    fallback: proxy\n") {
		t.Fatalf("global mode must stay proxied:\n%s", global)
	}
	st.DNS.OverseasUpstream = "tcp+udp://8.8.8.8:53"
	if ipRule := dae("rule"); !strings.Contains(ipRule, "    dip(8.8.8.8) -> proxy\n") {
		t.Fatalf("IP upstream must stay proxied:\n%s", ipRule)
	}
	st.Routing.Fallback = "proxy"
	if normal := dae("rule"); strings.Contains(normal, "dip(8.8.8.8) -> proxy") {
		t.Fatalf("extra DNS rule must only appear with a direct fallback:\n%s", normal)
	}
}
