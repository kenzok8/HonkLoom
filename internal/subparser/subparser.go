package subparser

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"honkloom/internal/model"
)

// SupportedProtocols lists protocols accepted by honk-core.
// ShadowsocksR (ssr) and Snell are intentionally excluded.
var SupportedProtocols = map[string]bool{
	"ss":        true,
	"vmess":     true,
	"vless":     true,
	"trojan":    true,
	"hysteria2": true,
	"hy2":       true,
	"tuic":      true,
	"anytls":    true,
	"socks5":    true,
	"juicity":   true,
}

var infoNodeRe = regexp.MustCompile(`(?i)官网|剩余|流量|套餐|免费|订阅|到期|过期|重置|直连|续费|应急|公告|通知|网址|客服|QQ群|Expire|Traffic|Bandwidth`)

var regionRules = []struct {
	Code string
	Re   *regexp.Regexp
}{
	{"HK", regexp.MustCompile(`(?i)🇭🇰|HK|Hong\s*Kong|香港|港`)},
	{"TW", regexp.MustCompile(`(?i)🇹🇼|TW|Taiwan|台湾|台灣|台|新北|台北|彰化`)},
	{"JP", regexp.MustCompile(`(?i)🇯🇵|JP|Japan|日本|东京|大阪|埼玉`)},
	{"SG", regexp.MustCompile(`(?i)🇸🇬|SG|Singapore|新加坡|狮城`)},
	{"US", regexp.MustCompile(`(?i)🇺🇸|US|United\s*States|美国|美|硅谷|洛杉矶|西雅图|圣何塞`)},
	{"KR", regexp.MustCompile(`(?i)🇰🇷|KR|Korea|韩国|首尔|韩`)},
	{"DE", regexp.MustCompile(`(?i)🇩🇪|DE|Germany|德国|法兰克福`)},
	{"UK", regexp.MustCompile(`(?i)🇬🇧|UK|GB|Britain|英国|伦敦`)},
}

type ParseResult struct {
	Nodes              []model.Node
	SkippedInfo        int
	SkippedUnsupported int
	UploadBytes        int64
	DownloadBytes      int64
	TotalBytes         int64
	ExpireUnix         int64
}

func DetectRegion(name string) string {
	for _, r := range regionRules {
		if r.Re.MatchString(name) {
			return r.Code
		}
	}
	return "OTHER"
}

func IsInfoNode(name string) bool {
	return infoNodeRe.MatchString(strings.TrimSpace(name))
}

func stableID(prefix, seed string) string {
	sum := sha1.Sum([]byte(seed))
	return prefix + "-" + hex.EncodeToString(sum[:6])
}

func safeBase64Decode(s string) (string, bool) {
	clean := strings.TrimSpace(s)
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

func FetchAndParse(rawURL, userAgent, subID, subTag string) (ParseResult, error) {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return ParseResult{}, fmt.Errorf("subscription URL must use http or https")
	}
	ua := strings.TrimSpace(userAgent)
	if ua == "" {
		ua = "clash.meta"
	}
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return ParseResult{}, err
	}
	req.Header.Set("User-Agent", ua)
	resp, err := client.Do(req)
	if err != nil {
		return ParseResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ParseResult{}, fmt.Errorf("HTTP %d from subscription server", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		return ParseResult{}, err
	}
	res := ParsePayload(string(body), subID, subTag)
	parseUserInfoHeader(resp.Header.Get("Subscription-Userinfo"), &res)
	return res, nil
}

func parseUserInfoHeader(hdr string, out *ParseResult) {
	if strings.TrimSpace(hdr) == "" {
		return
	}
	for _, part := range strings.Split(hdr, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		v, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(kv[0])) {
		case "upload":
			out.UploadBytes = v
		case "download":
			out.DownloadBytes = v
		case "total":
			out.TotalBytes = v
		case "expire":
			out.ExpireUnix = v
		}
	}
}

// ParsePayload auto-detects Base64, Sing-box JSON, Clash YAML, Surge INI, or raw URI list.
func ParsePayload(raw, subID, subTag string) ParseResult {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ParseResult{}
	}
	if !strings.Contains(text, "://") && !strings.Contains(text, "proxies:") && !strings.HasPrefix(text, "{") && !isSurgeINI(text) {
		if dec, ok := safeBase64Decode(text); ok {
			text = strings.TrimSpace(dec)
		}
	}
	if strings.HasPrefix(text, "{") && strings.Contains(text, `"outbounds"`) {
		return parseSingboxJSON(text, subID, subTag)
	}
	if strings.Contains(text, "proxies:") {
		return parseClashYAML(text, subID, subTag)
	}
	if isSurgeINI(text) {
		return parseSurgeINI(text, subID, subTag)
	}
	return parseURIList(text, subID, subTag)
}

var surgeLineRe = regexp.MustCompile(`(?im)^[^#;\[\]=\n][^=\n]*=\s*(ss|vmess|vless|trojan|hysteria2|hy2|tuic|anytls|socks5|snell|ssr|http|https)\s*,`)

func isSurgeINI(text string) bool {
	if strings.Contains(text, "[Proxy]") {
		return true
	}
	return surgeLineRe.MatchString(text)
}

func parseSurgeINI(text, subID, subTag string) ParseResult {
	var res ParseResult
	seen := map[string]bool{}
	hasSection := strings.Contains(text, "[Proxy]")
	inProxy := !hasSection

	for _, rawLine := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inProxy = strings.EqualFold(line, "[Proxy]")
			continue
		}
		if !inProxy {
			continue
		}
		eq := strings.Index(line, "=")
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(line[:eq])
		rhs := strings.TrimSpace(line[eq+1:])
		parts := strings.Split(rhs, ",")
		if len(parts) < 3 {
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(parts[0]))
		if proto == "direct" || proto == "reject" || proto == "reject-tinygif" {
			continue
		}
		if IsInfoNode(name) {
			res.SkippedInfo++
			continue
		}
		if !SupportedProtocols[proto] {
			res.SkippedUnsupported++
			continue
		}
		host := strings.TrimSpace(parts[1])
		port, err := strconv.Atoi(strings.TrimSpace(parts[2]))
		if err != nil || host == "" || port <= 0 {
			continue
		}
		m := map[string]any{}
		for _, tok := range parts[3:] {
			kv := strings.SplitN(strings.TrimSpace(tok), "=", 2)
			if len(kv) != 2 {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(kv[0]))
			v := strings.Trim(strings.TrimSpace(kv[1]), `"'`)
			switch k {
			case "encrypt-method":
				m["cipher"] = v
			case "username":
				if canonProto(proto) == "vmess" || canonProto(proto) == "vless" || canonProto(proto) == "tuic" {
					m["uuid"] = v
				} else {
					m["username"] = v
				}
			default:
				m[k] = v
			}
		}
		uri := synthURI(proto, name, host, port, m)
		if uri == "" || seen[uri] {
			continue
		}
		seen[uri] = true
		cp := canonProto(proto)
		tag := stableID("n", subID+name+host+strconv.Itoa(port))
		res.Nodes = append(res.Nodes, model.Node{
			ID:        tag,
			Tag:       tag,
			Name:      name,
			Protocol:  cp,
			Address:   host,
			Port:      port,
			URI:       uri,
			SubID:     subID,
			SubTag:    subTag,
			Region:    DetectRegion(name),
			Enabled:   true,
			LatencyMs: -1,
		})
	}
	return res
}

func parseURIList(text, subID, subTag string) ParseResult {
	var res ParseResult
	seen := map[string]bool{}
	idx := 0
	for _, rawLine := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		n, reason := ParseNodeURI(line, subID, subTag, idx)
		idx++
		if reason == "unsupported" {
			res.SkippedUnsupported++
			continue
		}
		if reason != "" {
			continue
		}
		if IsInfoNode(n.Name) {
			res.SkippedInfo++
			continue
		}
		if seen[n.URI] {
			continue
		}
		seen[n.URI] = true
		res.Nodes = append(res.Nodes, n)
	}
	return res
}

func ParseNodeURI(line, subID, subTag string, seq int) (model.Node, string) {
	sep := strings.Index(line, "://")
	if sep <= 0 {
		return model.Node{}, "invalid"
	}
	proto := strings.ToLower(strings.TrimSpace(line[:sep]))
	if !SupportedProtocols[proto] {
		return model.Node{}, "unsupported"
	}
	rest := line[sep+3:]

	if proto == "vmess" {
		dec, ok := safeBase64Decode(rest)
		if !ok {
			return model.Node{}, "invalid"
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(dec), &obj); err != nil {
			return model.Node{}, "invalid"
		}
		host := fmt.Sprint(obj["add"])
		port, _ := strconv.Atoi(fmt.Sprint(obj["port"]))
		if host == "" || host == "<nil>" || port <= 0 || port > 65535 {
			return model.Node{}, "invalid"
		}
		name := strings.TrimSpace(fmt.Sprint(obj["ps"]))
		if name == "" || name == "<nil>" {
			name = fmt.Sprintf("vmess-%d", seq+1)
		}
		return buildNode(name, "vmess", host, port, line, subID, subTag), ""
	}

	u, err := url.Parse(line)
	if err != nil {
		return model.Node{}, "invalid"
	}
	host := u.Hostname()
	portStr := u.Port()
	if proto == "ss" && (host == "" || portStr == "") {
		// Handle legacy ss://<base64(method:pass@host:port)>#name
		body := rest
		if hash := strings.Index(body, "#"); hash >= 0 {
			body = body[:hash]
		}
		if q := strings.Index(body, "?"); q >= 0 {
			body = body[:q]
		}
		if dec, ok := safeBase64Decode(body); ok {
			if at := strings.LastIndex(dec, "@"); at >= 0 {
				h, p, err := net.SplitHostPort(dec[at+1:])
				if err == nil {
					host, portStr = h, p
				}
			}
		}
	}
	port, _ := strconv.Atoi(portStr)
	if host == "" || port <= 0 || port > 65535 {
		return model.Node{}, "invalid"
	}
	canon := proto
	if canon == "hy2" {
		canon = "hysteria2"
	}
	name := strings.TrimSpace(u.Fragment)
	if unesc, err := url.QueryUnescape(name); err == nil && unesc != "" {
		name = strings.TrimSpace(unesc)
	}
	if name == "" {
		name = fmt.Sprintf("%s-%s:%d", canon, host, port)
	}
	return buildNode(name, canon, host, port, line, subID, subTag), ""
}

func buildNode(name, proto, host string, port int, uri, subID, subTag string) model.Node {
	tag := sanitizeTag(name)
	if tag == "" {
		tag = "node"
	}
	return model.Node{
		ID:        stableID("n", subID+"|"+uri),
		Tag:       tag,
		Name:      name,
		Protocol:  proto,
		Address:   host,
		Port:      port,
		URI:       uri,
		SubID:     subID,
		SubTag:    subTag,
		Region:    DetectRegion(name),
		Enabled:   true,
		LatencyMs: -1,
	}
}

func sanitizeTag(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) > 28 {
		out = out[:28]
	}
	return out
}

func parseSingboxJSON(text, subID, subTag string) ParseResult {
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return ParseResult{}
	}
	var res ParseResult
	for idx, ob := range doc.Outbounds {
		t := strings.ToLower(strings.TrimSpace(strVal(ob, "type")))
		if t == "direct" || t == "block" || t == "dns" || t == "selector" || t == "urltest" {
			continue
		}
		if t == "shadowsocks" {
			t = "ss"
		}
		if !SupportedProtocols[t] {
			res.SkippedUnsupported++
			continue
		}
		name := strVal(ob, "tag")
		if name == "" {
			name = fmt.Sprintf("%s-%d", t, idx+1)
		}
		if IsInfoNode(name) {
			res.SkippedInfo++
			continue
		}
		host := strVal(ob, "server")
		port := intVal(ob, "server_port")
		if host == "" || port <= 0 {
			continue
		}
		uri := synthURI(t, name, host, port, ob)
		if uri == "" {
			res.SkippedUnsupported++
			continue
		}
		res.Nodes = append(res.Nodes, buildNode(name, canonProto(t), host, port, uri, subID, subTag))
	}
	return res
}

// Lightweight zero-dependency Clash YAML proxies parser supporting both flow-style
// `- {name: ..., type: ...}` and block-style `- name: ...` entries.
func parseClashYAML(text, subID, subTag string) ParseResult {
	var res ParseResult
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	inProxies := false
	var current map[string]any
	flush := func() {
		if current == nil {
			return
		}
		t := strings.ToLower(strings.TrimSpace(strVal(current, "type")))
		if !SupportedProtocols[t] {
			if t != "" {
				res.SkippedUnsupported++
			}
			current = nil
			return
		}
		name := strVal(current, "name")
		if IsInfoNode(name) {
			res.SkippedInfo++
			current = nil
			return
		}
		host := strVal(current, "server")
		port := intVal(current, "port")
		if host != "" && port > 0 {
			if uri := synthURI(t, name, host, port, current); uri != "" {
				res.Nodes = append(res.Nodes, buildNode(name, canonProto(t), host, port, uri, subID, subTag))
			} else {
				res.SkippedUnsupported++
			}
		}
		current = nil
	}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.HasPrefix(raw, " ") && !strings.HasPrefix(raw, "\t") && !strings.HasPrefix(raw, "-") {
			if strings.HasPrefix(trimmed, "proxies:") {
				inProxies = true
				continue
			}
			if inProxies {
				flush()
				inProxies = false
			}
			continue
		}
		if !inProxies {
			continue
		}
		if strings.HasPrefix(trimmed, "- ") {
			flush()
			item := strings.TrimSpace(trimmed[2:])
			if strings.HasPrefix(item, "{") && strings.HasSuffix(item, "}") {
				current = parseFlowMap(item[1 : len(item)-1])
				flush()
				continue
			}
			current = map[string]any{}
			if k, v, ok := splitYAMLKV(item); ok {
				current[k] = v
			}
		} else if current != nil {
			if k, v, ok := splitYAMLKV(trimmed); ok {
				current[k] = v
			}
		}
	}
	flush()
	return res
}

func parseFlowMap(inner string) map[string]any {
	out := map[string]any{}
	var parts []string
	var cur strings.Builder
	depth := 0
	quote := rune(0)
	for _, r := range inner {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
			cur.WriteRune(r)
		case r == '\'' || r == '"':
			quote = r
			cur.WriteRune(r)
		case r == '{' || r == '[':
			depth++
			cur.WriteRune(r)
		case r == '}' || r == ']':
			if depth > 0 {
				depth--
			}
			cur.WriteRune(r)
		case r == ',' && depth == 0:
			parts = append(parts, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	for _, p := range parts {
		if k, v, ok := splitYAMLKV(p); ok {
			out[k] = v
		}
	}
	return out
}

func splitYAMLKV(s string) (string, string, bool) {
	idx := strings.Index(s, ":")
	if idx <= 0 {
		return "", "", false
	}
	k := strings.Trim(strings.TrimSpace(s[:idx]), `"'`)
	v := strings.TrimSpace(s[idx+1:])
	v = strings.Trim(v, `"'`)
	return k, v, k != ""
}

func canonProto(t string) string {
	if t == "hy2" {
		return "hysteria2"
	}
	return t
}

func strVal(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s := strings.TrimSpace(fmt.Sprint(v))
	if s == "<nil>" {
		return ""
	}
	return s
}

func intVal(m map[string]any, key string) int {
	s := strVal(m, key)
	n, _ := strconv.Atoi(s)
	return n
}

func hostPort(host string, port int) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return fmt.Sprintf("[%s]:%d", host, port)
	}
	return fmt.Sprintf("%s:%d", host, port)
}

func synthURI(proto, name, host string, port int, m map[string]any) string {
	hp := hostPort(host, port)
	frag := url.QueryEscape(name)
	switch canonProto(proto) {
	case "ss":
		cipher := strVal(m, "cipher")
		if cipher == "" {
			cipher = strVal(m, "method")
		}
		pass := strVal(m, "password")
		if cipher == "" || pass == "" {
			return ""
		}
		auth := base64.RawURLEncoding.EncodeToString([]byte(cipher + ":" + pass))
		return fmt.Sprintf("ss://%s@%s#%s", auth, hp, frag)
	case "trojan":
		pass := strVal(m, "password")
		if pass == "" {
			return ""
		}
		q := url.Values{}
		if sni := firstNonEmpty(strVal(m, "sni"), strVal(m, "servername")); sni != "" {
			q.Set("sni", sni)
		}
		return fmt.Sprintf("trojan://%s@%s?%s#%s", url.QueryEscape(pass), hp, q.Encode(), frag)
	case "vless":
		uuid := strVal(m, "uuid")
		if uuid == "" {
			return ""
		}
		q := url.Values{}
		q.Set("encryption", "none")
		if flow := strVal(m, "flow"); flow != "" {
			q.Set("flow", flow)
		}
		if sni := firstNonEmpty(strVal(m, "servername"), strVal(m, "sni")); sni != "" {
			q.Set("sni", sni)
			q.Set("security", "tls")
		}
		return fmt.Sprintf("vless://%s@%s?%s#%s", url.QueryEscape(uuid), hp, q.Encode(), frag)
	case "vmess":
		uuid := strVal(m, "uuid")
		if uuid == "" {
			return ""
		}
		payload := map[string]any{
			"v": "2", "ps": name, "add": host, "port": strconv.Itoa(port),
			"id": uuid, "aid": 0, "scy": firstNonEmpty(strVal(m, "cipher"), "auto"),
			"net": firstNonEmpty(strVal(m, "network"), "tcp"), "type": "none",
			"sni": firstNonEmpty(strVal(m, "servername"), strVal(m, "sni")),
		}
		b, _ := json.Marshal(payload)
		return "vmess://" + base64.StdEncoding.EncodeToString(b)
	case "hysteria2":
		pass := strVal(m, "password")
		if pass == "" {
			return ""
		}
		q := url.Values{}
		if sni := strVal(m, "sni"); sni != "" {
			q.Set("sni", sni)
		}
		return fmt.Sprintf("hysteria2://%s@%s?%s#%s", url.QueryEscape(pass), hp, q.Encode(), frag)
	case "tuic":
		uuid, pass := strVal(m, "uuid"), strVal(m, "password")
		if uuid == "" || pass == "" {
			return ""
		}
		return fmt.Sprintf("tuic://%s:%s@%s#%s", url.QueryEscape(uuid), url.QueryEscape(pass), hp, frag)
	case "anytls":
		pass := strVal(m, "password")
		if pass == "" {
			return ""
		}
		return fmt.Sprintf("anytls://%s@%s#%s", url.QueryEscape(pass), hp, frag)
	case "juicity":
		uuid, pass := strVal(m, "uuid"), strVal(m, "password")
		if uuid == "" || pass == "" {
			return ""
		}
		return fmt.Sprintf("juicity://%s:%s@%s#%s", url.QueryEscape(uuid), url.QueryEscape(pass), hp, frag)
	case "socks5":
		auth := ""
		if u, p := strVal(m, "username"), strVal(m, "password"); u != "" || p != "" {
			auth = url.QueryEscape(u) + ":" + url.QueryEscape(p) + "@"
		}
		return fmt.Sprintf("socks5://%s%s#%s", auth, hp, frag)
	default:
		return ""
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
