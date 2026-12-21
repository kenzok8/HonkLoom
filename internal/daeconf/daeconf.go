// Package daeconf reads the parts of a dae/honk config that HonkLoom can take over.
package daeconf

import (
	"strings"
)

// Entry is one subscription or node line; Tag is empty when the line has none.
type Entry struct {
	Tag   string
	Value string
}

type Config struct {
	Subs   []Entry
	Nodes  []Entry
	Groups int
	Rules  int
	DNS    bool
}

func (c Config) HasNodesOrSubs() bool { return len(c.Subs)+len(c.Nodes) > 0 }

type token struct {
	kind byte // 'w' bare word, 's' quoted string, '{', '}'
	text string
}

// tokenize treats braces and '#' inside quotes as data. A '#' glued to a bare
// word is kept as well, so unquoted links keep their name.
func tokenize(raw string) []token {
	var out []token
	raw = strings.TrimPrefix(raw, "\xef\xbb\xbf")
	for i := 0; i < len(raw); {
		switch c := raw[i]; {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '#':
			for i < len(raw) && raw[i] != '\n' {
				i++
			}
		case c == '{' || c == '}':
			out = append(out, token{kind: c})
			i++
		case c == '\'' || c == '"':
			end := strings.IndexByte(raw[i+1:], c)
			if end < 0 {
				return out
			}
			out = append(out, token{'s', raw[i+1 : i+1+end]})
			i += end + 2
		default:
			j := i
			for j < len(raw) && !strings.ContainsRune(" \t\r\n{}'\"", rune(raw[j])) {
				j++
			}
			out = append(out, token{'w', raw[i:j]})
			i = j
		}
	}
	return out
}

// Parse looks at top-level blocks only, so assets.subscription and dns.routing
// are not mistaken for the real ones. Links outside any block count as nodes,
// which lets users paste a plain list.
func Parse(raw string) Config {
	var c Config
	depth, block, word, tag := 0, "", "", ""
	add := func(value string) {
		value = strings.TrimSpace(value)
		if strings.Contains(value, "://") {
			switch e := (Entry{Tag: strings.TrimSpace(tag), Value: value}); block {
			case "subscription":
				c.Subs = append(c.Subs, e)
			case "node":
				c.Nodes = append(c.Nodes, e)
			case "":
				if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
					c.Nodes = append(c.Nodes, e)
				}
			}
		}
		word, tag = value, ""
	}
	for _, t := range tokenize(raw) {
		switch t.kind {
		case '{':
			if depth == 0 {
				block = strings.ToLower(word)
				if block == "" {
					block = "?"
				}
				c.DNS = c.DNS || block == "dns"
			} else if depth == 1 && block == "group" {
				c.Groups++
			}
			depth++
			word, tag = "", ""
		case '}':
			if depth > 0 {
				depth--
			}
			if depth == 0 {
				block = ""
			}
			word, tag = "", ""
		case 's':
			if depth <= 1 {
				add(t.text)
			}
		case 'w':
			if depth > 1 {
				continue
			}
			if block == "routing" && (strings.Contains(t.text, "->") || strings.HasPrefix(t.text, "fallback:")) {
				c.Rules++
			}
			if sep := strings.Index(t.text, "://"); sep >= 0 {
				value := strings.TrimSuffix(t.text, ",")
				if i := strings.LastIndexByte(t.text[:sep], ':'); i >= 0 {
					tag, value = value[:i], value[i+1:]
				}
				add(value)
			} else if t.text == ":" {
				tag = word
			} else if strings.HasSuffix(t.text, ":") {
				tag = strings.TrimSuffix(t.text, ":")
			} else {
				word, tag = t.text, ""
			}
		}
	}
	return c
}
