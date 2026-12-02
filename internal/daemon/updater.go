package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type ComponentUpdate struct {
	Name        string `json:"name"`
	Installed   string `json:"installed"`
	Latest      string `json:"latest"`
	HasUpdate   bool   `json:"hasUpdate"`
	ReleaseURL  string `json:"releaseUrl"`
	ChannelNote string `json:"channelNote"`
}

type UpdateCheckReport struct {
	CheckedAt string          `json:"checkedAt"`
	Panel     ComponentUpdate `json:"panel"`
	Core      ComponentUpdate `json:"core"`
}

func (m *Manager) CheckUpdates(ctx context.Context) UpdateCheckReport {
	st := m.Status()
	now := time.Now().Format("2006-01-02 15:04")

	panel := ComponentUpdate{
		Name:        "HonkLoom",
		Installed:   st.PanelVersion,
		Latest:      st.PanelVersion,
		HasUpdate:   false,
		ReleaseURL:  "https://github.com/" + DefaultUpdateRepo + "/releases",
		ChannelNote: "支持在线检测与 SHA-256 校验升级",
	}
	core := ComponentUpdate{
		Name:        "honk-core",
		Installed:   st.CoreVersion,
		Latest:      st.CoreVersion,
		HasUpdate:   false,
		ReleaseURL:  "https://github.com/daeuniverse/honk/releases",
		ChannelNote: "Linux 6.12+ 官方通道（6.6 兼容核由发行版包提供）",
	}

	if m.mockMode {
		return UpdateCheckReport{CheckedAt: now, Panel: panel, Core: core}
	}

	fetchLatestTag := func(repo string) (string, string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo), nil)
		if err != nil {
			return "", ""
		}
		req.Header.Set("User-Agent", "HonkLoom/"+PanelVersion)
		resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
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

	if tag, url := fetchLatestTag(DefaultUpdateRepo); tag != "" {
		panel.Latest = tag
		if url != "" {
			panel.ReleaseURL = url
		}
		panel.HasUpdate = normalizeTag(tag) != normalizeTag(panel.Installed)
	}
	if tag, url := fetchLatestTag("daeuniverse/honk"); tag != "" {
		core.Latest = tag
		if url != "" {
			core.ReleaseURL = url
		}
		core.HasUpdate = !strings.Contains(core.Installed, strings.TrimPrefix(tag, "v"))
	}

	return UpdateCheckReport{CheckedAt: now, Panel: panel, Core: core}
}

func normalizeTag(s string) string {
	return strings.TrimPrefix(strings.TrimSpace(s), "v")
}
