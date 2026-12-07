package daemon

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"honkloom/internal/model"
)

type ComponentUpdate struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Installed    string `json:"installed"`
	Latest       string `json:"latest"`
	HasUpdate    bool   `json:"hasUpdate"`
	Active       bool   `json:"active,omitempty"`
	InstalledBin bool   `json:"installedBin,omitempty"`
	CanUpgrade   bool   `json:"canUpgrade"`
	UpgradeVia   string `json:"upgradeVia,omitempty"` // apk | opkg | deb | binary
	ReleaseURL   string `json:"releaseUrl"`
	ChannelNote  string `json:"channelNote"`
}

type UpdateCheckReport struct {
	CheckedAt string            `json:"checkedAt"`
	Platform  string            `json:"platform"`
	Panel     ComponentUpdate   `json:"panel"`
	Core      ComponentUpdate   `json:"core"`
	Cores     []ComponentUpdate `json:"cores"`
}

type UpgradeResult struct {
	OK         bool   `json:"ok"`
	Target     string `json:"target"`
	Restarting bool   `json:"restarting"`
	Message    string `json:"message"`
	Output     string `json:"output,omitempty"`
}

func detectUpdatePlatform(mock bool) string {
	if mock || runtime.GOOS != "linux" {
		return "mock"
	}
	if fileReadable("/etc/openwrt_release") {
		if _, err := exec.LookPath("apk"); err == nil {
			return "openwrt-apk"
		}
		if _, err := exec.LookPath("opkg"); err == nil {
			return "openwrt-opkg"
		}
	}
	if _, err := exec.LookPath("dpkg"); err == nil {
		return "debian"
	}
	return "linux"
}

func (m *Manager) CheckUpdates(ctx context.Context) UpdateCheckReport {
	return m.CheckUpdatesWithRefresh(ctx, false)
}

func (m *Manager) CheckUpdatesWithRefresh(ctx context.Context, refreshFeed bool) UpdateCheckReport {
	st := m.Status()
	now := time.Now().Format("2006-01-02 15:04")
	platform := detectUpdatePlatform(m.mockMode)

	m.mu.Lock()
	honkBin := m.honkBin
	daeBin := m.daeBin
	m.mu.Unlock()

	panelVia := "binary"
	panelNote := "支持 SHA-256 校验在线自更新"
	switch platform {
	case "openwrt-apk":
		panelVia = "apk"
		panelNote = "OpenWrt 25.12 · 支持 R2 软件源在线升级"
	case "openwrt-opkg":
		panelVia = "opkg"
		panelNote = "OpenWrt 24.10 · 支持 R2 软件源在线升级"
	case "debian":
		panelVia = "deb"
		panelNote = "Debian / Ubuntu · 支持 SHA-256 校验 .deb 在线升级"
	}

	panel := ComponentUpdate{
		ID:          "panel",
		Name:        "HonkLoom",
		Installed:   st.PanelVersion,
		Latest:      st.PanelVersion,
		HasUpdate:   false,
		CanUpgrade:  true,
		UpgradeVia:  panelVia,
		ReleaseURL:  "https://github.com/" + DefaultUpdateRepo + "/releases",
		ChannelNote: panelNote,
	}

	avail := map[string]bool{}
	for _, e := range st.AvailableEngines {
		avail[e] = true
	}
	if !avail[st.Engine] {
		avail[st.Engine] = true
	}

	coreCanUpgrade := platform == "openwrt-apk" || platform == "openwrt-opkg"
	coreVia := ""
	if platform == "openwrt-apk" {
		coreVia = "apk"
	} else if platform == "openwrt-opkg" {
		coreVia = "opkg"
	}

	var cores []ComponentUpdate
	if avail[model.EngineHonk] {
		ver := queryBinaryVersion(honkBin, "honk-core v0.1.0-beta.7", m.mockMode)
		note := "Linux 6.12+ 官方通道（6.6 兼容核由发行版包提供）"
		if coreCanUpgrade {
			note = "openwrt-honk · 支持 R2 软件源在线升级"
		}
		cores = append(cores, ComponentUpdate{
			ID:           model.EngineHonk,
			Name:         "honk-core",
			Installed:    ver,
			Latest:       ver,
			Active:       st.Engine == model.EngineHonk,
			InstalledBin: true,
			CanUpgrade:   coreCanUpgrade,
			UpgradeVia:   coreVia,
			ReleaseURL:   "https://github.com/kenzok8/openwrt-honk/releases",
			ChannelNote:  note,
		})
	}
	if avail[model.EngineDAE] {
		ver := queryBinaryVersion(daeBin, "dae version 2026.11.28", m.mockMode)
		note := "daeuniverse/dae（支持 Linux 5.17+ / 6.6 / 6.12）"
		if coreCanUpgrade {
			note = "openwrt-daede · 支持 R2 软件源在线升级"
		}
		cores = append(cores, ComponentUpdate{
			ID:           model.EngineDAE,
			Name:         "dae",
			Installed:    ver,
			Latest:       ver,
			Active:       st.Engine == model.EngineDAE,
			InstalledBin: true,
			CanUpgrade:   coreCanUpgrade,
			UpgradeVia:   coreVia,
			ReleaseURL:   "https://github.com/kenzok8/openwrt-daede/releases",
			ChannelNote:  note,
		})
	}

	if m.mockMode {
		activeCore := pickActiveCore(cores, st.Engine)
		return UpdateCheckReport{CheckedAt: now, Platform: platform, Panel: panel, Core: activeCore, Cores: cores}
	}

	if refreshFeed && coreCanUpgrade {
		refreshOpenWrtFeed(ctx, platform)
	}

	// Query local OpenWrt package manager first so versions match actual R2 feed packages.
	feedFound := map[string]bool{}
	if coreCanUpgrade {
		if _, cand := queryOpenWrtPkgVersions(platform, "honkloom"); cand != "" {
			panel.Latest = "v" + stripOpenWrtRelease(cand)
			panel.HasUpdate = comparePkgVersions(panel.Installed, panel.Latest) < 0
			feedFound["panel"] = true
		}
		for i := range cores {
			pkg := "honk"
			if cores[i].ID == model.EngineDAE {
				pkg = "dae"
			}
			if inst, cand := queryOpenWrtPkgVersions(platform, pkg); inst != "" || cand != "" {
				if inst != "" {
					cores[i].Installed = inst
					cores[i].Latest = inst
				}
				if cand != "" {
					cores[i].Latest = cand
					cores[i].HasUpdate = inst != "" && comparePkgVersions(inst, cand) < 0
					feedFound[cores[i].ID] = true
				}
			}
		}
	}

	// Concurrently query GitHub Releases only for items not already resolved from local R2 feed.
	var wg sync.WaitGroup
	var mu sync.Mutex
	checkGH := func(repo string, apply func(tag, url string)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tag, u := fetchLatestGitHubTag(ctx, repo)
			if tag != "" {
				mu.Lock()
				apply(tag, u)
				mu.Unlock()
			}
		}()
	}

	if !feedFound["panel"] {
		checkGH(DefaultUpdateRepo, func(tag, u string) {
			panel.Latest = tag
			if u != "" {
				panel.ReleaseURL = u
			}
			panel.HasUpdate = normalizeTag(tag) != normalizeTag(panel.Installed)
		})
	}
	for i := range cores {
		idx := i
		if feedFound[cores[idx].ID] {
			continue
		}
		repo := "daeuniverse/honk"
		if cores[idx].ID == model.EngineDAE {
			if coreCanUpgrade {
				repo = "kenzok8/openwrt-daede"
			} else {
				repo = "daeuniverse/dae"
			}
		} else if coreCanUpgrade {
			repo = "kenzok8/openwrt-honk"
		}
		checkGH(repo, func(tag, u string) {
			cores[idx].Latest = tag
			if u != "" {
				cores[idx].ReleaseURL = u
			}
			cores[idx].HasUpdate = !strings.Contains(normalizeTag(cores[idx].Installed), normalizeTag(tag))
		})
	}
	wg.Wait()

	activeCore := pickActiveCore(cores, st.Engine)
	return UpdateCheckReport{
		CheckedAt: now,
		Platform:  platform,
		Panel:     panel,
		Core:      activeCore,
		Cores:     cores,
	}
}

func pickActiveCore(cores []ComponentUpdate, activeEngine string) ComponentUpdate {
	for _, c := range cores {
		if c.ID == activeEngine {
			return c
		}
	}
	if len(cores) > 0 {
		return cores[0]
	}
	return ComponentUpdate{ID: activeEngine, Name: activeEngine, Installed: "未安装", Latest: "-"}
}

func queryBinaryVersion(bin, mockVal string, mock bool) string {
	if mock {
		return mockVal
	}
	if strings.TrimSpace(bin) == "" {
		return "未安装"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return "未安装"
	}
	out, err := exec.Command(bin, "--version").CombinedOutput()
	if err != nil {
		return filepath.Base(bin)
	}
	if line := firstLine(string(out)); line != "" {
		return line
	}
	return filepath.Base(bin)
}

func fetchLatestGitHubTag(ctx context.Context, repo string) (string, string) {
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo), nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("User-Agent", "HonkLoom/"+PanelVersion)
	resp, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
	if err != nil {
		return "", ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", ""
	}
	var body struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", ""
	}
	return strings.TrimSpace(body.TagName), strings.TrimSpace(body.HTMLURL)
}

var feedRefreshMu sync.Mutex

func refreshOpenWrtFeed(ctx context.Context, platform string) {
	feedRefreshMu.Lock()
	defer feedRefreshMu.Unlock()
	// Allow enough time for opkg/apk to finish both Packages and Packages.sig;
	// killing opkg mid-download leaves a new list paired with an old .sig.
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	switch platform {
	case "openwrt-apk":
		_ = exec.CommandContext(cctx, "apk", "update").Run()
	case "openwrt-opkg":
		_ = exec.CommandContext(cctx, "opkg", "update").Run()
	}
}

func queryOpenWrtPkgVersions(platform, pkg string) (installed, candidate string) {
	switch platform {
	case "openwrt-apk":
		out, err := exec.Command("apk", "policy", pkg).CombinedOutput()
		if err != nil {
			return "", ""
		}
		return parseApkPolicy(string(out))
	case "openwrt-opkg":
		if out, err := exec.Command("opkg", "list-installed", pkg).Output(); err == nil {
			installed = parseOpkgVersionLine(string(out), pkg)
		}
		if out, err := exec.Command("opkg", "list", pkg).Output(); err == nil {
			candidate = parseOpkgVersionLine(string(out), pkg)
		}
		return installed, candidate
	default:
		return "", ""
	}
}

func parseApkPolicy(output string) (installed, candidate string) {
	var curVer string
	for _, raw := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(raw, "  ") && !strings.HasPrefix(raw, "    ") {
			v := strings.TrimSuffix(strings.TrimSpace(raw), ":")
			if v != "" {
				curVer = v
			}
			continue
		}
		if strings.HasPrefix(raw, "    ") && curVer != "" {
			src := strings.TrimSpace(raw)
			if strings.Contains(src, "lib/apk/db/installed") {
				installed = curVer
			} else if src != "" {
				if candidate == "" || comparePkgVersions(candidate, curVer) < 0 {
					candidate = curVer
				}
			}
		}
	}
	return installed, candidate
}

func parseOpkgVersionLine(output, pkg string) string {
	best := ""
	prefix := pkg + " - "
	for _, raw := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, prefix))
		if idx := strings.Index(rest, " - "); idx > 0 {
			rest = strings.TrimSpace(rest[:idx])
		}
		if rest != "" && (best == "" || comparePkgVersions(best, rest) < 0) {
			best = rest
		}
	}
	return best
}

func stripOpenWrtRelease(v string) string {
	v = strings.TrimSpace(v)
	if idx := strings.LastIndex(v, "-r"); idx > 0 {
		return v[:idx]
	}
	return v
}

func comparePkgVersions(a, b string) int {
	a, b = normalizeTag(a), normalizeTag(b)
	if a == b {
		return 0
	}
	pa := splitVersionTokens(a)
	pb := splitVersionTokens(b)
	n := max(len(pa), len(pb))
	for i := 0; i < n; i++ {
		var sa, sb string
		if i < len(pa) {
			sa = pa[i]
		}
		if i < len(pb) {
			sb = pb[i]
		}
		if sa == sb {
			continue
		}
		na, oka := parseSimpleUint(sa)
		nb, okb := parseSimpleUint(sb)
		if oka && okb {
			if na < nb {
				return -1
			}
			if na > nb {
				return 1
			}
			continue
		}
		if sa < sb {
			return -1
		}
		return 1
	}
	return 0
}

func splitVersionTokens(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool {
		return r == '.' || r == '-' || r == '_'
	})
}

func parseSimpleUint(s string) (uint64, bool) {
	if s == "" {
		return 0, false
	}
	s = strings.TrimPrefix(s, "r")
	if s == "" {
		return 0, false
	}
	var n uint64
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + uint64(r-'0')
	}
	return n, true
}

func (m *Manager) UpgradeComponent(ctx context.Context, target string) (UpgradeResult, error) {
	target = strings.ToLower(strings.TrimSpace(target))
	if target == "" {
		target = "panel"
	}
	switch target {
	case "panel", "honk", "dae":
	default:
		return UpgradeResult{}, fmt.Errorf("不支持的升级目标：%s", target)
	}

	if m.mockMode {
		m.AppendLog("info", "updater", fmt.Sprintf("预览模式：模拟在线升级 %s 完成", target))
		return UpgradeResult{
			OK:         true,
			Target:     target,
			Restarting: false,
			Message:    fmt.Sprintf("预览模式：%s 已完成模拟升级", target),
		}, nil
	}

	platform := detectUpdatePlatform(false)
	switch platform {
	case "openwrt-apk", "openwrt-opkg":
		return m.upgradeOpenWrt(ctx, platform, target)
	case "debian", "linux":
		if target != "panel" {
			return UpgradeResult{}, fmt.Errorf("当前平台请通过系统包管理器升级 %s 内核", target)
		}
		return m.upgradeLinuxPanel(ctx, platform)
	default:
		return UpgradeResult{}, fmt.Errorf("当前平台不支持在线升级")
	}
}

func (m *Manager) upgradeOpenWrt(ctx context.Context, platform, target string) (UpgradeResult, error) {
	pkg := "honkloom"
	switch target {
	case "honk":
		pkg = "honk"
	case "dae":
		pkg = "dae"
	}

	refreshOpenWrtFeed(ctx, platform)
	inst, cand := queryOpenWrtPkgVersions(platform, pkg)

	// If feed has this package, upgrade directly from the configured R2 software feed.
	if cand != "" {
		if inst != "" && comparePkgVersions(inst, cand) >= 0 {
			return UpgradeResult{
				OK:      true,
				Target:  target,
				Message: fmt.Sprintf("%s 已是更新源最新版本（%s）", pkg, inst),
			}, nil
		}
		if target == "panel" {
			if !safePkgVerRe.MatchString(cand) {
				return UpgradeResult{}, fmt.Errorf("软件源返回异常版本号：%q", cand)
			}
			var err error
			if platform == "openwrt-apk" {
				err = startDetachedShell(`sleep 1; apk add --upgrade "honkloom=$1" >/tmp/honkloom-upgrade.log 2>&1; /etc/init.d/honkloom restart >>/tmp/honkloom-upgrade.log 2>&1`, cand)
			} else {
				err = startDetachedShell(`sleep 1; opkg upgrade honkloom >/tmp/honkloom-upgrade.log 2>&1; /etc/init.d/honkloom restart >>/tmp/honkloom-upgrade.log 2>&1`)
			}
			if err != nil {
				return UpgradeResult{}, err
			}
			m.AppendLog("info", "updater", fmt.Sprintf("已通过软件源触发 honkloom 升级（%s → %s）", inst, cand))
			return UpgradeResult{
				OK:         true,
				Target:     target,
				Restarting: true,
				Message:    fmt.Sprintf("正在通过软件源升级 HonkLoom（%s → %s），数秒后自动重启", inst, cand),
			}, nil
		}

		// Core package upgrade runs synchronously.
		wasActiveCore := m.Engine() == target && m.Status().Running
		cctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		var cmd *exec.Cmd
		if platform == "openwrt-apk" {
			cmd = exec.CommandContext(cctx, "apk", "add", "--upgrade", pkg+"="+cand)
		} else {
			cmd = exec.CommandContext(cctx, "opkg", "upgrade", pkg)
		}
		raw, err := cmd.CombinedOutput()
		afterInst, _ := queryOpenWrtPkgVersions(platform, pkg)
		upgraded := afterInst != "" && comparePkgVersions(afterInst, cand) >= 0
		if err != nil && !upgraded {
			msg := strings.TrimSpace(string(raw))
			if msg == "" {
				msg = err.Error()
			}
			m.AppendLog("error", "updater", fmt.Sprintf("升级 %s 失败: %s", pkg, msg))
			return UpgradeResult{}, fmt.Errorf("升级 %s 失败: %s", pkg, msg)
		}
		if wasActiveCore {
			_ = m.Restart()
		}
		finalVer := cand
		if afterInst != "" {
			finalVer = afterInst
		}
		m.AppendLog("info", "updater", fmt.Sprintf("已通过软件源升级 %s（%s → %s）", pkg, inst, finalVer))
		return UpgradeResult{
			OK:      true,
			Target:  target,
			Message: fmt.Sprintf("%s 已升级至 %s", pkg, finalVer),
			Output:  strings.TrimSpace(string(raw)),
		}, nil
	}

	if target != "panel" {
		return UpgradeResult{}, fmt.Errorf("本地软件源未找到 %s，请先配置 R2 更新源后再在线升级", pkg)
	}
	// Fallback for OpenWrt devices without R2 feed configured: download verified .apk/.ipk from GitHub Releases.
	return m.upgradePanelFromRelease(ctx, platform)
}

func (m *Manager) upgradeLinuxPanel(ctx context.Context, platform string) (UpgradeResult, error) {
	return m.upgradePanelFromRelease(ctx, platform)
}

func (m *Manager) upgradePanelFromRelease(ctx context.Context, platform string) (UpgradeResult, error) {
	baseURL := fmt.Sprintf("https://github.com/%s/releases/latest/download", DefaultUpdateRepo)
	tmpDir, err := os.MkdirTemp("", "honkloom-upgrade-*")
	if err != nil {
		return UpgradeResult{}, err
	}
	sumsPath := filepath.Join(tmpDir, "SHA256SUMS")
	if _, err := fetchURLWithFallback(ctx, baseURL+"/SHA256SUMS", sumsPath); err != nil {
		_ = os.RemoveAll(tmpDir)
		return UpgradeResult{}, fmt.Errorf("下载 SHA256SUMS 失败: %w", err)
	}
	sumsBytes, err := os.ReadFile(sumsPath)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return UpgradeResult{}, err
	}

	assetName, expectedHash, mode := selectReleaseAsset(string(sumsBytes), platform, runtime.GOARCH)
	if assetName == "" || expectedHash == "" {
		_ = os.RemoveAll(tmpDir)
		return UpgradeResult{}, fmt.Errorf("未在最新版本中找到匹配当前平台（%s/%s）的安装包", platform, runtime.GOARCH)
	}

	assetPath := filepath.Join(tmpDir, assetName)
	if _, err := fetchURLWithFallback(ctx, baseURL+"/"+assetName, assetPath); err != nil {
		_ = os.RemoveAll(tmpDir)
		return UpgradeResult{}, fmt.Errorf("下载 %s 失败: %w", assetName, err)
	}
	if err := verifyFileSHA256(assetPath, expectedHash); err != nil {
		_ = os.RemoveAll(tmpDir)
		return UpgradeResult{}, err
	}

	var script string
	var scriptArgs []string
	switch mode {
	case "apk":
		script = `sleep 1; apk add --allow-untrusted "$1" >/tmp/honkloom-upgrade.log 2>&1; rm -rf "$2"; /etc/init.d/honkloom restart >>/tmp/honkloom-upgrade.log 2>&1`
		scriptArgs = []string{assetPath, tmpDir}
	case "ipk":
		script = `sleep 1; opkg install --force-reinstall "$1" >/tmp/honkloom-upgrade.log 2>&1; rm -rf "$2"; /etc/init.d/honkloom restart >>/tmp/honkloom-upgrade.log 2>&1`
		scriptArgs = []string{assetPath, tmpDir}
	case "deb":
		script = `sleep 1; dpkg -i "$1" >/tmp/honkloom-upgrade.log 2>&1; rm -rf "$2"; systemctl restart honkloom >>/tmp/honkloom-upgrade.log 2>&1 || true`
		scriptArgs = []string{assetPath, tmpDir}
	case "tar":
		binPath, err := extractHonkloomFromTarGz(assetPath, tmpDir)
		if err != nil {
			_ = os.RemoveAll(tmpDir)
			return UpgradeResult{}, err
		}
		targetBin, err := os.Executable()
		if err != nil || strings.TrimSpace(targetBin) == "" {
			targetBin = "/usr/bin/honkloom"
		}
		stagedBin := filepath.Join(filepath.Dir(targetBin), ".honkloom.upgrade.tmp")
		script = `sleep 1; cp "$1" "$2" >/tmp/honkloom-upgrade.log 2>&1 && chmod 0755 "$2" && mv -f "$2" "$3" >>/tmp/honkloom-upgrade.log 2>&1; rm -rf "$4"; (systemctl restart honkloom || /etc/init.d/honkloom restart) >>/tmp/honkloom-upgrade.log 2>&1 || true`
		scriptArgs = []string{binPath, stagedBin, targetBin, tmpDir}
	default:
		_ = os.RemoveAll(tmpDir)
		return UpgradeResult{}, fmt.Errorf("不支持的安装包类型：%s", mode)
	}

	if err := startDetachedShell(script, scriptArgs...); err != nil {
		_ = os.RemoveAll(tmpDir)
		return UpgradeResult{}, err
	}
	m.AppendLog("info", "updater", fmt.Sprintf("SHA-256 校验通过（%s），正在在线升级并重启面板", assetName))
	return UpgradeResult{
		OK:         true,
		Target:     "panel",
		Restarting: true,
		Message:    fmt.Sprintf("已校验 %s，正在升级并重启面板（约 3~5 秒）", assetName),
	}, nil
}

var (
	safeAssetNameRe = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)
	safePkgVerRe    = regexp.MustCompile(`^[A-Za-z0-9._+~:-]+$`)
)

func selectReleaseAsset(sumsText, platform, goarch string) (name, hash, mode string) {
	entries := map[string]string{}
	for _, raw := range strings.Split(strings.ReplaceAll(sumsText, "\r\n", "\n"), "\n") {
		fields := strings.Fields(raw)
		if len(fields) >= 2 {
			fn := strings.TrimPrefix(fields[1], "*")
			if filepath.Base(fn) != fn || !safeAssetNameRe.MatchString(fn) || strings.Contains(fn, "..") {
				continue
			}
			entries[fn] = strings.ToLower(fields[0])
		}
	}
	owrtArch := ""
	switch goarch {
	case "amd64":
		owrtArch = "x86_64"
	case "arm64":
		owrtArch = "aarch64_generic"
	}
	findMatch := func(prefix, suffix string) (string, string) {
		for f, h := range entries {
			if strings.HasPrefix(f, prefix) && strings.HasSuffix(f, suffix) {
				return f, h
			}
		}
		return "", ""
	}
	switch platform {
	case "openwrt-apk":
		if owrtArch != "" {
			if f, h := findMatch("honkloom_", "_openwrt-25.12_"+owrtArch+".apk"); f != "" {
				return f, h, "apk"
			}
		}
	case "openwrt-opkg":
		if owrtArch != "" {
			if f, h := findMatch("honkloom_", "_openwrt-24.10_"+owrtArch+".ipk"); f != "" {
				return f, h, "ipk"
			}
		}
	case "debian":
		if f, h := findMatch("honkloom_", "_"+goarch+".deb"); f != "" {
			return f, h, "deb"
		}
	}
	if f, h := findMatch("honkloom_", "_linux_"+goarch+".tar.gz"); f != "" {
		return f, h, "tar"
	}
	return "", "", ""
}

func fetchURLWithFallback(ctx context.Context, rawURL, dstPath string) (int64, error) {
	return fetchGeoToFile(ctx, rawURL, dstPath)
}

func verifyFileSHA256(path, expectedHex string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, strings.TrimSpace(expectedHex)) {
		return fmt.Errorf("SHA-256 校验失败（期望 %s，实际 %s）", expectedHex, got)
	}
	return nil
}

func extractHonkloomFromTarGz(tgzPath, dstDir string) (string, error) {
	f, err := os.Open(tgzPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if hdr.Typeflag == tar.TypeReg && filepath.Base(hdr.Name) == "honkloom" {
			outPath := filepath.Join(dstDir, "honkloom.new")
			out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
			if err != nil {
				return "", err
			}
			if _, err := io.Copy(out, io.LimitReader(tr, 64<<20)); err != nil {
				_ = out.Close()
				return "", err
			}
			_ = out.Close()
			return outPath, nil
		}
	}
	return "", fmt.Errorf("压缩包中未找到 honkloom 二进制文件")
}

func startDetachedShell(script string, args ...string) error {
	argv := make([]string, 0, len(args)+3)
	argv = append(argv, "-c", script, "_")
	argv = append(argv, args...)
	cmd := exec.Command("sh", argv...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

func normalizeTag(s string) string {
	return strings.TrimPrefix(strings.TrimSpace(s), "v")
}
