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
	{"HK", regexp.MustCompile(`(?i)🇭🇰|(?:^|[^a-z])HK(?:[^a-z]|$)|Hong\s*Kong|香港|港`)},
	{"TW", regexp.MustCompile(`(?i)🇹🇼|(?:^|[^a-z])TW(?:[^a-z]|$)|Taiwan|台湾|台灣|台|新北|台北|彰化`)},
	{"JP", regexp.MustCompile(`(?i)🇯🇵|(?:^|[^a-z])JP(?:[^a-z]|$)|Japan|日本|东京|大阪|埼玉`)},
	{"SG", regexp.MustCompile(`(?i)🇸🇬|(?:^|[^a-z])SG(?:[^a-z]|$)|Singapore|新加坡|狮城`)},
	{"US", regexp.MustCompile(`(?i)🇺🇸|(?:^|[^a-z])US(?:[^a-z]|$)|United\s*States|America|美国|美|硅谷|洛杉矶|西雅图|圣何塞|纽约|达拉斯|芝加哥|凤凰城`)},
	{"KR", regexp.MustCompile(`(?i)🇰🇷|(?:^|[^a-z])KR(?:[^a-z]|$)|Korea|韩国|首尔|春川|韩`)},
	{"DE", regexp.MustCompile(`(?i)🇩🇪|(?:^|[^a-z])DE(?:[^a-z]|$)|Germany|德国|法兰克福|柏林`)},
	{"UK", regexp.MustCompile(`(?i)🇬🇧|(?:^|[^a-z])(?:UK|GB)(?:[^a-z]|$)|Britain|United\s*Kingdom|England|英国|伦敦`)},
	{"FR", regexp.MustCompile(`(?i)🇫🇷|(?:^|[^a-z])FR(?:[^a-z]|$)|France|法国|巴黎|马赛`)},
	{"NL", regexp.MustCompile(`(?i)🇳🇱|(?:^|[^a-z])NL(?:[^a-z]|$)|Netherlands|Holland|荷兰|阿姆斯特丹`)},
	{"CA", regexp.MustCompile(`(?i)🇨🇦|(?:^|[^a-z])CA(?:[^a-z]|$)|Canada|加拿大|多伦多|温哥华|蒙特利尔`)},
	{"AU", regexp.MustCompile(`(?i)🇦🇺|(?:^|[^a-z])AU(?:[^a-z]|$)|Australia|澳大利亚|澳洲|悉尼|墨尔本`)},
	{"IN", regexp.MustCompile(`(?i)🇮🇳|(?:^|[^a-z])IN(?:[^a-z]|$)|India|印度|孟买|新德里|海得拉巴`)},
	{"RU", regexp.MustCompile(`(?i)🇷🇺|(?:^|[^a-z])RU(?:[^a-z]|$)|Russia|俄罗斯|俄|莫斯科|圣彼得堡|伯力`)},
	{"TR", regexp.MustCompile(`(?i)🇹🇷|(?:^|[^a-z])TR(?:[^a-z]|$)|Turkey|Türkiye|土耳其|伊斯坦布尔`)},
	{"MY", regexp.MustCompile(`(?i)🇲🇾|(?:^|[^a-z])MY(?:[^a-z]|$)|Malaysia|马来西亚|马来|吉隆坡`)},
	{"TH", regexp.MustCompile(`(?i)🇹🇭|(?:^|[^a-z])TH(?:[^a-z]|$)|Thailand|泰国|曼谷`)},
	{"VN", regexp.MustCompile(`(?i)🇻🇳|(?:^|[^a-z])VN(?:[^a-z]|$)|Vietnam|越南|胡志明|河内`)},
	{"PH", regexp.MustCompile(`(?i)🇵🇭|(?:^|[^a-z])PH(?:[^a-z]|$)|Philippines|菲律宾|马尼拉`)},
	{"ID", regexp.MustCompile(`(?i)🇮🇩|(?:^|[^a-z])ID(?:[^a-z]|$)|Indonesia|印度尼西亚|印尼|雅加达`)},
	{"CH", regexp.MustCompile(`(?i)🇨🇭|(?:^|[^a-z])CH(?:[^a-z]|$)|Switzerland|瑞士|苏黎世`)},
	{"IT", regexp.MustCompile(`(?i)🇮🇹|(?:^|[^a-z])IT(?:[^a-z]|$)|Italy|意大利|米兰|罗马`)},
	{"ES", regexp.MustCompile(`(?i)🇪🇸|(?:^|[^a-z])ES(?:[^a-z]|$)|Spain|西班牙|马德里|巴塞罗那`)},
	{"BR", regexp.MustCompile(`(?i)🇧🇷|(?:^|[^a-z])BR(?:[^a-z]|$)|Brazil|巴西|圣保罗`)},
	{"AR", regexp.MustCompile(`(?i)🇦🇷|(?:^|[^a-z])AR(?:[^a-z]|$)|Argentina|阿根廷|布宜诺斯艾利斯`)},
	{"NZ", regexp.MustCompile(`(?i)🇳🇿|(?:^|[^a-z])NZ(?:[^a-z]|$)|New\s*Zealand|新西兰|奥克兰`)},
	{"IE", regexp.MustCompile(`(?i)🇮🇪|(?:^|[^a-z])IE(?:[^a-z]|$)|Ireland|爱尔兰|都柏林`)},
	{"SE", regexp.MustCompile(`(?i)🇸🇪|(?:^|[^a-z])SE(?:[^a-z]|$)|Sweden|瑞典|斯德哥尔摩`)},
	{"PL", regexp.MustCompile(`(?i)🇵🇱|(?:^|[^a-z])PL(?:[^a-z]|$)|Poland|波兰|华沙`)},
	{"AE", regexp.MustCompile(`(?i)🇦🇪|(?:^|[^a-z])AE(?:[^a-z]|$)|UAE|Dubai|阿联酋|迪拜`)},
	{"FI", regexp.MustCompile(`(?i)🇫🇮|(?:^|[^a-z])FI(?:[^a-z]|$)|Finland|芬兰|赫尔辛基`)},
	{"NO", regexp.MustCompile(`(?i)🇳🇴|(?:^|[^a-z])NO(?:[^a-z]|$)|Norway|挪威|奥斯陆`)},
	{"DK", regexp.MustCompile(`(?i)🇩🇰|(?:^|[^a-z])DK(?:[^a-z]|$)|Denmark|丹麦|哥本哈根`)},
	{"AT", regexp.MustCompile(`(?i)🇦🇹|(?:^|[^a-z])AT(?:[^a-z]|$)|Austria|奥地利|维也纳`)},
	{"BE", regexp.MustCompile(`(?i)🇧🇪|(?:^|[^a-z])BE(?:[^a-z]|$)|Belgium|比利时|布鲁塞尔`)},
	{"PT", regexp.MustCompile(`(?i)🇵🇹|(?:^|[^a-z])PT(?:[^a-z]|$)|Portugal|葡萄牙|里斯本`)},
	{"UA", regexp.MustCompile(`(?i)🇺🇦|(?:^|[^a-z])UA(?:[^a-z]|$)|Ukraine|乌克兰|基辅`)},
	{"MX", regexp.MustCompile(`(?i)🇲🇽|(?:^|[^a-z])MX(?:[^a-z]|$)|Mexico|墨西哥`)},
	{"ZA", regexp.MustCompile(`(?i)🇿🇦|(?:^|[^a-z])ZA(?:[^a-z]|$)|South\s*Africa|南非|约翰内斯堡`)},
	{"EG", regexp.MustCompile(`(?i)🇪🇬|(?:^|[^a-z])EG(?:[^a-z]|$)|Egypt|埃及|开罗`)},
	{"KH", regexp.MustCompile(`(?i)🇰🇭|(?:^|[^a-z])KH(?:[^a-z]|$)|Cambodia|柬埔寨|金边`)},
	{"CL", regexp.MustCompile(`(?i)🇨🇱|(?:^|[^a-z])CL(?:[^a-z]|$)|Chile|智利|圣地亚哥`)},
	{"CO", regexp.MustCompile(`(?i)🇨🇴|(?:^|[^a-z])CO(?:[^a-z]|$)|Colombia|哥伦比亚`)},
	{"IL", regexp.MustCompile(`(?i)🇮🇱|(?:^|[^a-z])IL(?:[^a-z]|$)|Israel|以色列|特拉维夫`)},
	{"SA", regexp.MustCompile(`(?i)🇸🇦|(?:^|[^a-z])SA(?:[^a-z]|$)|Saudi|沙特`)},
	{"MO", regexp.MustCompile(`(?i)🇲🇴|(?:^|[^a-z])MO(?:[^a-z]|$)|Macau|Macao|澳门`)},
}

// extractFlagISO decodes any Unicode regional-indicator flag emoji pair (e.g. 🇨🇦 -> CA)
// so countries outside the curated keyword list are still recognized cleanly.
func extractFlagISO(s string) string {
	runes := []rune(s)
	for i := 0; i+1 < len(runes); i++ {
		a, b := runes[i], runes[i+1]
		if a >= 0x1F1E6 && a <= 0x1F1FF && b >= 0x1F1E6 && b <= 0x1F1FF {
			code := string([]rune{'A' + (a - 0x1F1E6), 'A' + (b - 0x1F1E6)})
			if code == "GB" {
				return "UK"
			}
			return code
		}
	}
	return ""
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
	if code := extractFlagISO(name); code != "" {
		return code
	}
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
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return ParseResult{}, fmt.Errorf("订阅服务器返回 HTTP %d（订阅链接可能已失效或被重置，请在机场重新复制链接）", resp.StatusCode)
		}
		return ParseResult{}, fmt.Errorf("订阅服务器返回 HTTP %d", resp.StatusCode)
	}
	const maxSubBytes = 5 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSubBytes+1))
	if err != nil {
		return ParseResult{}, err
	}
	if len(body) > maxSubBytes {
		return ParseResult{}, fmt.Errorf("订阅内容超过 5 MB 限制，已中止解析以防截断丢节点")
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
	text := strings.TrimSpace(strings.TrimPrefix(raw, "\xef\xbb\xbf"))
	if text == "" {
		return ParseResult{}
	}
	if !strings.Contains(text, "://") && !strings.Contains(text, "proxies:") && !strings.HasPrefix(text, "{") && !strings.HasPrefix(text, "[") && !isSurgeINI(text) {
		if dec, ok := safeBase64Decode(text); ok {
			text = strings.TrimSpace(strings.TrimPrefix(dec, "\xef\xbb\xbf"))
		}
	}
	if (strings.HasPrefix(text, "{") && strings.Contains(text, `"outbounds"`)) ||
		(strings.HasPrefix(text, "[") && strings.Contains(text, `"server"`)) {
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
		key := model.CanonicalNodeKey(uri)
		if uri == "" || key == "" || seen[key] {
			continue
		}
		seen[key] = true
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
		key := model.CanonicalNodeKey(n.URI)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		res.Nodes = append(res.Nodes, n)
	}
	return res
}

func ParseNodeURI(line, subID, subTag string, seq int) (model.Node, string) {
	line = strings.TrimSpace(line)
	sep := strings.Index(line, "://")
	if sep <= 0 {
		return model.Node{}, "invalid"
	}
	proto := strings.ToLower(strings.TrimSpace(line[:sep]))
	if !SupportedProtocols[proto] {
		return model.Node{}, "unsupported"
	}

	// Split #fragment before url.Parse so unescaped '%' in remarks (e.g. "50%倍率") never drops the node.
	baseLine := line
	rawFrag := ""
	if hash := strings.Index(line, "#"); hash >= 0 {
		baseLine = line[:hash]
		rawFrag = line[hash+1:]
	}
	decodeFrag := func(raw string) string {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return ""
		}
		if unesc, err := url.PathUnescape(raw); err == nil && unesc != "" {
			return strings.TrimSpace(unesc)
		}
		return raw
	}
	rest := baseLine[sep+3:]

	if proto == "vmess" {
		if dec, ok := safeBase64Decode(rest); ok {
			var obj map[string]any
			if err := json.Unmarshal([]byte(dec), &obj); err == nil {
				host := fmt.Sprint(obj["add"])
				port := intVal(obj, "port")
				if host == "" || host == "<nil>" || port <= 0 || port > 65535 {
					return model.Node{}, "invalid"
				}
				name := strings.TrimSpace(fmt.Sprint(obj["ps"]))
				if name == "" || name == "<nil>" {
					name = decodeFrag(rawFrag)
				}
				if name == "" {
					name = fmt.Sprintf("vmess-%d", seq+1)
				}
				return buildNode(name, "vmess", host, port, line, subID, subTag), ""
			}
		}
		if !strings.Contains(rest, "@") {
			return model.Node{}, "invalid"
		}
	}

	u, err := url.Parse(baseLine)
	if err != nil {
		return model.Node{}, "invalid"
	}
	host := u.Hostname()
	portStr := u.Port()
	if proto == "ss" && (host == "" || portStr == "") {
		// Handle legacy ss://<base64(method:pass@host:port)>[/?plugin=...]
		body := rest
		if q := strings.Index(body, "?"); q >= 0 {
			body = body[:q]
		}
		body = strings.TrimSuffix(body, "/")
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
	name := decodeFrag(rawFrag)
	if name == "" {
		name = fmt.Sprintf("%s-%s:%d", canon, host, port)
	}
	return buildNode(name, canon, host, port, line, subID, subTag), ""
}

func buildNode(name, proto, host string, port int, uri, subID, subTag string) model.Node {
	id := stableID("n", subID+"|"+uri)
	region := DetectRegion(name)
	tag := sanitizeTag(name)
	suffix := strings.TrimPrefix(id, "n-")
	if len(suffix) > 6 {
		suffix = suffix[:6]
	}
	if tag == "" || isAllDigits(tag) {
		prefix := strings.ToLower(region)
		if prefix == "" || prefix == "other" {
			prefix = "n"
		}
		if tag != "" {
			tag = prefix + "_" + tag + "_" + suffix
		} else {
			tag = prefix + "_" + suffix
		}
	}
	return model.Node{
		ID:        id,
		Tag:       tag,
		Name:      name,
		Protocol:  proto,
		Address:   host,
		Port:      port,
		URI:       uri,
		SubID:     subID,
		SubTag:    subTag,
		Region:    region,
		Enabled:   true,
		LatencyMs: -1,
	}
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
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
	var outbounds []map[string]any
	if strings.HasPrefix(text, "[") {
		if err := json.Unmarshal([]byte(text), &outbounds); err != nil {
			return ParseResult{}
		}
	} else {
		var doc struct {
			Outbounds []map[string]any `json:"outbounds"`
		}
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			return ParseResult{}
		}
		outbounds = doc.Outbounds
	}
	var res ParseResult
	seen := map[string]bool{}
	for idx, ob := range outbounds {
		t := strings.ToLower(strings.TrimSpace(strVal(ob, "type")))
		if t == "direct" || t == "block" || t == "dns" || t == "selector" || t == "urltest" {
			continue
		}
		switch t {
		case "shadowsocks":
			t = "ss"
		case "socks":
			t = "socks5"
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
		flat, port := normalizeSingboxOutbound(t, ob)
		if host == "" || port <= 0 {
			continue
		}
		uri := synthURI(t, name, host, port, flat)
		if uri == "" {
			res.SkippedUnsupported++
			continue
		}
		key := model.CanonicalNodeKey(uri)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		res.Nodes = append(res.Nodes, buildNode(name, canonProto(t), host, port, uri, subID, subTag))
	}
	return res
}

// normalizeSingboxOutbound flattens nested sing-box JSON objects (tls, reality, utls,
// transport, obfs, server_ports) into the key layout consumed by synthURI.
func normalizeSingboxOutbound(proto string, ob map[string]any) (map[string]any, int) {
	flat := make(map[string]any, len(ob)+12)
	for k, v := range ob {
		flat[strings.ToLower(k)] = v
	}

	port := intVal(flat, "server_port")
	if rawPorts, ok := ob["server_ports"]; ok && rawPorts != nil {
		var ranges []string
		collect := func(s string) {
			for _, part := range strings.Split(s, ",") {
				p := strings.TrimSpace(part)
				if p == "" {
					continue
				}
				norm := strings.ReplaceAll(p, ":", "-")
				ranges = append(ranges, norm)
				if port <= 0 {
					first := strings.SplitN(norm, "-", 2)[0]
					if n, err := strconv.Atoi(strings.TrimSpace(first)); err == nil && n > 0 {
						port = n
					}
				}
			}
		}
		switch vp := rawPorts.(type) {
		case string:
			collect(vp)
		case []any:
			for _, item := range vp {
				collect(fmt.Sprint(item))
			}
		}
		if len(ranges) > 0 {
			flat["ports"] = strings.Join(ranges, ",")
		}
	}

	if tlsObj, ok := ob["tls"].(map[string]any); ok {
		enabled := true
		if ev, hasEnabled := tlsObj["enabled"]; hasEnabled {
			enabled = strings.EqualFold(strings.TrimSpace(fmt.Sprint(ev)), "true")
		}
		if !enabled {
			flat["tls"] = "false"
		} else {
			flat["tls"] = "true"
			if sn := strVal(tlsObj, "server_name"); sn != "" {
				flat["sni"] = sn
				flat["servername"] = sn
			}
			if boolVal(tlsObj, "insecure") {
				flat["insecure"] = "true"
			}
			if alpn := strVal(tlsObj, "alpn"); alpn != "" {
				flat["alpn"] = alpn
			}
			if utlsObj, ok := tlsObj["utls"].(map[string]any); ok {
				if fp := strVal(utlsObj, "fingerprint"); fp != "" {
					flat["fp"] = fp
				}
			}
			if realObj, ok := tlsObj["reality"].(map[string]any); ok {
				realEnabled := true
				if ev, hasEnabled := realObj["enabled"]; hasEnabled {
					realEnabled = strings.EqualFold(strings.TrimSpace(fmt.Sprint(ev)), "true")
				}
				if realEnabled {
					if pbk := strVal(realObj, "public_key"); pbk != "" {
						flat["reality-opts.public-key"] = pbk
					}
					if sid := strVal(realObj, "short_id"); sid != "" {
						flat["reality-opts.short-id"] = sid
					}
				}
			}
		}
	}

	if trObj, ok := ob["transport"].(map[string]any); ok {
		if tt := strVal(trObj, "type"); tt != "" {
			flat["network"] = tt
		}
		if path := strVal(trObj, "path"); path != "" {
			flat["path"] = path
			flat["ws-opts.path"] = path
		}
		if svc := strVal(trObj, "service_name"); svc != "" {
			flat["grpc-opts.grpc-service-name"] = svc
		}
		if h := strVal(trObj, "host"); h != "" {
			first := strings.TrimSpace(strings.SplitN(h, ",", 2)[0])
			if first != "" {
				flat["host"] = first
				flat["ws-opts.headers.host"] = first
			}
		}
		if hdrs, ok := trObj["headers"].(map[string]any); ok {
			for hk, hv := range hdrs {
				if strings.EqualFold(hk, "host") {
					if hs := formatFlatValue(hv); hs != "" {
						first := strings.TrimSpace(strings.SplitN(hs, ",", 2)[0])
						flat["host"] = first
						flat["ws-opts.headers.host"] = first
					}
				}
			}
		}
	}

	if obfsObj, ok := ob["obfs"].(map[string]any); ok {
		if ot := strVal(obfsObj, "type"); ot != "" {
			flat["obfs"] = ot
		}
		if op := strVal(obfsObj, "password"); op != "" {
			flat["obfs-password"] = op
		}
	}

	if proto == "vmess" {
		if aid := intVal(flat, "alter_id"); aid > 0 {
			flat["alterid"] = strconv.Itoa(aid)
		}
		if sec := strVal(flat, "security"); sec != "" && strVal(flat, "cipher") == "" {
			flat["cipher"] = sec
		}
	}
	if cc := strVal(flat, "congestion_control"); cc != "" && strVal(flat, "congestion-controller") == "" {
		flat["congestion-controller"] = cc
	}
	if urm := strVal(flat, "udp_relay_mode"); urm != "" && strVal(flat, "udp-relay-mode") == "" {
		flat["udp-relay-mode"] = urm
	}

	return flat, port
}

// Lightweight zero-dependency Clash YAML proxies parser supporting both flow-style
// `- {name: ..., type: ...}` and block-style `- name: ...` entries with nested maps/lists.
func parseClashYAML(text, subID, subTag string) ParseResult {
	var res ParseResult
	seen := map[string]bool{}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	inProxies := false
	proxiesIndent := 0
	itemIndent := -1

	type indentScope struct {
		indent int
		key    string
	}
	var current map[string]any
	var scopes []indentScope
	var activeListKey string
	activeListIndent := -1

	flush := func() {
		if current == nil {
			return
		}
		t := strings.ToLower(strings.TrimSpace(strVal(current, "type")))
		if t == "shadowsocks" {
			t = "ss"
		}
		if !SupportedProtocols[t] {
			if t != "" {
				res.SkippedUnsupported++
			}
			current = nil
			scopes = nil
			activeListKey = ""
			activeListIndent = -1
			return
		}
		name := strVal(current, "name")
		if IsInfoNode(name) {
			res.SkippedInfo++
			current = nil
			scopes = nil
			activeListKey = ""
			activeListIndent = -1
			return
		}
		host := strVal(current, "server")
		port := intVal(current, "port")
		if port <= 0 {
			if portsStr := strVal(current, "ports"); portsStr != "" {
				first := strings.SplitN(strings.SplitN(portsStr, ",", 2)[0], "-", 2)[0]
				if n, err := strconv.Atoi(strings.TrimSpace(first)); err == nil && n > 0 {
					port = n
				}
			}
		}
		if host != "" && port > 0 {
			if uri := synthURI(t, name, host, port, current); uri != "" {
				key := model.CanonicalNodeKey(uri)
				if key != "" && !seen[key] {
					seen[key] = true
					res.Nodes = append(res.Nodes, buildNode(name, canonProto(t), host, port, uri, subID, subTag))
				}
			} else {
				res.SkippedUnsupported++
			}
		}
		current = nil
		scopes = nil
		activeListKey = ""
		activeListIndent = -1
	}

	setField := func(prefix, k, v string) {
		lk := strings.ToLower(k)
		fullKey := lk
		if prefix != "" {
			fullKey = prefix + "." + lk
		}
		trimmedV := strings.TrimSpace(v)
		if strings.HasPrefix(trimmedV, "{") && strings.HasSuffix(trimmedV, "}") {
			sub := parseFlowMap(trimmedV[1 : len(trimmedV)-1])
			for sk, sv := range sub {
				current[fullKey+"."+strings.ToLower(sk)] = sv
			}
			return
		}
		if strings.HasPrefix(trimmedV, "[") && strings.HasSuffix(trimmedV, "]") {
			current[fullKey] = parseFlowList(trimmedV[1 : len(trimmedV)-1])
			return
		}
		current[fullKey] = unquoteYAML(trimmedV)
	}

	scopePrefix := func() string {
		if len(scopes) == 0 {
			return ""
		}
		parts := make([]string, len(scopes))
		for i, sc := range scopes {
			parts[i] = sc.key
		}
		return strings.Join(parts, ".")
	}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := countYAMLIndent(raw)

		if !inProxies {
			if indent == 0 && strings.HasPrefix(trimmed, "proxies:") && (trimmed == "proxies:" || strings.HasPrefix(strings.TrimSpace(trimmed[len("proxies:"):]), "#")) {
				inProxies = true
				proxiesIndent = indent
				itemIndent = -1
			}
			continue
		}

		// Leaving proxies: section when a non-list key returns to proxiesIndent or outer level.
		if indent <= proxiesIndent && !strings.HasPrefix(trimmed, "-") {
			flush()
			inProxies = false
			continue
		}

		isDash := trimmed == "-" || strings.HasPrefix(trimmed, "- ")
		if isDash {
			if itemIndent < 0 {
				itemIndent = indent
			}
			// Nested list item (e.g., alpn: \n - h2) belongs to the current proxy, not a new proxy.
			if current != nil && indent > itemIndent {
				val := unquoteYAML(stripYAMLComment(strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))))
				if val != "" && activeListKey != "" {
					if prev := strVal(current, activeListKey); prev != "" {
						current[activeListKey] = prev + "," + val
					} else {
						current[activeListKey] = val
					}
				}
				continue
			}

			flush()
			item := stripYAMLComment(strings.TrimSpace(strings.TrimPrefix(trimmed, "-")))
			if strings.HasPrefix(item, "{") && strings.HasSuffix(item, "}") {
				current = parseFlowMap(item[1 : len(item)-1])
				flush()
				continue
			}
			current = map[string]any{}
			scopes = nil
			activeListKey = ""
			activeListIndent = -1
			if item != "" {
				if k, v, ok := splitYAMLKVRaw(item); ok {
					if v == "" {
						lk := strings.ToLower(k)
						scopes = append(scopes, indentScope{indent: indent + 2, key: lk})
						activeListKey = lk
						activeListIndent = indent + 2
					} else {
						setField("", k, v)
					}
				}
			}
			continue
		}

		if current == nil {
			continue
		}

		// Pop nested map scopes that are at or deeper than this line's indent.
		for len(scopes) > 0 && indent <= scopes[len(scopes)-1].indent {
			scopes = scopes[:len(scopes)-1]
		}
		if activeListKey != "" && indent <= activeListIndent {
			activeListKey = ""
			activeListIndent = -1
		}

		if k, v, ok := splitYAMLKVRaw(trimmed); ok {
			lk := strings.ToLower(k)
			pfx := scopePrefix()
			fullKey := lk
			if pfx != "" {
				fullKey = pfx + "." + lk
			}
			if v == "" {
				scopes = append(scopes, indentScope{indent: indent, key: lk})
				activeListKey = fullKey
				activeListIndent = indent
			} else {
				setField(pfx, k, v)
			}
		}
	}
	flush()
	return res
}

func countYAMLIndent(raw string) int {
	n := 0
	for _, r := range raw {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 2
		default:
			return n
		}
	}
	return n
}

func stripYAMLComment(s string) string {
	quote := rune(0)
	var prev rune
	for i, r := range s {
		if quote != 0 {
			if r == quote && prev != '\\' {
				quote = 0
			}
			prev = r
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			prev = r
			continue
		}
		if r == '#' && (i == 0 || prev == ' ' || prev == '\t') {
			return strings.TrimSpace(s[:i])
		}
		prev = r
	}
	return strings.TrimSpace(s)
}

func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func parseFlowList(inner string) string {
	var items []string
	var cur strings.Builder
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
		case r == ',':
			if v := unquoteYAML(cur.String()); v != "" {
				items = append(items, v)
			}
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if v := unquoteYAML(cur.String()); v != "" {
		items = append(items, v)
	}
	return strings.Join(items, ",")
}

func flattenJSONMap(prefix string, src map[string]any, dst map[string]any) {
	for k, v := range src {
		lk := strings.ToLower(k)
		full := lk
		if prefix != "" {
			full = prefix + "." + lk
		}
		switch sub := v.(type) {
		case map[string]any:
			flattenJSONMap(full, sub, dst)
		default:
			dst[full] = v
		}
	}
}

func parseFlowMap(inner string) map[string]any {
	out := map[string]any{}
	// Fast path for valid JSON flow objects (handles compact `"k":"v"` without spaces and \uXXXX escapes).
	var jsonObj map[string]any
	if err := json.Unmarshal([]byte("{"+inner+"}"), &jsonObj); err == nil {
		flattenJSONMap("", jsonObj, out)
		return out
	}

	var parts []string
	var cur strings.Builder
	depth := 0
	quote := rune(0)
	escaped := false
	for _, r := range inner {
		switch {
		case quote != 0:
			if escaped {
				escaped = false
				cur.WriteRune(r)
				continue
			}
			if r == '\\' && quote == '"' {
				escaped = true
				cur.WriteRune(r)
				continue
			}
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
		if k, v, ok := splitYAMLKVFlow(p); ok {
			lk := strings.ToLower(k)
			if strings.HasPrefix(v, "{") && strings.HasSuffix(v, "}") {
				for sk, sv := range parseFlowMap(v[1 : len(v)-1]) {
					out[lk+"."+strings.ToLower(sk)] = sv
				}
			} else if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
				out[lk] = parseFlowList(v[1 : len(v)-1])
			} else {
				out[lk] = unquoteYAML(v)
			}
		}
	}
	return out
}

func splitYAMLKVFlow(s string) (string, string, bool) {
	if k, v, ok := splitYAMLKVRaw(s); ok {
		return k, v, true
	}
	// In YAML flow context, allow compact key:value without trailing space (e.g. "name":"HK" or port:443).
	s = strings.TrimSpace(s)
	quote := rune(0)
	escaped := false
	for i, r := range s {
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if r == '\\' && quote == '"' {
				escaped = true
				continue
			}
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ':' && i > 0 {
			k := unquoteYAML(s[:i])
			v := strings.TrimSpace(s[i+1:])
			return k, v, k != ""
		}
	}
	return "", "", false
}

func splitYAMLKVRaw(s string) (string, string, bool) {
	s = strings.TrimSpace(s)
	quote := rune(0)
	idx := -1
	for i, r := range s {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ':' && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t') {
			idx = i
			break
		}
	}
	if idx <= 0 {
		return "", "", false
	}
	k := unquoteYAML(s[:idx])
	v := stripYAMLComment(s[idx+1:])
	return k, v, k != ""
}

func canonProto(t string) string {
	if t == "hy2" {
		return "hysteria2"
	}
	return t
}

func formatFlatValue(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []string:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			if s := strings.TrimSpace(item); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ",")
	case []any:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			if s := strings.TrimSpace(fmt.Sprint(item)); s != "" && s != "<nil>" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ",")
	case map[string]any:
		return ""
	default:
		s := strings.TrimSpace(fmt.Sprint(v))
		if s == "<nil>" {
			return ""
		}
		return s
	}
}

func strVal(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return formatFlatValue(v)
}

func intVal(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case json.Number:
		n, _ := x.Int64()
		return int(n)
	}
	s := formatFlatValue(v)
	n, _ := strconv.Atoi(s)
	return n
}

func hostPort(host string, port int) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return fmt.Sprintf("[%s]:%d", host, port)
	}
	return fmt.Sprintf("%s:%d", host, port)
}

func boolVal(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		switch strings.ToLower(strVal(m, k)) {
		case "true", "1", "yes":
			return true
		}
	}
	return false
}

func synthURI(proto, name, host string, port int, m map[string]any) string {
	hp := hostPort(host, port)
	frag := url.PathEscape(name)
	netType := strings.ToLower(firstNonEmpty(strVal(m, "network"), strVal(m, "transport.type")))
	wsPath := firstNonEmpty(strVal(m, "ws-opts.path"), strVal(m, "ws-path"), strVal(m, "h2-opts.path"), strVal(m, "http-opts.path"), strVal(m, "path"))
	wsHost := firstNonEmpty(strVal(m, "ws-opts.headers.host"), strVal(m, "ws-headers.host"), strVal(m, "h2-opts.host"), strVal(m, "http-opts.headers.host"), strVal(m, "host"))
	grpcSvc := firstNonEmpty(strVal(m, "grpc-opts.grpc-service-name"), strVal(m, "grpc-service-name"), strVal(m, "service-name"))
	alpn := strVal(m, "alpn")
	fp := firstNonEmpty(strVal(m, "client-fingerprint"), strVal(m, "fp"))
	insecure := boolVal(m, "skip-cert-verify", "allow-insecure", "insecure")

	switch canonProto(proto) {
	case "ss":
		cipher := firstNonEmpty(strVal(m, "cipher"), strVal(m, "method"))
		pass := strVal(m, "password")
		if cipher == "" || pass == "" {
			return ""
		}
		auth := base64.RawURLEncoding.EncodeToString([]byte(cipher + ":" + pass))
		if plugin := strVal(m, "plugin"); plugin != "" {
			var opts []string
			opts = append(opts, plugin)
			if rawOpts := strVal(m, "plugin_opts"); rawOpts != "" {
				opts = append(opts, rawOpts)
			} else {
				if mode := firstNonEmpty(strVal(m, "plugin-opts.mode"), strVal(m, "obfs")); mode != "" {
					if strings.Contains(plugin, "obfs") {
						opts = append(opts, "obfs="+mode)
					} else {
						opts = append(opts, "mode="+mode)
					}
				}
				if ph := firstNonEmpty(strVal(m, "plugin-opts.host"), strVal(m, "obfs-host")); ph != "" {
					if strings.Contains(plugin, "obfs") {
						opts = append(opts, "obfs-host="+ph)
					} else {
						opts = append(opts, "host="+ph)
					}
				}
				if pp := strVal(m, "plugin-opts.path"); pp != "" {
					opts = append(opts, "path="+pp)
				}
				if boolVal(m, "plugin-opts.tls") {
					opts = append(opts, "tls")
				}
			}
			q := url.Values{}
			q.Set("plugin", strings.Join(opts, ";"))
			return fmt.Sprintf("ss://%s@%s/?%s#%s", auth, hp, q.Encode(), frag)
		}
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
		if netType != "" && netType != "tcp" {
			q.Set("type", netType)
		}
		if wsPath != "" {
			q.Set("path", wsPath)
		}
		if wsHost != "" {
			q.Set("host", wsHost)
		}
		if grpcSvc != "" {
			q.Set("serviceName", grpcSvc)
		}
		if alpn != "" {
			q.Set("alpn", alpn)
		}
		if fp != "" {
			q.Set("fp", fp)
		}
		if insecure {
			q.Set("allowInsecure", "1")
		}
		if enc := q.Encode(); enc != "" {
			return fmt.Sprintf("trojan://%s@%s?%s#%s", url.PathEscape(pass), hp, enc, frag)
		}
		return fmt.Sprintf("trojan://%s@%s#%s", url.PathEscape(pass), hp, frag)
	case "vless":
		uuid := strVal(m, "uuid")
		if uuid == "" {
			return ""
		}
		q := url.Values{}
		q.Set("encryption", firstNonEmpty(strVal(m, "encryption"), "none"))
		if flow := strVal(m, "flow"); flow != "" {
			q.Set("flow", flow)
		}
		if netType != "" && netType != "tcp" {
			q.Set("type", netType)
		}
		if wsPath != "" {
			q.Set("path", wsPath)
		}
		if wsHost != "" {
			q.Set("host", wsHost)
		}
		if grpcSvc != "" {
			q.Set("serviceName", grpcSvc)
		}
		pbk := firstNonEmpty(strVal(m, "reality-opts.public-key"), strVal(m, "pbk"))
		sid := firstNonEmpty(strVal(m, "reality-opts.short-id"), strVal(m, "sid"))
		sni := firstNonEmpty(strVal(m, "servername"), strVal(m, "sni"))
		if pbk != "" {
			q.Set("security", "reality")
			q.Set("pbk", pbk)
			if sid != "" {
				q.Set("sid", sid)
			}
			if sni != "" {
				q.Set("sni", sni)
			}
		} else if !strings.EqualFold(strVal(m, "tls"), "false") && (boolVal(m, "tls") || sni != "") {
			q.Set("security", "tls")
			if sni != "" {
				q.Set("sni", sni)
			}
		}
		if alpn != "" {
			q.Set("alpn", alpn)
		}
		if fp != "" {
			q.Set("fp", fp)
		}
		if insecure {
			q.Set("allowInsecure", "1")
		}
		return fmt.Sprintf("vless://%s@%s?%s#%s", url.PathEscape(uuid), hp, q.Encode(), frag)
	case "vmess":
		uuid := strVal(m, "uuid")
		if uuid == "" {
			return ""
		}
		tlsFlag := ""
		if boolVal(m, "tls") {
			tlsFlag = "tls"
		}
		aid := intVal(m, "alterid")
		if aid == 0 {
			aid = intVal(m, "alterId")
		}
		payload := map[string]any{
			"v": "2", "ps": name, "add": host, "port": strconv.Itoa(port),
			"id": uuid, "aid": aid, "scy": firstNonEmpty(strVal(m, "cipher"), "auto"),
			"net": firstNonEmpty(netType, "tcp"), "type": "none",
			"host": wsHost,
			"path": firstNonEmpty(wsPath, grpcSvc),
			"tls":  tlsFlag,
			"sni":  firstNonEmpty(strVal(m, "servername"), strVal(m, "sni")),
		}
		if alpn != "" {
			payload["alpn"] = alpn
		}
		if fp != "" {
			payload["fp"] = fp
		}
		b, _ := json.Marshal(payload)
		return "vmess://" + base64.StdEncoding.EncodeToString(b)
	case "hysteria2":
		pass := strVal(m, "password")
		if pass == "" {
			return ""
		}
		q := url.Values{}
		if sni := firstNonEmpty(strVal(m, "sni"), strVal(m, "servername")); sni != "" {
			q.Set("sni", sni)
		}
		if obfs := strVal(m, "obfs"); obfs != "" {
			q.Set("obfs", obfs)
			if obfsPw := strVal(m, "obfs-password"); obfsPw != "" {
				q.Set("obfs-password", obfsPw)
			}
		}
		if mport := strVal(m, "ports"); mport != "" {
			q.Set("mport", mport)
		}
		if alpn != "" {
			q.Set("alpn", alpn)
		}
		if insecure {
			q.Set("insecure", "1")
		}
		if enc := q.Encode(); enc != "" {
			return fmt.Sprintf("hysteria2://%s@%s?%s#%s", url.PathEscape(pass), hp, enc, frag)
		}
		return fmt.Sprintf("hysteria2://%s@%s#%s", url.PathEscape(pass), hp, frag)
	case "tuic":
		uuid, pass := strVal(m, "uuid"), strVal(m, "password")
		if uuid == "" || pass == "" {
			return ""
		}
		q := url.Values{}
		if sni := firstNonEmpty(strVal(m, "sni"), strVal(m, "servername")); sni != "" {
			q.Set("sni", sni)
		}
		if alpn != "" {
			q.Set("alpn", alpn)
		}
		if cc := strVal(m, "congestion-controller"); cc != "" {
			q.Set("congestion_control", cc)
		}
		if urm := strVal(m, "udp-relay-mode"); urm != "" {
			q.Set("udp_relay_mode", urm)
		}
		if insecure {
			q.Set("allow_insecure", "1")
		}
		if enc := q.Encode(); enc != "" {
			return fmt.Sprintf("tuic://%s:%s@%s?%s#%s", url.PathEscape(uuid), url.PathEscape(pass), hp, enc, frag)
		}
		return fmt.Sprintf("tuic://%s:%s@%s#%s", url.PathEscape(uuid), url.PathEscape(pass), hp, frag)
	case "anytls":
		pass := strVal(m, "password")
		if pass == "" {
			return ""
		}
		q := url.Values{}
		if sni := firstNonEmpty(strVal(m, "sni"), strVal(m, "servername")); sni != "" {
			q.Set("sni", sni)
		}
		if alpn != "" {
			q.Set("alpn", alpn)
		}
		if insecure {
			q.Set("insecure", "1")
		}
		if enc := q.Encode(); enc != "" {
			return fmt.Sprintf("anytls://%s@%s?%s#%s", url.PathEscape(pass), hp, enc, frag)
		}
		return fmt.Sprintf("anytls://%s@%s#%s", url.PathEscape(pass), hp, frag)
	case "juicity":
		uuid, pass := strVal(m, "uuid"), strVal(m, "password")
		if uuid == "" || pass == "" {
			return ""
		}
		q := url.Values{}
		if sni := firstNonEmpty(strVal(m, "sni"), strVal(m, "servername")); sni != "" {
			q.Set("sni", sni)
		}
		if insecure {
			q.Set("allow_insecure", "1")
		}
		if enc := q.Encode(); enc != "" {
			return fmt.Sprintf("juicity://%s:%s@%s?%s#%s", url.PathEscape(uuid), url.PathEscape(pass), hp, enc, frag)
		}
		return fmt.Sprintf("juicity://%s:%s@%s#%s", url.PathEscape(uuid), url.PathEscape(pass), hp, frag)
	case "socks5":
		auth := ""
		if u, p := strVal(m, "username"), strVal(m, "password"); u != "" || p != "" {
			auth = url.PathEscape(u) + ":" + url.PathEscape(p) + "@"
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
