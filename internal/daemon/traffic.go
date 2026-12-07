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

type TrafficSample struct {
	Time string `json:"time"`
	Down int64  `json:"down"` // bytes/sec
	Up   int64  `json:"up"`   // bytes/sec
}

type TrafficRankItem struct {
	Name   string  `json:"name"`
	Region string  `json:"region,omitempty"`
	Down   int64   `json:"down"`
	Up     int64   `json:"up"`
	Conns  int     `json:"conns"`
	Share  float64 `json:"share"` // 0..100
}

type TrafficSnapshot struct {
	Window        string            `json:"window"` // 5m, 30m, 1h
	TotalDownload int64             `json:"totalDownload"`
	TotalUpload   int64             `json:"totalUpload"`
	ActiveConns   int               `json:"activeConns"`
	Samples       []TrafficSample   `json:"samples"`
	TopProxies    []TrafficRankItem `json:"topProxies"`
	TopDomains    []TrafficRankItem `json:"topDomains"`
}

type TrafficRing struct {
	mu          sync.Mutex
	samples     []TrafficSample
	totalDown   int64
	totalUp     int64
	lastPollAt  time.Time
	activeConns int
	topProxies  []TrafficRankItem
	topDomains  []TrafficRankItem
}

func newTrafficRing(mock bool) *TrafficRing {
	r := &TrafficRing{
		samples: make([]TrafficSample, 0, 180),
	}
	now := time.Now()
	if mock {
		// Seed 60 calm realistic points so Sparkline is immediately vivid on first load.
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
				Time: ts.Format("15:04"),
				Down: down,
				Up:   up,
			})
			r.totalDown += down * 30
			r.totalUp += up * 30
		}
		r.activeConns = 34
		r.topProxies = []TrafficRankItem{
			{Name: "香港 IEPL 01", Region: "HK", Down: 642 << 20, Up: 48 << 20, Conns: 142, Share: 48.2},
			{Name: "SG-Reality-Vision", Region: "SG", Down: 386 << 20, Up: 42 << 20, Conns: 89, Share: 29.8},
			{Name: "本地宽带直连", Region: "", Down: 214 << 20, Up: 34 << 20, Conns: 118, Share: 17.3},
			{Name: "日本 东京 01", Region: "JP", Down: 58 << 20, Up: 9 << 20, Conns: 24, Share: 4.7},
		}
		r.topDomains = []TrafficRankItem{
			{Name: "rr2---sn.googlevideo.com", Down: 412 << 20, Up: 18 << 20, Conns: 38, Share: 31.8},
			{Name: "api.anthropic.com", Down: 168 << 20, Up: 36 << 20, Conns: 64, Share: 15.1},
			{Name: "github.com", Down: 134 << 20, Up: 22 << 20, Conns: 45, Share: 11.5},
			{Name: "cdn.jsdelivr.net", Down: 96 << 20, Up: 8 << 20, Conns: 52, Share: 7.7},
			{Name: "v3-web.douyinvod.com", Down: 88 << 20, Up: 6 << 20, Conns: 29, Share: 6.9},
		}
	}
	return r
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

	limit := 30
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

	return TrafficSnapshot{
		Window:        window,
		TotalDownload: m.traffic.totalDown,
		TotalUpload:   m.traffic.totalUp,
		ActiveConns:   m.traffic.activeConns,
		Samples:       samples,
		TopProxies:    append([]TrafficRankItem(nil), m.traffic.topProxies...),
		TopDomains:    append([]TrafficRankItem(nil), m.traffic.topDomains...),
	}
}

func (m *Manager) tickMockTraffic() {
	m.traffic.mu.Lock()
	defer m.traffic.mu.Unlock()
	down := int64(180_000 + rand.IntN(420_000))
	up := int64(28_000 + rand.IntN(78_000))
	m.traffic.samples = append(m.traffic.samples, TrafficSample{
		Time: time.Now().Format("15:04"),
		Down: down,
		Up:   up,
	})
	if len(m.traffic.samples) > 180 {
		m.traffic.samples = m.traffic.samples[len(m.traffic.samples)-180:]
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
			Upload   int64    `json:"upload"`
			Download int64    `json:"download"`
			Chains   []string `json:"chains"`
			Metadata struct {
				Host          string `json:"host"`
				DestinationIP string `json:"destinationIP"`
			} `json:"metadata"`
		} `json:"connections"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return
	}

	proxyMap := map[string]*TrafficRankItem{}
	domMap := map[string]*TrafficRankItem{}
	var sumTotal int64
	for _, c := range body.Connections {
		tot := c.Download + c.Upload
		sumTotal += tot
		pName := "DIRECT"
		if len(c.Chains) > 0 && strings.TrimSpace(c.Chains[0]) != "" {
			pName = c.Chains[0]
		}
		pi := proxyMap[pName]
		if pi == nil {
			pi = &TrafficRankItem{Name: pName}
			proxyMap[pName] = pi
		}
		pi.Down += c.Download
		pi.Up += c.Upload
		pi.Conns++

		host := strings.TrimSpace(c.Metadata.Host)
		if host == "" {
			host = c.Metadata.DestinationIP
		}
		if host != "" {
			di := domMap[host]
			if di == nil {
				di = &TrafficRankItem{Name: host}
				domMap[host] = di
			}
			di.Down += c.Download
			di.Up += c.Upload
			di.Conns++
		}
	}

	rank := func(mp map[string]*TrafficRankItem) []TrafficRankItem {
		out := make([]TrafficRankItem, 0, len(mp))
		for _, v := range mp {
			if sumTotal > 0 {
				v.Share = math.Round(float64(v.Down+v.Up)/float64(sumTotal)*1000) / 10
			}
			out = append(out, *v)
		}
		sort.Slice(out, func(i, j int) bool { return (out[i].Down + out[i].Up) > (out[j].Down + out[j].Up) })
		if len(out) > 8 {
			out = out[:8]
		}
		return out
	}

	m.traffic.mu.Lock()
	defer m.traffic.mu.Unlock()
	deltaDown := max(int64(0), body.DownloadTotal-m.traffic.totalDown) / 3
	deltaUp := max(int64(0), body.UploadTotal-m.traffic.totalUp) / 3
	m.traffic.totalDown = body.DownloadTotal
	m.traffic.totalUp = body.UploadTotal
	m.traffic.activeConns = len(body.Connections)
	m.traffic.samples = append(m.traffic.samples, TrafficSample{
		Time: time.Now().Format("15:04"),
		Down: deltaDown,
		Up:   deltaUp,
	})
	if len(m.traffic.samples) > 180 {
		m.traffic.samples = m.traffic.samples[len(m.traffic.samples)-180:]
	}
	m.traffic.topProxies = rank(proxyMap)
	m.traffic.topDomains = rank(domMap)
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

	// 1. Traffic history samples (native bps time series)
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

	// 2. Active connections for top proxies & domains
	type daeConn struct {
		Dst           string   `json:"dst"`
		Domain        *string  `json:"domain"`
		Outbound      *string  `json:"outbound"`
		Chain         []string `json:"chain"`
		UploadBytes   *string  `json:"upload_bytes"`
		DownloadBytes *string  `json:"download_bytes"`
	}
	var connList struct {
		TCP      []daeConn `json:"tcp"`
		UDP      []daeConn `json:"udp"`
		TotalTCP uint64    `json:"total_tcp"`
		TotalUDP uint64    `json:"total_udp"`
	}
	connOK := m.daeNativeGetJSON(ctx, client, listen, secret, "/api/v1/connections?limit=500&sort=total&order=desc", &connList)

	// 3. Cumulative outbound counters & direct stats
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

	proxyMap := map[string]*TrafficRankItem{}
	domMap := map[string]*TrafficRankItem{}
	var connSum int64
	var activeConns int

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
			connSum += up + down

			pName := "DIRECT"
			if c.Outbound != nil && strings.TrimSpace(*c.Outbound) != "" {
				pName = strings.TrimSpace(*c.Outbound)
			} else if len(c.Chain) > 0 && strings.TrimSpace(c.Chain[0]) != "" {
				pName = strings.TrimSpace(c.Chain[0])
			}
			pi := proxyMap[pName]
			if pi == nil {
				pi = &TrafficRankItem{Name: pName}
				proxyMap[pName] = pi
			}
			pi.Down += down
			pi.Up += up
			pi.Conns++

			host := ""
			if c.Domain != nil {
				host = strings.TrimSpace(*c.Domain)
			}
			if host == "" {
				host = hostFromAddr(c.Dst)
			}
			if host != "" {
				di := domMap[host]
				if di == nil {
					di = &TrafficRankItem{Name: host}
					domMap[host] = di
				}
				di.Down += down
				di.Up += up
				di.Conns++
			}
		}
	}

	var obDirectDown, obDirectUp int64
	if obOK {
		for _, ob := range outbounds.Outbounds {
			u := parsePlainInt64(ob.UploadBytes)
			d := parsePlainInt64(ob.DownloadBytes)
			if strings.EqualFold(ob.Name, "direct") {
				obDirectDown = max(obDirectDown, d)
				obDirectUp = max(obDirectUp, u)
			}
			if u+d > 0 || ob.ActiveConnections > 0 {
				pi := proxyMap[ob.Name]
				if pi == nil {
					pi = &TrafficRankItem{Name: ob.Name}
					proxyMap[ob.Name] = pi
				}
				if d > pi.Down {
					pi.Down = d
				}
				if u > pi.Up {
					pi.Up = u
				}
				if int(ob.ActiveConnections) > pi.Conns {
					pi.Conns = int(ob.ActiveConnections)
				}
			}
		}
	}
	if dsOK && directStats.Attached {
		du := parsePlainInt64(directStats.UpBytes)
		dd := parsePlainInt64(directStats.DownBytes)
		// Avoid double-counting when runtime/outbounds already includes "direct".
		if du > obDirectUp || dd > obDirectDown {
			pi := proxyMap["direct"]
			if pi == nil {
				pi = &TrafficRankItem{Name: "direct"}
				proxyMap["direct"] = pi
			}
			if dd > pi.Down {
				pi.Down = dd
			}
			if du > pi.Up {
				pi.Up = du
			}
		}
	}

	var totalDown, totalUp int64
	for _, v := range proxyMap {
		totalDown += v.Down
		totalUp += v.Up
	}

	rank := func(mp map[string]*TrafficRankItem) []TrafficRankItem {
		var sum int64
		for _, v := range mp {
			sum += v.Down + v.Up
		}
		out := make([]TrafficRankItem, 0, len(mp))
		for _, v := range mp {
			if sum > 0 {
				v.Share = math.Round(float64(v.Down+v.Up)/float64(sum)*1000) / 10
			} else if len(mp) > 0 && v.Conns > 0 {
				v.Share = math.Round(float64(v.Conns)/float64(max(activeConns, 1))*1000) / 10
			}
			out = append(out, *v)
		}
		sort.Slice(out, func(i, j int) bool {
			ti, tj := out[i].Down+out[i].Up, out[j].Down+out[j].Up
			if ti != tj {
				return ti > tj
			}
			return out[i].Conns > out[j].Conns
		})
		if len(out) > 8 {
			out = out[:8]
		}
		return out
	}

	m.traffic.mu.Lock()
	defer m.traffic.mu.Unlock()
	now := time.Now()
	prevDown, prevUp, prevAt := m.traffic.totalDown, m.traffic.totalUp, m.traffic.lastPollAt
	if totalDown > 0 || totalUp > 0 {
		m.traffic.totalDown = totalDown
		m.traffic.totalUp = totalUp
	} else if connSum > 0 {
		var dSum, uSum int64
		for _, v := range proxyMap {
			dSum += v.Down
			uSum += v.Up
		}
		m.traffic.totalDown = dSum
		m.traffic.totalUp = uSum
	}
	m.traffic.lastPollAt = now
	if connOK {
		m.traffic.activeConns = activeConns
	}
	if histOK && len(hist.Samples) > 0 {
		samples := make([]TrafficSample, 0, len(hist.Samples))
		for _, s := range hist.Samples {
			label := now.Format("15:04")
			if ts, err := time.Parse(time.RFC3339Nano, s.SampledAt); err == nil {
				label = ts.Local().Format("15:04")
			}
			samples = append(samples, TrafficSample{
				Time: label,
				Down: parseStrInt64(s.DownloadBytesPerSecond),
				Up:   parseStrInt64(s.UploadBytesPerSecond),
			})
			if !connOK && s.Connections != nil {
				m.traffic.activeConns = int(*s.Connections)
			}
		}
		m.traffic.samples = samples
	} else {
		// Fallback delta sampling when dae traffic history buffer has no points yet.
		var downBps, upBps int64
		if !prevAt.IsZero() {
			dt := now.Sub(prevAt).Seconds()
			if dt < 1 {
				dt = 1
			}
			if m.traffic.totalDown > prevDown {
				downBps = int64(float64(m.traffic.totalDown-prevDown) / dt)
			}
			if m.traffic.totalUp > prevUp {
				upBps = int64(float64(m.traffic.totalUp-prevUp) / dt)
			}
		}
		m.traffic.samples = append(m.traffic.samples, TrafficSample{
			Time: now.Format("15:04"),
			Down: downBps,
			Up:   upBps,
		})
		if len(m.traffic.samples) > 180 {
			m.traffic.samples = m.traffic.samples[len(m.traffic.samples)-180:]
		}
	}
	if len(proxyMap) > 0 {
		m.traffic.topProxies = rank(proxyMap)
	}
	if len(domMap) > 0 {
		m.traffic.topDomains = rank(domMap)
	}
}
