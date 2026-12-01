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
	s.mgr.SetClashEndpoint(s.state.Global.ClashAPIListen, s.state.Global.ClashAPISecret)
	return s, nil
}

func (s *Server) loadOrInit() error {
	data, err := os.ReadFile(s.statePath)
	if os.IsNotExist(err) {
		st := model.DefaultState()
		if s.mockMode {
			seedMockData(&st)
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
	s.state = st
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
	mux.HandleFunc("/api/v1/subs/refresh", s.requireAuth(s.handleSubRefresh))
	mux.HandleFunc("/api/v1/probe/nodes", s.requireAuth(s.handleProbeNodes))
	mux.HandleFunc("/api/v1/probe/connectivity", s.requireAuth(s.handleProbeConnectivity))
	mux.HandleFunc("/api/v1/doctor", s.requireAuth(s.handleDoctor))
	mux.HandleFunc("/api/v1/logs", s.requireAuth(s.handleLogs))
	mux.HandleFunc("/api/v1/snapshots/restore", s.requireAuth(s.handleSnapshotRestore))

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
	} else {
		s.state.Auth.Enabled = false
	}
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "revision": s.state.Revision})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	st := s.sanitizedStateLocked()
	s.mu.RUnlock()
	active := compiler.EnabledNodes(st)
	groupMatches := map[string][]model.Node{}
	for _, g := range st.Groups {
		groupMatches[g.ID] = compiler.MatchNodes(g, active)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"state":        st,
		"runtime":      s.mgr.Status(),
		"doctor":       daemon.RunDoctor(s.mockMode, s.coreBin),
		"groupMatches": groupMatches,
	})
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
	s.mu.Lock()
	defer s.mu.Unlock()
	if incoming.Revision != "" && incoming.Revision != s.state.Revision {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "状态已在其他窗口更新，请刷新后重试", "currentRevision": s.state.Revision})
		return
	}
	// Preserve auth hash & snapshots server-side.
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
	s.mgr.SetClashEndpoint(s.state.Global.ClashAPIListen, s.state.Global.ClashAPISecret)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": s.sanitizedStateLocked()})
}

func (s *Server) handleApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		Reason       string `json:"reason"`
		GuardSeconds int    `json:"guardSeconds"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)

	s.mu.Lock()
	prevOut := compiler.Render(s.state, s.panelPort)
	out := prevOut
	snap := model.Snapshot{
		ID:        fmt.Sprintf("snap-%d", time.Now().Unix()),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Reason:    strings.TrimSpace(req.Reason),
		ConfigDAE: out.ConfigDAE,
		NodeCount: len(compiler.EnabledNodes(s.state)),
	}
	if snap.Reason == "" {
		snap.Reason = "保存并应用"
	}
	s.mu.Unlock()

	if err := s.mgr.ValidateAndWrite(out); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.mgr.Restart(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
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

	if req.GuardSeconds > 0 && prevSnap != nil {
		s.mgr.ArmRollback(req.GuardSeconds, func() {
			_ = s.mgr.ValidateAndWrite(compiler.RenderOutput{ConfigDAE: prevSnap.ConfigDAE, SecretsDAE: prevOut.SecretsDAE})
			_ = s.mgr.Restart()
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": stCopy, "runtime": s.mgr.Status()})
}

func (s *Server) handleConfirmRollback(w http.ResponseWriter, r *http.Request) {
	s.mgr.ConfirmRollback()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "runtime": s.mgr.Status()})
}

func (s *Server) handlePreviewDAE(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	out := compiler.Render(s.state, s.panelPort)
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
	var req struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.mgr.SwitchMode(req.Mode); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "runtime": s.mgr.Status()})
}

func (s *Server) handleSelectProxy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GroupID  string `json:"groupId"`
		NodeName string `json:"nodeName"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	s.mu.Lock()
	var gName string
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

	if gName != "" && req.NodeName != "" {
		_ = s.mgr.SelectProxy(gName, req.NodeName)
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
	if strings.TrimSpace(req.URL) != "" {
		s.state.Subscriptions = append(s.state.Subscriptions, model.Subscription{
			ID: subID, Tag: tag, Name: tag, URL: strings.TrimSpace(req.URL),
			UserAgent: req.UserAgent, Enabled: true, AutoUpdateHours: 24,
			NodeCount: len(res.Nodes), SkippedInfo: res.SkippedInfo, SkippedUnsupport: res.SkippedUnsupported,
			UsedUploadBytes: res.UploadBytes, UsedDownloadBytes: res.DownloadBytes,
			TotalTrafficBytes: res.TotalBytes, ExpireUnix: res.ExpireUnix,
			UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		})
	}
	s.state.Nodes = append(s.state.Nodes, res.Nodes...)
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()

	s.mgr.AppendLog("info", "sub", fmt.Sprintf("导入 [%s] 成功：%d 个节点（过滤信息 %d，跳过不支持含 SSR %d）", tag, len(res.Nodes), res.SkippedInfo, res.SkippedUnsupported))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "added": len(res.Nodes),
		"skippedInfo": res.SkippedInfo, "skippedUnsupported": res.SkippedUnsupported,
		"state": stCopy,
	})
}

func (s *Server) handleSubRefresh(w http.ResponseWriter, r *http.Request) {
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
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "added": target.NodeCount, "state": s.state})
		return
	}
	res, err := subparser.FetchAndParse(target.URL, target.UserAgent, target.ID, target.Tag)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	var kept []model.Node
	for _, n := range s.state.Nodes {
		if n.SubID != target.ID {
			kept = append(kept, n)
		}
	}
	s.state.Nodes = append(kept, res.Nodes...)
	for i := range s.state.Subscriptions {
		if s.state.Subscriptions[i].ID == target.ID {
			s.state.Subscriptions[i].NodeCount = len(res.Nodes)
			s.state.Subscriptions[i].SkippedInfo = res.SkippedInfo
			s.state.Subscriptions[i].SkippedUnsupport = res.SkippedUnsupported
			s.state.Subscriptions[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			s.state.Subscriptions[i].LastError = ""
		}
	}
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "added": len(res.Nodes), "state": stCopy})
}

func (s *Server) handleProbeNodes(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	nodes := make([]model.Node, len(s.state.Nodes))
	copy(nodes, s.state.Nodes)
	s.mu.RUnlock()

	var probed []model.Node
	if s.mockMode {
		now := time.Now().UTC().Format(time.RFC3339)
		probed = nodes
		for i := range probed {
			if probed[i].Protocol == "hysteria2" || probed[i].Protocol == "tuic" {
				probed[i].UDPOnly = true
				probed[i].Alive = false
				probed[i].LatencyMs = 0
			} else {
				base := 30 + (i*23)%140
				probed[i].Alive = true
				probed[i].LatencyMs = base
			}
			probed[i].CheckedAt = now
		}
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		probed = prober.ProbeNodes(ctx, nodes, 12)
	}

	s.mu.Lock()
	s.state.Nodes = probed
	s.bumpRevisionLocked()
	_ = s.persistLocked()
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()
	s.mgr.AppendLog("info", "prober", fmt.Sprintf("全节点并发测速完成，共探测 %d 个节点", len(probed)))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": stCopy})
}

func (s *Server) handleProbeConnectivity(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	sites := prober.CheckConnectivity(ctx, s.mockMode)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sites": sites})
}

func (s *Server) handleDoctor(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, daemon.RunDoctor(s.mockMode, s.coreBin))
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"logs": s.mgr.Logs()})
}

func (s *Server) handleSnapshotRestore(w http.ResponseWriter, r *http.Request) {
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
	secrets := compiler.Render(s.state, s.panelPort).SecretsDAE
	s.mu.RUnlock()
	if target == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "快照不存在"})
		return
	}
	if err := s.mgr.ValidateAndWrite(compiler.RenderOutput{ConfigDAE: target.ConfigDAE, SecretsDAE: secrets}); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	_ = s.mgr.Restart()
	s.mgr.AppendLog("info", "snapshot", "已恢复快照 "+target.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "runtime": s.mgr.Status()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
