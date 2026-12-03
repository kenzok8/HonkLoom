package model

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
)

// CanonicalNodeKey produces a normalized endpoint fingerprint matching honk-core's
// duplicate-node-id semantics: ignores display fragments (#name), query param order,
// and VMess "ps" display names so duplicate relays cannot fail validation.
func CanonicalNodeKey(rawURI string) string {
	s := strings.TrimSpace(rawURI)
	if s == "" {
		return ""
	}
	sep := strings.Index(s, "://")
	if sep <= 0 {
		if hash := strings.Index(s, "#"); hash >= 0 {
			s = s[:hash]
		}
		return strings.TrimSpace(s)
	}
	scheme := strings.ToLower(strings.TrimSpace(s[:sep]))
	if scheme == "hy2" {
		scheme = "hysteria2"
	}
	rest := s[sep+3:]

	if scheme == "vmess" {
		if dec, ok := decodeBase64Flexible(rest); ok {
			var obj map[string]any
			if err := json.Unmarshal([]byte(dec), &obj); err == nil {
				delete(obj, "ps")
				// Normalize string/number formatting for common integer fields.
				if canon, err := canonicalJSON(obj); err == nil {
					return "vmess:" + canon
				}
			}
		}
		return "vmess:" + strings.TrimSpace(rest)
	}

	// Normalize legacy ss://<base64(method:pass@host:port)>[?plugin=...][#name]
	if scheme == "ss" {
		body := rest
		if hash := strings.Index(body, "#"); hash >= 0 {
			body = body[:hash]
		}
		queryPart := ""
		if q := strings.Index(body, "?"); q >= 0 {
			queryPart = body[q+1:]
			body = body[:q]
		}
		if !strings.Contains(body, "@") {
			if dec, ok := decodeBase64Flexible(body); ok && strings.Contains(dec, "@") {
				rebuilt := "ss://" + dec
				if queryPart != "" {
					rebuilt += "?" + queryPart
				}
				s = rebuilt
			}
		}
	}

	u, err := url.Parse(s)
	if err != nil {
		if hash := strings.Index(s, "#"); hash >= 0 {
			s = s[:hash]
		}
		return strings.TrimSpace(s)
	}
	u.Scheme = scheme
	u.Fragment = ""
	u.RawFragment = ""
	u.Host = strings.ToLower(u.Host)
	if u.RawQuery != "" {
		// url.Values.Encode sorts query keys alphabetically.
		u.RawQuery = u.Query().Encode()
	}
	return u.String()
}

func decodeBase64Flexible(s string) (string, bool) {
	clean := strings.TrimSpace(s)
	if hash := strings.Index(clean, "#"); hash >= 0 {
		clean = clean[:hash]
	}
	clean = strings.NewReplacer("\r", "", "\n", "", " ", "", "-", "+", "_", "/").Replace(clean)
	if len(clean) < 4 {
		return "", false
	}
	switch len(clean) % 4 {
	case 2:
		clean += "=="
	case 3:
		clean += "="
	case 1:
		return "", false
	}
	b, err := base64.StdEncoding.DecodeString(clean)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func canonicalJSON(m map[string]any) (string, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(m[k])
		if err != nil {
			return "", err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.String(), nil
}
