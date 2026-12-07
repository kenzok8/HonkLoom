package subparser

import (
	"strings"
	"testing"
)

func TestParsePayloadRejectsSSRAndFiltersInfo(t *testing.T) {
	raw := `
vless://11111111-1111-1111-1111-111111111111@1.1.1.1:443?encryption=none&security=tls#HK-01
ssr://MTIuMzQuNTYuNzg6NDQzOm9yaWdpbjphZXMtMjU2LWNmYjpwbGFpbjpiV0Z5Yw==
snell://abc@2.2.2.2:443#Snell-Node
trojan://secret@3.3.3.3:443#剩余流量：88GB
trojan://secret@3.3.3.3:443#续费应急网址
juicity://uuid:pass@4.4.4.4:443#SG-Juicity
anytls://pw@5.5.5.5:443#US-AnyTLS
`
	res := ParsePayload(raw, "sub-1", "airport")
	if len(res.Nodes) != 3 {
		t.Fatalf("expected 3 valid Honk nodes, got %d", len(res.Nodes))
	}
	if res.SkippedUnsupported != 2 {
		t.Fatalf("expected 2 unsupported (ssr + snell), got %d", res.SkippedUnsupported)
	}
	if res.SkippedInfo != 2 {
		t.Fatalf("expected 2 info nodes filtered, got %d", res.SkippedInfo)
	}
	if res.Nodes[0].Region != "HK" || res.Nodes[1].Region != "SG" || res.Nodes[2].Region != "US" {
		t.Fatalf("unexpected regions: %+v", res.Nodes)
	}
}

func TestParseClashYAMLFlowStyle(t *testing.T) {
	yamlText := `
proxies:
  - {name: "🇯🇵 东京 01", type: vless, server: jp.example.com, port: 443, uuid: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", servername: jp.example.com}
  - {name: "SSR 旧节点", type: ssr, server: ssr.example.com, port: 443, password: "pw", cipher: "aes-256-cfb"}
  - {name: "到期时间：2027-01-01", type: trojan, server: info.example.com, port: 443, password: "pw"}
`
	res := ParsePayload(yamlText, "sub-yaml", "yaml")
	if len(res.Nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(res.Nodes))
	}
	if res.Nodes[0].Region != "JP" || res.Nodes[0].Protocol != "vless" {
		t.Fatalf("unexpected node: %+v", res.Nodes[0])
	}
	if res.SkippedUnsupported != 1 || res.SkippedInfo != 1 {
		t.Fatalf("expected 1 unsupported & 1 info skipped, got %d / %d", res.SkippedUnsupported, res.SkippedInfo)
	}
}

func TestParseSurgeINI(t *testing.T) {
	surgeText := `
[Proxy]
SG-Trojan = trojan, sg.example.com, 443, password=secret, sni=sg.example.com
HK-SS = ss, hk.example.com, 8388, encrypt-method=aes-128-gcm, password=pass
JP-Snell = snell, jp.example.com, 443, psk=abc, version=4
剩余流量 500GB = trojan, info.example.com, 443, password=x
`
	res := ParsePayload(surgeText, "", "")
	if len(res.Nodes) != 2 {
		t.Fatalf("expected 2 valid Surge nodes, got %d", len(res.Nodes))
	}
	if res.Nodes[0].Protocol != "trojan" || res.Nodes[0].Region != "SG" {
		t.Fatalf("unexpected first node: %+v", res.Nodes[0])
	}
	if res.Nodes[1].Protocol != "ss" || res.Nodes[1].Region != "HK" {
		t.Fatalf("unexpected second node: %+v", res.Nodes[1])
	}
	if res.SkippedUnsupported != 1 || res.SkippedInfo != 1 {
		t.Fatalf("expected 1 unsupported (snell) & 1 info skipped, got %d / %d", res.SkippedUnsupported, res.SkippedInfo)
	}
}

func TestDetectRegionExpandedAndFlagEmoji(t *testing.T) {
	cases := map[string]string{
		"🇨🇦 V加拿大":           "CA",
		"🇻🇳 V越南":            "VN",
		"🇰🇭 V柬埔寨":           "KH",
		"🇫🇷 France Paris":   "FR",
		"SG-Reality-Vision": "SG",
		"United-Relay-01":   "OTHER",
		"🇮🇳 印度孟买":           "IN",
		"🇬🇧 London BGP":     "UK",
		"🇮🇸 V冰岛":            "IS",
		"🇳🇿 V新西兰":           "NZ",
	}
	for name, want := range cases {
		if got := DetectRegion(name); got != want {
			t.Errorf("DetectRegion(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestParsePayloadDeduplicatesCanonicalEndpoints(t *testing.T) {
	raw := `
vless://11111111-1111-1111-1111-111111111111@1.1.1.1:443?encryption=none&sni=a.com#HK-01
vless://11111111-1111-1111-1111-111111111111@1.1.1.1:443?sni=a.com&encryption=none#HK-01-Backup
vless://22222222-2222-2222-2222-222222222222@1.1.1.1:443?encryption=none&sni=a.com#HK-02
`
	res := ParsePayload(raw, "sub-dup", "dup")
	if len(res.Nodes) != 2 {
		t.Fatalf("expected 2 unique nodes after canonical dedup, got %d", len(res.Nodes))
	}
}

func TestParseClashYAMLBlockNestedListsAndTransportOpts(t *testing.T) {
	yamlText := "\xef\xbb\xbf" + `
proxies:
  - name: "🇭🇰 香港 WS 01"
    type: vmess
    server: relay.example.com
    port: 443
    uuid: "11111111-1111-1111-1111-111111111111"
    alterId: 0
    cipher: auto
    tls: true
    network: ws
    ws-opts:
      path: /hk01
      headers:
        Host: hk01.cdn.example.com
  - name: "🇸🇬 新加坡 WS 02"
    type: vmess
    server: relay.example.com
    port: 443
    uuid: "11111111-1111-1111-1111-111111111111"
    alterId: 0
    cipher: auto
    tls: true
    network: ws
    ws-opts:
      path: /sg02
      headers:
        Host: sg02.cdn.example.com
  - name: "🇯🇵 日本 AnyTLS"
    type: anytls
    server: jp.example.com
    port: 443
    alpn:
      - h2
      - http/1.1
    sni: jp.sni.example.com
    password: secret-jp-password
    skip-cert-verify: true
  - name: "🇺🇸 美国 Reality"
    type: vless
    server: us.example.com
    port: 443
    uuid: "22222222-2222-2222-2222-222222222222"
    tls: true
    servername: www.microsoft.com
    client-fingerprint: chrome
    reality-opts:
      public-key: pubkey123
      short-id: abcd1234
  - name: "🇩🇪 德国 SS"
    type: shadowsocks
    server: de.example.com
    port: 8388
    cipher: aes-256-gcm
    password: sspw
    plugin: obfs
    plugin-opts:
      mode: http
      host: de.obfs.example.com
  - {name: "🇹🇼 台湾 Flow WS", type: trojan, server: relay.example.com, port: 443, password: "tpw", sni: "tw.example.com", network: ws, ws-opts: {path: "/tw", headers: {Host: "tw.cdn.example.com"}}} # inline comment
proxy-groups:
  - name: Proxy
    type: select
    proxies:
      - "🇭🇰 香港 WS 01"
`
	res := ParsePayload(yamlText, "sub-clash", "clash")
	if len(res.Nodes) != 6 {
		t.Fatalf("expected all 6 clash YAML nodes preserved, got %d (skippedInfo=%d, skippedUnsupported=%d): %+v",
			len(res.Nodes), res.SkippedInfo, res.SkippedUnsupported, res.Nodes)
	}
	if res.Nodes[2].Protocol != "anytls" || !containsAll(res.Nodes[2].URI, "sni=jp.sni.example.com", "alpn=h2%2Chttp%2F1.1", "insecure=1") {
		t.Fatalf("unexpected anytls URI after nested alpn list: %s", res.Nodes[2].URI)
	}
	if res.Nodes[3].Protocol != "vless" || !containsAll(res.Nodes[3].URI, "security=reality", "pbk=pubkey123", "sid=abcd1234", "fp=chrome") {
		t.Fatalf("unexpected vless reality URI: %s", res.Nodes[3].URI)
	}
	if res.Nodes[4].Protocol != "ss" || !containsAll(res.Nodes[4].URI, "plugin=obfs") {
		t.Fatalf("unexpected shadowsocks URI: %s", res.Nodes[4].URI)
	}
	if res.Nodes[5].Protocol != "trojan" || !containsAll(res.Nodes[5].URI, "type=ws", "path=%2Ftw", "host=tw.cdn.example.com") {
		t.Fatalf("unexpected flow-style trojan ws URI: %s", res.Nodes[5].URI)
	}
}

func TestParseSingboxJSONNestedTLSAndPortHopping(t *testing.T) {
	sbJSON := `{
  "outbounds": [
    {"type": "direct", "tag": "direct"},
    {"type": "selector", "tag": "proxy", "outbounds": ["HK-WS-1", "HK-WS-2"]},
    {
      "type": "vless",
      "tag": "🇭🇰 HK-WS-1",
      "server": "cdn.example.com",
      "server_port": 443,
      "uuid": "11111111-1111-1111-1111-111111111111",
      "tls": {
        "enabled": true,
        "server_name": "hk1.example.com",
        "alpn": ["h2", "http/1.1"],
        "utls": {"enabled": true, "fingerprint": "chrome"}
      },
      "transport": {
        "type": "ws",
        "path": "/hk1",
        "headers": {"Host": "hk1.example.com"}
      }
    },
    {
      "type": "vless",
      "tag": "🇭🇰 HK-WS-2",
      "server": "cdn.example.com",
      "server_port": 443,
      "uuid": "11111111-1111-1111-1111-111111111111",
      "tls": {
        "enabled": true,
        "server_name": "hk2.example.com",
        "reality": {"enabled": true, "public_key": "pubKEY999", "short_id": "1234abcd"},
        "utls": {"enabled": true, "fingerprint": "firefox"}
      },
      "transport": {
        "type": "grpc",
        "service_name": "hk2grpc"
      }
    },
    {
      "type": "hysteria2",
      "tag": "🇯🇵 JP-Hy2-Hop",
      "server": "jp.example.com",
      "server_ports": ["20000:30000"],
      "password": "hy2-secret",
      "obfs": {"type": "salamander", "password": "obfs-pw"},
      "tls": {"enabled": true, "server_name": "jp.sni.example.com", "insecure": true}
    },
    {
      "type": "tuic",
      "tag": "🇸🇬 SG-TUIC",
      "server": "sg.example.com",
      "server_port": 8443,
      "uuid": "22222222-2222-2222-2222-222222222222",
      "password": "tuic-secret",
      "congestion_control": "bbr",
      "udp_relay_mode": "native",
      "tls": {"enabled": true, "server_name": "sg.sni.example.com", "alpn": ["h3"], "insecure": true}
    },
    {
      "type": "shadowsocks",
      "tag": "🇺🇸 US-SS-Obfs",
      "server": "us.example.com",
      "server_port": 8388,
      "method": "aes-128-gcm",
      "password": "ss-secret",
      "plugin": "obfs-local",
      "plugin_opts": "obfs=http;obfs-host=bing.com"
    },
    {
      "type": "vmess",
      "tag": "🇹🇼 TW-VMess",
      "server": "tw.example.com",
      "server_port": 443,
      "uuid": "33333333-3333-3333-3333-333333333333",
      "security": "aes-128-gcm",
      "alter_id": 0,
      "tls": {"enabled": true, "server_name": "tw.sni.example.com"},
      "transport": {"type": "ws", "path": "/vmess", "headers": {"Host": "tw.sni.example.com"}}
    },
    {
      "type": "socks",
      "tag": "🇩🇪 DE-Socks",
      "server": "de.example.com",
      "server_port": 1080,
      "username": "u",
      "password": "p"
    }
  ]
}`

	res := ParsePayload(sbJSON, "sub-sb", "sb")
	if len(res.Nodes) != 7 {
		t.Fatalf("expected all 7 sing-box nodes preserved, got %d (skippedInfo=%d, skippedUnsupported=%d): %+v",
			len(res.Nodes), res.SkippedInfo, res.SkippedUnsupported, res.Nodes)
	}
	if !containsAll(res.Nodes[0].URI, "security=tls", "sni=hk1.example.com", "type=ws", "path=%2Fhk1", "host=hk1.example.com", "alpn=h2%2Chttp%2F1.1", "fp=chrome") {
		t.Fatalf("unexpected sing-box vless ws URI: %s", res.Nodes[0].URI)
	}
	if !containsAll(res.Nodes[1].URI, "security=reality", "pbk=pubKEY999", "sid=1234abcd", "type=grpc", "serviceName=hk2grpc", "fp=firefox") {
		t.Fatalf("unexpected sing-box vless reality URI: %s", res.Nodes[1].URI)
	}
	if res.Nodes[2].Port != 20000 || !containsAll(res.Nodes[2].URI, "mport=20000-30000", "obfs=salamander", "obfs-password=obfs-pw", "sni=jp.sni.example.com", "insecure=1") {
		t.Fatalf("unexpected sing-box hy2 port-hop URI: port=%d uri=%s", res.Nodes[2].Port, res.Nodes[2].URI)
	}
	if !containsAll(res.Nodes[3].URI, "congestion_control=bbr", "udp_relay_mode=native", "alpn=h3", "allow_insecure=1") {
		t.Fatalf("unexpected sing-box tuic URI: %s", res.Nodes[3].URI)
	}
	if !containsAll(res.Nodes[4].URI, "plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Dbing.com") {
		t.Fatalf("unexpected sing-box ss plugin_opts URI: %s", res.Nodes[4].URI)
	}
	if res.Nodes[5].Protocol != "vmess" {
		t.Fatalf("expected vmess protocol, got %s", res.Nodes[5].Protocol)
	}
	if res.Nodes[6].Protocol != "socks5" || res.Nodes[6].Port != 1080 {
		t.Fatalf("expected socks5 mapped from sing-box socks, got %+v", res.Nodes[6])
	}

	// Bare JSON array format
	arrJSON := `[{"type":"trojan","tag":"🇯🇵 Bare","server":"b.example.com","server_port":443,"password":"pw","tls":{"enabled":true,"server_name":"b.example.com"}}]`
	arrRes := ParsePayload(arrJSON, "sub-arr", "arr")
	if len(arrRes.Nodes) != 1 || !containsAll(arrRes.Nodes[0].URI, "sni=b.example.com") {
		t.Fatalf("expected bare sing-box JSON array parsed, got %+v", arrRes.Nodes)
	}
}

func TestAuditFixesCompactClashSSPluginCJKTagsAndRemarks(t *testing.T) {
	// 1. Compact JSON-in-YAML Clash flow maps without spaces after colons + ports-only Hy2
	compactYAML := `proxies:
  - {"name":"🇭🇰 香港 01","type":"vless","server":"1.1.1.1","port":443,"uuid":"11111111-1111-1111-1111-111111111111","tls":true,"servername":"hk.example.com"}
  - {"name":"🇯🇵 日本 01","type":"vless","server":"2.2.2.2","port":443,"uuid":"11111111-1111-1111-1111-111111111111","tls":true,"servername":"jp.example.com"}
  - {"name":"🇺🇸 美国 01","type":"hysteria2","server":"3.3.3.3","ports":"20000-30000","password":"pw","sni":"us.example.com"}
`
	res := ParsePayload(compactYAML, "sub-c", "c")
	if len(res.Nodes) != 3 {
		t.Fatalf("expected 3 compact Clash YAML nodes, got %d: %+v", len(res.Nodes), res.Nodes)
	}
	if res.Nodes[0].Tag == res.Nodes[1].Tag || res.Nodes[1].Tag == res.Nodes[2].Tag {
		t.Fatalf("expected distinct non-colliding CJK node tags, got %q / %q / %q", res.Nodes[0].Tag, res.Nodes[1].Tag, res.Nodes[2].Tag)
	}
	if res.Nodes[2].Port != 20000 {
		t.Fatalf("expected ports-only hy2 port=20000, got %d", res.Nodes[2].Port)
	}

	// 2. SS ?plugin= with unescaped ';' must not falsely deduplicate, and remarks with '%' / '+' plus VMess AEAD
	uriList := strings.Join([]string{
		"ss://YWVzLTEyOC1nY206cGFzcw@relay.example.com:443/?plugin=obfs-local;obfs=http;obfs-host=hk1.cdn.com#香港 50%倍率",
		"ss://YWVzLTEyOC1nY206cGFzcw@relay.example.com:443/?plugin=obfs-local;obfs=http;obfs-host=sg2.cdn.com#新加坡 Disney+",
		"vmess://11111111-1111-1111-1111-111111111111@aead.example.com:443?encryption=auto&security=tls&type=ws#VMess-AEAD",
	}, "\n")
	uRes := ParsePayload(uriList, "sub-u", "u")
	if len(uRes.Nodes) != 3 {
		t.Fatalf("expected all 3 URI nodes preserved (distinct SS plugin + %%/+ remarks + VMess AEAD), got %d: %+v", len(uRes.Nodes), uRes.Nodes)
	}
	if uRes.Nodes[0].Name != "香港 50%倍率" {
		t.Fatalf("expected raw %% remark preserved, got %q", uRes.Nodes[0].Name)
	}
	if uRes.Nodes[1].Name != "新加坡 Disney+" {
		t.Fatalf("expected literal '+' remark preserved, got %q", uRes.Nodes[1].Name)
	}
	if uRes.Nodes[2].Protocol != "vmess" || uRes.Nodes[2].Address != "aead.example.com" {
		t.Fatalf("unexpected VMess AEAD node: %+v", uRes.Nodes[2])
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) > 0 && !containsSub(s, sub) {
			return false
		}
	}
	return true
}

func containsSub(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
