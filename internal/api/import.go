package api

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"honkloom/internal/daeconf"
	"honkloom/internal/model"
	"honkloom/internal/subparser"
)

type daeImport struct {
	nodes        []model.Node
	subs         []model.Subscription
	skippedNodes int
	skippedSubs  int
}

// collectImport picks what HonkLoom can take over: remote subscriptions and
// nodes in a supported protocol.
func collectImport(c daeconf.Config) daeImport {
	var out daeImport
	var links []string
	for _, n := range c.Nodes {
		link := n.Value
		// Without a name in the link, the tag is the name.
		if n.Tag != "" && !strings.Contains(link, "#") && !strings.HasPrefix(strings.ToLower(link), "vmess://") {
			link += "#" + url.PathEscape(n.Tag)
		}
		links = append(links, link)
	}
	if len(links) > 0 {
		out.nodes = subparser.ParsePayload(strings.Join(links, "\n"), "", "").Nodes
		out.skippedNodes = len(links) - len(out.nodes)
	}
	for _, s := range c.Subs {
		// dae's *-file:// schemes only add a local cache to a normal URL.
		u := s.Value
		for _, scheme := range []string{"https", "http"} {
			if rest, ok := strings.CutPrefix(u, scheme+"-file://"); ok {
				u = scheme + "://" + rest
			}
		}
		parsed, err := url.Parse(u)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			out.skippedSubs++
			continue
		}
		name := s.Tag
		if name == "" {
			name = parsed.Hostname()
		}
		out.subs = append(out.subs, model.Subscription{Tag: name, Name: name, URL: u})
	}
	return out
}

func newNodes(have, found []model.Node) (fresh []model.Node, known int) {
	seen := map[string]bool{}
	for _, n := range have {
		seen[model.CanonicalNodeKey(n.URI)] = true
	}
	for _, n := range found {
		key := model.CanonicalNodeKey(n.URI)
		if seen[key] {
			known++
			continue
		}
		seen[key] = true
		fresh = append(fresh, n)
	}
	return fresh, known
}

// newSubs drops known URLs and keeps tags unique.
func newSubs(have, found []model.Subscription) []model.Subscription {
	urls, tags := map[string]bool{}, map[string]bool{}
	for _, s := range have {
		urls[s.URL], tags[s.Tag] = true, true
	}
	var fresh []model.Subscription
	for _, s := range found {
		if urls[s.URL] {
			continue
		}
		base := s.Tag
		for i := 2; tags[s.Tag]; i++ {
			s.Tag = fmt.Sprintf("%s-%d", base, i)
		}
		s.Name = s.Tag
		urls[s.URL], tags[s.Tag] = true, true
		fresh = append(fresh, s)
	}
	return fresh
}

// importDAE adds subscriptions and nodes to the state; everything else in the
// file is only reported as skipped.
func (s *Server) importDAE(w http.ResponseWriter, raw string) {
	c := daeconf.Parse(raw)
	found := collectImport(c)
	if len(found.nodes)+len(found.subs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "没有找到可导入的订阅或节点（不支持本地文件订阅、SSR、Snell）"})
		return
	}

	s.mu.Lock()
	nodes, known := newNodes(s.state.Nodes, found.nodes)
	subs := newSubs(s.state.Subscriptions, found.subs)
	known += len(found.subs) - len(subs)
	now := time.Now().UTC()
	subIDs := []string{}
	for i := range subs {
		subs[i].ID = fmt.Sprintf("sub-%d-%d", now.UnixNano(), i)
		subs[i].UserAgent = "clash.meta"
		subs[i].Enabled = true
		subs[i].AutoUpdateHours = 24
		subs[i].UpdatedAt = now.Format(time.RFC3339)
		subIDs = append(subIDs, subs[i].ID)
	}
	if len(nodes)+len(subs) > 0 {
		s.state.Nodes = append(s.state.Nodes, nodes...)
		s.state.Subscriptions = append(s.state.Subscriptions, subs...)
		s.syncNodeMetaLocked()
		s.bumpRevisionLocked()
		if err := s.persistLocked(); err != nil {
			s.mu.Unlock()
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	stCopy := s.sanitizedStateLocked()
	s.mu.Unlock()

	msg := fmt.Sprintf("已导入 %d 个订阅、%d 个节点", len(subs), len(nodes))
	if known > 0 {
		msg += fmt.Sprintf("，%d 个已存在", known)
	}
	if n := found.skippedSubs + found.skippedNodes; n > 0 {
		msg += fmt.Sprintf("，%d 个无效或不支持已跳过", n)
	}
	var left []string
	if c.Groups > 0 {
		left = append(left, "分组")
	}
	if c.Rules > 0 {
		left = append(left, "规则")
	}
	if c.DNS {
		left = append(left, "DNS")
	}
	if len(left) > 0 {
		msg += "；" + strings.Join(left, "、") + "未导入"
	}
	s.mgr.AppendLog("info", "import", msg)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "summary": msg, "state": stCopy, "addedSubIds": subIDs,
		"skipped": map[string]any{"subs": found.skippedSubs, "nodes": found.skippedNodes, "sections": left},
	})
}
