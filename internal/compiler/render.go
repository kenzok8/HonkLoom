package compiler

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"

	"honkloom/internal/model"
)

var regionRegexMap = map[string]string{
	"HK": `HK|Hong\s*Kong|香港|港`,
	"TW": `TW|Taiwan|台湾|台|新北|台北|彰化`,
	"JP": `JP|Japan|日本|东京|大阪|埼玉`,
	"SG": `SG|Singapore|新加坡|狮城`,
	"US": `US|United\s*States|美国|美|硅谷|洛杉矶|西雅图|圣何塞`,
	"KR": `KR|Korea|韩国|首尔|韩`,
	"DE": `DE|Germany|德国|法兰克福`,
	"UK": `UK|GB|Britain|英国|伦敦`,
}

// DoonaUIDir is where luci-app-honk installs the optional Doona web UI.
const DoonaUIDir = "/usr/share/doona"

var doonaUILineRegex = regexp.MustCompile(`(?m)^[ \t]*ui:[ \t]*['"]?` + DoonaUIDir + `/?['"]?[ \t]*\r?\n`)

// StripDoonaUI removes the Doona ui line: honk-core refuses to start when that directory is missing.
func StripDoonaUI(cfg string) string {
	return doonaUILineRegex.ReplaceAllString(cfg, "")
}

const infoExcludeRegex = `官网|剩余|流量|套餐|免费|订阅|到期|过期|重置|直连|续费|应急|公告|通知|网址|客服|Expire|Traffic`

func sanitizeQuote(s string) string {
	out := strings.NewReplacer("'", "", "\n", "", "\r", "").Replace(strings.TrimSpace(s))
	return strings.TrimRight(out, `\`)
}

func sanitizeURIForDAE(s string) string {
	out := strings.NewReplacer("'", "%27", "\n", "", "\r", "").Replace(strings.TrimSpace(s))
	return strings.TrimRight(out, `\`)
}

func sanitizeRuleArg(s string) string {
	return strings.NewReplacer("'", "", "\n", "", "\r", "", "(", "", ")", "", "{", "", "}", "", "->", "").Replace(strings.TrimSpace(s))
}

func sanitizeRawLine(s string) string {
	return strings.NewReplacer("\n", "", "\r", "", "{", "", "}", "").Replace(strings.TrimSpace(s))
}

func safeIdent(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "proxy"
	}
	return b.String()
}

// daeSafeIdent returns a key that is a valid dae declaration identifier.
// dae's grammar (dae_config.g4) requires declaration keys to be ID tokens
// matching [A-Za-z_][...]; a leading digit or '-' is tokenized as NON_ID and
// makes the whole config fail to parse ("mismatched input ':' expecting '}'").
// Prefix such keys with "n_" so they stay valid identifiers. Honk's parser
// accepts any non-blank key, so this is only used on the dae engine.
func daeSafeIdent(s string) string {
	out := safeIdent(s)
	if c := out[0]; !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_') {
		out = "n_" + out
	}
	return out
}

func EnabledNodes(st model.AppState) []model.Node {
	return EnabledNodesForEngine(st, st.Global.Engine)
}

func EnabledNodesForEngine(st model.AppState, engine string) []model.Node {
	isDAE := strings.EqualFold(strings.TrimSpace(engine), model.EngineDAE)
	enabledSubs := map[string]bool{}
	for _, s := range st.Subscriptions {
		if s.Enabled {
			enabledSubs[s.ID] = true
		}
	}
	seenKeys := map[string]bool{}
	var out []model.Node
	for _, n := range st.Nodes {
		if !n.Enabled || strings.TrimSpace(n.URI) == "" {
			continue
		}
		low := strings.ToLower(strings.TrimSpace(n.URI))
		if strings.HasPrefix(low, "snell://") || (!isDAE && strings.HasPrefix(low, "ssr://")) {
			continue
		}
		if n.SubID != "" && !enabledSubs[n.SubID] {
			continue
		}
		// Deduplicate by canonical endpoint fingerprint so core never fails with duplicate-node-id.
		key := model.CanonicalNodeKey(n.URI)
		if key != "" {
			if seenKeys[key] {
				continue
			}
			seenKeys[key] = true
		}
		out = append(out, n)
	}
	return out
}

// BuildEmittedTagMap returns node.ID -> emitted node tag matching renderHonk/renderDAE.
func BuildEmittedTagMap(st model.AppState, engine string) map[string]string {
	activeNodes := EnabledNodesForEngine(st, engine)
	res := make(map[string]string, len(activeNodes))
	usedTags := map[string]bool{}
	for i, n := range activeNodes {
		ident := safeIdent
		if strings.EqualFold(strings.TrimSpace(engine), model.EngineDAE) {
			ident = daeSafeIdent
		}
		base := ident(n.Tag)
		if base == "" || base == "proxy" {
			base = fmt.Sprintf("n_%d", i+1)
		}
		tag := base
		for suffix := 2; usedTags[tag]; suffix++ {
			tag = fmt.Sprintf("%s_%d", base, suffix)
		}
		usedTags[tag] = true
		if n.ID != "" {
			res[n.ID] = tag
		}
	}
	return res
}

// MatchNodes evaluates a Group's filter against active nodes so the UI can show
// exact live matched counts and candidate lists.
func MatchNodes(g model.Group, active []model.Node) []model.Node {
	f := g.Filter
	subSet := map[string]bool{}
	for _, id := range f.SubIDs {
		if strings.TrimSpace(id) != "" {
			subSet[id] = true
		}
	}
	regSet := map[string]bool{}
	for _, r := range f.Regions {
		if u := strings.ToUpper(strings.TrimSpace(r)); u != "" {
			regSet[u] = true
		}
	}
	manualSet := map[string]bool{}
	for _, m := range f.ManualNodeTags {
		if t := strings.TrimSpace(m); t != "" {
			manualSet[t] = true
		}
	}
	hasOtherFilter := len(subSet) > 0 || len(regSet) > 0 || len(f.IncludeKeywords) > 0 || len(f.ExcludeKeywords) > 0
	var matched []model.Node
	for _, n := range active {
		if len(manualSet) > 0 && (manualSet[n.ID] || manualSet[n.Tag] || manualSet[n.Name]) {
			matched = append(matched, n)
			continue
		}
		if len(manualSet) > 0 && !hasOtherFilter {
			continue
		}
		if len(subSet) > 0 && !subSet[n.SubID] {
			continue
		}
		if len(regSet) > 0 && !regSet[strings.ToUpper(n.Region)] {
			continue
		}
		lowName := strings.ToLower(n.Name)
		if len(f.IncludeKeywords) > 0 {
			hit := false
			for _, kw := range f.IncludeKeywords {
				kw = strings.ToLower(strings.TrimSpace(kw))
				if kw != "" && strings.Contains(lowName, kw) {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
		}
		excluded := false
		for _, kw := range f.ExcludeKeywords {
			kw = strings.ToLower(strings.TrimSpace(kw))
			if kw != "" && strings.Contains(lowName, kw) {
				excluded = true
				break
			}
		}
		if excluded {
			continue
		}
		matched = append(matched, n)
	}
	return matched
}

type RenderOutput struct {
	ConfigDAE  string
	SecretsDAE string
}

type RenderOptions struct {
	Engine    string // honk | dae
	PanelPort int
	Mode      string // rule | global | direct (applied by dae engine)
}

// Render compiles AppState into config.dae (and isolated secrets.dae for Honk).
func Render(st model.AppState, panelPort int) RenderOutput {
	return RenderWithOptions(st, RenderOptions{
		Engine:    st.Global.Engine,
		PanelPort: panelPort,
		Mode:      "rule",
	})
}

func RenderWithOptions(st model.AppState, opts RenderOptions) RenderOutput {
	if opts.PanelPort <= 0 {
		opts.PanelPort = 2027
	}
	if strings.EqualFold(strings.TrimSpace(opts.Engine), model.EngineDAE) {
		return renderDAE(st, opts)
	}
	return renderHonk(st, opts.PanelPort)
}

// renderHonk compiles AppState into Honk-native config.dae and isolated secrets.dae.
// Never puts secret fields into config.dae (which would force Honk into read-only mode).
func renderHonk(st model.AppState, panelPort int) RenderOutput {
	if panelPort <= 0 {
		panelPort = 2027
	}
	var b strings.Builder
	b.WriteString("# Generated by HonkLoom. Listener secrets are isolated in secrets.dae.\n")
	b.WriteString("include {\n    secrets.dae\n}\n\n")

	// global {}
	g := st.Global
	var cleanLans []string
	if strings.ToLower(strings.TrimSpace(g.DeployRole)) != "local" {
		for _, it := range g.LanInterfaces {
			if c := sanitizeQuote(it); c != "" {
				cleanLans = append(cleanLans, c)
			}
		}
	}
	lan := strings.Join(cleanLans, ",")
	wan := sanitizeQuote(g.WanInterface)
	if wan == "" {
		wan = "auto"
	}
	dial := sanitizeQuote(g.DialMode)
	if dial == "" {
		dial = "domain"
	}
	logLevel := sanitizeQuote(g.LogLevel)
	if logLevel == "" {
		logLevel = "info"
	}
	dataDir := sanitizeQuote(g.DataDir)
	if dataDir == "" {
		dataDir = "/etc/honk"
	}
	checkInt := sanitizeQuote(g.CheckInterval)
	if checkInt == "" {
		checkInt = "300s"
	}
	tcpURL := sanitizeQuote(g.TcpCheckURL)
	if tcpURL == "" {
		tcpURL = "https://www.gstatic.com/generate_204"
	}
	udpDNS := sanitizeQuote(g.UdpCheckDNS)
	if udpDNS == "" {
		udpDNS = "dns.google.com:53, 8.8.8.8"
	}
	bootRes := sanitizeQuote(g.BootstrapResolver)
	if bootRes == "" {
		bootRes = "1.1.1.1:53"
	}

	b.WriteString("global {\n")
	fmt.Fprintf(&b, "    wan_interface: %s\n", wan)
	if lan != "" {
		fmt.Fprintf(&b, "    lan_interface: '%s'\n", lan)
	}
	fmt.Fprintf(&b, "    log_level: %s\n", logLevel)
	fmt.Fprintf(&b, "    dial_mode: %s\n", dial)
	fmt.Fprintf(&b, "    allow_insecure: %t\n", g.AllowInsecure)
	fmt.Fprintf(&b, "    auto_config_kernel_parameter: %t\n", g.AutoConfigKernelParameter)
	fmt.Fprintf(&b, "    data_dir: '%s'\n", dataDir)
	b.WriteString("    log_file: ''\n")
	fmt.Fprintf(&b, "    tcp_check_url: '%s'\n", tcpURL)
	b.WriteString("    tcp_check_http_method: HEAD\n")
	fmt.Fprintf(&b, "    udp_check_dns: %s\n", udpDNS)
	fmt.Fprintf(&b, "    check_interval: %s\n", checkInt)
	fmt.Fprintf(&b, "    bootstrap_resolver: '%s'\n", bootRes)
	fmt.Fprintf(&b, "    store_subscribe: %t\n", g.StoreSubscribe)
	fmt.Fprintf(&b, "    nfqueue_enable: %t\n", g.NfqueueEnable)
	b.WriteString("}\n\n")

	// experimental {} (strictly NO secret field in config.dae)
	b.WriteString("experimental {\n")
	if g.NativeAPIEnabled {
		listen := sanitizeQuote(g.NativeAPIListen)
		if listen == "" {
			listen = "127.0.0.1:9527"
		}
		b.WriteString("    native_api {\n")
		b.WriteString("        enabled: true\n")
		fmt.Fprintf(&b, "        listen: '%s'\n", listen)
		b.WriteString("        password_auth: true\n")
		b.WriteString("        allow_anonymous_loopback: false\n")
		b.WriteString("        config_write: true\n")
		b.WriteString("        ui: '" + DoonaUIDir + "'\n")
		b.WriteString("    }\n")
	}
	if g.ClashAPIEnabled {
		cl := sanitizeQuote(g.ClashAPIListen)
		if cl == "" {
			cl = "127.0.0.1:9090"
		}
		b.WriteString("    clash_api {\n")
		fmt.Fprintf(&b, "        external_controller: '%s'\n", cl)
		b.WriteString("        default_mode: Rule\n")
		b.WriteString("    }\n")
	}
	b.WriteString("    cache_file {\n        enabled: true\n    }\n")
	b.WriteString("}\n\n")

	// node {} — emit enabled deduplicated nodes directly so SSR, info & duplicate nodes are never passed to core.
	activeNodes := EnabledNodesForEngine(st, model.EngineHonk)
	emittedTagByID := map[string]string{}
	emittedTagByKey := map[string]string{}
	if len(activeNodes) > 0 {
		b.WriteString("node {\n")
		usedTags := map[string]bool{}
		for i, n := range activeNodes {
			base := safeIdent(n.Tag)
			if base == "" || base == "proxy" {
				base = fmt.Sprintf("n_%d", i+1)
			}
			tag := base
			for suffix := 2; usedTags[tag]; suffix++ {
				tag = fmt.Sprintf("%s_%d", base, suffix)
			}
			usedTags[tag] = true
			if n.ID != "" {
				emittedTagByID[n.ID] = tag
			}
			if k := model.CanonicalNodeKey(n.URI); k != "" {
				emittedTagByKey[k] = tag
			}
			fmt.Fprintf(&b, "    %s: '%s'\n", tag, sanitizeURIForDAE(n.URI))
		}
		b.WriteString("}\n\n")
	}

	resolveEmittedTag := func(n model.Node) string {
		if n.ID != "" {
			if t, ok := emittedTagByID[n.ID]; ok {
				return t
			}
		}
		if k := model.CanonicalNodeKey(n.URI); k != "" {
			if t, ok := emittedTagByKey[k]; ok {
				return t
			}
		}
		return safeIdent(n.Tag)
	}

	// group {}
	groups := st.Groups
	if len(groups) == 0 {
		groups = []model.Group{{Name: "proxy", Policy: "score", Tolerance: 50, Final: "direct"}}
	}
	seenGroups := map[string]bool{}
	firstGroup := ""
	b.WriteString("group {\n")
	for _, grp := range groups {
		gname := safeIdent(grp.Name)
		if seenGroups[gname] {
			continue
		}
		seenGroups[gname] = true
		if firstGroup == "" {
			firstGroup = gname
		}
		pol := normalizeHonkPolicy(grp.Policy)
		fmt.Fprintf(&b, "    %s {\n", gname)

		if grp.SelectedNode != "" && pol == "selector" {
			sel := ""
			for _, n := range activeNodes {
				if n.ID == grp.SelectedNode {
					sel = resolveEmittedTag(n)
					break
				}
			}
			if sel == "" {
				for _, n := range activeNodes {
					if n.Tag == grp.SelectedNode || n.Name == grp.SelectedNode {
						sel = resolveEmittedTag(n)
						break
					}
				}
			}
			if sel != "" {
				fmt.Fprintf(&b, "        default: '%s'\n", sanitizeQuote(sel))
			}
		}

		f := grp.Filter
		hasFilter := len(f.SubIDs) > 0 || len(f.Regions) > 0 || len(f.IncludeKeywords) > 0 || len(f.ExcludeKeywords) > 0 || len(f.ManualNodeTags) > 0
		hasExplicitScope := len(f.SubIDs) > 0 || len(f.ManualNodeTags) > 0
		emittedExact := false
		if hasFilter && len(activeNodes) > 0 {
			matched := MatchNodes(grp, activeNodes)
			if len(matched) > 0 {
				names := make([]string, 0, len(matched))
				seenN := map[string]bool{}
				for _, n := range matched {
					t := resolveEmittedTag(n)
					if t != "" && !seenN[t] {
						seenN[t] = true
						names = append(names, fmt.Sprintf("'%s'", sanitizeQuote(t)))
					}
				}
				if len(names) > 0 {
					fmt.Fprintf(&b, "        filter: name(%s)\n", strings.Join(names, ", "))
					emittedExact = true
				}
			} else if hasExplicitScope {
				// Prevent stale SubIDs or ManualNodeTags from broadening to all nodes.
				b.WriteString("        filter: name('__honkloom_empty__')\n")
				emittedExact = true
			}
		}
		if !emittedExact && len(activeNodes) > 0 {
			preds := []string{fmt.Sprintf("!name(regex: '%s')", infoExcludeRegex)}
			if len(grp.Filter.Regions) > 0 {
				var pats []string
				for _, r := range grp.Filter.Regions {
					code := strings.ToUpper(strings.TrimSpace(r))
					if p, ok := regionRegexMap[code]; ok {
						pats = append(pats, p)
					} else if code != "" && code != "OTHER" {
						pats = append(pats, regexp.QuoteMeta(sanitizeQuote(code)))
					}
				}
				if len(pats) > 0 {
					preds = append(preds, fmt.Sprintf("name(regex: '%s')", strings.Join(pats, "|")))
				}
			}
			if len(grp.Filter.IncludeKeywords) > 0 {
				var kws []string
				for _, kw := range grp.Filter.IncludeKeywords {
					if c := sanitizeQuote(kw); c != "" {
						kws = append(kws, fmt.Sprintf("keyword: '%s'", c))
					}
				}
				if len(kws) > 0 {
					preds = append(preds, fmt.Sprintf("name(%s)", strings.Join(kws, ", ")))
				}
			}
			for _, kw := range grp.Filter.ExcludeKeywords {
				if c := sanitizeQuote(kw); c != "" {
					preds = append(preds, fmt.Sprintf("!name(keyword: '%s')", c))
				}
			}
			fmt.Fprintf(&b, "        filter: %s\n", strings.Join(preds, " && "))
		}
		fmt.Fprintf(&b, "        policy: %s\n", pol)
		// Honk requires tolerance as a plain integer (ms) without "ms" suffix.
		if pol == "urltest" && grp.Tolerance > 0 {
			fmt.Fprintf(&b, "        tolerance: %d\n", grp.Tolerance)
		}
		if grp.Final == "direct" || grp.Final == "block" {
			fmt.Fprintf(&b, "        final: %s\n", grp.Final)
		}
		b.WriteString("    }\n")
	}
	b.WriteString("}\n\n")

	// dns {}
	fallback := safeIdent(st.Routing.Fallback)
	if !seenGroups[fallback] && fallback != "direct" {
		fallback = firstGroup
	}
	// Overseas DNS and stale group names must stay proxied even when unmatched traffic goes direct.
	proxyGroup := fallback
	if fallback == "direct" {
		proxyGroup = firstGroup
	}
	cnDNS := sanitizeQuote(st.DNS.DomesticUpstream)
	if cnDNS == "" {
		cnDNS = "https://223.5.5.5/dns-query?tls_server_name=dns.alidns.com"
	}
	osDNS := sanitizeQuote(st.DNS.OverseasUpstream)
	if osDNS == "" {
		osDNS = "https://8.8.8.8/dns-query?tls_server_name=dns.google"
	}
	locDNS := sanitizeQuote(st.DNS.LocalUpstream)
	if locDNS == "" {
		locDNS = "udp://127.0.0.1:53"
	}

	b.WriteString("dns {\n")
	cs := sanitizeRuleArg(st.DNS.ClientSubnet)
	if cs == "" {
		cs = "auto"
	}
	fmt.Fprintf(&b, "    client_subnet: %s\n", cs)
	b.WriteString("    upstream {\n")
	fmt.Fprintf(&b, "        default: '%s' -> direct\n", cnDNS)
	fmt.Fprintf(&b, "        remote: '%s' -> %s\n", osDNS, proxyGroup)
	fmt.Fprintf(&b, "        local: '%s' -> direct\n", locDNS)
	b.WriteString("    }\n")
	b.WriteString("    routing {\n")
	b.WriteString("        request {\n")
	if st.Routing.BlockAds {
		b.WriteString("            qname(geosite: category-ads-all) -> reject\n")
	}
	b.WriteString("            qname(geosite: private) -> local\n")
	b.WriteString("            qname(geosite: cn) -> default\n")
	b.WriteString("            fallback: remote\n")
	b.WriteString("        }\n")
	b.WriteString("        response {\n")
	b.WriteString("            upstream(remote) -> accept\n")
	b.WriteString("            qname(geosite: private) -> accept\n")
	b.WriteString("            ip(geoip: cn) -> accept\n")
	b.WriteString("            fallback: remote\n")
	b.WriteString("        }\n")
	b.WriteString("    }\n")
	b.WriteString("}\n\n")

	// routing {} — includes anti-lockout guards (SSH, panel port, DNS, proxies, DSCP 4).
	b.WriteString("routing {\n")
	b.WriteString("    dip(224.0.0.0/3, 'ff00::/8') -> direct\n")
	b.WriteString("    pname(honkloom, AdGuardHome, mosdns, mihomo, sing-box, clash, frpc, xray, v2ray) -> direct(must)\n")
	b.WriteString("    pname(qbittorrent, transmission-da, aria2c) -> direct(must)\n")
	b.WriteString("    dscp(4) -> direct(must)\n")
	b.WriteString("    pname(dnsmasq) && l4proto(udp) && dport(53) -> direct(must)\n")
	fmt.Fprintf(&b, "    sport(%d, 22) -> direct(must)\n", panelPort)
	b.WriteString("    # honk:local-direct-begin\n")
	b.WriteString("    # honk:local-direct-end\n")
	b.WriteString("    l4proto(udp) && dport(123) -> direct\n")
	b.WriteString("    domain(connectivitycheck.gstatic.com, msftconnecttest.com) -> direct\n")

	// Per-device source IP routing (above custom domain rules and scenarios)
	if devLines := renderDeviceRoutingLines(st.Routing, "direct(must)"); len(devLines) > 0 {
		b.WriteString("    # honkloom:device-routing-begin\n")
		for _, ln := range devLines {
			fmt.Fprintf(&b, "    %s\n", ln)
		}
		b.WriteString("    # honkloom:device-routing-end\n")
	}

	resolveOut := func(candidate, def string) string {
		c := strings.TrimSpace(candidate)
		if c == "" {
			c = def
		}
		if c == "direct" || c == "direct(must)" || c == "block" {
			return c
		}
		id := safeIdent(c)
		if seenGroups[id] {
			return id
		}
		return proxyGroup
	}

	// User custom rules (highest priority after anti-lockout guards)
	for _, r := range st.Routing.CustomRules {
		if !r.Enabled || strings.TrimSpace(r.Value) == "" {
			continue
		}
		out := resolveOut(r.Outbound, fallback)
		switch r.Match {
		case "raw":
			if val := sanitizeRawLine(r.Value); val != "" {
				fmt.Fprintf(&b, "    %s\n", val)
			}
		case "geosite":
			if val := strings.TrimSpace(strings.TrimPrefix(sanitizeRuleArg(r.Value), "geosite:")); val != "" {
				fmt.Fprintf(&b, "    domain(geosite: %s) -> %s\n", val, out)
			}
		case "domain":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    domain(%s) -> %s\n", val, out)
			}
		case "suffix":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    domain(suffix: %s) -> %s\n", val, out)
			}
		case "keyword":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    domain(keyword: %s) -> %s\n", val, out)
			}
		case "dip":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    dip(%s) -> %s\n", val, out)
			}
		case "pname":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    pname(%s) -> %s\n", val, out)
			}
		}
	}

	// Custom raw routing snippet preserved across UI edits
	if snip := strings.TrimSpace(st.Routing.RawRoutingSnippet); snip != "" {
		b.WriteString("    # honkloom:custom-snippet-begin\n")
		for _, ln := range strings.Split(strings.ReplaceAll(snip, "\r\n", "\n"), "\n") {
			t := sanitizeRawLine(ln)
			if t == "" {
				continue
			}
			fmt.Fprintf(&b, "    %s\n", t)
		}
		b.WriteString("    # honkloom:custom-snippet-end\n")
	}

	// Built-in scenario blocks emitted strictly in user-dragged priority order
	formatDomainItem := func(raw string) string {
		s := strings.TrimSpace(sanitizeQuote(raw))
		if s == "" {
			return ""
		}
		low := strings.ToLower(s)
		for _, pfx := range []string{"geosite:", "suffix:", "full:", "keyword:", "regexp:"} {
			if strings.HasPrefix(low, pfx) {
				rest := strings.TrimSpace(s[len(pfx):])
				if rest == "" {
					return ""
				}
				return pfx + " " + rest
			}
		}
		return "suffix: " + s
	}
	emitOverride := func(ov model.ScenarioOverride, out string, keepIPRule string) bool {
		hasDom := len(ov.Domains) > 0
		hasRaw := len(ov.RawLines) > 0
		if !hasDom && !hasRaw {
			return false
		}
		if hasDom {
			var parts []string
			for _, d := range ov.Domains {
				if f := formatDomainItem(d); f != "" {
					parts = append(parts, f)
				}
			}
			if keepIPRule != "" && !hasRaw {
				b.WriteString("    " + keepIPRule + "\n")
			}
			if len(parts) > 0 {
				fmt.Fprintf(&b, "    domain(%s) -> %s\n", strings.Join(parts, ", "), out)
			}
		}
		for _, ln := range ov.RawLines {
			t := sanitizeRawLine(ln)
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			if !strings.Contains(t, "->") {
				fmt.Fprintf(&b, "    %s -> %s\n", t, out)
			} else {
				fmt.Fprintf(&b, "    %s\n", t)
			}
		}
		return true
	}

	defaultOrder := []string{"private", "ads", "quic", "ai", "media", "steam", "china"}
	order := st.Routing.ScenarioOrder
	if len(order) == 0 {
		order = defaultOrder
	}
	emitted := map[string]bool{}
	emitScenario := func(key string) {
		if emitted[key] {
			return
		}
		emitted[key] = true
		ov := st.Routing.ScenarioOverrides[key]
		switch key {
		case "private":
			if st.Routing.PrivateDirect {
				out := resolveOut(ov.Outbound, "direct")
				if !emitOverride(ov, out, "dip(geoip: private) && !dport(53) -> direct(must)") {
					b.WriteString("    dip(geoip: private) && !dport(53) -> direct(must)\n")
					fmt.Fprintf(&b, "    domain(geosite: private) -> %s\n", out)
				}
			}
		case "steam":
			if st.Routing.SteamDirect {
				out := resolveOut(ov.Outbound, "direct")
				if !emitOverride(ov, out, "") {
					fmt.Fprintf(&b, "    domain(geosite: steam@cn, suffix: steamcontent.com) -> %s\n", out)
				}
			}
		case "quic":
			if st.Routing.BlockQUIC {
				out := resolveOut(ov.Outbound, "block")
				if !emitOverride(ov, out, "") {
					fmt.Fprintf(&b, "    l4proto(udp) && dport(443) && !dip(geoip: cn) -> %s\n", out)
				}
			}
		case "ai":
			if st.Routing.AISplit {
				ag := resolveOut(ov.Outbound, st.Routing.AIGroup)
				if !emitOverride(ov, ag, "") {
					fmt.Fprintf(&b, "    domain(geosite: openai, suffix: chatgpt.com, geosite: anthropic, suffix: claude.ai, suffix: claude.com, geosite: google-gemini, suffix: gemini.google.com, suffix: cursor.sh, suffix: cursor.com, geosite: category-ai-!cn) -> %s\n", ag)
				}
			}
		case "media":
			if st.Routing.MediaSplit {
				mg := resolveOut(ov.Outbound, st.Routing.MediaGroup)
				if !emitOverride(ov, mg, "") {
					fmt.Fprintf(&b, "    domain(geosite: netflix, geosite: disney, geosite: youtube, geosite: spotify, geosite: bahamut) -> %s\n", mg)
				}
			}
		case "china":
			if st.Routing.ChinaDirect {
				out := resolveOut(ov.Outbound, "direct")
				if !emitOverride(ov, out, "dip(geoip: cn) && !dport(53) -> direct(must)") {
					b.WriteString("    dip(geoip: cn) && !dport(53) -> direct(must)\n")
					fmt.Fprintf(&b, "    domain(geosite: cn) -> %s\n", out)
					fmt.Fprintf(&b, "    domain(geosite: apple-cn) -> %s\n", out)
					fmt.Fprintf(&b, "    domain(geosite: category-games@cn) -> %s\n", out)
					fmt.Fprintf(&b, "    domain(geosite: category-ai-cn) -> %s\n", out)
					fmt.Fprintf(&b, "    domain(geosite: onedrive) -> %s\n", out)
				}
			}
		case "ads":
			if st.Routing.BlockAds {
				out := resolveOut(ov.Outbound, "block")
				if !emitOverride(ov, out, "") {
					fmt.Fprintf(&b, "    domain(geosite: category-ads-all) -> %s\n", out)
				}
			}
		}
	}
	for _, k := range order {
		emitScenario(k)
	}
	for _, k := range defaultOrder {
		emitScenario(k)
	}
	fmt.Fprintf(&b, "    fallback: %s\n", fallback)
	b.WriteString("}\n")

	// secrets.dae (strictly separated)
	var sb strings.Builder
	sb.WriteString("# Isolated listener secrets managed by HonkLoom (chmod 0600).\n")
	if g.ClashAPIEnabled && strings.TrimSpace(g.ClashAPISecret) != "" {
		sb.WriteString("experimental {\n    clash_api {\n")
		fmt.Fprintf(&sb, "        secret: '%s'\n", sanitizeQuote(g.ClashAPISecret))
		sb.WriteString("    }\n}\n")
	}

	return RenderOutput{
		ConfigDAE:  b.String(),
		SecretsDAE: sb.String(),
	}
}

var privateLANCIDRs = []string{
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"'fc00::/7'",
	"'fe80::/10'",
}

func formatSipArg(cidr string) string {
	if strings.Contains(cidr, ":") {
		return "'" + cidr + "'"
	}
	return cidr
}

func renderDeviceRoutingLines(r model.RoutingConfig, mustDirect string) []string {
	var lines []string
	var pendingDirect []string
	seenPending := map[string]bool{}
	var excludedRoute []string
	seenExcluded := map[string]bool{}

	flushDirect := func() {
		if len(pendingDirect) == 0 {
			return
		}
		if len(excludedRoute) == 0 {
			lines = append(lines, fmt.Sprintf("sip(%s) && !dport(53) -> %s", strings.Join(pendingDirect, ", "), mustDirect))
		} else {
			lines = append(lines, fmt.Sprintf("sip(%s) && !sip(%s) && !dport(53) -> %s", strings.Join(pendingDirect, ", "), strings.Join(excludedRoute, ", "), mustDirect))
		}
		pendingDirect = nil
		seenPending = map[string]bool{}
	}

	for _, rule := range r.DeviceRules {
		if !rule.Enabled {
			continue
		}
		cidr, err := model.NormalizeDeviceTarget(rule.Target)
		if err != nil {
			continue
		}
		arg := formatSipArg(cidr)
		switch strings.ToLower(strings.TrimSpace(rule.Policy)) {
		case "direct":
			if !seenPending[arg] {
				seenPending[arg] = true
				pendingDirect = append(pendingDirect, arg)
			}
		case "route":
			// Flush earlier direct rules before adding exclusions so top-down order holds.
			flushDirect()
			if !seenExcluded[arg] {
				seenExcluded[arg] = true
				excludedRoute = append(excludedRoute, arg)
			}
		}
	}
	flushDirect()

	if strings.ToLower(strings.TrimSpace(r.DeviceDefaultPolicy)) == "direct" {
		if len(excludedRoute) == 0 {
			lines = append(lines, fmt.Sprintf("sip(%s) && !dport(53) -> %s", strings.Join(privateLANCIDRs, ", "), mustDirect))
		} else {
			lines = append(lines, fmt.Sprintf("sip(%s) && !sip(%s) && !dport(53) -> %s", strings.Join(privateLANCIDRs, ", "), strings.Join(excludedRoute, ", "), mustDirect))
		}
	}
	return lines
}

func normalizeHonkPolicy(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "score", "urltest", "selector", "fallback", "loadbalance":
		return strings.ToLower(strings.TrimSpace(p))
	case "min_moving_avg", "min_avg10", "min_last_delay":
		return "urltest"
	case "select", "fixed":
		return "selector"
	case "roundrobin":
		return "loadbalance"
	default:
		return "score"
	}
}

func normalizeDaePolicy(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "min_moving_avg", "min_avg10", "min", "random":
		return strings.ToLower(strings.TrimSpace(p))
	case "score", "urltest":
		return "min_moving_avg"
	case "min_last_delay":
		return "min"
	case "fallback", "fixed", "fixed(0)":
		return "fixed(0)"
	case "loadbalance", "roundrobin":
		return "random"
	case "selector", "select":
		return "fixed(0)"
	default:
		return "min_moving_avg"
	}
}

// daeUpstreamMatch returns the routing condition that matches a DNS upstream URL.
func daeUpstreamMatch(upstream string) string {
	u, err := url.Parse(upstream)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	host := sanitizeRuleArg(u.Hostname())
	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() == nil {
			return fmt.Sprintf("dip('%s')", host)
		}
		return fmt.Sprintf("dip(%s)", host)
	}
	return fmt.Sprintf("domain(full: %s)", host)
}

func normalizeDaeDNSUpstream(raw, fallback string) string {
	s := sanitizeQuote(raw)
	if s == "" {
		return fallback
	}
	// Honk defaults encode SNI via ?tls_server_name=host; dae expects the hostname directly.
	if strings.HasPrefix(s, "https://") && strings.Contains(s, "tls_server_name=") {
		if u, err := url.Parse(s); err == nil {
			if sni := strings.TrimSpace(u.Query().Get("tls_server_name")); sni != "" {
				q := u.Query()
				q.Del("tls_server_name")
				u.Host = sni
				u.RawQuery = q.Encode()
				return u.String()
			}
		}
	}
	return s
}

func isLoopbackListen(listen string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(listen))
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func normalizeDaeOutbound(out string) string {
	out = strings.TrimSpace(out)
	if out == "direct(must)" {
		return "must_direct"
	}
	return out
}

func normalizeDaeRawLine(line string) string {
	return strings.ReplaceAll(line, "direct(must)", "must_direct")
}

// renderDAE compiles AppState into dae-native config.dae (single file, chmod 0600).
func renderDAE(st model.AppState, opts RenderOptions) RenderOutput {
	panelPort := opts.PanelPort
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode != "global" && mode != "direct" {
		mode = "rule"
	}

	var b strings.Builder
	b.WriteString("# Generated by HonkLoom for dae engine.\n\n")

	// global {}
	g := st.Global
	var cleanLans []string
	if strings.ToLower(strings.TrimSpace(g.DeployRole)) != "local" {
		for _, it := range g.LanInterfaces {
			if c := sanitizeQuote(it); c != "" {
				cleanLans = append(cleanLans, c)
			}
		}
	}
	lan := strings.Join(cleanLans, ",")
	wan := sanitizeQuote(g.WanInterface)
	if wan == "" {
		wan = "auto"
	}
	dial := sanitizeQuote(g.DialMode)
	if dial == "" {
		dial = "domain"
	}
	logLevel := sanitizeQuote(g.LogLevel)
	if logLevel == "" {
		logLevel = "info"
	}
	checkInt := sanitizeQuote(g.CheckInterval)
	if checkInt == "" {
		checkInt = "30s"
	}
	tcpURL := sanitizeQuote(g.TcpCheckURL)
	if tcpURL == "" {
		tcpURL = "http://cp.cloudflare.com,1.1.1.1,2606:4700:4700::1111"
	}
	udpDNS := strings.ReplaceAll(sanitizeQuote(g.UdpCheckDNS), " ", "")
	if udpDNS == "" {
		udpDNS = "dns.google:53,8.8.8.8,2001:4860:4860::8888"
	}
	tol := 50
	for _, grp := range st.Groups {
		if grp.Tolerance > 0 {
			tol = grp.Tolerance
			break
		}
	}

	b.WriteString("global {\n")
	b.WriteString("    tproxy_port: 12345\n")
	b.WriteString("    tproxy_port_protect: true\n")
	b.WriteString("    so_mark_from_dae: 0\n")
	fmt.Fprintf(&b, "    log_level: %s\n", logLevel)
	if lan != "" {
		fmt.Fprintf(&b, "    lan_interface: %s\n", lan)
	}
	fmt.Fprintf(&b, "    wan_interface: %s\n", wan)
	fmt.Fprintf(&b, "    auto_config_kernel_parameter: %t\n", g.AutoConfigKernelParameter)
	fmt.Fprintf(&b, "    dial_mode: %s\n", dial)
	fmt.Fprintf(&b, "    allow_insecure: %t\n", g.AllowInsecure)
	fmt.Fprintf(&b, "    tcp_check_url: '%s'\n", tcpURL)
	b.WriteString("    tcp_check_http_method: HEAD\n")
	fmt.Fprintf(&b, "    udp_check_dns: '%s'\n", udpDNS)
	fmt.Fprintf(&b, "    check_interval: %s\n", checkInt)
	fmt.Fprintf(&b, "    check_tolerance: %dms\n", tol)
	b.WriteString("}\n\n")

	// api {} — native HTTP control plane for traffic stats & connections.
	if g.NativeAPIEnabled {
		listen := sanitizeQuote(g.NativeAPIListen)
		if listen == "" {
			listen = "127.0.0.1:9527"
		}
		secret := sanitizeQuote(g.ClashAPISecret)
		// dae rejects non-loopback listeners without secret; fall back to loopback.
		if !isLoopbackListen(listen) && secret == "" {
			listen = "127.0.0.1:9527"
		}
		b.WriteString("api {\n")
		b.WriteString("    enabled: true\n")
		fmt.Fprintf(&b, "    listen: '%s'\n", listen)
		if secret != "" {
			fmt.Fprintf(&b, "    secret: '%s'\n", secret)
			b.WriteString("    allow_anonymous_loopback: false\n")
		} else {
			b.WriteString("    allow_anonymous_loopback: true\n")
		}
		b.WriteString("    direct_stats: true\n")
		b.WriteString("}\n\n")
	}

	// node {}
	activeNodes := EnabledNodesForEngine(st, model.EngineDAE)
	emittedTagByID := map[string]string{}
	emittedTagByKey := map[string]string{}
	if len(activeNodes) > 0 {
		b.WriteString("node {\n")
		usedTags := map[string]bool{}
		for i, n := range activeNodes {
			base := daeSafeIdent(n.Tag)
			if base == "" || base == "proxy" {
				base = fmt.Sprintf("n_%d", i+1)
			}
			tag := base
			for suffix := 2; usedTags[tag]; suffix++ {
				tag = fmt.Sprintf("%s_%d", base, suffix)
			}
			usedTags[tag] = true
			if n.ID != "" {
				emittedTagByID[n.ID] = tag
			}
			if k := model.CanonicalNodeKey(n.URI); k != "" {
				emittedTagByKey[k] = tag
			}
			fmt.Fprintf(&b, "    %s: '%s'\n", tag, sanitizeURIForDAE(n.URI))
		}
		b.WriteString("}\n\n")
	}

	resolveEmittedTag := func(n model.Node) string {
		if n.ID != "" {
			if t, ok := emittedTagByID[n.ID]; ok {
				return t
			}
		}
		if k := model.CanonicalNodeKey(n.URI); k != "" {
			if t, ok := emittedTagByKey[k]; ok {
				return t
			}
		}
		return daeSafeIdent(n.Tag)
	}

	// group {}
	groups := st.Groups
	if len(groups) == 0 {
		groups = []model.Group{{Name: "proxy", Policy: "min_moving_avg"}}
	}
	seenGroups := map[string]bool{}
	firstGroup := ""
	b.WriteString("group {\n")
	for _, grp := range groups {
		gname := daeSafeIdent(grp.Name)
		if seenGroups[gname] {
			continue
		}
		seenGroups[gname] = true
		if firstGroup == "" {
			firstGroup = gname
		}
		pol := normalizeDaePolicy(grp.Policy)
		fmt.Fprintf(&b, "    %s {\n", gname)

		selectedTag := ""
		if grp.SelectedNode != "" && (strings.EqualFold(grp.Policy, "selector") || strings.EqualFold(grp.Policy, "select")) {
			for _, n := range activeNodes {
				if n.ID == grp.SelectedNode {
					selectedTag = resolveEmittedTag(n)
					break
				}
			}
			if selectedTag == "" {
				for _, n := range activeNodes {
					if n.Tag == grp.SelectedNode || n.Name == grp.SelectedNode {
						selectedTag = resolveEmittedTag(n)
						break
					}
				}
			}
		}

		if selectedTag != "" {
			fmt.Fprintf(&b, "        filter: name('%s')\n", sanitizeQuote(selectedTag))
			b.WriteString("        policy: fixed(0)\n")
			b.WriteString("    }\n")
			continue
		}

		f := grp.Filter
		hasFilter := len(f.SubIDs) > 0 || len(f.Regions) > 0 || len(f.IncludeKeywords) > 0 || len(f.ExcludeKeywords) > 0 || len(f.ManualNodeTags) > 0
		hasExplicitScope := len(f.SubIDs) > 0 || len(f.ManualNodeTags) > 0
		emittedExact := false
		if hasFilter && len(activeNodes) > 0 {
			matched := MatchNodes(grp, activeNodes)
			if len(matched) > 0 {
				names := make([]string, 0, len(matched))
				seenN := map[string]bool{}
				for _, n := range matched {
					t := resolveEmittedTag(n)
					if t != "" && !seenN[t] {
						seenN[t] = true
						names = append(names, fmt.Sprintf("'%s'", sanitizeQuote(t)))
					}
				}
				if len(names) > 0 {
					fmt.Fprintf(&b, "        filter: name(%s)\n", strings.Join(names, ", "))
					emittedExact = true
				}
			} else if hasExplicitScope {
				b.WriteString("        filter: name('__honkloom_empty__')\n")
				emittedExact = true
			}
		}
		if !emittedExact && len(activeNodes) > 0 {
			preds := []string{fmt.Sprintf("!name(regex: '%s')", infoExcludeRegex)}
			if len(grp.Filter.Regions) > 0 {
				var pats []string
				for _, r := range grp.Filter.Regions {
					code := strings.ToUpper(strings.TrimSpace(r))
					if p, ok := regionRegexMap[code]; ok {
						pats = append(pats, p)
					} else if code != "" && code != "OTHER" {
						pats = append(pats, regexp.QuoteMeta(sanitizeQuote(code)))
					}
				}
				if len(pats) > 0 {
					preds = append(preds, fmt.Sprintf("name(regex: '%s')", strings.Join(pats, "|")))
				}
			}
			if len(grp.Filter.IncludeKeywords) > 0 {
				var kws []string
				for _, kw := range grp.Filter.IncludeKeywords {
					if c := sanitizeQuote(kw); c != "" {
						kws = append(kws, fmt.Sprintf("keyword: '%s'", c))
					}
				}
				if len(kws) > 0 {
					preds = append(preds, fmt.Sprintf("name(%s)", strings.Join(kws, ", ")))
				}
			}
			for _, kw := range grp.Filter.ExcludeKeywords {
				if c := sanitizeQuote(kw); c != "" {
					preds = append(preds, fmt.Sprintf("!name(keyword: '%s')", c))
				}
			}
			fmt.Fprintf(&b, "        filter: %s\n", strings.Join(preds, " && "))
		}
		fmt.Fprintf(&b, "        policy: %s\n", pol)
		b.WriteString("    }\n")
	}
	b.WriteString("}\n\n")

	// dns {}
	fallback := daeSafeIdent(st.Routing.Fallback)
	if !seenGroups[fallback] && fallback != "direct" {
		fallback = firstGroup
	}
	// Overseas DNS and stale group names must stay proxied even when unmatched traffic goes direct.
	proxyGroup := fallback
	if fallback == "direct" {
		proxyGroup = firstGroup
	}
	cnDNS := normalizeDaeDNSUpstream(st.DNS.DomesticUpstream, "udp://dns.alidns.com:53")
	osDNS := normalizeDaeDNSUpstream(st.DNS.OverseasUpstream, "tcp+udp://dns.google:53")
	locDNS := normalizeDaeDNSUpstream(st.DNS.LocalUpstream, "udp://127.0.0.1:53")

	b.WriteString("dns {\n")
	b.WriteString("    ipversion_prefer: 4\n")
	b.WriteString("    upstream {\n")
	fmt.Fprintf(&b, "        cndns: '%s'\n", cnDNS)
	fmt.Fprintf(&b, "        fallbackdns: '%s'\n", osDNS)
	fmt.Fprintf(&b, "        localdns: '%s'\n", locDNS)
	b.WriteString("    }\n")
	b.WriteString("    routing {\n")
	b.WriteString("        request {\n")
	if st.Routing.BlockAds {
		b.WriteString("            qname(geosite:category-ads-all) -> reject\n")
	}
	b.WriteString("            qname(geosite:private) -> localdns\n")
	b.WriteString("            qname(geosite:cn) -> cndns\n")
	b.WriteString("            fallback: fallbackdns\n")
	b.WriteString("        }\n")
	b.WriteString("        response {\n")
	b.WriteString("            upstream(fallbackdns) -> accept\n")
	b.WriteString("            qname(geosite:private) -> accept\n")
	b.WriteString("            ip(geoip:cn) -> accept\n")
	b.WriteString("            fallback: fallbackdns\n")
	b.WriteString("        }\n")
	b.WriteString("    }\n")
	b.WriteString("}\n\n")

	// routing {}
	b.WriteString("routing {\n")
	b.WriteString("    dip(224.0.0.0/3, 'ff00::/8') -> direct\n")
	b.WriteString("    pname(honkloom, AdGuardHome, mosdns, mihomo, sing-box, clash, frpc, xray, v2ray) -> must_direct\n")
	b.WriteString("    pname(qbittorrent, transmission-da, aria2c) -> must_direct\n")
	b.WriteString("    dscp(4) -> must_direct\n")
	b.WriteString("    pname(dnsmasq) && l4proto(udp) && dport(53) -> must_direct\n")
	fmt.Fprintf(&b, "    sport(%d, 22) -> must_direct\n", panelPort)
	b.WriteString("    l4proto(udp) && dport(123) -> direct\n")
	b.WriteString("    domain(connectivitycheck.gstatic.com, msftconnecttest.com) -> direct\n")

	if mode == "direct" {
		b.WriteString("    # honkloom:mode=direct\n")
		b.WriteString("    fallback: direct\n")
		b.WriteString("}\n")
		return RenderOutput{ConfigDAE: b.String()}
	}

	// dae routes its own DNS queries through these rules, unlike honk's per-upstream outbound.
	if fallback == "direct" {
		if rule := daeUpstreamMatch(osDNS); rule != "" {
			fmt.Fprintf(&b, "    %s -> %s\n", rule, proxyGroup)
		}
	}

	if devLines := renderDeviceRoutingLines(st.Routing, "must_direct"); len(devLines) > 0 {
		b.WriteString("    # honkloom:device-routing-begin\n")
		for _, ln := range devLines {
			fmt.Fprintf(&b, "    %s\n", ln)
		}
		b.WriteString("    # honkloom:device-routing-end\n")
	}

	if mode == "global" {
		b.WriteString("    # honkloom:mode=global\n")
		b.WriteString("    dip(geoip:private) && !dport(53) -> must_direct\n")
		b.WriteString("    domain(geosite:private) -> direct\n")
		fmt.Fprintf(&b, "    fallback: %s\n", proxyGroup)
		b.WriteString("}\n")
		return RenderOutput{ConfigDAE: b.String()}
	}

	resolveOut := func(candidate, def string) string {
		c := normalizeDaeOutbound(candidate)
		if c == "" {
			c = normalizeDaeOutbound(def)
		}
		if c == "direct" || c == "must_direct" || c == "block" {
			return c
		}
		id := daeSafeIdent(c)
		if seenGroups[id] {
			return id
		}
		return proxyGroup
	}

	for _, r := range st.Routing.CustomRules {
		if !r.Enabled || strings.TrimSpace(r.Value) == "" {
			continue
		}
		out := resolveOut(r.Outbound, fallback)
		switch r.Match {
		case "raw":
			if val := sanitizeRawLine(r.Value); val != "" {
				fmt.Fprintf(&b, "    %s\n", normalizeDaeRawLine(val))
			}
		case "geosite":
			if val := strings.TrimSpace(strings.TrimPrefix(sanitizeRuleArg(r.Value), "geosite:")); val != "" {
				fmt.Fprintf(&b, "    domain(geosite:%s) -> %s\n", val, out)
			}
		case "domain":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    domain(%s) -> %s\n", val, out)
			}
		case "suffix":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    domain(suffix: %s) -> %s\n", val, out)
			}
		case "keyword":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    domain(keyword: %s) -> %s\n", val, out)
			}
		case "dip":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    dip(%s) -> %s\n", val, out)
			}
		case "pname":
			if val := sanitizeRuleArg(r.Value); val != "" {
				fmt.Fprintf(&b, "    pname(%s) -> %s\n", val, out)
			}
		}
	}

	if snip := strings.TrimSpace(st.Routing.RawRoutingSnippet); snip != "" {
		b.WriteString("    # honkloom:custom-snippet-begin\n")
		for _, ln := range strings.Split(strings.ReplaceAll(snip, "\r\n", "\n"), "\n") {
			t := sanitizeRawLine(ln)
			if t == "" {
				continue
			}
			fmt.Fprintf(&b, "    %s\n", normalizeDaeRawLine(t))
		}
		b.WriteString("    # honkloom:custom-snippet-end\n")
	}
	formatDomainItem := func(raw string) string {
		s := strings.TrimSpace(sanitizeQuote(raw))
		if s == "" {
			return ""
		}
		low := strings.ToLower(s)
		for _, pfx := range []string{"geosite:", "suffix:", "full:", "keyword:", "regexp:"} {
			if strings.HasPrefix(low, pfx) {
				rest := strings.TrimSpace(s[len(pfx):])
				if rest == "" {
					return ""
				}
				return pfx + " " + rest
			}
		}
		return "suffix: " + s
	}
	emitOverride := func(ov model.ScenarioOverride, out string, keepIPRule string) bool {
		hasDom := len(ov.Domains) > 0
		hasRaw := len(ov.RawLines) > 0
		if !hasDom && !hasRaw {
			return false
		}
		if hasDom {
			var parts []string
			for _, d := range ov.Domains {
				if f := formatDomainItem(d); f != "" {
					parts = append(parts, f)
				}
			}
			if keepIPRule != "" && !hasRaw {
				b.WriteString("    " + keepIPRule + "\n")
			}
			if len(parts) > 0 {
				fmt.Fprintf(&b, "    domain(%s) -> %s\n", strings.Join(parts, ", "), out)
			}
		}
		for _, ln := range ov.RawLines {
			t := normalizeDaeRawLine(sanitizeRawLine(ln))
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			if !strings.Contains(t, "->") {
				fmt.Fprintf(&b, "    %s -> %s\n", t, out)
			} else {
				fmt.Fprintf(&b, "    %s\n", t)
			}
		}
		return true
	}

	defaultOrder := []string{"private", "ads", "quic", "ai", "media", "steam", "china"}
	order := st.Routing.ScenarioOrder
	if len(order) == 0 {
		order = defaultOrder
	}
	emitted := map[string]bool{}
	emitScenario := func(key string) {
		if emitted[key] {
			return
		}
		emitted[key] = true
		ov := st.Routing.ScenarioOverrides[key]
		switch key {
		case "private":
			if st.Routing.PrivateDirect {
				out := resolveOut(ov.Outbound, "direct")
				if !emitOverride(ov, out, "dip(geoip: private) && !dport(53) -> must_direct") {
					b.WriteString("    dip(geoip: private) && !dport(53) -> must_direct\n")
					fmt.Fprintf(&b, "    domain(geosite: private) -> %s\n", out)
				}
			}
		case "steam":
			if st.Routing.SteamDirect {
				out := resolveOut(ov.Outbound, "direct")
				if !emitOverride(ov, out, "") {
					fmt.Fprintf(&b, "    domain(geosite: steam@cn, suffix: steamcontent.com) -> %s\n", out)
				}
			}
		case "quic":
			if st.Routing.BlockQUIC {
				out := resolveOut(ov.Outbound, "block")
				if !emitOverride(ov, out, "") {
					fmt.Fprintf(&b, "    l4proto(udp) && dport(443) && !dip(geoip: cn) -> %s\n", out)
				}
			}
		case "ai":
			if st.Routing.AISplit {
				ag := resolveOut(ov.Outbound, st.Routing.AIGroup)
				if !emitOverride(ov, ag, "") {
					fmt.Fprintf(&b, "    domain(geosite: openai, suffix: chatgpt.com, geosite: anthropic, suffix: claude.ai, suffix: claude.com, geosite: google-gemini, suffix: gemini.google.com, suffix: cursor.sh, suffix: cursor.com, geosite: category-ai-!cn) -> %s\n", ag)
				}
			}
		case "media":
			if st.Routing.MediaSplit {
				mg := resolveOut(ov.Outbound, st.Routing.MediaGroup)
				if !emitOverride(ov, mg, "") {
					fmt.Fprintf(&b, "    domain(geosite: netflix, geosite: disney, geosite: youtube, geosite: spotify, geosite: bahamut) -> %s\n", mg)
				}
			}
		case "china":
			if st.Routing.ChinaDirect {
				out := resolveOut(ov.Outbound, "direct")
				if !emitOverride(ov, out, "dip(geoip: cn) && !dport(53) -> must_direct") {
					b.WriteString("    dip(geoip: cn) && !dport(53) -> must_direct\n")
					fmt.Fprintf(&b, "    domain(geosite: cn) -> %s\n", out)
					fmt.Fprintf(&b, "    domain(geosite: apple-cn) -> %s\n", out)
					fmt.Fprintf(&b, "    domain(geosite: category-games@cn) -> %s\n", out)
					fmt.Fprintf(&b, "    domain(geosite: category-ai-cn) -> %s\n", out)
					fmt.Fprintf(&b, "    domain(geosite: onedrive) -> %s\n", out)
				}
			}
		case "ads":
			if st.Routing.BlockAds {
				out := resolveOut(ov.Outbound, "block")
				if !emitOverride(ov, out, "") {
					fmt.Fprintf(&b, "    domain(geosite: category-ads-all) -> %s\n", out)
				}
			}
		}
	}
	for _, k := range order {
		emitScenario(k)
	}
	for _, k := range defaultOrder {
		emitScenario(k)
	}
	fmt.Fprintf(&b, "    fallback: %s\n", fallback)
	b.WriteString("}\n")

	return RenderOutput{ConfigDAE: b.String()}
}

var _ = regexp.Compile
