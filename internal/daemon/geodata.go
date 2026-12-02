package daemon

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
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

func (m *Manager) GeoDataStatus(cfg model.GeoDataConfig) GeoStatus {
	dir := "/usr/share/v2ray"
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
	dir := "/usr/share/v2ray"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	download := func(rawURL, dstName string) error {
		if rawURL == "" {
			return fmt.Errorf("未配置 %s 下载地址", dstName)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("下载 %s 失败: HTTP %d", dstName, resp.StatusCode)
		}
		tmp := filepath.Join(dir, dstName+".honkloom.tmp")
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		n, copyErr := io.Copy(f, io.LimitReader(resp.Body, 80<<20))
		_ = f.Close()
		if copyErr != nil || n < 64*1024 {
			_ = os.Remove(tmp)
			return fmt.Errorf("%s 文件不完整或下载中断", dstName)
		}
		if err := os.Rename(tmp, filepath.Join(dir, dstName)); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		return nil
	}
	if target == "geoip" || target == "all" {
		if err := download(geoipURL, "geoip.dat"); err != nil {
			return err
		}
	}
	if target == "geosite" || target == "all" {
		if err := download(geositeURL, "geosite.dat"); err != nil {
			return err
		}
	}
	m.AppendLog("info", "geodata", fmt.Sprintf("Geo 数据库 (%s) 更新完成并重载核心", target))
	_ = m.Restart()
	return nil
}
