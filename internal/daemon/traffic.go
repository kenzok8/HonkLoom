package daemon

import (
	"context"
	"encoding/json"
	"math"
	"math/rand/v2"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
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
		m.pollClashConnections()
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
