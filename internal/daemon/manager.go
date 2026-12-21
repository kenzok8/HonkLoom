package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"honkloom/internal/compiler"
	"honkloom/internal/model"
)

var (
	PanelVersion      = "v0.6.0"
	DefaultUpdateRepo = "kenzok8/HonkLoom"
)

type LogEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

type RuntimeStatus struct {
	Running          bool     `json:"running"`
	MockMode         bool     `json:"mockMode"`
	Engine           string   `json:"engine"`
	AvailableEngines []string `json:"availableEngines"`
	PanelVersion     string   `json:"panelVersion"`
	CoreVersion      string   `json:"coreVersion"`
	Mode             string   `json:"mode"` // rule | global | direct
	UptimeSeconds    int64    `json:"uptimeSeconds"`
	UploadBps        int64    `json:"uploadBps"`
	DownloadBps      int64    `json:"downloadBps"`
	ActiveConns      int      `json:"activeConns"`
	ConfigPath       string   `json:"configPath"`
	LastAppliedAt    string   `json:"lastAppliedAt,omitempty"`
	RollbackPending  bool     `json:"rollbackPending"`
	RollbackLeftSec  int      `json:"rollbackLeftSec,omitempty"`
}

type Manager struct {
	mu           sync.Mutex
	engine       string // honk | dae
	honkBin      string
	honkConfig   string
	daeBin       string
	daeConfig    string
	coreBin      string
	configPath   string
	doonaDir     string
	assetDir     string
	mockMode     bool
	running      bool
	mode         string
	startedAt    time.Time
	lastApplied  string
	cmd          *exec.Cmd
	childDone    chan struct{}
	coreLog      chan LogEntry
	logs         []LogEntry
	clashListen  string
	clashSecret  string
	nativeListen string
	nativeSecret string
	nodeMetaMu   sync.RWMutex
	nodeMeta     map[string]NodeDisplayMeta
	traffic      *TrafficRing
	applyMu      sync.Mutex
	ownMu        sync.Mutex
	stateDir     string
	written      map[string]string // config path -> checksum of what HonkLoom wrote

	// 60s dead-man's switch rollback guard
	rollbackGen    uint64
	rollbackTimer  *time.Timer
	rollbackUntil  time.Time
	rollbackCancel func()
}

func DetectAvailableEngines(honkBin, daeBin string, mock bool) []string {
	if mock || runtime.GOOS != "linux" {
		return []string{model.EngineHonk, model.EngineDAE}
	}
	if strings.TrimSpace(honkBin) == "" {
		honkBin = "/usr/bin/honk-core"
	}
	if strings.TrimSpace(daeBin) == "" {
		daeBin = "/usr/bin/dae"
	}
	var out []string
	if _, err := exec.LookPath(honkBin); err == nil {
		out = append(out, model.EngineHonk)
	}
	if _, err := exec.LookPath(daeBin); err == nil {
		out = append(out, model.EngineDAE)
	}
	return out
}

func isProcessRunning(name string) bool {
	return exec.Command("pidof", name).Run() == nil
}

func ResolveEngine(preferred, honkBin, daeBin string, mock bool) string {
	switch model.NormalizeEngine(preferred) {
	case model.EngineHonk:
		return model.EngineHonk
	case model.EngineDAE:
		return model.EngineDAE
	}
	if mock || runtime.GOOS != "linux" {
		return model.EngineHonk
	}
	if strings.TrimSpace(honkBin) == "" {
		honkBin = "/usr/bin/honk-core"
	}
	if strings.TrimSpace(daeBin) == "" {
		daeBin = "/usr/bin/dae"
	}
	_, hasHonk := exec.LookPath(honkBin)
	_, hasDae := exec.LookPath(daeBin)
	// Prefer whichever core is currently running on dual-core hosts.
	honkUp := hasHonk == nil && isProcessRunning("honk-core")
	daeUp := hasDae == nil && isProcessRunning("dae")
	if daeUp && !honkUp {
		return model.EngineDAE
	}
	if honkUp && !daeUp {
		return model.EngineHonk
	}
	if hasHonk == nil {
		return model.EngineHonk
	}
	if hasDae == nil {
		return model.EngineDAE
	}
	return model.EngineHonk
}

func NewManager(coreBin, configPath string, forceMock bool) *Manager {
	isMock := forceMock || runtime.GOOS != "linux"
	honkBin := "/usr/bin/honk-core"
	honkCfg := "/etc/honk/config.dae"
	daeBin := "/usr/bin/dae"
	daeCfg := "/etc/dae/config.dae"

	initEngine := model.EngineHonk
	trimmedBin := strings.TrimSpace(coreBin)
	trimmedCfg := strings.TrimSpace(configPath)
	if strings.EqualFold(filepath.Base(trimmedBin), "dae") {
		initEngine = model.EngineDAE
		daeBin = trimmedBin
		if trimmedCfg != "" {
			daeCfg = trimmedCfg
		}
	} else {
		if trimmedBin != "" {
			honkBin = trimmedBin
		}
		if trimmedCfg != "" {
			honkCfg = trimmedCfg
		}
		initEngine = ResolveEngine(model.EngineAuto, honkBin, daeBin, isMock)
	}

	activeBin, activeCfg := honkBin, honkCfg
	if initEngine == model.EngineDAE {
		activeBin, activeCfg = daeBin, daeCfg
	}

	m := &Manager{
		doonaDir:     compiler.DoonaUIDir,
		engine:       initEngine,
		honkBin:      honkBin,
		honkConfig:   honkCfg,
		daeBin:       daeBin,
		daeConfig:    daeCfg,
		coreBin:      activeBin,
		configPath:   activeCfg,
		assetDir:     "/usr/share/v2ray",
		mockMode:     isMock,
		mode:         "rule",
		nativeListen: "127.0.0.1:9527",
		nodeMeta:     map[string]NodeDisplayMeta{},
		written:      map[string]string{},
		logs:         make([]LogEntry, 0, 200),
		coreLog:      make(chan LogEntry, 256),
		traffic:      newTrafficRing(isMock),
	}
	m.StartTrafficCollector()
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
		m.AppendLog("info", "panel", fmt.Sprintf("HonkLoom 控制面就绪（引擎: %s, 核心: %s, 配置: %s）", initEngine, activeBin, activeCfg))
	}
	return m
}

func (m *Manager) SetEnginePaths(honkBin, honkCfg, daeBin, daeCfg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := strings.TrimSpace(honkBin); s != "" {
		m.honkBin = s
	}
	if s := strings.TrimSpace(honkCfg); s != "" {
		m.honkConfig = s
	}
	if s := strings.TrimSpace(daeBin); s != "" {
		m.daeBin = s
	}
	if s := strings.TrimSpace(daeCfg); s != "" {
		m.daeConfig = s
	}
	if m.engine == model.EngineDAE {
		m.coreBin = m.daeBin
		m.configPath = m.daeConfig
	} else {
		m.coreBin = m.honkBin
		m.configPath = m.honkConfig
	}
}

func (m *Manager) Engine() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.engine
}

func (m *Manager) CoreBin() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.coreBin
}

func (m *Manager) Mode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mode
}

// ConfigureEngine switches the active backend engine (honk | dae | auto).
// If switching on a live system while the previous engine is active, stops the previous engine first to avoid eBPF conflicts.
func (m *Manager) ConfigureEngine(preferred string) (switched bool) {
	m.mu.Lock()
	next := ResolveEngine(preferred, m.honkBin, m.daeBin, m.mockMode)
	if next == m.engine {
		m.mu.Unlock()
		return false
	}
	prev := m.engine
	wasRunning := !m.mockMode && m.coreActiveLocked()
	if wasRunning {
		_ = m.runServiceCmdLocked("stop")
		m.running = false
	}
	m.engine = next
	if next == model.EngineDAE {
		m.coreBin = m.daeBin
		m.configPath = m.daeConfig
	} else {
		m.coreBin = m.honkBin
		m.configPath = m.honkConfig
	}
	tr := m.traffic
	mock := m.mockMode
	m.appendLogLocked("info", "panel", fmt.Sprintf("代理引擎已切换：%s → %s（核心: %s, 配置: %s）", prev, next, m.coreBin, m.configPath))
	m.mu.Unlock()
	if tr != nil {
		tr.Reset(mock)
	}
	return true
}

func (m *Manager) SetNativeEndpoint(listen, secret string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := strings.TrimSpace(listen); s != "" {
		m.nativeListen = s
	} else {
		m.nativeListen = "127.0.0.1:9527"
	}
	m.nativeSecret = strings.TrimSpace(secret)
}

func (m *Manager) ClashEndpoint() (string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.clashListen, m.clashSecret
}

func (m *Manager) NativeEndpoint() (string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.nativeListen, m.nativeSecret
}

func (m *Manager) ConfigPath() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.configPath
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
		m.running = m.coreActiveLocked()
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
		} else if m.traffic != nil {
			m.traffic.mu.Lock()
			conns = m.traffic.activeConns
			if n := len(m.traffic.samples); n > 0 {
				downBps = m.traffic.samples[n-1].Down
				upBps = m.traffic.samples[n-1].Up
			}
			m.traffic.mu.Unlock()
		}
	}
	left := 0
	pending := !m.rollbackUntil.IsZero() && time.Now().Before(m.rollbackUntil)
	if pending {
		left = int(time.Until(m.rollbackUntil).Seconds()) + 1
	}

	coreVer := "honk-core v0.1.0-beta.7"
	if m.engine == model.EngineDAE {
		coreVer = "dae version 2026.11.28"
	}
	if !m.mockMode {
		if out, err := exec.Command(m.coreBin, "--version").CombinedOutput(); err == nil {
			if s := firstLine(string(out)); s != "" {
				coreVer = s
			}
		} else {
			coreVer = "未安装"
		}
	}

	return RuntimeStatus{
		Running:          m.running,
		MockMode:         m.mockMode,
		Engine:           m.engine,
		AvailableEngines: DetectAvailableEngines(m.honkBin, m.daeBin, m.mockMode),
		PanelVersion:     PanelVersion,
		CoreVersion:      coreVer,
		Mode:             m.mode,
		UptimeSeconds:    up,
		UploadBps:        upBps,
		DownloadBps:      downBps,
		ActiveConns:      conns,
		ConfigPath:       m.configPath,
		LastAppliedAt:    m.lastApplied,
		RollbackPending:  pending,
		RollbackLeftSec:  left,
	}
}

func firstLine(s string) string {
	for _, ln := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			return t
		}
	}
	return ""
}

func validateConfigCmdFor(engine, coreBin, assetDir, cfgPath string) *exec.Cmd {
	var cmd *exec.Cmd
	if engine == model.EngineDAE {
		cmd = exec.Command(coreBin, "validate", "-c", cfgPath)
	} else {
		cmd = exec.Command(coreBin, "config", "validate", "--config", cfgPath)
	}
	asset := strings.TrimSpace(assetDir)
	if asset == "" {
		asset = "/usr/share/v2ray"
	}
	cmd.Env = append(os.Environ(), "DAE_LOCATION_ASSET="+asset)
	return cmd
}

func (m *Manager) coreDisplayNameLocked() string {
	if m.engine == model.EngineDAE {
		return "dae"
	}
	return "honk-core"
}

func (m *Manager) coreDisplayName() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.coreDisplayNameLocked()
}

func (m *Manager) ValidateOnly(out compiler.RenderOutput) error {
	if m.mockMode {
		m.AppendLog("info", "validator", "预览模式：config.dae 语法校验通过（未改写文件）")
		return nil
	}
	m.mu.Lock()
	cfgPath := m.configPath
	coreBin := m.coreBin
	engine := m.engine
	assetDir := m.assetDir
	name := m.coreDisplayNameLocked()
	m.mu.Unlock()

	dir := filepath.Dir(cfgPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(dir, "config.dae.honkloom.check.*.dae")
	if err != nil {
		return err
	}
	tmpCfg := tmpFile.Name()
	_ = tmpFile.Close()
	if err := os.WriteFile(tmpCfg, []byte(out.ConfigDAE), 0o600); err != nil {
		_ = os.Remove(tmpCfg)
		return err
	}
	defer os.Remove(tmpCfg)
	if _, err := exec.LookPath(coreBin); err == nil {
		cmd := validateConfigCmdFor(engine, coreBin, assetDir, tmpCfg)
		if raw, err := cmd.CombinedOutput(); err != nil {
			m.AppendLog("error", "validator", "配置校验失败: "+strings.TrimSpace(string(raw)))
			return fmt.Errorf("%s 语法校验失败: %s", name, strings.TrimSpace(string(raw)))
		}
	}
	m.AppendLog("info", "validator", name+" 配置语法校验通过")
	return nil
}

// DropMissingUI drops the Doona ui line when Doona is not installed; HonkLoom itself never needs it.
func (m *Manager) DropMissingUI(cfg string) string {
	if st, err := os.Stat(filepath.Join(m.doonaDir, "index.html")); err == nil && st.Mode().IsRegular() {
		return cfg
	}
	return compiler.StripDoonaUI(cfg)
}

// dropMissingUIOnDiskLocked repairs configs written before Doona was removed or by older panels.
func (m *Manager) dropMissingUIOnDiskLocked() error {
	st, err := os.Lstat(m.configPath)
	if err != nil || !st.Mode().IsRegular() {
		return nil
	}
	raw, err := os.ReadFile(m.configPath)
	if err != nil {
		return nil
	}
	cfg := m.DropMissingUI(string(raw))
	if cfg == string(raw) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(m.configPath), "config.dae.honkloom.tmp.*.dae")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(cfg)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), m.configPath)
	}
	if err != nil {
		return err
	}
	m.appendLogLocked("info", "core", "未安装 Doona，已从配置中去掉它的页面目录")
	return nil
}

func (m *Manager) ValidateAndWrite(out compiler.RenderOutput) error {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()
	out.ConfigDAE = m.DropMissingUI(out.ConfigDAE)

	m.mu.Lock()
	cfgPath := m.configPath
	coreBin := m.coreBin
	engine := m.engine
	assetDir := m.assetDir
	name := m.coreDisplayNameLocked()
	m.mu.Unlock()

	dir := filepath.Dir(cfgPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(dir, "config.dae.honkloom.tmp.*.dae")
	if err != nil {
		return err
	}
	tmpCfg := tmpFile.Name()
	_ = tmpFile.Close()

	if err := m.backupReplaced(engine, cfgPath); err != nil {
		_ = os.Remove(tmpCfg)
		return fmt.Errorf("备份原配置失败，未做任何改动: %w", err)
	}

	var restoreSecrets func()
	if engine != model.EngineDAE {
		secretsPath := filepath.Join(dir, "secrets.dae")
		oldSecrets, oldErr := os.ReadFile(secretsPath)
		restoreSecrets = func() {
			if oldErr == nil {
				_ = os.WriteFile(secretsPath, oldSecrets, 0o600)
			} else {
				_ = os.Remove(secretsPath)
			}
		}
		if err := os.WriteFile(secretsPath, []byte(out.SecretsDAE), 0o600); err != nil {
			_ = os.Remove(tmpCfg)
			return err
		}
	} else {
		restoreSecrets = func() {}
	}

	if err := os.WriteFile(tmpCfg, []byte(out.ConfigDAE), 0o600); err != nil {
		_ = os.Remove(tmpCfg)
		restoreSecrets()
		return err
	}
	defer os.Remove(tmpCfg)

	if !m.mockMode {
		if _, err := exec.LookPath(coreBin); err == nil {
			cmd := validateConfigCmdFor(engine, coreBin, assetDir, tmpCfg)
			if raw, err := cmd.CombinedOutput(); err != nil {
				restoreSecrets()
				m.AppendLog("error", "compiler", "配置校验失败: "+strings.TrimSpace(string(raw)))
				return fmt.Errorf("%s 语法校验失败: %s", name, strings.TrimSpace(string(raw)))
			}
		}
	}

	if err := os.Rename(tmpCfg, cfgPath); err != nil {
		restoreSecrets()
		return err
	}
	_ = os.Chmod(cfgPath, 0o600)
	m.recordWritten(cfgPath, configSum([]byte(out.ConfigDAE)))
	m.mu.Lock()
	m.lastApplied = time.Now().Format(time.RFC3339)
	m.mu.Unlock()
	m.AppendLog("info", "compiler", "配置校验通过并已原子写入 "+cfgPath)
	return nil
}

func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mockMode {
		m.running = true
		m.startedAt = time.Now()
		m.logs = append(m.logs, LogEntry{Time: time.Now().Format("15:04:05"), Level: "info", Source: "core", Message: "模拟模式：" + m.coreDisplayNameLocked() + " 已启动"})
		return nil
	}
	if m.engine != model.EngineDAE {
		if err := m.dropMissingUIOnDiskLocked(); err != nil {
			return fmt.Errorf("更新配置失败: %w", err)
		}
	}
	if err := m.runServiceCmdLocked("start"); err != nil {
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
		m.logs = append(m.logs, LogEntry{Time: time.Now().Format("15:04:05"), Level: "info", Source: "core", Message: "模拟模式：" + m.coreDisplayNameLocked() + " 已停止"})
		return nil
	}
	if err := m.runServiceCmdLocked("stop"); err != nil {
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

// Reload hot-reloads the running core when supported, falling back to Restart or Start.
func (m *Manager) Reload() error {
	m.mu.Lock()
	if m.mockMode {
		m.running = true
		m.appendLogLocked("info", "core", "模拟模式："+m.coreDisplayNameLocked()+" 已热重载")
		m.mu.Unlock()
		return nil
	}
	active := m.coreActiveLocked()
	engine := m.engine
	coreBin := m.coreBin
	m.mu.Unlock()

	if !active {
		return m.Start()
	}
	if engine == model.EngineDAE {
		if _, err := os.Stat("/etc/init.d/dae"); err == nil {
			if out, err := exec.Command("/etc/init.d/dae", "hot_reload").CombinedOutput(); err == nil {
				m.AppendLog("info", "core", "dae 已无断流热重载")
				return nil
			} else {
				m.AppendLog("warn", "core", "dae hot_reload 回退为重启: "+strings.TrimSpace(string(out)))
			}
		} else if pidOut, err := exec.Command("pidof", "dae").Output(); err == nil {
			fields := strings.Fields(string(pidOut))
			if len(fields) > 0 {
				if err := exec.Command(coreBin, "reload", fields[0]).Run(); err == nil {
					m.AppendLog("info", "core", "dae 已无断流热重载")
					return nil
				}
			}
		}
		return m.Restart()
	}
	if err := exec.Command(coreBin, "reload").Run(); err == nil {
		m.AppendLog("info", "core", "honk-core 已热重载")
		return nil
	}
	return m.Restart()
}

func (m *Manager) runServiceCmdLocked(action string) error {
	if m.engine == model.EngineDAE {
		return m.runDaeServiceCmdLocked(action)
	}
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
				if m.coreActiveLocked() {
					m.appendLogLocked("info", "core", "honk-core 服务已启动")
					return nil
				}
				time.Sleep(250 * time.Millisecond)
			}
			setOpenWrtHonkUCI(false)
			hint := readRecentSyslog("honk")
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
			for time.Now().Before(deadline) && m.coreActiveLocked() {
				time.Sleep(200 * time.Millisecond)
			}
			m.appendLogLocked("info", "core", "honk-core 服务已停止")
		}
		return nil
	}
	if hasSystemdUnit("honk.service") {
		if out, err := exec.Command("systemctl", action, "honk").CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s honk failed: %s", action, strings.TrimSpace(string(out)))
		}
		return nil
	}
	// No service manager (containers, bare hosts): supervise honk-core ourselves.
	if action == "start" {
		return m.startChildLocked()
	}
	m.stopChildLocked()
	return nil
}

func (m *Manager) runDaeServiceCmdLocked(action string) error {
	if _, err := os.Stat("/etc/init.d/dae"); err == nil {
		if action == "start" {
			setOpenWrtDaeUCI(true, m.configPath)
		}
		if out, err := exec.Command("/etc/init.d/dae", action).CombinedOutput(); err != nil {
			if action == "start" {
				setOpenWrtDaeUCI(false, m.configPath)
			}
			return fmt.Errorf("init.d dae %s failed: %s", action, strings.TrimSpace(string(out)))
		}
		if action == "start" {
			deadline := time.Now().Add(8 * time.Second)
			for time.Now().Before(deadline) {
				if m.coreActiveLocked() {
					m.appendLogLocked("info", "core", "dae 服务已启动")
					return nil
				}
				time.Sleep(250 * time.Millisecond)
			}
			setOpenWrtDaeUCI(false, m.configPath)
			hint := readRecentSyslog("dae")
			if hint != "" {
				m.appendLogLocked("error", "core", "dae 启动失败: "+hint)
				return fmt.Errorf("dae 未能启动：%s", hint)
			}
			m.appendLogLocked("error", "core", "dae 启动超时，进程未运行")
			return fmt.Errorf("dae 未能启动，请检查系统日志或配置")
		}
		if action == "stop" {
			setOpenWrtDaeUCI(false, m.configPath)
			deadline := time.Now().Add(4 * time.Second)
			for time.Now().Before(deadline) && m.coreActiveLocked() {
				time.Sleep(200 * time.Millisecond)
			}
			m.appendLogLocked("info", "core", "dae 服务已停止")
		}
		return nil
	}
	if hasSystemdUnit("dae.service") {
		if out, err := exec.Command("systemctl", action, "dae").CombinedOutput(); err != nil {
			return fmt.Errorf("systemctl %s dae failed: %s", action, strings.TrimSpace(string(out)))
		}
		return nil
	}
	if action == "start" {
		return m.startChildLocked()
	}
	m.stopChildLocked()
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

func setOpenWrtDaeUCI(enabled bool, configPath string) {
	if _, err := exec.LookPath("uci"); err != nil {
		return
	}
	val := "0"
	if enabled {
		val = "1"
	}
	_ = exec.Command("uci", "-q", "set", "dae.config.enabled="+val).Run()
	if strings.TrimSpace(configPath) != "" {
		_ = exec.Command("uci", "-q", "set", "dae.config.config_file="+configPath).Run()
	}
	_ = exec.Command("uci", "-q", "commit", "dae").Run()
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

func readRecentSyslog(keyword string) string {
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
		if strings.Contains(low, keyword) && (strings.Contains(low, "err") || strings.Contains(low, "fail") || strings.Contains(low, "refus")) {
			return strings.TrimSpace(lines[i])
		}
	}
	return ""
}

func hasSystemdUnit(unitFile string) bool {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	for _, dir := range []string{"/etc/systemd/system", "/lib/systemd/system", "/usr/lib/systemd/system"} {
		if _, err := os.Stat(filepath.Join(dir, unitFile)); err == nil {
			return true
		}
	}
	return false
}

// coreActiveLocked reports the real core state; caller holds m.mu.
func (m *Manager) coreActiveLocked() bool {
	if m.engine == model.EngineDAE {
		if _, err := os.Stat("/etc/init.d/dae"); err == nil {
			return exec.Command("/etc/init.d/dae", "running").Run() == nil
		}
		if hasSystemdUnit("dae.service") {
			return exec.Command("systemctl", "is-active", "--quiet", "dae").Run() == nil
		}
		return m.cmd != nil
	}
	if _, err := os.Stat("/etc/init.d/honk"); err == nil {
		return exec.Command("/etc/init.d/honk", "running").Run() == nil
	}
	if hasSystemdUnit("honk.service") {
		return exec.Command("systemctl", "is-active", "--quiet", "honk").Run() == nil
	}
	return m.cmd != nil
}

func (m *Manager) coreActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.coreActiveLocked()
}

type logWriter struct {
	m      *Manager
	level  string
	buffer []byte
}

// Write never takes m.mu: stopChildLocked waits for exit while holding it.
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

// startChildLocked runs the core binary directly; caller holds m.mu.
func (m *Manager) startChildLocked() error {
	if m.cmd != nil {
		return nil
	}
	var cmd *exec.Cmd
	if m.engine == model.EngineDAE {
		cmd = exec.Command(m.coreBin, "run", "--config", m.configPath, "--disable-timestamp")
	} else {
		cmd = exec.Command(m.coreBin, "--config", m.configPath, "--disable-timestamp")
	}
	cmd.Env = append(os.Environ(), "DAE_LOCATION_ASSET="+m.assetDir)
	cmd.Stdout = &logWriter{m: m, level: "info"}
	cmd.Stderr = &logWriter{m: m, level: "warn"}
	name := m.coreDisplayNameLocked()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 %s 失败: %w", name, err)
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
			m.AppendLog("warn", "core", name+" 已退出: "+err.Error())
		}
	}()
	return nil
}

// stopChildLocked terminates the supervised core; caller holds m.mu.
func (m *Manager) stopChildLocked() {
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

// SwitchMode changes runtime routing mode (rule / global / direct).
// For Honk, switches via Clash API; for dae, caller re-renders and reloads.
func (m *Manager) SwitchMode(mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "rule" && mode != "global" && mode != "direct" {
		return fmt.Errorf("unsupported mode: %s", mode)
	}
	m.mu.Lock()
	m.mode = mode
	mock := m.mockMode
	engine := m.engine
	listen := m.clashListen
	secret := m.clashSecret
	m.mu.Unlock()
	m.AppendLog("info", "runtime", "已切换代理模式为 "+strings.ToUpper(mode))
	if mock || engine == model.EngineDAE || listen == "" {
		return nil
	}
	payload, _ := json.Marshal(map[string]string{"mode": mode})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPatch, "http://"+listen+"/configs", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("clash API 切换模式失败（HTTP %d）", resp.StatusCode)
	}
	return nil
}

// SelectProxy hot-switches a selector group's active node via Honk's Clash API without dropping connections.
// For dae, caller re-renders and hot-reloads via Reload().
func (m *Manager) SelectProxy(groupName, nodeName string) error {
	m.mu.Lock()
	mock := m.mockMode
	engine := m.engine
	listen := m.clashListen
	secret := m.clashSecret
	m.mu.Unlock()
	m.AppendLog("info", "runtime", fmt.Sprintf("策略组 [%s] 切换出口 → %s", groupName, nodeName))
	if mock || engine == model.EngineDAE || listen == "" {
		return nil
	}
	payload, _ := json.Marshal(map[string]string{"name": nodeName})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPut, fmt.Sprintf("http://%s/proxies/%s", listen, url.PathEscape(groupName)), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("clash API 切换出口失败（HTTP %d）", resp.StatusCode)
	}
	return nil
}

// ArmRollback starts a dead-man's switch timer; if the browser does not confirm within seconds, onExpire restores previous config.
func (m *Manager) ArmRollback(seconds int, onExpire func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rollbackGen++
	gen := m.rollbackGen
	if m.rollbackTimer != nil {
		m.rollbackTimer.Stop()
		m.rollbackTimer = nil
	}
	if seconds <= 0 {
		m.rollbackUntil = time.Time{}
		return
	}
	m.rollbackUntil = time.Now().Add(time.Duration(seconds) * time.Second)
	m.rollbackTimer = time.AfterFunc(time.Duration(seconds)*time.Second, func() {
		m.mu.Lock()
		if m.rollbackGen != gen {
			m.mu.Unlock()
			return
		}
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
	m.rollbackGen++
	if m.rollbackTimer != nil {
		m.rollbackTimer.Stop()
		m.rollbackTimer = nil
	}
	if !m.rollbackUntil.IsZero() {
		m.rollbackUntil = time.Time{}
		m.logs = append(m.logs, LogEntry{Time: time.Now().Format("15:04:05"), Level: "info", Source: "rollback", Message: "已确认网络连通正常，解除自动回滚保护"})
	}
}
