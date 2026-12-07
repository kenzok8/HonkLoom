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
	if hash := strings.Index(s, "#"); hash >= 0 {
		s = strings.TrimSpace(s[:hash])
	}
	sep := strings.Index(s, "://")
	if sep <= 0 {
		return s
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
				for _, k := range []string{"port", "aid", "v"} {
					if v, exists := obj[k]; exists && v != nil {
						switch n := v.(type) {
						case float64:
							obj[k] = strings.TrimSuffix(strings.TrimSuffix(jsonNumberString(n), ".0"), ".")
						}
					}
				}
				if canon, err := canonicalJSON(obj); err == nil {
					return "vmess:" + canon
				}
			}
		}
		if !strings.Contains(rest, "@") {
			return "vmess:" + strings.TrimSpace(rest)
		}
	}

	// Normalize legacy ss://<base64(method:pass@host:port)>[/?plugin=...]
	if scheme == "ss" {
		body := rest
		queryPart := ""
		if q := strings.Index(body, "?"); q >= 0 {
			queryPart = body[q+1:]
			body = body[:q]
		}
		body = strings.TrimSuffix(body, "/")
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
		return s
	}
	u.Scheme = scheme
	u.Fragment = ""
	u.RawFragment = ""
	u.Host = strings.ToLower(u.Host)
	if u.RawQuery != "" {
		u.RawQuery = canonicalizeQuery(u.RawQuery)
	}
	return u.String()
}

func jsonNumberString(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

// canonicalizeQuery sorts query parameters without dropping values containing
// unescaped semicolons (common in Shadowsocks ?plugin=obfs-local;obfs=http;...).
func canonicalizeQuery(raw string) string {
	parts := strings.Split(raw, "&")
	pairs := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		k, v, hasEq := strings.Cut(p, "=")
		if dk, err := url.QueryUnescape(k); err == nil {
			k = dk
		}
		if hasEq {
			if dv, err := url.QueryUnescape(v); err == nil {
				v = dv
			}
			pairs = append(pairs, url.QueryEscape(k)+"="+url.QueryEscape(v))
		} else {
			pairs = append(pairs, url.QueryEscape(k))
		}
	}
	sort.Strings(pairs)
	return strings.Join(pairs, "&")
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
