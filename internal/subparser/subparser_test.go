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
