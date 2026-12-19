package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"honkloom/internal/compiler"
	"honkloom/internal/daemon"
	"honkloom/internal/model"
	"honkloom/internal/prober"
	"honkloom/internal/subparser"
)

type loginBucket struct {
	window time.Time
	count  int
}

type Server struct {
	mu        sync.RWMutex
	statePath string
	panelPort int
	mockMode  bool
	coreBin   string
	state     model.AppState
	mgr       *daemon.Manager
	webFS     fs.FS
	sessions  map[string]time.Time
	loginMu   sync.Mutex
	loginByIP map[string]*loginBucket
}

func NewServer(statePath, coreBin string, panelPort int, mockMode bool, mgr *daemon.Manager, webFS fs.FS) (*Server, error) {
	s := &Server{
		statePath: statePath,
		panelPort: panelPort,
		mockMode:  mockMode,
		coreBin:   coreBin,
		mgr:       mgr,
		webFS:     webFS,
		sessions:  map[string]time.Time{},
		loginByIP: map[string]*loginBucket{},
	}
	if err := s.loadOrInit(); err != nil {
		return nil, err
	}
	s.mgr.ConfigureEngine(s.state.Global.Engine)
	s.mgr.SetClashEndpoint(s.state.Global.ClashAPIListen, s.state.Global.ClashAPISecret)
	s.mgr.SetNativeEndpoint(s.state.Global.NativeAPIListen, s.state.Global.ClashAPISecret)
	s.syncNodeMetaLocked()
	return s, nil
}

func (s *Server) syncNodeMetaLocked() {
	eng := s.mgr.Engine()
	tagMap := compiler.BuildEmittedTagMap(s.state, eng)
	meta := make(map[string]daemon.NodeDisplayMeta, len(s.state.Nodes)*2)
	for _, n := range s.state.Nodes {
		dm := daemon.NodeDisplayMeta{Name: n.Name, Region: n.Region}
		if t := tagMap[n.ID]; t != "" {
			meta[t] = dm
		}
		if n.Tag != "" {
			meta[n.Tag] = dm
		}
	}
	s.mgr.SetNodeMeta(meta)
}

func (s *Server) renderForCurrentEngine(st model.AppState) compiler.RenderOutput {
	out := compiler.RenderWithOptions(st, compiler.RenderOptions{
		Engine:    s.mgr.Engine(),
		PanelPort: s.panelPort,
		Mode:      s.mgr.Mode(),
	})
	out.ConfigDAE = s.mgr.DropMissingUI(out.ConfigDAE)
	return out
}

func daeConfigHasNodesOrSubs(raw string) bool {
	inBlock := false
	for _, ln := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if !inBlock {
			if (strings.HasPrefix(t, "node") || strings.HasPrefix(t, "subscription")) && strings.Contains(t, "{") {
				rest := strings.TrimSpace(t[strings.Index(t, "{")+1:])
				if strings.Contains(rest, "://") {
					return true
				}
				if !strings.Contains(rest, "}") {
					inBlock = true
				}
			}
			continue
		}
		if strings.Contains(t, "://") {
			return true
		}
		if strings.HasPrefix(t, "}") || strings.Contains(t, "}") {
			inBlock = false
		}
	}
	return false
}

func (s *Server) loadOrInit() error {
	data, err := os.ReadFile(s.statePath)
	if os.IsNotExist(err) {
		st := model.DefaultState()
		if s.mockMode {
			seedMockData(&st)
		} else if existingCfg, readErr := os.ReadFile(s.mgr.ConfigPath()); readErr == nil && daeConfigHasNodesOrSubs(string(existingCfg)) {
			s.mgr.AppendLog("warn", "state", "未找到 state.json，已初始化默认配置；检测到磁盘 config.dae 已有节点，请前往「分流 → 导入与源码」导入后再应用")
		}
		s.state = st
		return s.persistLocked()
	}
	if err != nil {
		return fmt.Errorf("read state %s: %w", s.statePath, err)
	}
	var st model.AppState
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("state.json is corrupted (refusing to overwrite): %w", err)
	}
	upgraded := false
	for i := range st.Nodes {
		n := &st.Nodes[i]
		if !n.RegionCustom && (strings.TrimSpace(n.Region) == "" || strings.EqualFold(n.Region, "OTHER")) {
			if det := subparser.DetectRegion(n.Name); det != "" && det != "OTHER" {
				n.Region = det
				upgraded = true
			}
		}
	}
	s.state = st
	if upgraded {
		_ = s.persistLocked()
	}
	return nil
}

func seedMockData(st *model.AppState) {
	now := time.Now().UTC().Format(time.RFC3339)
	st.Subscriptions = []model.Subscription{
		{
			ID: "sub-demo-1", Tag: "cloudline", Name: "示例高速机场（预览）",
			URL:       "https://sub.example.invalid/api/v1/client/subscribe?token=demo",
			UserAgent: "clash.meta", Enabled: true, AutoUpdateHours: 24,
			NodeCount: 6, SkippedInfo: 2, SkippedUnsupport: 1,
			UsedUploadBytes: 18 << 30, UsedDownloadBytes: 142 << 30, TotalTrafficBytes: 500 << 30,
			ExpireUnix: time.Now().Add(90 * 24 * time.Hour).Unix(), UpdatedAt: now,
		},
	}
	st.Nodes = []model.Node{
		{ID: "n-hk1", Tag: "hk_iepl_01", Name: "香港 IEPL 01", Protocol: "vless", Address: "hk1.example.invalid", Port: 443, URI: "vless://11111111-1111-1111-1111-111111111111@hk1.example.invalid:443?security=tls#HK-01", SubID: "sub-demo-1", SubTag: "cloudline", Region: "HK", Enabled: true, LatencyMs: 32, Alive: true, CheckedAt: now},
		{ID: "n-hk2", Tag: "hk_bgp_02", Name: "香港 BGP 02", Protocol: "anytls", Address: "hk2.example.invalid", Port: 443, URI: "anytls://demo@hk2.example.invalid:443#HK-02", SubID: "sub-demo-1", SubTag: "cloudline", Region: "HK", Enabled: true, LatencyMs: 41, Alive: true, CheckedAt: now},
		{ID: "n-jp1", Tag: "jp_tokyo_01", Name: "日本 东京 01", Protocol: "vless", Address: "jp1.example.invalid", Port: 443, URI: "vless://22222222-2222-2222-2222-222222222222@jp1.example.invalid:443?security=tls#JP-01", SubID: "sub-demo-1", SubTag: "cloudline", Region: "JP", Enabled: true, LatencyMs: 58, Alive: true, CheckedAt: now},
		{ID: "n-sg1", Tag: "sg_01", Name: "新加坡 狮城 01", Protocol: "trojan", Address: "sg1.example.invalid", Port: 443, URI: "trojan://demo@sg1.example.invalid:443#SG-01", SubID: "sub-demo-1", SubTag: "cloudline", Region: "SG", Enabled: true, LatencyMs: 66, Alive: true, CheckedAt: now},
		{ID: "n-us1", Tag: "us_sjc_01", Name: "美国 圣何塞 AI 专线", Protocol: "vless", Address: "us1.example.invalid", Port: 443, URI: "vless://33333333-3333-3333-3333-333333333333@us1.example.invalid:443?security=tls#US-01", SubID: "sub-demo-1", SubTag: "cloudline", Region: "US", Enabled: true, LatencyMs: 142, Alive: true, CheckedAt: now},
		{ID: "n-tw1", Tag: "tw_hinet_01", Name: "台湾 台北 流媒体", Protocol: "hysteria2", Address: "tw1.example.invalid", Port: 443, URI: "hysteria2://demo@tw1.example.invalid:443#TW-01", SubID: "sub-demo-1", SubTag: "cloudline", Region: "TW", Enabled: true, LatencyMs: 0, Alive: false, UDPOnly: true, CheckedAt: now},
		{ID: "n-own-sg", Tag: "own_sg_reality", Name: "SG-Reality-Vision", Protocol: "vless", Address: "185.180.19.154", Port: 28443, URI: "vless://44444444-4444-4444-4444-444444444444@185.180.19.154:28443?security=reality#SG-Reality-Vision", Region: "SG", Enabled: true, LatencyMs: 52, Alive: true, CheckedAt: now},
		{ID: "n-own-hk", Tag: "own_hk_hy2", Name: "HK-Hysteria2-Self", Protocol: "hysteria2", Address: "185.180.19.154", Port: 28080, URI: "hysteria2://selfdemo@185.180.19.154:28080#HK-Hysteria2-Self", Region: "HK", Enabled: true, LatencyMs: 0, Alive: false, UDPOnly: true, CheckedAt: now},
	}
	st.Snapshots = []model.Snapshot{
		{ID: "snap-init", CreatedAt: now, Reason: "初始基线配置", ConfigDAE: compiler.Render(*st, 2027).ConfigDAE, NodeCount: len(st.Nodes)},
	}
}

func (s *Server) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.statePath), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.statePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.statePath)
}

func (s *Server) bumpRevisionLocked() {
	s.state.Revision = fmt.Sprintf("rev-%d", time.Now().UnixNano())
	s.state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
}

func (s *Server) sanitizedStateLocked() model.AppState {
	cp := s.state
	cp.Auth.PasswordHash = ""
	return cp
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/status", s.handleAuthStatus)
	mux.HandleFunc("/api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("/api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("/api/v1/auth/settings", s.requireAuth(s.handleAuthSettings))

	mux.HandleFunc("/api/v1/bootstrap", s.requireAuth(s.handleBootstrap))
	mux.HandleFunc("/api/v1/state", s.requireAuth(s.handleSaveState))
	mux.HandleFunc("/api/v1/apply", s.requireAuth(s.handleApply))
	mux.HandleFunc("/api/v1/rollback/confirm", s.requireAuth(s.handleConfirmRollback))
	mux.HandleFunc("/api/v1/preview-dae", s.requireAuth(s.handlePreviewDAE))

	mux.HandleFunc("/api/v1/runtime/start", s.requireAuth(s.handleRuntimeAction("start")))
	mux.HandleFunc("/api/v1/runtime/stop", s.requireAuth(s.handleRuntimeAction("stop")))
	mux.HandleFunc("/api/v1/runtime/restart", s.requireAuth(s.handleRuntimeAction("restart")))
	mux.HandleFunc("/api/v1/runtime/mode", s.requireAuth(s.handleSwitchMode))
	mux.HandleFunc("/api/v1/runtime/select", s.requireAuth(s.handleSelectProxy))

	mux.HandleFunc("/api/v1/subs/import", s.requireAuth(s.handleSubImport))
	mux.HandleFunc("/api/v1/subs/update", s.requireAuth(s.handleSubUpdate))
	mux.HandleFunc("/api/v1/subs/refresh", s.requireAuth(s.handleSubRefresh))
	mux.HandleFunc("/api/v1/nodes/region", s.requireAuth(s.handleUpdateNodeRegion))
	mux.HandleFunc("/api/v1/nodes/update", s.requireAuth(s.handleUpdateNode))
	mux.HandleFunc("/api/v1/probe/nodes", s.requireAuth(s.handleProbeNodes))
	mux.HandleFunc("/api/v1/probe/connectivity", s.requireAuth(s.handleProbeConnectivity))
	mux.HandleFunc("/api/v1/doctor", s.requireAuth(s.handleDoctor))
	mux.HandleFunc("/api/v1/logs", s.requireAuth(s.handleLogs))
	mux.HandleFunc("/api/v1/snapshots/restore", s.requireAuth(s.handleSnapshotRestore))

	mux.HandleFunc("/api/v1/geodata/status", s.requireAuth(s.handleGeoStatus))
	mux.HandleFunc("/api/v1/geodata/update", s.requireAuth(s.handleGeoUpdate))
	mux.HandleFunc("/api/v1/updates/check", s.requireAuth(s.handleUpdatesCheck))
	mux.HandleFunc("/api/v1/updates/upgrade", s.requireAuth(s.handleUpdatesUpgrade))
	mux.HandleFunc("/api/v1/traffic", s.requireAuth(s.handleTraffic))
	mux.HandleFunc("/api/v1/config/validate", s.requireAuth(s.handleConfigValidate))
	mux.HandleFunc("/api/v1/config/import", s.requireAuth(s.handleConfigImport))
	mux.HandleFunc("/api/v1/config/export", s.requireAuth(s.handleConfigExport))

	if s.webFS != nil {
		sub, err := fs.Sub(s.webFS, "web")
		if err == nil {
			mux.Handle("/", http.FileServer(http.FS(sub)))
		}
	}
	return mux
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		enabled := s.state.Auth.Enabled
		s.mu.RUnlock()
		if !enabled {
			next(w, r)
			return
		}
		c, err := r.Cookie("honkloom_session")
		if err != nil || !s.validSession(c.Value) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "authentication required"})
			return
		}
		next(w, r)
	}
}

func (s *Server) validSession(tok string) bool {
	s.mu.RLock()
	exp, ok := s.sessions[tok]
	s.mu.RUnlock()
	return ok && time.Now().Before(exp)
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	enabled := s.state.Auth.Enabled
	user := s.state.Auth.Username
	s.mu.RUnlock()
	authed := !enabled
	if enabled {
		if c, err := r.Cookie("honkloom_session"); err == nil && s.validSession(c.Value) {
			authed = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": enabled, "username": user, "authenticated": authed})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip == "" {
		ip = r.RemoteAddr
	}
	s.loginMu.Lock()
	b := s.loginByIP[ip]
	now := time.Now()
	if b == nil || now.Sub(b.window) > time.Minute {
		b = &loginBucket{window: now}
		s.loginByIP[ip] = b
	}
	if b.count >= maxLoginPerMin {
		s.loginMu.Unlock()
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "尝试次数过多，请 1 分钟后再试"})
		return
	}
	b.count++
	s.loginMu.Unlock()

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	s.mu.RLock()
	u := s.state.Auth.Username
	h := s.state.Auth.PasswordHash
	s.mu.RUnlock()
	if req.Username != u || !VerifyPassword(req.Password, h) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "用户名或密码错误"})
		return
	}
	tok := randomToken()
	s.mu.Lock()
	s.sessions[tok] = time.Now().Add(sessionTTL)
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: "honkloom_session", Value: tok, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if c, err := r.Cookie("honkloom_session"); err == nil {
		s.mu.Lock()
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "honkloom_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Enabled  bool   `json:"enabled"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.Enabled {
		if strings.TrimSpace(req.Username) == "" {
			req.Username = "admin"
		}
		if len(req.Password) > 0 {
			if len(req.Password) < 6 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "密码至少 6 位"})
				return
			}
			hash, err := HashPassword(req.Password)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			s.state.Auth.PasswordHash = hash
		} else if s.state.Auth.PasswordHash == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "首次开启鉴权必须设置密码"})
			return
		}
		s.state.Auth.Username = strings.TrimSpace(req.Username)
		s.state.Auth.Enabled = true
		if len(req.Password) > 0 {
			s.sessions = map[string]time.Time{}
		}
	} else {
		s.state.Auth.Enabled = false
		s.sessions = map[string]time.Time{}
	}
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "revision": s.state.Revision})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	engPref := model.NormalizeEngine(s.state.Global.Engine)
	s.mu.RUnlock()
	if engPref == model.EngineAuto {
		s.mgr.ConfigureEngine(model.EngineAuto)
	}
	eng := s.mgr.Engine()
	s.mu.RLock()
	st := s.sanitizedStateLocked()
	active := compiler.EnabledNodesForEngine(st, eng)
	groupMatches := map[string][]model.Node{}
	for _, g := range st.Groups {
		groupMatches[g.ID] = compiler.MatchNodes(g, active)
	}
	payload := map[string]any{
		"state":        st,
		"runtime":      s.mgr.Status(),
		"doctor":       daemon.RunDoctorForEngine(s.mockMode, eng, s.mgr.CoreBin()),
		"groupMatches": groupMatches,
	}
	raw, err := json.Marshal(payload)
	s.mu.RUnlock()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleSaveState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var incoming model.AppState
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&incoming); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := model.ValidateDeviceRouting(&incoming.Routing); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if incoming.Revision != "" && incoming.Revision != s.state.Revision {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "状态已在其他窗口更新，请刷新后重试", "currentRevision": s.state.Revision})
		return
	}
	// Preserve auth hash & snapshots server-side.
	incoming.Global.Engine = model.NormalizeEngine(incoming.Global.Engine)
	incoming.Auth.PasswordHash = s.state.Auth.PasswordHash
	incoming.Auth.Enabled = s.state.Auth.Enabled
	incoming.Auth.Username = s.state.Auth.Username
	incoming.Snapshots = s.state.Snapshots
	s.state = incoming
	s.bumpRevisionLocked()
	if err := s.persistLocked(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.mgr.ConfigureEngine(s.state.Global.Engine)
	s.mgr.SetClashEndpoint(s.state.Global.ClashAPIListen, s.state.Global.ClashAPISecret)
	s.mgr.SetNativeEndpoint(s.state.Global.NativeAPIListen, s.state.Global.ClashAPISecret)
	s.syncNodeMetaLocked()
	eng := s.mgr.Engine()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"state":   s.sanitizedStateLocked(),
		"runtime": s.mgr.Status(),
		"doctor":  daemon.RunDoctorForEngine(s.mockMode, eng, s.mgr.CoreBin()),
	})
}

func (s *Server) handleApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Reason          string `json:"reason"`
		GuardSeconds    int    `json:"guardSeconds"`
		ForceEmptyNodes bool   `json:"forceEmptyNodes"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)

	s.mu.Lock()
	eng := s.mgr.Engine()
	hasNoStateNodes := len(s.state.Nodes) == 0 && len(s.state.Subscriptions) == 0
	prevOut := s.renderForCurrentEngine(s.state)
	out := prevOut
	snap := model.Snapshot{
		ID:        fmt.Sprintf("snap-%d", time.Now().Unix()),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Reason:    strings.TrimSpace(req.Reason),
		ConfigDAE: out.ConfigDAE,
		NodeCount: len(compiler.EnabledNodesForEngine(s.state, eng)),
	}
	if snap.Reason == "" {
		snap.Reason = "保存并应用"
	}
	s.mu.Unlock()

	wasRunning := s.mgr.Status().Running
	cfgPath := s.mgr.ConfigPath()
	prevDiskCfg, prevDiskErr := os.ReadFile(cfgPath)
	prevDiskSecrets, _ := os.ReadFile(filepath.Join(filepath.Dir(cfgPath), "secrets.dae"))

	if hasNoStateNodes && !req.ForceEmptyNodes && prevDiskErr == nil && daeConfigHasNodesOrSubs(string(prevDiskCfg)) {
		msg := "当前面板无任何节点或订阅，但磁盘 config.dae 已有节点配置；为防止重置覆盖，已中止写入。请先前往「分流 → 导入与源码」导入现有 config.dae，或添加节点后再应用。"
		s.mgr.AppendLog("warn", "apply", msg)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}

	if err := s.mgr.ValidateAndWrite(out); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if wasRunning {
		if err := s.mgr.Restart(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	} else {
		s.mgr.AppendLog("info", "compiler", "配置已校验并写入，核心当前为暂停状态，未自动启动")
	}

	s.mu.Lock()
	var prevSnap *model.Snapshot
	if len(s.state.Snapshots) > 0 {
		cp := s.state.Snapshots[0]
		prevSnap = &cp
	}
	s.state.Snapshots = append([]model.Snapshot{snap}, s.state.Snapshots...)
	if len(s.state.Snapshots) > 15 {
		s.state.Snapshots = s.state.Snapshots[:15]
	}
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()

	rollbackCfg := ""
	rollbackSec := out.SecretsDAE
	if prevDiskErr == nil && len(prevDiskCfg) > 0 {
		rollbackCfg = string(prevDiskCfg)
		if len(prevDiskSecrets) > 0 {
			rollbackSec = string(prevDiskSecrets)
		}
	} else if prevSnap != nil {
		rollbackCfg = prevSnap.ConfigDAE
	}
	if wasRunning && req.GuardSeconds > 0 && rollbackCfg != "" {
		s.mgr.ArmRollback(req.GuardSeconds, func() {
			if err := s.mgr.ValidateAndWrite(compiler.RenderOutput{ConfigDAE: rollbackCfg, SecretsDAE: rollbackSec}); err != nil {
				s.mgr.AppendLog("error", "rollback", "自动回滚写入失败: "+err.Error())
				return
			}
			if err := s.mgr.Restart(); err != nil {
				s.mgr.AppendLog("error", "rollback", "自动回滚重启核心失败: "+err.Error())
			}
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restarted": wasRunning, "state": stCopy, "runtime": s.mgr.Status()})
}

func (s *Server) handleConfirmRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	s.mgr.ConfirmRollback()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "runtime": s.mgr.Status()})
}

func (s *Server) handlePreviewDAE(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	out := s.renderForCurrentEngine(s.state)
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"configDae": out.ConfigDAE, "secretsDae": out.SecretsDAE})
}

func (s *Server) handleRuntimeAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		var err error
		switch action {
		case "start":
			err = s.mgr.Start()
		case "stop":
			err = s.mgr.Stop()
		case "restart":
			err = s.mgr.Restart()
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "runtime": s.mgr.Status()})
	}
}

func (s *Server) handleSwitchMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	prevMode := s.mgr.Mode()
	if err := s.mgr.SwitchMode(req.Mode); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if s.mgr.Engine() == model.EngineDAE && !s.mockMode && s.mgr.Status().Running {
		s.mu.RLock()
		out := s.renderForCurrentEngine(s.state)
		s.mu.RUnlock()
		if err := s.mgr.ValidateAndWrite(out); err != nil {
			_ = s.mgr.SwitchMode(prevMode)
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := s.mgr.Reload(); err != nil {
			_ = s.mgr.SwitchMode(prevMode)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "runtime": s.mgr.Status()})
}

func (s *Server) handleSelectProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		GroupID  string `json:"groupId"`
		NodeName string `json:"nodeName"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	eng := s.mgr.Engine()
	s.mu.Lock()
	var gName string
	emittedNodeTag := req.NodeName
	if req.NodeName != "" {
		tagMap := compiler.BuildEmittedTagMap(s.state, eng)
		for _, n := range s.state.Nodes {
			if n.ID == req.NodeName || n.Tag == req.NodeName || n.Name == req.NodeName {
				if t := tagMap[n.ID]; t != "" {
					emittedNodeTag = t
				}
				break
			}
		}
	}
	for i := range s.state.Groups {
		if s.state.Groups[i].ID == req.GroupID || s.state.Groups[i].Name == req.GroupID {
			s.state.Groups[i].SelectedNode = req.NodeName
			if req.NodeName != "" {
				s.state.Groups[i].Policy = "selector"
			}
			gName = s.state.Groups[i].Name
			break
		}
	}
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()

	if gName != "" && emittedNodeTag != "" {
		_ = s.mgr.SelectProxy(gName, emittedNodeTag)
		if eng == model.EngineDAE && !s.mockMode && s.mgr.Status().Running {
			s.mu.RLock()
			out := s.renderForCurrentEngine(s.state)
			s.mu.RUnlock()
			if err := s.mgr.ValidateAndWrite(out); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := s.mgr.Reload(); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": stCopy})
}

func (s *Server) handleSubImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Name      string `json:"name"`
		URL       string `json:"url"`
		UserAgent string `json:"userAgent"`
		RawText   string `json:"rawText"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	subID := fmt.Sprintf("sub-%d", time.Now().UnixNano())
	tag := strings.TrimSpace(req.Name)
	if tag == "" {
		tag = "airport"
	}
	var res subparser.ParseResult
	var err error
	if strings.TrimSpace(req.RawText) != "" {
		res = subparser.ParsePayload(req.RawText, "", "")
	} else {
		res, err = subparser.FetchAndParse(strings.TrimSpace(req.URL), req.UserAgent, subID, tag)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
	}
	if len(res.Nodes) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":              fmt.Sprintf("未解析到 Honk 支持的节点（已过滤信息节点 %d 条，跳过不支持协议含 SSR %d 条）", res.SkippedInfo, res.SkippedUnsupported),
			"skippedInfo":        res.SkippedInfo,
			"skippedUnsupported": res.SkippedUnsupported,
		})
		return
	}

	s.mu.Lock()
	existingKeys := map[string]bool{}
	for _, n := range s.state.Nodes {
		if k := model.CanonicalNodeKey(n.URI); k != "" {
			existingKeys[k] = true
		}
	}
	var uniqueNodes []model.Node
	skippedDup := 0
	for _, n := range res.Nodes {
		k := model.CanonicalNodeKey(n.URI)
		if k != "" && existingKeys[k] {
			skippedDup++
			continue
		}
		if k != "" {
			existingKeys[k] = true
		}
		uniqueNodes = append(uniqueNodes, n)
	}
	if strings.TrimSpace(req.RawText) == "" && strings.TrimSpace(req.URL) != "" {
		ua := strings.TrimSpace(req.UserAgent)
		if ua == "" {
			ua = "clash.meta"
		}
		s.state.Subscriptions = append(s.state.Subscriptions, model.Subscription{
			ID: subID, Tag: tag, Name: tag, URL: strings.TrimSpace(req.URL),
			UserAgent: ua, Enabled: true, AutoUpdateHours: 24,
			NodeCount: len(uniqueNodes), SkippedInfo: res.SkippedInfo, SkippedUnsupport: res.SkippedUnsupported,
			UsedUploadBytes: res.UploadBytes, UsedDownloadBytes: res.DownloadBytes,
			TotalTrafficBytes: res.TotalBytes, ExpireUnix: res.ExpireUnix,
			UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		})
	}
	s.state.Nodes = append(s.state.Nodes, uniqueNodes...)
	s.syncNodeMetaLocked()
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()

	s.mgr.AppendLog("info", "sub", fmt.Sprintf("导入 [%s] 成功：%d 个节点（过滤信息 %d，去重 %d，跳过不支持含 SSR %d）", tag, len(uniqueNodes), res.SkippedInfo, skippedDup, res.SkippedUnsupported))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "added": len(uniqueNodes), "skippedDuplicates": skippedDup,
		"skippedInfo": res.SkippedInfo, "skippedUnsupported": res.SkippedUnsupported,
		"state": stCopy,
	})
}

func (s *Server) handleSubUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		URL       string `json:"url"`
		UserAgent string `json:"userAgent"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "订阅链接必须以 http:// 或 https:// 开头"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "airport"
	}
	ua := strings.TrimSpace(req.UserAgent)
	if ua == "" {
		ua = "clash.meta"
	}

	s.mu.Lock()
	found := false
	for i := range s.state.Subscriptions {
		if s.state.Subscriptions[i].ID == req.ID {
			s.state.Subscriptions[i].Name = name
			s.state.Subscriptions[i].Tag = name
			s.state.Subscriptions[i].URL = rawURL
			s.state.Subscriptions[i].UserAgent = ua
			found = true
			break
		}
	}
	if !found {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "订阅不存在"})
		return
	}
	for i := range s.state.Nodes {
		if s.state.Nodes[i].SubID == req.ID {
			s.state.Nodes[i].SubTag = name
		}
	}
	s.bumpRevisionLocked()
	if err := s.persistLocked(); err != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()
	s.mgr.AppendLog("info", "sub", fmt.Sprintf("已修改订阅 [%s]（UA: %s）", name, ua))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": stCopy})
}

func (s *Server) handleSubRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	s.mu.RLock()
	var target *model.Subscription
	for i := range s.state.Subscriptions {
		if s.state.Subscriptions[i].ID == req.ID {
			cp := s.state.Subscriptions[i]
			target = &cp
			break
		}
	}
	s.mu.RUnlock()
	if target == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "订阅不存在"})
		return
	}
	if s.mockMode && strings.Contains(target.URL, ".invalid") {
		s.mgr.AppendLog("info", "sub", "模拟模式：刷新示例订阅完成（6 个节点）")
		s.mu.RLock()
		stCopy := s.sanitizedStateLocked()
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "added": target.NodeCount, "state": stCopy})
		return
	}
	res, err := subparser.FetchAndParse(target.URL, target.UserAgent, target.ID, target.Tag)
	if err != nil {
		s.mu.Lock()
		for i := range s.state.Subscriptions {
			if s.state.Subscriptions[i].ID == target.ID {
				s.state.Subscriptions[i].LastError = err.Error()
				_ = s.persistLocked()
				break
			}
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if len(res.Nodes) == 0 {
		msg := "订阅返回 0 个可用节点，已保留原有节点（请检查链接或 User-Agent）"
		s.mu.Lock()
		for i := range s.state.Subscriptions {
			if s.state.Subscriptions[i].ID == target.ID {
				s.state.Subscriptions[i].LastError = msg
				_ = s.persistLocked()
				break
			}
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": msg})
		return
	}
	s.mu.Lock()
	subIdx := -1
	for i := range s.state.Subscriptions {
		if s.state.Subscriptions[i].ID == target.ID {
			subIdx = i
			break
		}
	}
	if subIdx < 0 {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "订阅已被删除"})
		return
	}
	curSubTag := s.state.Subscriptions[subIdx].Tag
	var kept []model.Node
	existingKeys := map[string]bool{}
	prevByID := map[string]model.Node{}
	prevByKey := map[string]model.Node{}
	for _, n := range s.state.Nodes {
		if n.SubID != target.ID {
			kept = append(kept, n)
			if k := model.CanonicalNodeKey(n.URI); k != "" {
				existingKeys[k] = true
			}
		} else {
			prevByID[n.ID] = n
			if k := model.CanonicalNodeKey(n.URI); k != "" {
				prevByKey[k] = n
			}
		}
	}
	var freshNodes []model.Node
	for _, n := range res.Nodes {
		n.SubTag = curSubTag
		k := model.CanonicalNodeKey(n.URI)
		if k != "" && existingKeys[k] {
			continue
		}
		if k != "" {
			existingKeys[k] = true
		}
		prev, hasPrev := prevByID[n.ID]
		if !hasPrev && k != "" {
			prev, hasPrev = prevByKey[k]
		}
		if hasPrev {
			n.Enabled = prev.Enabled
			if prev.RegionCustom && strings.TrimSpace(prev.Region) != "" {
				n.Region = prev.Region
				n.RegionCustom = true
			}
			if prev.NameCustom && strings.TrimSpace(prev.Name) != "" {
				n.Name = prev.Name
				n.NameCustom = true
			}
			if prev.CheckedAt != "" {
				n.LatencyMs = prev.LatencyMs
				n.Alive = prev.Alive
				n.UDPOnly = prev.UDPOnly
				n.ProbeMode = prev.ProbeMode
				n.CheckedAt = prev.CheckedAt
			}
		}
		freshNodes = append(freshNodes, n)
	}
	s.state.Nodes = append(kept, freshNodes...)
	sub := &s.state.Subscriptions[subIdx]
	sub.NodeCount = len(freshNodes)
	sub.SkippedInfo = res.SkippedInfo
	sub.SkippedUnsupport = res.SkippedUnsupported
	if res.TotalBytes > 0 || res.UploadBytes > 0 || res.DownloadBytes > 0 {
		sub.UsedUploadBytes = res.UploadBytes
		sub.UsedDownloadBytes = res.DownloadBytes
		sub.TotalTrafficBytes = res.TotalBytes
	}
	if res.ExpireUnix > 0 {
		sub.ExpireUnix = res.ExpireUnix
	}
	sub.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	sub.LastError = ""
	s.syncNodeMetaLocked()
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "added": len(freshNodes), "state": stCopy})
}

func normalizeCustomRegion(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > 16 {
		s = string(runes[:16])
	}
	asciiOnly := true
	for _, r := range s {
		if r > 127 {
			asciiOnly = false
			break
		}
	}
	if asciiOnly {
		return strings.ToUpper(s)
	}
	return s
}

func (s *Server) handleUpdateNodeRegion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		ID     string `json:"id"`
		Region string `json:"region"`
		Auto   bool   `json:"auto"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	s.mu.Lock()
	var updated *model.Node
	for i := range s.state.Nodes {
		if s.state.Nodes[i].ID == req.ID {
			if req.Auto {
				s.state.Nodes[i].Region = subparser.DetectRegion(s.state.Nodes[i].Name)
				s.state.Nodes[i].RegionCustom = false
			} else {
				reg := normalizeCustomRegion(req.Region)
				if reg == "" {
					s.mu.Unlock()
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": "地区标签不能为空"})
					return
				}
				s.state.Nodes[i].Region = reg
				s.state.Nodes[i].RegionCustom = true
			}
			cp := s.state.Nodes[i]
			updated = &cp
			break
		}
	}
	if updated == nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "节点不存在"})
		return
	}
	s.syncNodeMetaLocked()
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": updated, "state": stCopy})
}

func (s *Server) handleUpdateNode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		Region        string `json:"region"`
		URI           string `json:"uri"`
		DetachFromSub bool   `json:"detachFromSub"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	rawURI := strings.TrimSpace(req.URI)
	if rawURI == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "节点链接不能为空"})
		return
	}
	parsed, reason := subparser.ParseNodeURI(rawURI, "", "", 0)
	if reason == "unsupported" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不支持的节点协议"})
		return
	}
	if reason != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "节点链接格式无效，请检查协议、地址和端口"})
		return
	}

	s.mu.Lock()
	var updated *model.Node
	for i := range s.state.Nodes {
		if s.state.Nodes[i].ID == req.ID {
			cur := &s.state.Nodes[i]
			uriChanged := strings.TrimSpace(cur.URI) != rawURI
			newName := strings.TrimSpace(req.Name)
			if newName == "" {
				newName = parsed.Name
			}
			if newName != cur.Name {
				cur.Name = newName
				cur.NameCustom = true
			}
			if reg := normalizeCustomRegion(req.Region); reg != "" {
				if reg != cur.Region {
					cur.Region = reg
					cur.RegionCustom = true
				}
			} else if !cur.RegionCustom {
				cur.Region = subparser.DetectRegion(cur.Name)
			}
			if uriChanged {
				oldSubID := cur.SubID
				cur.URI = rawURI
				cur.Protocol = parsed.Protocol
				cur.Address = parsed.Address
				cur.Port = parsed.Port
				cur.LatencyMs = -1
				cur.Alive = false
				cur.UDPOnly = false
				cur.ProbeMode = ""
				cur.CheckedAt = ""
				if req.DetachFromSub && oldSubID != "" {
					cur.SubID = ""
					cur.SubTag = ""
					for si := range s.state.Subscriptions {
						if s.state.Subscriptions[si].ID == oldSubID && s.state.Subscriptions[si].NodeCount > 0 {
							s.state.Subscriptions[si].NodeCount--
						}
					}
				}
			}
			cp := *cur
			updated = &cp
			break
		}
	}
	if updated == nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "节点不存在"})
		return
	}
	s.syncNodeMetaLocked()
	s.bumpRevisionLocked()
	if err := s.persistLocked(); err != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()
	s.mgr.AppendLog("info", "node", fmt.Sprintf("已修改节点 [%s] (%s:%d)", updated.Name, updated.Address, updated.Port))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": updated, "state": stCopy})
}

func (s *Server) handleProbeNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	eng := s.mgr.Engine()
	s.mu.RLock()
	nodes := make([]model.Node, len(s.state.Nodes))
	copy(nodes, s.state.Nodes)
	tagByID := compiler.BuildEmittedTagMap(s.state, eng)
	s.mu.RUnlock()

	var probed []model.Node
	probeMode := "tcp"
	if s.mockMode {
		now := time.Now().UTC().Format(time.RFC3339)
		probed = nodes
		probeMode = "proxy"
		for i := range probed {
			base := 38 + (i*27)%155
			probed[i].Alive = true
			probed[i].UDPOnly = false
			probed[i].LatencyMs = base
			probed[i].ProbeMode = "proxy"
			probed[i].CheckedAt = now
		}
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
		defer cancel()
		clashListen, clashSecret := s.mgr.ClashEndpoint()
		nativeListen, nativeSecret := s.mgr.NativeEndpoint()
		probed, probeMode = prober.ProbeNodesViaCore(ctx, nodes, prober.CoreProbeOptions{
			Engine:       eng,
			CoreRunning:  s.mgr.Status().Running,
			ClashListen:  clashListen,
			ClashSecret:  clashSecret,
			NativeListen: nativeListen,
			NativeSecret: nativeSecret,
			TagByID:      tagByID,
		}, 8)
	}

	probedByID := make(map[string]model.Node, len(probed))
	for _, pn := range probed {
		if pn.ID != "" {
			probedByID[pn.ID] = pn
		}
	}

	s.mu.Lock()
	for i := range s.state.Nodes {
		if pn, ok := probedByID[s.state.Nodes[i].ID]; ok {
			s.state.Nodes[i].Alive = pn.Alive
			s.state.Nodes[i].LatencyMs = pn.LatencyMs
			s.state.Nodes[i].UDPOnly = pn.UDPOnly
			s.state.Nodes[i].ProbeMode = pn.ProbeMode
			s.state.Nodes[i].CheckedAt = pn.CheckedAt
		}
	}
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()
	modeHint := "真代理端到端测速"
	if probeMode == "tcp" {
		modeHint = "TCP 握手测速（核心未运行）"
	}
	s.mgr.AppendLog("info", "prober", fmt.Sprintf("%s完成，共探测 %d 个节点", modeHint, len(probed)))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "probeMode": probeMode, "state": stCopy})
}

func (s *Server) handleProbeConnectivity(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	sites := prober.CheckConnectivity(ctx, s.mockMode)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sites": sites})
}

func (s *Server) handleDoctor(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, daemon.RunDoctorForEngine(s.mockMode, s.mgr.Engine(), s.mgr.CoreBin()))
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"logs": s.mgr.Logs()})
}

func (s *Server) handleSnapshotRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	s.mu.RLock()
	var target *model.Snapshot
	for i := range s.state.Snapshots {
		if s.state.Snapshots[i].ID == req.ID {
			cp := s.state.Snapshots[i]
			target = &cp
			break
		}
	}
	secrets := s.renderForCurrentEngine(s.state).SecretsDAE
	s.mu.RUnlock()
	if target == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "快照不存在"})
		return
	}
	wasRunning := s.mgr.Status().Running
	if err := s.mgr.ValidateAndWrite(compiler.RenderOutput{ConfigDAE: target.ConfigDAE, SecretsDAE: secrets}); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if wasRunning {
		_ = s.mgr.Restart()
	}
	s.mgr.AppendLog("info", "snapshot", "已恢复快照 "+target.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restarted": wasRunning, "runtime": s.mgr.Status()})
}

func (s *Server) handleGeoStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cfg := s.state.GeoData
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, s.mgr.GeoDataStatus(cfg))
}

func (s *Server) handleGeoUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Target string `json:"target"` // geoip | geosite | all
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	s.mu.RLock()
	cfg := s.state.GeoData
	s.mu.RUnlock()
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	if err := s.mgr.UpdateGeoData(ctx, cfg, req.Target); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	s.state.GeoData.LastUpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.state.GeoData.LastStatus = "更新成功"
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	cfgCopy := s.state.GeoData
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "geo": s.mgr.GeoDataStatus(cfgCopy), "state": stCopy})
}

func (s *Server) handleUpdatesCheck(w http.ResponseWriter, r *http.Request) {
	refresh := r.URL.Query().Get("refresh") == "1"
	timeout := 15 * time.Second
	if refresh {
		timeout = 75 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	writeJSON(w, http.StatusOK, s.mgr.CheckUpdatesWithRefresh(ctx, refresh))
}

func (s *Server) handleUpdatesUpgrade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Target string `json:"target"` // panel | honk | dae
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()
	res, err := s.mgr.UpgradeComponent(ctx, req.Target)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTraffic(w http.ResponseWriter, r *http.Request) {
	win := r.URL.Query().Get("window")
	writeJSON(w, http.StatusOK, s.mgr.TrafficStats(win))
}

func (s *Server) handleConfigValidate(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	out := s.renderForCurrentEngine(s.state)
	s.mu.RUnlock()
	if err := s.mgr.ValidateOnly(out); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error(), "configDae": out.ConfigDAE})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "配置语法校验通过，未改写系统文件", "configDae": out.ConfigDAE})
}

func (s *Server) handleConfigExport(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	st := s.sanitizedStateLocked()
	s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="honkloom-backup.json"`)
	_ = json.NewEncoder(w).Encode(st)
}

// handleConfigImport safely absorbs either a HonkLoom JSON backup or a raw .dae file
// (extracting nodes & subscription URLs without breaking state.json as single source of truth).
func (s *Server) handleConfigImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Kind    string `json:"kind"` // auto | json | dae
		Content string `json:"content"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	raw := strings.TrimSpace(req.Content)
	if raw == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "配置内容为空"})
		return
	}
	// JSON state backup restore
	if req.Kind == "json" || (req.Kind != "dae" && strings.HasPrefix(raw, "{") && strings.Contains(raw, `"groups"`)) {
		var imported model.AppState
		if err := json.Unmarshal([]byte(raw), &imported); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON 备份格式无效: " + err.Error()})
			return
		}
		s.mu.Lock()
		imported.Auth = s.state.Auth
		imported.Snapshots = s.state.Snapshots
		s.state = imported
		s.bumpRevisionLocked()
		_ = s.persistLocked()
		stCopy := s.sanitizedStateLocked()
		s.mu.Unlock()
		s.mgr.AppendLog("info", "import", "已导入 HonkLoom JSON 备份配置")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "summary": "已恢复 HonkLoom 完整备份配置", "state": stCopy})
		return
	}

	// Raw .dae extraction: pull out node URIs & subscription URLs safely into state.json
	var extractedURIs []string
	var extractedSubs []struct{ Tag, URL string }
	inSub := false
	for _, ln := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "subscription") && strings.Contains(t, "{") {
			inSub = true
			continue
		}
		if inSub && t == "}" {
			inSub = false
			continue
		}
		if inSub && strings.Contains(t, "http") {
			parts := strings.SplitN(t, ":", 2)
			if len(parts) == 2 {
				tag := strings.TrimSpace(parts[0])
				u := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
				if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
					extractedSubs = append(extractedSubs, struct{ Tag, URL string }{tag, u})
				}
			}
			continue
		}
		if strings.Contains(t, "://") {
			// Handle `tag: 'vless://...'` or bare URI
			if idx := strings.Index(t, "://"); idx > 0 {
				// Find scheme start
				schemeStart := idx
				for schemeStart > 0 && ((t[schemeStart-1] >= 'a' && t[schemeStart-1] <= 'z') || (t[schemeStart-1] >= 'A' && t[schemeStart-1] <= 'Z') || (t[schemeStart-1] >= '0' && t[schemeStart-1] <= '9')) {
					schemeStart--
				}
				candidate := strings.Trim(t[schemeStart:], `'", `)
				if !strings.HasPrefix(candidate, "http://") && !strings.HasPrefix(candidate, "https://") {
					extractedURIs = append(extractedURIs, candidate)
				}
			}
		}
	}

	parsed := subparser.ParsePayload(strings.Join(extractedURIs, "\n"), "", "")
	addedNodes := len(parsed.Nodes)
	addedSubs := 0

	s.mu.Lock()
	if addedNodes > 0 {
		s.state.Nodes = append(s.state.Nodes, parsed.Nodes...)
	}
	for _, es := range extractedSubs {
		dup := false
		for _, cur := range s.state.Subscriptions {
			if cur.URL == es.URL {
				dup = true
				break
			}
		}
		if !dup {
			s.state.Subscriptions = append(s.state.Subscriptions, model.Subscription{
				ID: fmt.Sprintf("sub-%d-%d", time.Now().UnixNano(), addedSubs),
				Tag: es.Tag, Name: es.Tag, URL: es.URL, UserAgent: "clash.meta",
				Enabled: true, AutoUpdateHours: 24, UpdatedAt: time.Now().UTC().Format(time.RFC3339),
			})
			addedSubs++
		}
	}
	if addedNodes == 0 && addedSubs == 0 {
		s.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未从 .dae 文件中识别到可导入的订阅或 Honk 节点（SSR/Snell 已自动忽略）"})
		return
	}
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()

	msg := fmt.Sprintf("已从 .dae 安全提取 %d 个订阅、%d 个自有节点（未覆盖现有分流）", addedSubs, addedNodes)
	s.mgr.AppendLog("info", "import", msg)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "summary": msg, "state": stCopy})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
