package model

import (
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"time"
)

// AppState is the single source of truth persisted at /etc/honkloom/state.json.
type AppState struct {
	Version       string         `json:"version"`
	Revision      string         `json:"revision"`
	UpdatedAt     string         `json:"updatedAt"`
	Auth          AuthConfig     `json:"auth"`
	Global        GlobalConfig   `json:"global"`
	Subscriptions []Subscription `json:"subscriptions"`
	Nodes         []Node         `json:"nodes"`
	Groups        []Group        `json:"groups"`
	DNS           DNSConfig      `json:"dns"`
	Routing       RoutingConfig  `json:"routing"`
	GeoData       GeoDataConfig  `json:"geoData"`
	Snapshots     []Snapshot     `json:"snapshots"`
}

type AuthConfig struct {
	Enabled      bool   `json:"enabled"`
	Username     string `json:"username"`
	PasswordHash string `json:"passwordHash,omitempty"`
}

const (
	EngineAuto = "auto"
	EngineHonk = "honk"
	EngineDAE  = "dae"
)

func NormalizeEngine(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case EngineHonk:
		return EngineHonk
	case EngineDAE:
		return EngineDAE
	default:
		return EngineAuto
	}
}

type GlobalConfig struct {
	Engine                    string   `json:"engine,omitempty"`     // auto | honk | dae
	DeployRole                string   `json:"deployRole,omitempty"` // router | gateway | local
	WanInterface              string   `json:"wanInterface"`
	LanInterfaces             []string `json:"lanInterfaces"`
	DialMode                  string   `json:"dialMode"`
	LogLevel                  string   `json:"logLevel"`
	AllowInsecure             bool     `json:"allowInsecure"`
	AutoConfigKernelParameter bool     `json:"autoConfigKernelParameter"`
	DataDir                   string   `json:"dataDir"`
	CheckInterval             string   `json:"checkInterval"`
	TcpCheckURL               string   `json:"tcpCheckUrl"`
	UdpCheckDNS               string   `json:"udpCheckDns"`
	BootstrapResolver         string   `json:"bootstrapResolver"`
	StoreSubscribe            bool     `json:"storeSubscribe"`
	NfqueueEnable             bool     `json:"nfqueueEnable"`
	NativeAPIEnabled          bool     `json:"nativeApiEnabled"`
	NativeAPIListen           string   `json:"nativeApiListen"`
	ClashAPIEnabled           bool     `json:"clashApiEnabled"`
	ClashAPIListen            string   `json:"clashApiListen"`
	ClashAPISecret            string   `json:"clashApiSecret,omitempty"`
	DeadmanRollbackSeconds    int      `json:"deadmanRollbackSeconds"`
}

type Subscription struct {
	ID                string `json:"id"`
	Tag               string `json:"tag"`
	Name              string `json:"name"`
	URL               string `json:"url"`
	UserAgent         string `json:"userAgent"`
	Enabled           bool   `json:"enabled"`
	AutoUpdateHours   int    `json:"autoUpdateHours"`
	ExcludeKeywords   string `json:"excludeKeywords"`
	NodeCount         int    `json:"nodeCount"`
	SkippedInfo       int    `json:"skippedInfo"`
	SkippedUnsupport  int    `json:"skippedUnsupported"`
	UsedUploadBytes   int64  `json:"usedUploadBytes"`
	UsedDownloadBytes int64  `json:"usedDownloadBytes"`
	TotalTrafficBytes int64  `json:"totalTrafficBytes"`
	ExpireUnix        int64  `json:"expireUnix"`
	UpdatedAt         string `json:"updatedAt"`
	LastError         string `json:"lastError,omitempty"`
}

type Node struct {
	ID        string `json:"id"`
	Tag       string `json:"tag"`
	Name      string `json:"name"`
	Protocol  string `json:"protocol"` // ss, vmess, vless, trojan, hysteria2, tuic, anytls, socks5, juicity
	Address   string `json:"address"`
	Port      int    `json:"port"`
	URI       string `json:"uri"`
	SubID        string `json:"subId,omitempty"`
	SubTag       string `json:"subTag,omitempty"`
	Region       string `json:"region"`
	RegionCustom bool   `json:"regionCustom,omitempty"`
	NameCustom   bool   `json:"nameCustom,omitempty"`
	Enabled      bool   `json:"enabled"`
	LatencyMs    int    `json:"latencyMs"` // -1 untested, 0 timeout, >0 ms
	Alive        bool   `json:"alive"`
	UDPOnly      bool   `json:"udpOnly,omitempty"`
	ProbeMode    string `json:"probeMode,omitempty"` // proxy | tcp
	CheckedAt    string `json:"checkedAt,omitempty"`
}

type GroupFilter struct {
	SubIDs          []string `json:"subIds,omitempty"`
	Regions         []string `json:"regions,omitempty"`
	IncludeKeywords []string `json:"includeKeywords,omitempty"`
	ExcludeKeywords []string `json:"excludeKeywords,omitempty"`
	ManualNodeTags  []string `json:"manualNodeTags,omitempty"`
}

// Group maps cleanly to Honk group {} syntax.
// Policies: score | urltest | selector | fallback | loadbalance.
// Tolerance is a plain integer (ms) per Honk's config grammar.
type Group struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Policy       string      `json:"policy"`
	Tolerance    int         `json:"tolerance,omitempty"`
	Final        string      `json:"final,omitempty"`
	SelectedNode string      `json:"selectedNode,omitempty"`
	Filter       GroupFilter `json:"filter"`
}

type DNSConfig struct {
	ClientSubnet     string `json:"clientSubnet"`
	DomesticUpstream string `json:"domesticUpstream"`
	OverseasUpstream string `json:"overseasUpstream"`
	LocalUpstream    string `json:"localUpstream"`
}

type CustomRule struct {
	ID       string `json:"id"`
	Enabled  bool   `json:"enabled"`
	Match    string `json:"match"`    // geosite, domain, suffix, keyword, dip, pname, raw
	Value    string `json:"value"`    // e.g. openai.com or full dae expression when raw
	Outbound string `json:"outbound"` // group name, direct, direct(must), block
	Note     string `json:"note,omitempty"`
}

type ScenarioOverride struct {
	Domains  []string `json:"domains,omitempty"`  // Friendly domains or geosite:* entries
	RawLines []string `json:"rawLines,omitempty"` // Optional advanced raw DAE routing lines
	Outbound string   `json:"outbound,omitempty"` // Optional outbound override
}

type DeviceRule struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	Target  string `json:"target"`         // IPv4/IPv6 IP or CIDR
	Policy  string `json:"policy"`         // direct | route
	Note    string `json:"note,omitempty"` // Optional device label
}

type RoutingConfig struct {
	PrivateDirect       bool                        `json:"privateDirect"`
	ChinaDirect         bool                        `json:"chinaDirect"`
	BlockAds            bool                        `json:"blockAds"`
	AISplit             bool                        `json:"aiSplit"`
	AIGroup             string                      `json:"aiGroup"`
	MediaSplit          bool                        `json:"mediaSplit"`
	MediaGroup          string                      `json:"mediaGroup"`
	SteamDirect         bool                        `json:"steamDirect"`
	BlockQUIC           bool                        `json:"blockQuic"`
	Fallback            string                      `json:"fallback"`
	ScenarioOrder       []string                    `json:"scenarioOrder,omitempty"`
	ScenarioOverrides   map[string]ScenarioOverride `json:"scenarioOverrides,omitempty"`
	RawRoutingSnippet   string                      `json:"rawRoutingSnippet,omitempty"`
	CustomRules         []CustomRule                `json:"customRules"`
	DeviceDefaultPolicy string                      `json:"deviceDefaultPolicy,omitempty"` // route (default) | direct
	DeviceRules         []DeviceRule                `json:"deviceRules,omitempty"`
}

// NormalizeDeviceTarget validates an IP or CIDR and returns canonical CIDR notation.
func NormalizeDeviceTarget(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("设备 IP 或 CIDR 不能为空")
	}
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil || !p.IsValid() || p.Addr().Zone() != "" {
			return "", fmt.Errorf("无效的 CIDR：%s", s)
		}
		return p.Masked().String(), nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil || !a.IsValid() || a.Zone() != "" {
		return "", fmt.Errorf("无效的 IP 地址：%s", s)
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()).String(), nil
}

// ValidateDeviceRouting validates and normalizes device routing fields in place.
func ValidateDeviceRouting(r *RoutingConfig) error {
	if r == nil {
		return nil
	}
	def := strings.ToLower(strings.TrimSpace(r.DeviceDefaultPolicy))
	switch def {
	case "", "route", "direct":
		r.DeviceDefaultPolicy = def
	default:
		return fmt.Errorf("无效的其它 LAN 设备默认策略：%s", r.DeviceDefaultPolicy)
	}
	for i := range r.DeviceRules {
		rule := &r.DeviceRules[i]
		rule.Target = strings.TrimSpace(rule.Target)
		if _, err := NormalizeDeviceTarget(rule.Target); err != nil {
			return err
		}
		pol := strings.ToLower(strings.TrimSpace(rule.Policy))
		if pol != "direct" && pol != "route" {
			return fmt.Errorf("设备 %s 的策略无效：%s", rule.Target, rule.Policy)
		}
		rule.Policy = pol
		rule.Note = strings.TrimSpace(rule.Note)
	}
	return nil
}

type GeoDataConfig struct {
	Preset        string `json:"preset"` // loyalsoldier, v2fly, custom
	GeoIPURL      string `json:"geoipUrl,omitempty"`
	GeoSiteURL    string `json:"geositeUrl,omitempty"`
	AutoUpdate    bool   `json:"autoUpdate"`
	ScheduleMode  string `json:"scheduleMode"` // daily, weekly
	ScheduleTime  string `json:"scheduleTime"` // HH:MM
	LastUpdatedAt string `json:"lastUpdatedAt,omitempty"`
	LastStatus    string `json:"lastStatus,omitempty"`
}

type Snapshot struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Reason    string `json:"reason"`
	ConfigDAE string `json:"configDae"`
	NodeCount int    `json:"nodeCount"`
}

func detectDefaultRoleAndLAN() (string, []string) {
	if runtime.GOOS != "linux" {
		return "router", []string{"br-lan"}
	}
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Name == "br-lan" {
				return "router", []string{"br-lan"}
			}
		}
	}
	// Non-OpenWrt Linux (Debian/Ubuntu/Armbian): start safely in local-only mode to avoid loop/lockout
	return "local", []string{}
}

func DefaultState() AppState {
	now := time.Now().UTC().Format(time.RFC3339)
	role, lans := detectDefaultRoleAndLAN()
	return AppState{
		Version:   "1",
		Revision:  "rev-1",
		UpdatedAt: now,
		Auth: AuthConfig{
			Enabled:  false,
			Username: "admin",
		},
		Global: GlobalConfig{
			Engine:                    EngineAuto,
			DeployRole:                role,
			WanInterface:              "auto",
			LanInterfaces:             lans,
			DialMode:                  "domain",
			LogLevel:                  "info",
			AllowInsecure:             false,
			AutoConfigKernelParameter: true,
			DataDir:                   "/etc/honk",
			CheckInterval:             "300s",
			TcpCheckURL:               "https://www.gstatic.com/generate_204",
			UdpCheckDNS:               "dns.google.com:53, 8.8.8.8",
			BootstrapResolver:         "1.1.1.1:53",
			StoreSubscribe:            true,
			NfqueueEnable:             true,
			NativeAPIEnabled:          true,
			NativeAPIListen:           "127.0.0.1:9527",
			ClashAPIEnabled:           true,
			ClashAPIListen:            "127.0.0.1:9090",
			DeadmanRollbackSeconds:    60,
		},
		Subscriptions: []Subscription{},
		Nodes:         []Node{},
		Groups: []Group{
			{
				ID:        "grp-proxy",
				Name:      "proxy",
				Policy:    "score",
				Tolerance: 50,
				Final:     "direct",
			},
			{
				ID:        "grp-ai",
				Name:      "ai_service",
				Policy:    "urltest",
				Tolerance: 50,
				Filter: GroupFilter{
					Regions:         []string{"US", "JP", "SG"},
					ExcludeKeywords: []string{"香港", "HK"},
				},
			},
			{
				ID:        "grp-media",
				Name:      "streaming",
				Policy:    "urltest",
				Tolerance: 50,
				Filter: GroupFilter{
					Regions: []string{"HK", "TW", "JP", "SG", "US"},
				},
			},
		},
		DNS: DNSConfig{
			ClientSubnet:     "auto",
			DomesticUpstream: "https://223.5.5.5/dns-query?tls_server_name=dns.alidns.com",
			OverseasUpstream: "https://8.8.8.8/dns-query?tls_server_name=dns.google",
			LocalUpstream:    "udp://127.0.0.1:53",
		},
		Routing: RoutingConfig{
			PrivateDirect: true,
			ChinaDirect:   true,
			BlockAds:      false,
			AISplit:       true,
			AIGroup:       "ai_service",
			MediaSplit:    true,
			MediaGroup:    "streaming",
			SteamDirect:   true,
			BlockQUIC:     true,
			Fallback:      "proxy",
			ScenarioOrder: []string{"private", "ads", "quic", "ai", "media", "steam", "china"},
			CustomRules:   []CustomRule{},
		},
		GeoData: GeoDataConfig{
			Preset:       "loyalsoldier",
			AutoUpdate:   true,
			ScheduleMode: "daily",
			ScheduleTime: "04:00",
		},
		Snapshots: []Snapshot{},
	}
}
