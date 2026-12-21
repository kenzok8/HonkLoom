package daemon

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"honkloom/internal/model"
)

type GeoFileStatus struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Exists    bool   `json:"exists"`
	SizeBytes int64  `json:"sizeBytes"`
	UpdatedAt string `json:"updatedAt"`
}

type GeoStatus struct {
	Dir     string        `json:"dir"`
	Preset  string        `json:"preset"`
	GeoIP   GeoFileStatus `json:"geoip"`
	GeoSite GeoFileStatus `json:"geosite"`
}

func GeoPresetURLs(cfg model.GeoDataConfig) (string, string) {
	switch strings.ToLower(strings.TrimSpace(cfg.Preset)) {
	case "v2fly":
		return "https://github.com/v2fly/geoip/releases/latest/download/geoip.dat",
			"https://github.com/v2fly/domain-list-community/releases/latest/download/dlc.dat"
	case "custom":
		return strings.TrimSpace(cfg.GeoIPURL), strings.TrimSpace(cfg.GeoSiteURL)
	default:
		return "https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geoip.dat",
			"https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geosite.dat"
	}
}

func (m *Manager) geoAssetDir() string {
	m.mu.Lock()
	dir := strings.TrimSpace(m.assetDir)
	m.mu.Unlock()
	if dir != "" {
		return dir
	}
	return "/usr/share/v2ray"
}

func (m *Manager) GeoDataStatus(cfg model.GeoDataConfig) GeoStatus {
	dir := m.geoAssetDir()
	if m.mockMode {
		now := time.Now().Format("2006-01-02 15:04")
		if cfg.LastUpdatedAt != "" {
			if t, err := time.Parse(time.RFC3339, cfg.LastUpdatedAt); err == nil {
				now = t.Local().Format("2006-01-02 15:04")
			}
		}
		return GeoStatus{
			Dir:    dir,
			Preset: cfg.Preset,
			GeoIP: GeoFileStatus{
				Name: "geoip.dat", Path: filepath.Join(dir, "geoip.dat"),
				Exists: true, SizeBytes: 15_900_000, UpdatedAt: now,
			},
			GeoSite: GeoFileStatus{
				Name: "geosite.dat", Path: filepath.Join(dir, "geosite.dat"),
				Exists: true, SizeBytes: 11_050_000, UpdatedAt: now,
			},
		}
	}
	statFile := func(name string) GeoFileStatus {
		p := filepath.Join(dir, name)
		st, err := os.Stat(p)
		if err != nil {
			return GeoFileStatus{Name: name, Path: p, Exists: false}
		}
		return GeoFileStatus{
			Name: name, Path: p, Exists: true,
			SizeBytes: st.Size(),
			UpdatedAt: st.ModTime().Format("2006-01-02 15:04"),
		}
	}
	return GeoStatus{
		Dir:     dir,
		Preset:  cfg.Preset,
		GeoIP:   statFile("geoip.dat"),
		GeoSite: statFile("geosite.dat"),
	}
}

func acquireSharedGeoLock(kind string) (func(), error) {
	lockPath := filepath.Join("/tmp", fmt.Sprintf("openwrt-geodata.%s.lock", kind))
	if st, err := os.Stat(lockPath); err == nil {
		if time.Since(st.ModTime()) < 5*time.Minute {
			return nil, fmt.Errorf("%s 正在由其他组件更新中，请稍后再试", kind)
		}
		_ = os.Remove(lockPath)
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("%s 正在由其他组件更新中，请稍后再试", kind)
	}
	_, _ = f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
	_ = f.Close()
	return func() { _ = os.Remove(lockPath) }, nil
}

func fetchGeoToFile(ctx context.Context, rawURL, tmp string) (int64, error) {
	tryFetch := func(u string) (int64, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return 0, err
		}
		resp, err := (&http.Client{Timeout: 120 * time.Second}).Do(req)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return 0, err
		}
		const maxGeoBytes = 80 << 20
		n, copyErr := io.Copy(f, io.LimitReader(resp.Body, maxGeoBytes+1))
		_ = f.Close()
		if copyErr != nil {
			return n, copyErr
		}
		if n > maxGeoBytes {
			_ = os.Remove(tmp)
			return n, fmt.Errorf("文件超过 80 MB 安全上限")
		}
		return n, nil
	}
	n, err := tryFetch(rawURL)
	if err != nil && strings.HasPrefix(rawURL, "https://github.com/") {
		n, err = tryFetch("https://gh-proxy.com/" + rawURL)
	}
	return n, err
}

func validGeoDatFile(path string, size int64) bool {
	if size < 64*1024 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var head [1]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return false
	}
	return head[0] == 0x0a
}

func (m *Manager) reloadAfterGeoUpdate() {
	if m.coreActive() {
		if err := m.Reload(); err == nil {
			m.AppendLog("info", "geodata", "已热重载 "+m.coreDisplayName()+"，新 Geo 数据生效")
			return
		}
		_ = m.Restart()
	}
	// If the other eBPF core is running on the same OpenWrt box, hot-reload it too.
	if err := exec.Command("/bin/pidof", "daed").Run(); err == nil {
		_ = exec.Command("/etc/init.d/daed", "reload").Run()
	} else if m.Engine() != model.EngineDAE {
		if err := exec.Command("/bin/pidof", "dae").Run(); err == nil {
			_ = exec.Command("/etc/init.d/dae", "hot_reload").Run()
		}
	} else if err := exec.Command("/bin/pidof", "honk-core").Run(); err == nil {
		_ = exec.Command("/usr/bin/honk-core", "reload").Run()
	}
}

func (m *Manager) UpdateGeoData(ctx context.Context, cfg model.GeoDataConfig, target string) error {
	target = strings.ToLower(strings.TrimSpace(target))
	if target == "" {
		target = "all"
	}
	if m.mockMode {
		m.AppendLog("info", "geodata", fmt.Sprintf("预览模式：已模拟更新 %s（来源：%s）", target, cfg.Preset))
		return nil
	}
	geoipURL, geositeURL := GeoPresetURLs(cfg)
	dir := m.geoAssetDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	download := func(kind, rawURL, dstName string) error {
		if rawURL == "" {
			return fmt.Errorf("未配置 %s 下载地址", dstName)
		}
		unlock, err := acquireSharedGeoLock(kind)
		if err != nil {
			return err
		}
		defer unlock()

		tmp := filepath.Join(dir, fmt.Sprintf("%s.honkloom-%d.tmp", dstName, os.Getpid()))
		n, err := fetchGeoToFile(ctx, rawURL, tmp)
		if err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("下载 %s 失败: %w", dstName, err)
		}
		if !validGeoDatFile(tmp, n) {
			_ = os.Remove(tmp)
			return fmt.Errorf("%s 文件格式无效或下载不完整", dstName)
		}
		_ = os.Chmod(tmp, 0o644)
		if err := os.Rename(tmp, filepath.Join(dir, dstName)); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		return nil
	}
	if target == "geoip" || target == "all" {
		if err := download("geoip", geoipURL, "geoip.dat"); err != nil {
			return err
		}
	}
	if target == "geosite" || target == "all" {
		if err := download("geosite", geositeURL, "geosite.dat"); err != nil {
			return err
		}
	}
	m.AppendLog("info", "geodata", fmt.Sprintf("Geo 数据库 (%s) 已更新至 %s", target, dir))
	m.reloadAfterGeoUpdate()
	return nil
}
