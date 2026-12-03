package subparser

import "testing"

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
