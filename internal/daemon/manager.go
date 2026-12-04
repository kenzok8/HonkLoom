package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"honkloom/internal/compiler"
)

var (
	PanelVersion      = "v0.1.5"
	DefaultUpdateRepo = "kenzok8/HonkLoom"
)

type LogEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

type RuntimeStatus struct {
	Running         bool   `json:"running"`
	MockMode        bool   `json:"mockMode"`
	PanelVersion    string `json:"panelVersion"`
	CoreVersion     string `json:"coreVersion"`
	Mode            string `json:"mode"` // rule | global | direct
	UptimeSeconds   int64  `json:"uptimeSeconds"`
	UploadBps       int64  `json:"uploadBps"`
	DownloadBps     int64  `json:"downloadBps"`
	ActiveConns     int    `json:"activeConns"`
	ConfigPath      string `json:"configPath"`
	LastAppliedAt   string `json:"lastAppliedAt,omitempty"`
	RollbackPending bool   `json:"rollbackPending"`
	RollbackLeftSec int    `json:"rollbackLeftSec,omitempty"`
}

type Manager struct {
	mu          sync.Mutex
	coreBin     string
	configPath  string
	assetDir    string
	mockMode    bool
	running     bool
	mode        string
	startedAt   time.Time
	lastApplied string
	cmd         *exec.Cmd
	childDone   chan struct{}
	coreLog     chan LogEntry
	logs        []LogEntry
	clashListen string
	clashSecret string
	traffic     *TrafficRing

	// 60s dead-man's switch rollback guard
	rollbackTimer  *time.Timer
	rollbackUntil  time.Time
	rollbackCancel func()
}

func NewManager(coreBin, configPath string, forceMock bool) *Manager {
	isMock := forceMock || runtime.GOOS != "linux"
	if strings.TrimSpace(coreBin) == "" {
		coreBin = "/usr/bin/honk-core"
	}
	m := &Manager{
		coreBin:    coreBin,
		configPath: configPath,
		assetDir:   "/usr/share/v2ray",
		mockMode:   isMock,
		mode:       "rule",
		logs:       make([]LogEntry, 0, 200),
		coreLog:    make(chan LogEntry, 256),
		traffic:    newTrafficRing(isMock),
	}
	go func() {
		for e := range m.coreLog {
			m.AppendLog(e.Level, e.Source, e.Message)
		}
	}()
	if isMock {
		m.running = true
		m.startedAt = time.Now()
		m.lastApplied = time.Now().Format(time.RFC3339)
		m.AppendLog("info", "panel", "HonkLoom 已在本地苹果风预览模式启动（默认端口 :2027）")
		m.AppendLog("info", "core", "mock honk-core v0.1.0-beta.7 eBPF datapath ready")
	} else {
		m.AppendLog("info", "panel", fmt.Sprintf("HonkLoom 控制面就绪（核心: %s, 配置: %s）", coreBin, configPath))
	}
	return m
}

// SetAssetDir points honk-core at geoip.dat / geosite.dat.
func (m *Manager) SetAssetDir(dir string) {
	if dir = strings.TrimSpace(dir); dir == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.assetDir = dir
}

func (m *Manager) SetClashEndpoint(listen, secret string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clashListen = strings.TrimSpace(listen)
	m.clashSecret = strings.TrimSpace(secret)
}

func (m *Manager) AppendLog(level, source, msg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.appendLogLocked(level, source, msg)
}

func (m *Manager) appendLogLocked(level, source, msg string) {
	m.logs = append(m.logs, LogEntry{
		Time:    time.Now().Format("15:04:05"),
		Level:   level,
		Source:  source,
		Message: msg,
	})
	if len(m.logs) > 300 {
		m.logs = m.logs[len(m.logs)-300:]
	}
}

func (m *Manager) Logs() []LogEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]LogEntry, len(m.logs))
	copy(out, m.logs)
	return out
}

func (m *Manager) Status() RuntimeStatus {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.mockMode {
		m.running = m.coreActive()
	}
	var up int64
	if m.running && !m.startedAt.IsZero() {
		up = int64(time.Since(m.startedAt).Seconds())
	}
	var upBps, downBps int64
	var conns int
	if m.running {
		if m.mockMode {
			downBps = 180_000 + int64(rand.IntN(420_000))
			upBps = 28_000 + int64(rand.IntN(72_000))
			conns = 18 + rand.IntN(24)
		}
	}
	left := 0
	pending := !m.rollbackUntil.IsZero() && time.Now().Before(m.rollbackUntil)
	if pending {
		left = int(time.Until(m.rollbackUntil).Seconds()) + 1
	}

	coreVer := "honk-core v0.1.0-beta.7"
	if !m.mockMode {
		if out, err := exec.Command(m.coreBin, "--version").CombinedOutput(); err == nil {
			if s := strings.TrimSpace(string(out)); s != "" {
				coreVer = s
			}
		} else {
			coreVer = "未安装"
		}
	}

	return RuntimeStatus{
		Running:         m.running,
		MockMode:        m.mockMode,
		PanelVersion:    PanelVersion,
		CoreVersion:     coreVer,
		Mode:            m.mode,
		UptimeSeconds:   up,
		UploadBps:       upBps,
		DownloadBps:     downBps,
		ActiveConns:     conns,
		ConfigPath:      m.configPath,
		LastAppliedAt:   m.lastApplied,
		RollbackPending: pending,
		RollbackLeftSec: left,
	}
}

func (m *Manager) ValidateOnly(out compiler.RenderOutput) error {
	if m.mockMode {
		m.AppendLog("info", "validator", "预览模式：config.dae 语法校验通过（未改写文件）")
		return nil
	}
	dir := filepath.Dir(m.configPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmpCfg := m.configPath + ".honkloom.check.dae"
	if err := os.WriteFile(tmpCfg, []byte(out.ConfigDAE), 0o600); err != nil {
		return err
	}
	defer os.Remove(tmpCfg)
	if _, err := exec.LookPath(m.coreBin); err == nil {
		cmd := exec.Command(m.coreBin, "config", "validate", "--config", tmpCfg)
		cmd.Env = append(os.Environ(), "DAE_LOCATION_ASSET=/usr/share/v2ray")
		if raw, err := cmd.CombinedOutput(); err != nil {
			m.AppendLog("error", "validator", "配置校验失败: "+strings.TrimSpace(string(raw)))
			return fmt.Errorf("honk-core 语法校验失败: %s", strings.TrimSpace(string(raw)))
		}
	}
	m.AppendLog("info", "validator", "honk-core 配置语法校验通过")
	return nil
}

func (m *Manager) ValidateAndWrite(out compiler.RenderOutput) error {
	dir := filepath.Dir(m.configPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmpCfg := m.configPath + ".honkloom.tmp.dae"
	secretsPath := filepath.Join(dir, "secrets.dae")
	oldSecrets, oldErr := os.ReadFile(secretsPath)
	restoreSecrets := func() {
		if oldErr == nil {
			_ = os.WriteFile(secretsPath, oldSecrets, 0o600)
		} else {
			_ = os.Remove(secretsPath)
		}
	}
	if err := os.WriteFile(secretsPath, []byte(out.SecretsDAE), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(tmpCfg, []byte(out.ConfigDAE), 0o600); err != nil {
		restoreSecrets()
		return err
	}
	defer os.Remove(tmpCfg)

	if !m.mockMode {
		if _, err := exec.LookPath(m.coreBin); err == nil {
			cmd := exec.Command(m.coreBin, "config", "validate", "--config", tmpCfg)
			cmd.Env = append(os.Environ(), "DAE_LOCATION_ASSET="+m.assetDir)
			if raw, err := cmd.CombinedOutput(); err != nil {
				// The live config.dae still includes secrets.dae; keep them paired.
				restoreSecrets()
				m.AppendLog("error", "compiler", "配置校验失败: "+strings.TrimSpace(string(raw)))
				return fmt.Errorf("honk-core 语法校验失败: %s", strings.TrimSpace(string(raw)))
			}
		}
	}

	if err := os.Rename(tmpCfg, m.configPath); err != nil {
		restoreSecrets()
		return err
	}
	_ = os.Chmod(m.configPath, 0o600)
	m.mu.Lock()
	m.lastApplied = time.Now().Format(time.RFC3339)
	m.mu.Unlock()
	m.AppendLog("info", "compiler", "配置校验通过并已原子写入 "+m.configPath)
	return nil
}

func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mockMode {
		m.running = true
		m.startedAt = time.Now()
		m.logs = append(m.logs, LogEntry{Time: time.Now().Format("15:04:05"), Level: "info", Source: "core", Message: "模拟模式：honk-core 已启动"})
		return nil
	}
	if err := m.runServiceCmd("start"); err != nil {
		return err
	}
	m.running = true
	m.startedAt = time.Now()
	return nil
}

func (m *Manager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mockMode {
		m.running = false
		m.logs = append(m.logs, LogEntry{Time: time.Now().Format("15:04:05"), Level: "info", Source: "core", Message: "模拟模式：honk-core 已停止"})
		return nil
	}
	if err := m.runServiceCmd("stop"); err != nil {
		return err
	}
	m.running = false
	return nil
}

func (m *Manager) Restart() error {
	if err := m.Stop(); err != nil && !m.mockMode {
		return err
	}
	return m.Start()
}

func (m *Manager) runServiceCmd(action string) error {
	if _, err := os.Stat("/etc/init.d/honk"); err == nil {
		if action == "start" {
			setOpenWrtHonkUCI(true)
			if err := runOpenWrtPreflight(); err != nil {
				setOpenWrtHonkUCI(false)
				m.appendLogLocked("error", "core", "启动前检查未通过: "+err.Error())
				return err
			}
		}
		if out, err := exec.Command("/etc/init.d/honk", action).CombinedOutput(); err != nil {
			if action == "start" {
				setOpenWrtHonkUCI(false)
			}
			return fmt.Errorf("init.d honk %s failed: %s", action, strings.TrimSpace(string(out)))
		}
		if action == "start" {
			deadline := time.Now().Add(6 * time.Second)
			for time.Now().Before(deadline) {
				if m.coreActive() {
					m.appendLogLocked("info", "core", "honk-core 服务已启动")
					return nil
				}
				time.Sleep(250 * time.Millisecond)
			}
			setOpenWrtHonkUCI(false)
			hint := readRecentHonkSyslog()
			if hint != "" {
				m.appendLogLocked("error", "core", "honk-core 启动失败: "+hint)
				return fmt.Errorf("honk-core 未能启动：%s", hint)
			}
			m.appendLogLocked("error", "core", "honk-core 启动超时，进程未运行")
			return fmt.Errorf("honk-core 未能启动，请检查系统日志或配置")
		}
		if action == "stop" {
			setOpenWrtHonkUCI(false)
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) && m.coreActive() {
				time.Sleep(200 * time.Millisecond)
			}
			m.appendLogLocked("info", "core", "honk-core 服务已停止")
		}
		return nil
	}
	if hasSystemdUnit() {
		if out, err := exec.Command("systemctl", action, "honk").CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s honk failed: %s", action, strings.TrimSpace(string(out)))
		}
		return nil
	}
	// No service manager (containers, bare hosts): supervise honk-core ourselves.
	if action == "start" {
		return m.startChild()
	}
	m.stopChild()
	return nil
}

func setOpenWrtHonkUCI(enabled bool) {
	if _, err := exec.LookPath("uci"); err != nil {
		return
	}
	val := "0"
	if enabled {
		val = "1"
		_ = exec.Command("uci", "-q", "set", "honk.main.initialized=1").Run()
	}
	_ = exec.Command("uci", "-q", "set", "honk.main.enabled="+val).Run()
	_ = exec.Command("uci", "-q", "commit", "honk").Run()
}

func runOpenWrtPreflight() error {
	if _, err := os.Stat("/usr/share/honk/control.sh"); err != nil {
		return nil
	}
	out, err := exec.Command("/usr/share/honk/control.sh", "check").CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func readRecentHonkSyslog() string {
	if _, err := exec.LookPath("logread"); err != nil {
		return ""
	}
	out, err := exec.Command("logread", "-l", "30").Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		low := strings.ToLower(lines[i])
		if strings.Contains(low, "honk") && (strings.Contains(low, "err") || strings.Contains(low, "fail") || strings.Contains(low, "refus")) {
			return strings.TrimSpace(lines[i])
		}
	}
	return ""
}

func hasSystemdUnit() bool {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	for _, dir := range []string{"/etc/systemd/system", "/lib/systemd/system", "/usr/lib/systemd/system"} {
		if _, err := os.Stat(filepath.Join(dir, "honk.service")); err == nil {
			return true
		}
	}
	return false
}

// coreActive reports the real core state; caller holds m.mu.
func (m *Manager) coreActive() bool {
	if _, err := os.Stat("/etc/init.d/honk"); err == nil {
		return exec.Command("/etc/init.d/honk", "running").Run() == nil
	}
	if hasSystemdUnit() {
		return exec.Command("systemctl", "is-active", "--quiet", "honk").Run() == nil
	}
	return m.cmd != nil
}

type logWriter struct {
	m      *Manager
	level  string
	buffer []byte
}

// Write never takes m.mu: stopChild waits for exit while holding it.
func (w *logWriter) Write(p []byte) (int, error) {
	w.buffer = append(w.buffer, p...)
	for {
		i := bytes.IndexByte(w.buffer, '\n')
		if i < 0 {
			break
		}
		if line := strings.TrimSpace(string(w.buffer[:i])); line != "" {
			select {
			case w.m.coreLog <- LogEntry{Time: time.Now().Format("15:04:05"), Level: w.level, Source: "core", Message: line}:
			default:
			}
		}
		w.buffer = w.buffer[i+1:]
	}
	return len(p), nil
}

// startChild runs honk-core directly; caller holds m.mu.
func (m *Manager) startChild() error {
	if m.cmd != nil {
		return nil
	}
	cmd := exec.Command(m.coreBin, "--config", m.configPath, "--disable-timestamp")
	cmd.Env = append(os.Environ(), "DAE_LOCATION_ASSET="+m.assetDir)
	cmd.Stdout = &logWriter{m: m, level: "info"}
	cmd.Stderr = &logWriter{m: m, level: "warn"}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 honk-core 失败: %w", err)
	}
	done := make(chan struct{})
	m.cmd = cmd
	m.childDone = done
	go func() {
		err := cmd.Wait()
		close(done)
		m.mu.Lock()
		if m.cmd == cmd {
			m.cmd = nil
			m.childDone = nil
			m.running = false
		}
		m.mu.Unlock()
		if err != nil {
			m.AppendLog("warn", "core", "honk-core 已退出: "+err.Error())
		}
	}()
	return nil
}

// stopChild terminates the supervised core; caller holds m.mu.
func (m *Manager) stopChild() {
	cmd, done := m.cmd, m.childDone
	if cmd == nil || cmd.Process == nil {
		return
	}
	m.cmd = nil
	m.childDone = nil
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}

// SwitchMode changes runtime routing mode (rule / global / direct) via Clash API without restarting core.
func (m *Manager) SwitchMode(mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "rule" && mode != "global" && mode != "direct" {
		return fmt.Errorf("unsupported mode: %s", mode)
	}
	m.mu.Lock()
	m.mode = mode
	mock := m.mockMode
	listen := m.clashListen
	secret := m.clashSecret
	m.mu.Unlock()
	m.AppendLog("info", "runtime", "已无感切换代理模式为 "+strings.ToUpper(mode))
	if mock || listen == "" {
		return nil
	}
	payload, _ := json.Marshal(map[string]string{"mode": mode})
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPatch, "http://"+listen+"/configs", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

// SelectProxy hot-switches a selector group's active node via Honk's Clash API without dropping connections.
func (m *Manager) SelectProxy(groupName, nodeName string) error {
	m.mu.Lock()
	mock := m.mockMode
	listen := m.clashListen
	secret := m.clashSecret
	m.mu.Unlock()
	m.AppendLog("info", "runtime", fmt.Sprintf("策略组 [%s] 无感切换出口 → %s", groupName, nodeName))
	if mock || listen == "" {
		return nil
	}
	payload, _ := json.Marshal(map[string]string{"name": nodeName})
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPut, fmt.Sprintf("http://%s/proxies/%s", listen, groupName), bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

// ArmRollback starts a dead-man's switch timer; if the browser does not confirm within seconds, onExpire restores previous config.
func (m *Manager) ArmRollback(seconds int, onExpire func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rollbackTimer != nil {
		m.rollbackTimer.Stop()
	}
	if seconds <= 0 {
		m.rollbackUntil = time.Time{}
		return
	}
	m.rollbackUntil = time.Now().Add(time.Duration(seconds) * time.Second)
	m.rollbackTimer = time.AfterFunc(time.Duration(seconds)*time.Second, func() {
		m.mu.Lock()
		m.rollbackUntil = time.Time{}
		m.rollbackTimer = nil
		m.mu.Unlock()
		m.AppendLog("warn", "rollback", "60 秒内未收到浏览器回连确认，已自动回滚到上一份可用配置")
		if onExpire != nil {
			onExpire()
		}
	})
}

func (m *Manager) ConfirmRollback() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rollbackTimer != nil {
		m.rollbackTimer.Stop()
		m.rollbackTimer = nil
	}
	if !m.rollbackUntil.IsZero() {
		m.rollbackUntil = time.Time{}
		m.logs = append(m.logs, LogEntry{Time: time.Now().Format("15:04:05"), Level: "info", Source: "rollback", Message: "已确认网络连通正常，解除自动回滚保护"})
	}
}
