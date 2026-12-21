package daeconf

import (
	"reflect"
	"strings"
	"testing"
)

const sample = `# node { 'trojan://no@0.0.0.0:1' }
global { log_level: info }
assets {
    subscription {
        ua: 'clash.meta'
        mirror: 'https://not-a-sub.invalid'
    }
}
subscription {
    # off: 'https://off.invalid'
    air: 'https://a.invalid/x?y=1#z' {
        interval: 86400s
        ua: 'https://ua.invalid'
    }
    'https://b.invalid/{id}'
    '我的 机场': "https-file://c.invalid/sub" # note
    local: 'file://sub.txt'
}
node { one: 'trojan://p@1.1.1.1:443#HK } 01' 'vless://u@2.2.2.2:443#JP' }
dns {
    upstream { a: 'https://dns.invalid/dns-query' }
    routing { request { qname(geosite:cn) -> a
 fallback: a } }
}
group {
    Proxy { filter: name(regex: 'HK|{') }
    '香港' {
        policy: min
    }
}
routing {
    pname(x) -> direct # a -> b
    domain(geosite:cn)->direct
    fallback: Proxy
}
`

func TestParse(t *testing.T) {
	want := Config{
		Subs: []Entry{
			{"air", "https://a.invalid/x?y=1#z"},
			{"", "https://b.invalid/{id}"},
			{"我的 机场", "https-file://c.invalid/sub"},
			{"local", "file://sub.txt"},
		},
		Nodes: []Entry{
			{"one", "trojan://p@1.1.1.1:443#HK } 01"},
			{"", "vless://u@2.2.2.2:443#JP"},
		},
		Groups: 2, Rules: 3, DNS: true,
	}
	for name, raw := range map[string]string{
		"lf":   sample,
		"crlf": strings.ReplaceAll(sample, "\n", "\r\n"),
		"bom":  "\xef\xbb\xbf" + sample,
	} {
		if got := Parse(raw); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
		}
	}
}

func TestParseLooseInput(t *testing.T) {
	got := Parse("trojan://p@1.1.1.1:443#HK\nhk: vless://u@2.2.2.2:443#JP\njp:ss://x@3.3.3.3:1\nhttps://site.invalid\n")
	want := []Entry{{"", "trojan://p@1.1.1.1:443#HK"}, {"hk", "vless://u@2.2.2.2:443#JP"}, {"jp", "ss://x@3.3.3.3:1"}}
	if !reflect.DeepEqual(got.Nodes, want) || len(got.Subs) != 0 {
		t.Fatalf("got %+v", got)
	}
	for _, raw := range []string{"", "}}}{", "node {", "subscription {}\nnode {}", "node { a: 'unterminated"} {
		if c := Parse(raw); c.HasNodesOrSubs() {
			t.Errorf("%q: %+v", raw, c)
		}
	}
}
