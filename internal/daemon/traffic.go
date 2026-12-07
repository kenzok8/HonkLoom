package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"honkloom/internal/model"
)

type NodeDisplayMeta struct {
	Name   string
	Region string
}

type TrafficSample struct {
	TS        int64  `json:"ts,omitempty"`
	Time      string `json:"time"`
	Down      int64  `json:"down"`      // bytes/sec
	Up        int64  `json:"up"`        // bytes/sec
	DownBytes int64  `json:"downBytes"` // bytes in bucket
	UpBytes   int64  `json:"upBytes"`   // bytes in bucket
}

type TrafficRankItem struct {
	Name   string  `json:"name"`
	Region string  `json:"region,omitempty"`
	Down   int64   `json:"down"`
	Up     int64   `json:"up"`
	Conns  int     `json:"conns"`
	Share  float64 `json:"share"` // 0..100
}

type EntityStat struct {
	Name       string            `json:"name"`
	Region     string            `json:"region,omitempty"`
	Down       int64             `json:"down"`
	Up         int64             `json:"up"`
	Conns      int               `json:"conns"`
	Share      float64           `json:"share"`
	TopDomains []TrafficRankItem `json:"topDomains,omitempty"`
}

type DomainDetail struct {
	Domain     string   `json:"domain"`
	Proxies    []string `json:"proxies,omitempty"`
	Rule       string   `json:"rule,omitempty"`
	Down       int64    `json:"down"`
	Up         int64    `json:"up"`
	Conns      int      `json:"conns"`
	LastSeen   string   `json:"lastSeen,omitempty"`
	LastSeenTS int64    `json:"lastSeenTs,omitempty"`
}

type ChainEdge struct {
	Rule   string `json:"rule"`
	Group  string `json:"group"`
	Proxy  string `json:"proxy"`
	Region string `json:"region,omitempty"`
	Down   int64  `json:"down"`
	Up     int64  `json:"up"`
	Conns  int    `json:"conns"`
}

type TrafficSnapshot struct {
	Window        string            `json:"window"` // 5m, 30m, 1h
	TotalDownload int64             `json:"totalDownload"`
	TotalUpload   int64             `json:"totalUpload"`
	DownBps       int64             `json:"downBps"`
	UpBps         int64             `json:"upBps"`
	ActiveConns   int               `json:"activeConns"`
	TotalConns    int               `json:"totalConns"`
	DomainCount   int               `json:"domainCount"`
	DeviceCount   int               `json:"deviceCount"`
	RuleCount     int               `json:"ruleCount"`
	Samples       []TrafficSample   `json:"samples"`
	TopProxies    []TrafficRankItem `json:"topProxies"`
	TopDomains    []TrafficRankItem `json:"topDomains"`
	TopDevices    []TrafficRankItem `json:"topDevices"`
	Rules         []EntityStat      `json:"rules"`
	Devices       []EntityStat      `json:"devices"`
	Proxies       []EntityStat      `json:"proxies"`
	Domains       []DomainDetail    `json:"domains"`
	ChainEdges    []ChainEdge       `json:"chainEdges"`
}

type connCheckpoint struct {
	down     int64
	up       int64
	lastSeen time.Time
}

type miniCounter struct {
	down  int64
	up    int64
	conns int
}

type entityAgg struct {
	name    string
	region  string
	down    int64
	up      int64
	conns   int
	domains map[string]*miniCounter
}

type domainAgg struct {
	domain   string
	down     int64
	up       int64
	conns    int
	proxies  map[string]bool
	lastRule string
	lastSeen time.Time
}

type chainAgg struct {
	rule   string
	group  string
	proxy  string
	region string
	down   int64
	up     int64
	conns  int
}

type TrafficRing struct {
	mu          sync.Mutex
	samples     []TrafficSample
	totalDown   int64
	totalUp     int64
	lastRawDown int64
	lastRawUp   int64
	downBps     int64
	upBps       int64
	lastPollAt  time.Time
	activeConns int
	totalConns  int

	seenConns    map[string]connCheckpoint
	daeNodeNames map[string]string
	proxies      map[string]*entityAgg
	devices   map[string]*entityAgg
	rules     map[string]*entityAgg
	domains   map[string]*domainAgg
	chains    map[string]*chainAgg
}

func newTrafficRing(mock bool) *TrafficRing {
	r := &TrafficRing{
		samples:      make([]TrafficSample, 0, 240),
		seenConns:    map[string]connCheckpoint{},
		daeNodeNames: map[string]string{},
		proxies:      map[string]*entityAgg{},
		devices:      map[string]*entityAgg{},
		rules:        map[string]*entityAgg{},
		domains:      map[string]*domainAgg{},
		chains:       map[string]*chainAgg{},
	}
	if mock {
		seedMockTrafficRing(r)
	}
	return r
}

func (r *TrafficRing) Reset(mock bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.samples = make([]TrafficSample, 0, 240)
	r.totalDown = 0
	r.totalUp = 0
	r.lastRawDown = 0
	r.lastRawUp = 0
	r.downBps = 0
	r.upBps = 0
	r.lastPollAt = time.Time{}
	r.activeConns = 0
	r.totalConns = 0
	r.seenConns = map[string]connCheckpoint{}
	r.daeNodeNames = map[string]string{}
	r.proxies = map[string]*entityAgg{}
	r.devices = map[string]*entityAgg{}
	r.rules = map[string]*entityAgg{}
	r.domains = map[string]*domainAgg{}
	r.chains = map[string]*chainAgg{}
	if mock {
		seedMockTrafficRing(r)
	}
}

func seedMockTrafficRing(r *TrafficRing) {
	now := time.Now()
	for i := 59; i >= 0; i-- {
		ts := now.Add(-time.Duration(i*30) * time.Second)
		wave := 0.55 + 0.45*math.Sin(float64(i)/5.0)
		spike := 1.0
		if i == 14 || i == 37 {
			spike = 2.6
		}
		down := int64((190_000 + float64(rand.IntN(160_000))) * wave * spike)
		up := int64((32_000 + float64(rand.IntN(36_000))) * wave * (0.9 + 0.3*spike))
		r.samples = append(r.samples, TrafficSample{
			TS:        ts.Unix(),
			Time:      ts.Format("15:04"),
			Down:      down,
			Up:        up,
			DownBytes: down * 30,
			UpBytes:   up * 30,
		})
		r.totalDown += down * 30
		r.totalUp += up * 30
	}
	r.downBps = r.samples[len(r.samples)-1].Down
	r.upBps = r.samples[len(r.samples)-1].Up
	r.activeConns = 34

	type sampleFlow struct {
		rule, group, proxy, region, device, domain string
		down, up                                   int64
		conns                                      int
	}
	flows := []sampleFlow{
		{"流媒体", "streaming", "香港 IEPL 01", "HK", "192.168.3.129", "rr2---sn.googlevideo.com", 412 << 20, 18 << 20, 128},
		{"AI / Claude", "ai_service", "美国 圣何塞 AI 专线", "US", "192.168.3.129", "api.anthropic.com", 168 << 20, 42 << 20, 214},
		{"AI / OpenAI", "ai_service", "美国 圣何塞 AI 专线", "US", "192.168.3.23", "chatgpt.com", 92 << 20, 24 << 20, 146},
		{"默认代理", "proxy", "SG-Reality-Vision", "SG", "192.168.3.129", "github.com", 134 << 20, 22 << 20, 185},
		{"默认代理", "proxy", "香港 IEPL 01", "HK", "192.168.3.234", "cdn.jsdelivr.net", 96 << 20, 8 << 20, 162},
		{"默认代理", "proxy", "日本 东京 01", "JP", "192.168.3.234", "video.twimg.com", 118 << 20, 11 << 20, 94},
		{"国内直连", "direct", "直连", "", "192.168.3.23", "v3-web.douyinvod.com", 188 << 20, 24 << 20, 260},
		{"国内直连", "direct", "直连", "", "192.168.3.121", "upos-sz-mirror.bilivideo.com", 142 << 20, 16 << 20, 195},
		{"流媒体", "streaming", "SG-Reality-Vision", "SG", "192.168.3.121", "nflxvideo.net", 174 << 20, 9 << 20, 76},
	}
	for _, f := range flows {
		r.recordDeltaLocked(f.rule, f.group, f.proxy, f.region, f.device, f.domain, f.down, f.up, f.conns, now)
	}
}

func (r *TrafficRing) recordDeltaLocked(rule, group, proxy, region, device, domain string, dDown, dUp int64, dConns int, now time.Time) {
	if proxy == "" {
		proxy = "DIRECT"
	}
	if rule == "" {
		rule = "默认代理"
	}
	if group == "" {
		if strings.EqualFold(proxy, "direct") || proxy == "直连" {
			group = "direct"
		} else {
			group = "proxy"
		}
	}
	r.totalConns += dConns

	addEntity := func(mp map[string]*entityAgg, key, rgn, dom string, capLimit int) {
		if key == "" {
			return
		}
		e := mp[key]
		if e == nil {
			if len(mp) >= capLimit {
				return
			}
			e = &entityAgg{name: key, region: rgn, domains: map[string]*miniCounter{}}
			mp[key] = e
		}
		if e.region == "" && rgn != "" {
			e.region = rgn
		}
		e.down += dDown
		e.up += dUp
		e.conns += dConns
		if dom != "" {
			mc := e.domains[dom]
			if mc == nil && len(e.domains) < 40 {
				mc = &miniCounter{}
				e.domains[dom] = mc
			}
			if mc != nil {
				mc.down += dDown
				mc.up += dUp
				mc.conns += dConns
			}
		}
	}

	addEntity(r.proxies, proxy, region, domain, 80)
	addEntity(r.rules, rule, "", domain, 64)
	if device != "" {
		addEntity(r.devices, device, "", domain, 80)
	}

	if domain != "" {
		d := r.domains[domain]
		if d == nil && len(r.domains) < 400 {
			d = &domainAgg{domain: domain, proxies: map[string]bool{}}
			r.domains[domain] = d
		}
		if d != nil {
			d.down += dDown
			d.up += dUp
			d.conns += dConns
			d.proxies[proxy] = true
			d.lastRule = rule
			d.lastSeen = now
		}
	}

	ck := rule + "\x00" + group + "\x00" + proxy
	ce := r.chains[ck]
	if ce == nil && len(r.chains) < 200 {
		ce = &chainAgg{rule: rule, group: group, proxy: proxy, region: region}
		r.chains[ck] = ce
	}
	if ce != nil {
		if ce.region == "" && region != "" {
			ce.region = region
		}
		ce.down += dDown
		ce.up += dUp
		ce.conns += dConns
	}
}

func (r *TrafficRing) pruneCheckpointsLocked(now time.Time) {
	if len(r.seenConns) < 512 {
		return
	}
	cutoff := now.Add(-5 * time.Minute)
	for id, cp := range r.seenConns {
		if cp.lastSeen.Before(cutoff) {
			delete(r.seenConns, id)
		}
	}
}

// StartTrafficCollector runs a lightweight 3s background poller so traffic history
// and domain/device/rule stats stay populated even while the web UI is closed.
func (m *Manager) StartTrafficCollector() {
	if m.mockMode {
		return
	}
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if !m.coreActive() {
				continue
			}
			if m.Engine() == model.EngineDAE {
				m.pollDAENativeTraffic("30m")
			} else {
				m.pollClashConnections()
			}
		}
	}()
}

func (m *Manager) SetNodeMeta(meta map[string]NodeDisplayMeta) {
	m.nodeMetaMu.Lock()
	defer m.nodeMetaMu.Unlock()
	m.nodeMeta = meta
}

func (m *Manager) resolveProxyDisplay(raw string) (string, string) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "direct") {
		return "直连", ""
	}
	if strings.EqualFold(s, "block") || strings.EqualFold(s, "reject") {
		return "拦截", ""
	}
	m.nodeMetaMu.RLock()
	meta, ok := m.nodeMeta[s]
	m.nodeMetaMu.RUnlock()
	if ok && strings.TrimSpace(meta.Name) != "" {
		return meta.Name, meta.Region
	}
	return s, ""
}

func classifyRuleLabel(rule, payload, proxy string) string {
	low := strings.ToLower(strings.TrimSpace(rule + " " + payload))
	switch {
	case strings.Contains(low, "openai") || strings.Contains(low, "chatgpt") || strings.Contains(low, "anthropic") || strings.Contains(low, "claude") || strings.Contains(low, "gemini") || strings.Contains(low, "cursor") || strings.Contains(low, "category-ai-!cn"):
		return "AI 服务"
	case strings.Contains(low, "youtube") || strings.Contains(low, "netflix") || strings.Contains(low, "disney") || strings.Contains(low, "spotify") || strings.Contains(low, "bahamut"):
		return "流媒体"
	case strings.Contains(low, "steam"):
		return "Steam / 游戏"
	case strings.Contains(low, "category-ads") || strings.Contains(low, "block") || strings.Contains(low, "reject"):
		return "广告 / 拦截"
	case strings.Contains(low, "geoip:private") || strings.Contains(low, "geosite:private") || strings.Contains(low, "private"):
		return "局域网直连"
	case strings.Contains(low, "geosite:cn") || strings.Contains(low, "geoip:cn") || strings.Contains(low, "apple-cn") || strings.Contains(low, "category-ai-cn") || strings.Contains(low, "@cn"):
		if strings.EqualFold(proxy, "direct") || proxy == "直连" {
			return "国内直连"
		}
	case strings.Contains(low, "sip("):
		return "设备源 IP 规则"
	case strings.Contains(low, "pname("):
		return "本机进程规则"
	case strings.Contains(low, "match") || strings.Contains(low, "fallback") || low == "":
		if strings.EqualFold(proxy, "direct") || proxy == "直连" {
			return "默认直连"
		}
		return "默认代理"
	}
	label := strings.TrimSpace(payload)
	if label == "" {
		label = strings.TrimSpace(rule)
	}
	if runes := []rune(label); len(runes) > 28 {
		label = string(runes[:28]) + "…"
	}
	if label == "" {
		return "默认代理"
	}
	return label
}

func (m *Manager) TrafficStats(window string) TrafficSnapshot {
	if m.traffic == nil {
		m.traffic = newTrafficRing(m.mockMode)
	}
	if !m.mockMode {
		if m.Engine() == model.EngineDAE {
			m.pollDAENativeTraffic(window)
		} else {
			m.pollClashConnections()
		}
	} else {
		m.tickMockTraffic()
	}

	m.traffic.mu.Lock()
	defer m.traffic.mu.Unlock()

	limit := 40
	switch window {
	case "5m":
		limit = 20
	case "1h":
		limit = 60
	default:
		window = "30m"
		limit = 40
	}
	all := m.traffic.samples
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	samples := make([]TrafficSample, len(all))
	copy(samples, all)

	buildEntities := func(mp map[string]*entityAgg, maxItems int) ([]EntityStat, []TrafficRankItem) {
		var sum int64
		var connSum int
		for _, e := range mp {
			sum += e.down + e.up
			connSum += e.conns
		}
		list := make([]EntityStat, 0, len(mp))
		for _, e := range mp {
			share := 0.0
			if sum > 0 {
				share = math.Round(float64(e.down+e.up)/float64(sum)*1000) / 10
			} else if connSum > 0 {
				share = math.Round(float64(e.conns)/float64(connSum)*1000) / 10
			}
			doms := make([]TrafficRankItem, 0, len(e.domains))
			eTot := e.down + e.up
			for dn, dc := range e.domains {
				ds := 0.0
				if eTot > 0 {
					ds = math.Round(float64(dc.down+dc.up)/float64(eTot)*1000) / 10
				}
				doms = append(doms, TrafficRankItem{Name: dn, Down: dc.down, Up: dc.up, Conns: dc.conns, Share: ds})
			}
			sort.Slice(doms, func(i, j int) bool {
				ti, tj := doms[i].Down+doms[i].Up, doms[j].Down+doms[j].Up
				if ti != tj {
					return ti > tj
				}
				return doms[i].Conns > doms[j].Conns
			})
			if len(doms) > 10 {
				doms = doms[:10]
			}
			list = append(list, EntityStat{
				Name:       e.name,
				Region:     e.region,
				Down:       e.down,
				Up:         e.up,
				Conns:      e.conns,
				Share:      share,
				TopDomains: doms,
			})
		}
		sort.Slice(list, func(i, j int) bool {
			ti, tj := list[i].Down+list[i].Up, list[j].Down+list[j].Up
			if ti != tj {
				return ti > tj
			}
			return list[i].Conns > list[j].Conns
		})
		if len(list) > maxItems {
			list = list[:maxItems]
		}
		top := make([]TrafficRankItem, 0, min(len(list), 8))
		for i := 0; i < len(list) && i < 8; i++ {
			top = append(top, TrafficRankItem{
				Name:   list[i].Name,
				Region: list[i].Region,
				Down:   list[i].Down,
				Up:     list[i].Up,
				Conns:  list[i].Conns,
				Share:  list[i].Share,
			})
		}
		return list, top
	}

	proxies, topProxies := buildEntities(m.traffic.proxies, 24)
	devices, topDevices := buildEntities(m.traffic.devices, 24)
	rules, _ := buildEntities(m.traffic.rules, 24)

	var domTotal int64
	for _, d := range m.traffic.domains {
		domTotal += d.down + d.up
	}
	domainList := make([]DomainDetail, 0, len(m.traffic.domains))
	for _, d := range m.traffic.domains {
		ps := make([]string, 0, len(d.proxies))
		for p := range d.proxies {
			ps = append(ps, p)
		}
		sort.Strings(ps)
		domainList = append(domainList, DomainDetail{
			Domain:     d.domain,
			Proxies:    ps,
			Rule:       d.lastRule,
			Down:       d.down,
			Up:         d.up,
			Conns:      d.conns,
			LastSeen:   d.lastSeen.Format("15:04:05"),
			LastSeenTS: d.lastSeen.Unix(),
		})
	}
	sort.Slice(domainList, func(i, j int) bool {
		ti, tj := domainList[i].Down+domainList[i].Up, domainList[j].Down+domainList[j].Up
		if ti != tj {
			return ti > tj
		}
		return domainList[i].Conns > domainList[j].Conns
	})
	if len(domainList) > 120 {
		domainList = domainList[:120]
	}
	topDomains := make([]TrafficRankItem, 0, min(len(domainList), 8))
	for i := 0; i < len(domainList) && i < 8; i++ {
		d := domainList[i]
		sh := 0.0
		if domTotal > 0 {
			sh = math.Round(float64(d.Down+d.Up)/float64(domTotal)*1000) / 10
		}
		topDomains = append(topDomains, TrafficRankItem{
			Name:  d.Domain,
			Down:  d.Down,
			Up:    d.Up,
			Conns: d.Conns,
			Share: sh,
		})
	}

	chainEdges := make([]ChainEdge, 0, len(m.traffic.chains))
	for _, c := range m.traffic.chains {
		chainEdges = append(chainEdges, ChainEdge{
			Rule:   c.rule,
			Group:  c.group,
			Proxy:  c.proxy,
			Region: c.region,
			Down:   c.down,
			Up:     c.up,
			Conns:  c.conns,
		})
	}
	sort.Slice(chainEdges, func(i, j int) bool {
		ti, tj := chainEdges[i].Down+chainEdges[i].Up, chainEdges[j].Down+chainEdges[j].Up
		if ti != tj {
			return ti > tj
		}
		return chainEdges[i].Conns > chainEdges[j].Conns
	})
	if len(chainEdges) > 64 {
		chainEdges = chainEdges[:64]
	}

	return TrafficSnapshot{
		Window:        window,
		TotalDownload: m.traffic.totalDown,
		TotalUpload:   m.traffic.totalUp,
		DownBps:       m.traffic.downBps,
		UpBps:         m.traffic.upBps,
		ActiveConns:   m.traffic.activeConns,
		TotalConns:    max(m.traffic.totalConns, m.traffic.activeConns),
		DomainCount:   len(m.traffic.domains),
		DeviceCount:   len(m.traffic.devices),
		RuleCount:     len(m.traffic.rules),
		Samples:       samples,
		TopProxies:    topProxies,
		TopDomains:    topDomains,
		TopDevices:    topDevices,
		Rules:         rules,
		Devices:       devices,
		Proxies:       proxies,
		Domains:       domainList,
		ChainEdges:    chainEdges,
	}
}

func (m *Manager) tickMockTraffic() {
	m.traffic.mu.Lock()
	defer m.traffic.mu.Unlock()
	down := int64(180_000 + rand.IntN(420_000))
	up := int64(28_000 + rand.IntN(78_000))
	m.traffic.downBps = down
	m.traffic.upBps = up
	now := time.Now()
	m.traffic.samples = append(m.traffic.samples, TrafficSample{
		TS:        now.Unix(),
		Time:      now.Format("15:04"),
		Down:      down,
		Up:        up,
		DownBytes: down * 3,
		UpBytes:   up * 3,
	})
	if len(m.traffic.samples) > 240 {
		m.traffic.samples = m.traffic.samples[len(m.traffic.samples)-240:]
	}
	m.traffic.totalDown += down * 3
	m.traffic.totalUp += up * 3
	m.traffic.activeConns = 22 + rand.IntN(20)
}

func (m *Manager) pollClashConnections() {
	m.mu.Lock()
	listen := m.clashListen
	secret := m.clashSecret
	m.mu.Unlock()
	if listen == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+listen+"/connections", nil)
	if err != nil {
		return
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var body struct {
		DownloadTotal int64 `json:"downloadTotal"`
		UploadTotal   int64 `json:"uploadTotal"`
		Connections   []struct {
			ID          string   `json:"id"`
			Upload      int64    `json:"upload"`
			Download    int64    `json:"download"`
			Chains      []string `json:"chains"`
			Rule        string   `json:"rule"`
			RulePayload string   `json:"rulePayload"`
			Metadata    struct {
				Host          string `json:"host"`
				DestinationIP string `json:"destinationIP"`
				SourceIP      string `json:"sourceIP"`
			} `json:"metadata"`
		} `json:"connections"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return
	}

	now := time.Now()
	m.traffic.mu.Lock()
	defer m.traffic.mu.Unlock()

	var connDeltaDown, connDeltaUp int64
	for _, c := range body.Connections {
		cid := c.ID
		if cid == "" {
			cid = fmt.Sprintf("%s|%s|%s", c.Metadata.SourceIP, c.Metadata.Host, c.Metadata.DestinationIP)
		}
		prev, existed := m.traffic.seenConns[cid]
		dDown := max(int64(0), c.Download-prev.down)
		dUp := max(int64(0), c.Upload-prev.up)
		dConns := 0
		if !existed {
			dConns = 1
		}
		m.traffic.seenConns[cid] = connCheckpoint{down: c.Download, up: c.Upload, lastSeen: now}
		if dDown == 0 && dUp == 0 && dConns == 0 {
			continue
		}
		connDeltaDown += dDown
		connDeltaUp += dUp

		rawProxy := "DIRECT"
		groupName := "proxy"
		if len(c.Chains) > 0 {
			rawProxy = strings.TrimSpace(c.Chains[0])
			if len(c.Chains) > 1 {
				groupName = strings.TrimSpace(c.Chains[len(c.Chains)-1])
			} else {
				groupName = rawProxy
			}
		}
		proxyDisp, region := m.resolveProxyDisplay(rawProxy)
		host := strings.TrimSpace(c.Metadata.Host)
		if host == "" {
			host = strings.TrimSpace(c.Metadata.DestinationIP)
		}
		devIP := strings.TrimSpace(c.Metadata.SourceIP)
		ruleLbl := classifyRuleLabel(c.Rule, c.RulePayload, proxyDisp)
		m.traffic.recordDeltaLocked(ruleLbl, groupName, proxyDisp, region, devIP, host, dDown, dUp, dConns, now)
	}
	m.traffic.pruneCheckpointsLocked(now)

	dt := 3.0
	if !m.traffic.lastPollAt.IsZero() {
		if d := now.Sub(m.traffic.lastPollAt).Seconds(); d >= 0.8 {
			dt = d
		}
	}
	var rawDeltaDown, rawDeltaUp int64
	if !m.traffic.lastPollAt.IsZero() {
		rawDeltaDown = max(int64(0), body.DownloadTotal-m.traffic.lastRawDown)
		rawDeltaUp = max(int64(0), body.UploadTotal-m.traffic.lastRawUp)
	}
	m.traffic.lastRawDown = body.DownloadTotal
	m.traffic.lastRawUp = body.UploadTotal

	// honk-core reports downloadTotal as the sum of active connections (drops to 0 on close),
	// whereas Mihomo reports cumulative totals. Taking max(per-conn delta, raw total delta)
	// and monotonically accumulating keeps totals accurate for both cores.
	deltaDownBytes := max(connDeltaDown, rawDeltaDown)
	deltaUpBytes := max(connDeltaUp, rawDeltaUp)
	m.traffic.totalDown += deltaDownBytes
	m.traffic.totalUp += deltaUpBytes
	m.traffic.downBps = int64(float64(deltaDownBytes) / dt)
	m.traffic.upBps = int64(float64(deltaUpBytes) / dt)
	m.traffic.lastPollAt = now
	m.traffic.activeConns = len(body.Connections)
	m.traffic.samples = append(m.traffic.samples, TrafficSample{
		TS:        now.Unix(),
		Time:      now.Format("15:04"),
		Down:      m.traffic.downBps,
		Up:        m.traffic.upBps,
		DownBytes: deltaDownBytes,
		UpBytes:   deltaUpBytes,
	})
	if len(m.traffic.samples) > 240 {
		m.traffic.samples = m.traffic.samples[len(m.traffic.samples)-240:]
	}
}

func parseStrInt64(p *string) int64 {
	if p == nil {
		return 0
	}
	v, err := strconv.ParseInt(strings.TrimSpace(*p), 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func parsePlainInt64(s string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func hostFromAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(addr); err == nil && h != "" {
		return h
	}
	return addr
}

func (m *Manager) daeNativeGetJSON(ctx context.Context, client *http.Client, listen, secret, path string, dst any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+listen+path, nil)
	if err != nil {
		return false
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(resp.Body).Decode(dst) == nil
}

func (m *Manager) pollDAENativeTraffic(window string) {
	m.mu.Lock()
	listen := m.nativeListen
	secret := m.nativeSecret
	m.mu.Unlock()
	if listen == "" {
		listen = "127.0.0.1:9527"
	}

	winSec, maxPts := 1800, 40
	switch window {
	case "5m":
		winSec, maxPts = 300, 20
	case "1h":
		winSec, maxPts = 3600, 60
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 2500 * time.Millisecond}

	var hist struct {
		Samples []struct {
			SampledAt              string  `json:"sampled_at"`
			UploadBytesPerSecond   *string `json:"upload_bytes_per_second"`
			DownloadBytesPerSecond *string `json:"download_bytes_per_second"`
			Connections            *uint64 `json:"connections"`
		} `json:"samples"`
	}
	histOK := m.daeNativeGetJSON(ctx, client, listen, secret,
		fmt.Sprintf("/api/v1/runtime/traffic/history?window_seconds=%d&max_points=%d", winSec, maxPts), &hist)

	type daeConn struct {
		ID             string   `json:"id"`
		Src            string   `json:"src"`
		Dst            string   `json:"dst"`
		Domain         *string  `json:"domain"`
		Outbound       *string  `json:"outbound"`
		Chain          []string `json:"chain"`
		RuleExpression *string  `json:"rule_expression"`
		UploadBytes    *string  `json:"upload_bytes"`
		DownloadBytes  *string  `json:"download_bytes"`
	}
	var connList struct {
		TCP      []daeConn `json:"tcp"`
		UDP      []daeConn `json:"udp"`
		TotalTCP uint64    `json:"total_tcp"`
		TotalUDP uint64    `json:"total_udp"`
	}
	connOK := m.daeNativeGetJSON(ctx, client, listen, secret, "/api/v1/connections?limit=500&sort=total&order=desc", &connList)

	var outbounds struct {
		Outbounds []struct {
			Name              string `json:"name"`
			Kind              string `json:"kind"`
			ActiveConnections uint64 `json:"active_connections"`
			UploadBytes       string `json:"upload_bytes"`
			DownloadBytes     string `json:"download_bytes"`
		} `json:"outbounds"`
	}
	obOK := m.daeNativeGetJSON(ctx, client, listen, secret, "/api/v1/runtime/outbounds", &outbounds)

	var directStats struct {
		Enabled   bool   `json:"enabled"`
		Attached  bool   `json:"attached"`
		UpBytes   string `json:"up_bytes"`
		DownBytes string `json:"down_bytes"`
	}
	dsOK := m.daeNativeGetJSON(ctx, client, listen, secret, "/api/v1/runtime/direct-stats", &directStats)

	if !histOK && !connOK && !obOK {
		return
	}

	var resolvedNodes map[string]string
	if connOK {
		needNodes := false
		m.traffic.mu.Lock()
		for _, c := range append(connList.TCP, connList.UDP...) {
			for _, hop := range c.Chain {
				if strings.HasPrefix(hop, "n_") && m.traffic.daeNodeNames[hop] == "" {
					needNodes = true
					break
				}
			}
			if needNodes {
				break
			}
		}
		m.traffic.mu.Unlock()
		if needNodes {
			var nl struct {
				Nodes []struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"nodes"`
			}
			if m.daeNativeGetJSON(ctx, client, listen, secret, "/api/v1/nodes?limit=500", &nl) {
				resolvedNodes = make(map[string]string, len(nl.Nodes))
				for _, dn := range nl.Nodes {
					if dn.ID != "" && dn.Name != "" {
						resolvedNodes[dn.ID] = dn.Name
					}
				}
			}
		}
	}

	now := time.Now()
	m.traffic.mu.Lock()
	defer m.traffic.mu.Unlock()
	for id, name := range resolvedNodes {
		m.traffic.daeNodeNames[id] = name
	}

	activeConns := 0
	if connOK {
		allConns := make([]daeConn, 0, len(connList.TCP)+len(connList.UDP))
		allConns = append(allConns, connList.TCP...)
		allConns = append(allConns, connList.UDP...)
		activeConns = int(connList.TotalTCP + connList.TotalUDP)
		if activeConns == 0 {
			activeConns = len(allConns)
		}

		for _, c := range allConns {
			up := parseStrInt64(c.UploadBytes)
			down := parseStrInt64(c.DownloadBytes)
			cid := c.ID
			if cid == "" {
				cid = c.Src + "|" + c.Dst
			}
			prev, existed := m.traffic.seenConns[cid]
			dDown := max(int64(0), down-prev.down)
			dUp := max(int64(0), up-prev.up)
			dConns := 0
			if !existed {
				dConns = 1
			}
			m.traffic.seenConns[cid] = connCheckpoint{down: down, up: up, lastSeen: now}
			if dDown == 0 && dUp == 0 && dConns == 0 {
				continue
			}

			rawProxy := "direct"
			groupName := "proxy"
			outbound := ""
			if c.Outbound != nil {
				outbound = strings.TrimSpace(*c.Outbound)
			}
			if outbound != "" {
				rawProxy = outbound
				groupName = outbound
			}
			if len(c.Chain) > 0 {
				first := strings.TrimSpace(c.Chain[0])
				if first != "" && !strings.HasPrefix(first, "g_") && !strings.HasPrefix(first, "n_") {
					groupName = first
				}
				last := strings.TrimSpace(c.Chain[len(c.Chain)-1])
				if strings.HasPrefix(last, "n_") {
					if resolved := m.traffic.daeNodeNames[last]; resolved != "" {
						rawProxy = resolved
					}
				} else if last != "" && !strings.HasPrefix(last, "g_") {
					rawProxy = last
				}
			}
			proxyDisp, region := m.resolveProxyDisplay(rawProxy)
			host := ""
			if c.Domain != nil {
				host = strings.TrimSpace(*c.Domain)
			}
			if host == "" {
				host = hostFromAddr(c.Dst)
			}
			devIP := hostFromAddr(c.Src)
			ruleExpr := ""
			if c.RuleExpression != nil {
				ruleExpr = *c.RuleExpression
			}
			ruleLbl := classifyRuleLabel(ruleExpr, "", proxyDisp)
			m.traffic.recordDeltaLocked(ruleLbl, groupName, proxyDisp, region, devIP, host, dDown, dUp, dConns, now)
		}
		m.traffic.pruneCheckpointsLocked(now)
	}

	// Merge cumulative outbound counters (captures direct & UDP traffic too without double-counting).
	obTotals := map[string][2]int64{}
	var obDirectDown, obDirectUp int64
	if obOK {
		groupHasNode := map[string]bool{}
		for _, c := range m.traffic.chains {
			if c.group != "" && c.proxy != "" && c.proxy != c.group {
				groupHasNode[c.group] = true
			}
		}
		for _, ob := range outbounds.Outbounds {
			u := parsePlainInt64(ob.UploadBytes)
			d := parsePlainInt64(ob.DownloadBytes)
			if strings.EqualFold(ob.Name, "direct") {
				obDirectDown = max(obDirectDown, d)
				obDirectUp = max(obDirectUp, u)
			}
			disp, rgn := m.resolveProxyDisplay(ob.Name)
			cur := obTotals[disp]
			obTotals[disp] = [2]int64{max(cur[0], d), max(cur[1], u)}
			if u+d > 0 {
				if strings.EqualFold(ob.Kind, "group") && groupHasNode[ob.Name] {
					continue
				}
				e := m.traffic.proxies[disp]
				if e == nil {
					e = &entityAgg{name: disp, region: rgn, domains: map[string]*miniCounter{}}
					m.traffic.proxies[disp] = e
				}
				if d > e.down {
					e.down = d
				}
				if u > e.up {
					e.up = u
				}
			}
		}
	}
	if dsOK && directStats.Attached {
		du := parsePlainInt64(directStats.UpBytes)
		dd := parsePlainInt64(directStats.DownBytes)
		if du > obDirectUp || dd > obDirectDown {
			disp, _ := m.resolveProxyDisplay("direct")
			cur := obTotals[disp]
			obTotals[disp] = [2]int64{max(cur[0], dd), max(cur[1], du)}
			e := m.traffic.proxies[disp]
			if e == nil {
				e = &entityAgg{name: disp, domains: map[string]*miniCounter{}}
				m.traffic.proxies[disp] = e
			}
			if dd > e.down {
				e.down = dd
			}
			if du > e.up {
				e.up = du
			}
		}
	}

	var totalDown, totalUp int64
	for _, v := range obTotals {
		totalDown += v[0]
		totalUp += v[1]
	}
	if totalDown == 0 && totalUp == 0 {
		for _, e := range m.traffic.proxies {
			totalDown += e.down
			totalUp += e.up
		}
	}

	prevDown, prevUp, prevAt := m.traffic.totalDown, m.traffic.totalUp, m.traffic.lastPollAt
	if totalDown > 0 || totalUp > 0 {
		m.traffic.totalDown = totalDown
		m.traffic.totalUp = totalUp
	}
	m.traffic.lastPollAt = now
	if connOK {
		m.traffic.activeConns = activeConns
	}
	if histOK && len(hist.Samples) > 0 {
		samples := make([]TrafficSample, 0, len(hist.Samples))
		for _, s := range hist.Samples {
			tsUnix := now.Unix()
			label := now.Format("15:04")
			if ts, err := time.Parse(time.RFC3339Nano, s.SampledAt); err == nil {
				tsUnix = ts.Unix()
				label = ts.Local().Format("15:04")
			}
			dBps := parseStrInt64(s.DownloadBytesPerSecond)
			uBps := parseStrInt64(s.UploadBytesPerSecond)
			samples = append(samples, TrafficSample{
				TS:        tsUnix,
				Time:      label,
				Down:      dBps,
				Up:        uBps,
				DownBytes: dBps * 5,
				UpBytes:   uBps * 5,
			})
			if !connOK && s.Connections != nil {
				m.traffic.activeConns = int(*s.Connections)
			}
		}
		m.traffic.samples = samples
		m.traffic.downBps = samples[len(samples)-1].Down
		m.traffic.upBps = samples[len(samples)-1].Up
	} else {
		var deltaDown, deltaUp, downBps, upBps int64
		if !prevAt.IsZero() {
			dt := now.Sub(prevAt).Seconds()
			if dt < 1 {
				dt = 1
			}
			if m.traffic.totalDown > prevDown {
				deltaDown = m.traffic.totalDown - prevDown
				downBps = int64(float64(deltaDown) / dt)
			}
			if m.traffic.totalUp > prevUp {
				deltaUp = m.traffic.totalUp - prevUp
				upBps = int64(float64(deltaUp) / dt)
			}
		}
		m.traffic.downBps = downBps
		m.traffic.upBps = upBps
		m.traffic.samples = append(m.traffic.samples, TrafficSample{
			TS:        now.Unix(),
			Time:      now.Format("15:04"),
			Down:      downBps,
			Up:        upBps,
			DownBytes: deltaDown,
			UpBytes:   deltaUp,
		})
		if len(m.traffic.samples) > 240 {
			m.traffic.samples = m.traffic.samples[len(m.traffic.samples)-240:]
		}
	}
}
