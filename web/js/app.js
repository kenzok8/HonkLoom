(() => {
  const S = window.HonkStore;
  const P = window.HonkPresets;
  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

  let pollTimer = null;

  const CHEVRON_SVG = `<svg class="chevron" viewBox="0 0 16 16" fill="none"><path d="M6 3.5L10.5 8L6 12.5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
  const CHECK_SVG = `<svg width="11" height="11" viewBox="0 0 12 12" fill="none"><path d="M2.5 6.3L4.9 8.7L9.5 3.5" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`;

  function renderRailAndOverlays() {
    const rt = S.data.runtime;
    const st = S.data.state;
    const doc = S.data.doctor;

    const enabledNodes = (st?.nodes || []).filter((n) => n.enabled).length;
    $("#nav-badge-nodes").textContent = String(enabledNodes);

    if (rt) {
      $("#sidebar-subtitle").textContent = rt.mockMode ? ":2027 · 预览" : ":2027";
      const dot = $("#rail-status-dot");
      dot.className = "pulse-dot " + (rt.running ? "ok" : "err");
      $("#rail-status-text").textContent = rt.running ? `运行中 · ${P.formatSpeed(rt.downloadBps)}` : "已暂停";

      const banner = $("#rollback-banner");
      if (rt.rollbackPending && rt.rollbackLeftSec > 0) {
        banner.classList.remove("hidden");
        $("#rollback-countdown").textContent = String(rt.rollbackLeftSec);
      } else {
        banner.classList.add("hidden");
      }
    }

    if (doc) {
      const hasErr = (doc.checks || []).some((c) => c.status === "err");
      const hasWarn = (doc.checks || []).some((c) => c.status === "warn");
      const dot = $("#nav-dot-doctor");
      dot.classList.toggle("hidden", !hasErr && !hasWarn);
      dot.classList.toggle("err", hasErr);
    }

    $("#btn-logout").classList.toggle("hidden", !S.data.auth.enabled);
    $("#dirty-pill").classList.toggle("hidden", !S.data.dirty);

    $$(".nav-item, .mobile-tab").forEach((el) => {
      el.classList.toggle("active", el.dataset.tab === S.data.tab);
    });
  }

  function renderCurrentPage() {
    renderRailAndOverlays();
    const root = $("#page-root");
    if (!S.data.state) {
      root.innerHTML = `<div class="sheet empty-state">正在连接 HonkLoom 控制面…</div>`;
      return;
    }
    switch (S.data.tab) {
      case "overview":
        renderOverview(root);
        break;
      case "nodes":
        renderNodesAndGroups(root);
        break;
      case "routing":
        renderRouting(root);
        break;
      case "settings":
        renderSettings(root);
        break;
    }
  }

  // ==================== 1. Overview (Stitch Minimalist Hero) ====================
  function renderOverview(root) {
    const st = S.data.state;
    const rt = S.data.runtime || {};
    const nodes = st.nodes || [];
    const groups = st.groups || [];
    const sites = S.data.sites || [];

    const activeGroup = groups.find((g) => g.id === S.data.overviewGroupId) || groups[0] || null;
    if (activeGroup) S.data.overviewGroupId = activeGroup.id;
    const matched = activeGroup ? P.matchNodesLocally(activeGroup, nodes) : [];

    const modeNames = { rule: "规则模式", global: "全局模式", direct: "直连模式" };
    const hostMap = { baidu: "baidu.com", cloudflare: "1.1.1.1", google: "google.com", github: "github.com" };

    const probeHTML = sites.length
      ? sites
          .map((s) => {
            const cls = !s.ok ? "err" : s.ms <= 120 ? "ok" : "warn";
            const bars = !s.ok ? "s1" : s.ms <= 60 ? "s4" : s.ms <= 125 ? "s3" : "s2";
            const shortName = s.name.replace("海外连通 · ", "");
            return `
              <div class="probe-cell">
                <div class="probe-top">
                  <span class="probe-name">${P.escapeHTML(shortName)}</span>
                  <div class="signal-bars ${bars}" aria-hidden="true"><span></span><span></span><span></span><span></span></div>
                </div>
                <div class="probe-bottom">
                  <span class="probe-ms mono num ${cls}">${s.ok ? `${s.ms} ms` : "超时"}</span>
                  <span class="probe-host mono">${hostMap[s.id] || ""}</span>
                </div>
              </div>`;
          })
          .join("")
      : `<div class="probe-cell" style="grid-column:1/-1;align-items:center;padding:20px"><span class="muted small">点击右上角「重测」探测国内直连与海外代理连通性</span></div>`;

    const groupTabsHTML = groups
      .map((g) => {
        const cnt = P.matchNodesLocally(g, nodes).length;
        const active = activeGroup && g.id === activeGroup.id;
        return `<button class="group-tab num ${active ? "active" : ""}" data-ov-group="${P.escapeHTML(g.id)}" type="button">${P.escapeHTML(g.name)} · ${cnt}</button>`;
      })
      .join("");

    const nodeTilesHTML = matched.length
      ? matched
          .map((n, i) => {
            const isSel = activeGroup.selectedNode
              ? activeGroup.selectedNode === n.tag || activeGroup.selectedNode === n.name
              : i === 0;
            const latText = n.udpOnly ? "UDP" : n.alive && n.latencyMs > 0 ? `${n.latencyMs} ms` : n.latencyMs === 0 ? "超时" : "未测";
            const latCls = n.udpOnly ? "" : n.alive ? (n.latencyMs <= 100 ? "ok" : "warn") : n.latencyMs === 0 ? "err" : "";
            return `
              <button class="node-tile ${isSel ? "selected" : ""}" data-select-group="${P.escapeHTML(activeGroup.id)}" data-select-node="${P.escapeHTML(n.tag)}" type="button">
                <div class="node-tile-left">
                  <span class="radio-mark" aria-hidden="true">${CHECK_SVG}</span>
                  <div class="node-tile-info">
                    <div class="node-tile-name">${P.escapeHTML(n.name || n.tag)}</div>
                    <div class="node-tile-proto">${P.escapeHTML(n.protocol || "node")}</div>
                  </div>
                </div>
                <span class="lat-badge mono num ${latCls}">${latText}</span>
              </button>`;
          })
          .join("")
      : `<div class="empty-state" style="grid-column:1/-1;padding:24px">
           <h3>当前策略组没有可用节点</h3>
           <p>前往「节点与分组」导入机场订阅或调整该策略组的筛选条件。</p>
           <button class="btn btn-primary btn-sm" id="btn-ov-go-nodes" type="button">去导入节点</button>
         </div>`;

    root.innerHTML = `
      <div class="page-head">
        <div>
          <h1 class="page-title">总览</h1>
          <p class="page-sub">透明代理状态与出口路由控制</p>
        </div>
        <div class="version-pill mono">
          <span class="status-dot ${rt.running ? "ok" : "err"}"></span>
          <span>${P.escapeHTML(rt.coreVersion || "honk-core")}</span>
        </div>
      </div>

      <!-- Hero Control Surface -->
      <section class="sheet">
        <div class="hero-row">
          <div class="hero-left">
            <button class="power-switch ${rt.running ? "on" : ""}" id="btn-power-toggle" role="switch" aria-checked="${rt.running ? "true" : "false"}" aria-label="启停 Honk 服务" type="button">
              <span class="power-knob"></span>
            </button>
            <div>
              <div class="hero-title-line">
                <span class="hero-title">${rt.running ? "Honk 加速已开启" : "Honk 加速已暂停"}</span>
                <span class="status-dot ${rt.running ? "ok" : ""}"></span>
              </div>
              <div class="hero-meta mono">
                ${modeNames[rt.mode] || "规则模式"} · 活跃连接 ${rt.activeConns || 0} · ↓ ${P.formatSpeed(rt.downloadBps)} ↑ ${P.formatSpeed(rt.uploadBps)}
              </div>
            </div>
          </div>

          <div class="segmented" role="tablist" aria-label="代理模式">
            <button class="seg-btn ${rt.mode === "rule" ? "active" : ""}" data-mode="rule" type="button">规则</button>
            <button class="seg-btn ${rt.mode === "global" ? "active" : ""}" data-mode="global" type="button">全局</button>
            <button class="seg-btn ${rt.mode === "direct" ? "active" : ""}" data-mode="direct" type="button">直连</button>
          </div>
        </div>
      </section>

      <!-- Connectivity Strip -->
      <section class="sheet">
        <div class="sheet-head">
          <span class="section-label">网络连通性</span>
          <button class="text-action" id="btn-retest-sites" type="button">
            <svg width="14" height="14" viewBox="0 0 20 20" fill="none"><path d="M16 10A6 6 0 1 1 14.2 5.7M16 4V7.5H12.5" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>
            <span>重测</span>
          </button>
        </div>
        <div class="probe-grid">${probeHTML}</div>
      </section>

      <!-- Exit Node Selector (Single Active Group) -->
      <section class="sheet">
        <div class="sheet-head">
          <div class="group-tabs">${groupTabsHTML}</div>
          <button class="text-action" id="btn-ov-speedtest" type="button">
            <svg width="14" height="14" viewBox="0 0 20 20" fill="none"><path d="M11 2.5L4.5 11H10L9 17.5L15.5 9H10L11 2.5Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg>
            <span>测速</span>
          </button>
        </div>
        <div class="node-grid">${nodeTilesHTML}</div>
      </section>
    `;

    $("#btn-power-toggle")?.addEventListener("click", async () => {
      const action = rt.running ? "stop" : "start";
      await runRuntimeAction(action, rt.running ? "Honk 已暂停" : "Honk 已开启");
    });

    $$("[data-mode]", root).forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          const res = await S.request("/api/v1/runtime/mode", {
            method: "POST",
            body: JSON.stringify({ mode: btn.dataset.mode })
          });
          S.data.runtime = res.runtime;
          renderOverview(root);
          S.toast(`已切换至${btn.textContent}模式`);
        } catch (e) {
          S.toast(e.message, "err");
        }
      });
    });

    $("#btn-retest-sites")?.addEventListener("click", async () => {
      try {
        const res = await S.request("/api/v1/probe/connectivity");
        S.data.sites = res.sites || [];
        renderOverview(root);
        S.toast("连通性探测已刷新");
      } catch (e) {
        S.toast(e.message, "err");
      }
    });

    $("#btn-ov-speedtest")?.addEventListener("click", runNodeSpeedtest);
    $("#btn-ov-go-nodes")?.addEventListener("click", () => switchTab("nodes"));

    $$("[data-ov-group]", root).forEach((btn) => {
      btn.addEventListener("click", () => {
        S.data.overviewGroupId = btn.dataset.ovGroup;
        renderOverview(root);
      });
    });

    $$("[data-select-group]", root).forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          const res = await S.request("/api/v1/runtime/select", {
            method: "POST",
            body: JSON.stringify({ groupId: btn.dataset.selectGroup, nodeName: btn.dataset.selectNode })
          });
          S.data.state = res.state;
          S.toast(`出口已切换至 ${btn.dataset.selectNode}`);
          renderOverview(root);
        } catch (e) {
          S.toast(e.message, "err");
        }
      });
    });
  }

  // ==================== 2. Nodes & Groups (2 Sub-tabs + Right Inspector Sheet) ====================
  function renderNodesAndGroups(root) {
    const st = S.data.state;
    const subTab = S.data.nodesSubTab;

    root.innerHTML = `
      <div class="page-head">
        <div>
          <h1 class="page-title">节点与分组</h1>
          <p class="page-sub">管理机场订阅、可用节点与出站策略分组</p>
        </div>
        <div class="head-right">
          <div class="segmented" role="tablist">
            <button class="seg-btn ${subTab === "subs" ? "active" : ""}" data-nodes-sub="subs" type="button">节点订阅</button>
            <button class="seg-btn ${subTab === "groups" ? "active" : ""}" data-nodes-sub="groups" type="button">策略组</button>
          </div>
          ${
            subTab === "subs"
              ? `<button class="btn btn-primary" id="btn-open-import" type="button">+ 添加订阅</button>`
              : `<button class="btn btn-primary" id="btn-new-group" type="button">+ 新建策略组</button>`
          }
        </div>
      </div>
      <div id="nodes-sub-body" style="display:flex;flex-direction:column;gap:18px"></div>
    `;

    $$("[data-nodes-sub]", root).forEach((b) => {
      b.addEventListener("click", () => {
        S.data.nodesSubTab = b.dataset.nodesSub;
        renderNodesAndGroups(root);
      });
    });

    $("#btn-open-import")?.addEventListener("click", openImportModal);
    $("#btn-new-group")?.addEventListener("click", () => {
      const idx = st.groups.length;
      st.groups.push({
        id: `grp-${Date.now()}`,
        name: `custom_${idx + 1}`,
        policy: "score",
        tolerance: 50,
        final: "direct",
        filter: { subIds: [], regions: [], includeKeywords: [], excludeKeywords: [] }
      });
      S.markDirty();
      renderNodesAndGroups(root);
      openGroupInspector(idx);
    });

    const body = $("#nodes-sub-body", root);
    if (subTab === "subs") {
      renderSubsSubTab(body);
    } else {
      renderGroupsSubTab(body);
    }
  }

  function renderSubsSubTab(container) {
    const st = S.data.state;
    const subs = st.subscriptions || [];
    const nodes = st.nodes || [];

    if (!subs.length && !nodes.length) {
      container.innerHTML = `
        <section class="sheet empty-state">
          <h3>还没有添加机场订阅</h3>
          <p>支持 Clash YAML、Sing-box JSON、Base64 与分享链接。系统会自动过滤到期信息节点，并跳过 Honk 不支持的 SSR 协议。</p>
          <button class="btn btn-primary" id="btn-empty-import" type="button">+ 导入第一个订阅</button>
        </section>
      `;
      $("#btn-empty-import", container)?.addEventListener("click", openImportModal);
      return;
    }

    const subRows = subs
      .map((sub) => {
        const used = (sub.usedUploadBytes || 0) + (sub.usedDownloadBytes || 0);
        const total = sub.totalTrafficBytes || 0;
        const pct = total > 0 ? Math.min(100, Math.round((used / total) * 100)) : 0;
        const expire = sub.expireUnix > 0 ? new Date(sub.expireUnix * 1000).toLocaleDateString("zh-CN") : "长期有效";
        const meta =
          total > 0
            ? `${P.maskURL(sub.url)} · 已用 ${P.formatBytes(used)} / ${P.formatBytes(total)} · 到期 ${expire}`
            : `${P.maskURL(sub.url)} · 已过滤信息节点 ${sub.skippedInfo || 0} 条`;
        return `
          <div class="list-row">
            <div class="row-main">
              <div class="row-title">
                <span>${P.escapeHTML(sub.name)}</span>
                <span class="tag tag-accent num">${sub.nodeCount || 0} 节点</span>
              </div>
              <div class="row-sub mono">${P.escapeHTML(meta)}</div>
            </div>
            <div class="row-right">
              ${total > 0 ? `<div class="progress-track" title="流量已用 ${pct}%"><div class="progress-fill" style="width:${pct}%"></div></div>` : ""}
              <button class="btn btn-secondary btn-sm" data-sub-refresh="${P.escapeHTML(sub.id)}" type="button">更新</button>
              <button class="btn btn-ghost btn-sm row-hover-btn" data-sub-del="${P.escapeHTML(sub.id)}" type="button">删除</button>
            </div>
          </div>`;
      })
      .join("");

    const regionCounts = { ALL: nodes.length };
    nodes.forEach((n) => {
      const r = (n.region || "OTHER").toUpperCase();
      regionCounts[r] = (regionCounts[r] || 0) + 1;
    });
    const regionKeys = ["ALL", ...P.regions.map((r) => r.code).filter((c) => regionCounts[c]), ...(regionCounts.OTHER ? ["OTHER"] : [])];
    const regionPills = regionKeys
      .map((code) => {
        const label = code === "ALL" ? "全部" : code === "OTHER" ? "其他" : code;
        return `<button class="filter-pill num ${S.data.nodeRegionFilter === code ? "active" : ""}" data-region-pill="${code}" type="button">${label} ${regionCounts[code] || 0}</button>`;
      })
      .join("");

    const filteredNodes = nodes.filter((n) => {
      if (S.data.nodeRegionFilter !== "ALL" && (n.region || "OTHER").toUpperCase() !== S.data.nodeRegionFilter) return false;
      if (S.data.nodeSearch.trim()) {
        const q = S.data.nodeSearch.trim().toLowerCase();
        if (!`${n.name} ${n.tag} ${n.protocol} ${n.address} ${n.region}`.toLowerCase().includes(q)) return false;
      }
      return true;
    });

    const nodeRows = filteredNodes.length
      ? filteredNodes
          .map((n) => {
            const lat = n.udpOnly
              ? `<span class="lat-badge">UDP</span>`
              : n.alive && n.latencyMs > 0
              ? `<span class="lat-badge mono num ${n.latencyMs <= 100 ? "ok" : "warn"}">${n.latencyMs} ms</span>`
              : n.latencyMs === 0
              ? `<span class="lat-badge err">超时</span>`
              : `<span class="lat-badge">未测</span>`;
            return `
              <div class="list-row">
                <div class="row-main">
                  <div class="row-title">
                    <span>${P.escapeHTML(n.name)}</span>
                    <span class="tag">${P.escapeHTML((n.protocol || "").toUpperCase())}</span>
                    <span class="tag">${P.escapeHTML(n.region || "OTHER")}</span>
                  </div>
                  <div class="row-sub mono">${P.escapeHTML(n.address)}:${n.port}</div>
                </div>
                <div class="row-right">
                  ${lat}
                  <label class="switch">
                    <input type="checkbox" data-node-toggle="${P.escapeHTML(n.id)}" ${n.enabled ? "checked" : ""} />
                    <span class="switch-slider"></span>
                  </label>
                  <button class="btn btn-ghost btn-sm row-hover-btn" data-node-del="${P.escapeHTML(n.id)}" type="button">移除</button>
                </div>
              </div>`;
          })
          .join("")
      : `<div class="empty-state"><p>当前筛选下没有匹配的节点</p></div>`;

    container.innerHTML = `
      ${
        subs.length
          ? `<div>
               <div class="sheet-head" style="margin-bottom:8px;padding:0 4px">
                 <span class="section-label">已订阅机场</span>
                 <span class="small muted">链接已自动脱敏</span>
               </div>
               <div class="sheet-flush">${subRows}</div>
             </div>`
          : ""
      }
      <div>
        <div class="sheet-head" style="margin-bottom:10px;padding:0 4px">
          <div class="filter-pills">${regionPills}</div>
          <div style="display:flex;align-items:center;gap:10px">
            <input type="text" id="node-search-input" style="width:190px;min-height:32px;padding:5px 10px" placeholder="搜索节点…" value="${P.escapeHTML(S.data.nodeSearch)}" />
            <button class="text-action" id="btn-nodes-speedtest" type="button">测速</button>
          </div>
        </div>
        <div class="sheet-flush">${nodeRows}</div>
      </div>
    `;

    $("#btn-nodes-speedtest", container)?.addEventListener("click", runNodeSpeedtest);
    $("#node-search-input", container)?.addEventListener("input", (e) => {
      S.data.nodeSearch = e.target.value;
      renderSubsSubTab(container);
      const inp = $("#node-search-input", container);
      if (inp) {
        inp.focus();
        inp.setSelectionRange(inp.value.length, inp.value.length);
      }
    });

    $$("[data-region-pill]", container).forEach((b) => {
      b.addEventListener("click", () => {
        S.data.nodeRegionFilter = b.dataset.regionPill;
        renderSubsSubTab(container);
      });
    });

    $$("[data-sub-refresh]", container).forEach((b) => {
      b.addEventListener("click", async () => {
        b.disabled = true;
        try {
          const res = await S.request("/api/v1/subs/refresh", { method: "POST", body: JSON.stringify({ id: b.dataset.subRefresh }) });
          S.data.state = res.state;
          S.toast(`订阅已更新（${res.added || 0} 个节点）`);
          renderCurrentPage();
        } catch (e) {
          S.toast(e.message, "err");
          b.disabled = false;
        }
      });
    });

    $$("[data-sub-del]", container).forEach((b) => {
      b.addEventListener("click", () => {
        const id = b.dataset.subDel;
        S.data.state.subscriptions = S.data.state.subscriptions.filter((s) => s.id !== id);
        S.data.state.nodes = S.data.state.nodes.filter((n) => n.subId !== id);
        S.markDirty();
        S.toast("已移除订阅及关联节点", "warn");
        renderCurrentPage();
      });
    });

    $$("[data-node-toggle]", container).forEach((chk) => {
      chk.addEventListener("change", () => {
        const node = S.data.state.nodes.find((n) => n.id === chk.dataset.nodeToggle);
        if (node) {
          node.enabled = chk.checked;
          S.markDirty();
          renderRailAndOverlays();
        }
      });
    });

    $$("[data-node-del]", container).forEach((b) => {
      b.addEventListener("click", () => {
        S.data.state.nodes = S.data.state.nodes.filter((n) => n.id !== b.dataset.nodeDel);
        S.markDirty();
        renderCurrentPage();
      });
    });
  }

  function renderGroupsSubTab(container) {
    const st = S.data.state;
    const groups = st.groups || [];
    const nodes = st.nodes || [];

    const rows = groups
      .map((g, idx) => {
        const matched = P.matchNodesLocally(g, nodes);
        const f = g.filter || {};
        const policyShort = (P.policies.find((p) => p.value === g.policy) || { label: g.policy }).label;
        const regionSummary = (f.regions || []).length ? f.regions.join(" / ") : "全部地区";
        const isEditing = S.data.editingGroupIndex === idx;
        return `
          <div class="list-row clickable ${isEditing ? "selected-row" : ""}" data-edit-group="${idx}">
            <div class="row-main">
              <div class="row-title">
                <span>${P.escapeHTML(g.name)}</span>
                <span class="tag tag-accent">${P.escapeHTML(g.policy)}</span>
              </div>
              <div class="row-sub">${P.escapeHTML(policyShort)} · ${P.escapeHTML(regionSummary)} · 容差 ${g.tolerance || 0} ms</div>
            </div>
            <div class="row-right">
              <span class="tag num">${matched.length} 节点</span>
              ${CHEVRON_SVG}
            </div>
          </div>`;
      })
      .join("");

    container.innerHTML = `
      <div>
        <div class="sheet-head" style="margin-bottom:8px;padding:0 4px">
          <span class="section-label">出站策略分组（点击任意行在右侧抽屉编辑）</span>
          <button class="text-action" id="btn-grp-preview-dae" type="button">预览 config.dae</button>
        </div>
        <div class="sheet-flush">${rows || `<div class="empty-state"><p>尚未创建策略组</p></div>`}</div>
      </div>
    `;

    $("#btn-grp-preview-dae", container)?.addEventListener("click", openPreviewDAEModal);
    $$("[data-edit-group]", container).forEach((row) => {
      row.addEventListener("click", () => openGroupInspector(Number(row.dataset.editGroup)));
    });
  }

  // Right Slide-Over Inspector Sheet for Strategy Group Editing
  function openGroupInspector(idx) {
    const st = S.data.state;
    const orig = st.groups[idx];
    if (!orig) return;
    S.data.editingGroupIndex = idx;
    renderCurrentPage();

    const draft = JSON.parse(JSON.stringify(orig));
    draft.filter = draft.filter || { subIds: [], regions: [], includeKeywords: [], excludeKeywords: [] };

    const renderSheet = () => {
      const matched = P.matchNodesLocally(draft, st.nodes || []);
      const subs = st.subscriptions || [];
      const subPills = subs.length
        ? subs
            .map((s) => {
              const on = (draft.filter.subIds || []).includes(s.id);
              return `<button class="filter-pill ${on ? "active" : ""}" data-sh-sub="${P.escapeHTML(s.id)}" type="button">${P.escapeHTML(s.name)}</button>`;
            })
            .join("")
        : `<span class="small muted">全部已启用节点</span>`;

      const regPills = P.regions
        .map((r) => {
          const on = (draft.filter.regions || []).includes(r.code);
          return `<button class="filter-pill ${on ? "active" : ""}" data-sh-reg="${r.code}" type="button">${r.code}</button>`;
        })
        .join("");

      const root = $("#sheet-root");
      root.innerHTML = `
        <div class="sheet-backdrop" id="inspector-backdrop">
          <aside class="inspector-sheet" role="dialog" aria-modal="true" aria-label="编辑策略组">
            <div class="inspector-head">
              <h3 class="inspector-title">
                <span class="status-dot" style="background:var(--accent)"></span>
                <span>编辑策略组</span>
              </h3>
              <button class="icon-close" id="btn-sheet-close" type="button" aria-label="关闭">✕</button>
            </div>

            <div class="inspector-body">
              <label class="field">
                <span>策略组名称</span>
                <input type="text" id="sh-name" value="${P.escapeHTML(draft.name)}" placeholder="proxy" />
              </label>

              <label class="field">
                <span>调度策略（Honk 原生）</span>
                <select id="sh-policy">
                  ${P.policies.map((p) => `<option value="${p.value}" ${draft.policy === p.value ? "selected" : ""}>${P.escapeHTML(p.label)}</option>`).join("")}
                </select>
              </label>

              <div class="form-grid">
                <label class="field">
                  <span>容差阈值 (ms)</span>
                  <input type="number" min="0" max="2000" id="sh-tol" value="${draft.tolerance || 0}" />
                </label>
                <label class="field">
                  <span>全部失效回退</span>
                  <select id="sh-final">
                    <option value="" ${!draft.final ? "selected" : ""}>默认</option>
                    <option value="direct" ${draft.final === "direct" ? "selected" : ""}>direct（直连）</option>
                    <option value="block" ${draft.final === "block" ? "selected" : ""}>block（拦截）</option>
                  </select>
                </label>
              </div>

              <div class="field">
                <span>订阅来源（留空代表全部）</span>
                <div class="filter-pills">${subPills}</div>
              </div>

              <div class="field">
                <span>地区筛选（已选 ${(draft.filter.regions || []).length} 个）</span>
                <div class="filter-pills">${regPills}</div>
              </div>

              <label class="field">
                <span>包含关键词（逗号分隔）</span>
                <input type="text" id="sh-inc" value="${P.escapeHTML((draft.filter.includeKeywords || []).join(", "))}" placeholder="例如：IEPL, 专线" />
              </label>

              <label class="field">
                <span>排除关键词（逗号分隔）</span>
                <input type="text" id="sh-exc" value="${P.escapeHTML((draft.filter.excludeKeywords || []).join(", "))}" placeholder="例如：香港, HK" />
              </label>

              <div class="preview-strip">
                实时命中 <strong style="color:var(--ink)" class="num">${matched.length}</strong> 个节点${
                  matched.length ? `：${P.escapeHTML(matched.slice(0, 5).map((n) => n.name).join("、"))}${matched.length > 5 ? " 等" : ""}` : "（请放宽筛选条件）"
                }
              </div>
            </div>

            <div class="inspector-foot">
              <button class="btn btn-danger-text btn-sm" id="btn-sheet-del" type="button">删除策略组</button>
              <div style="display:flex;gap:8px">
                <button class="btn btn-ghost btn-sm" id="btn-sheet-cancel" type="button">取消</button>
                <button class="btn btn-primary btn-sm" id="btn-sheet-save" type="button">保存并生效</button>
              </div>
            </div>
          </aside>
        </div>
      `;

      const close = () => closeGroupInspector();
      $("#btn-sheet-close", root)?.addEventListener("click", close);
      $("#btn-sheet-cancel", root)?.addEventListener("click", close);
      $("#inspector-backdrop", root)?.addEventListener("click", (e) => {
        if (e.target.id === "inspector-backdrop") close();
      });

      $("#sh-name", root)?.addEventListener("input", (e) => { draft.name = e.target.value.trim(); });
      $("#sh-policy", root)?.addEventListener("change", (e) => { draft.policy = e.target.value; });
      $("#sh-tol", root)?.addEventListener("input", (e) => { draft.tolerance = Math.max(0, parseInt(e.target.value, 10) || 0); });
      $("#sh-final", root)?.addEventListener("change", (e) => { draft.final = e.target.value; });
      $("#sh-inc", root)?.addEventListener("change", (e) => {
        draft.filter.includeKeywords = e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean);
        renderSheet();
      });
      $("#sh-exc", root)?.addEventListener("change", (e) => {
        draft.filter.excludeKeywords = e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean);
        renderSheet();
      });

      $$("[data-sh-sub]", root).forEach((b) => {
        b.addEventListener("click", () => {
          const set = new Set(draft.filter.subIds || []);
          set.has(b.dataset.shSub) ? set.delete(b.dataset.shSub) : set.add(b.dataset.shSub);
          draft.filter.subIds = Array.from(set);
          renderSheet();
        });
      });

      $$("[data-sh-reg]", root).forEach((b) => {
        b.addEventListener("click", () => {
          const set = new Set(draft.filter.regions || []);
          set.has(b.dataset.shReg) ? set.delete(b.dataset.shReg) : set.add(b.dataset.shReg);
          draft.filter.regions = Array.from(set);
          renderSheet();
        });
      });

      $("#btn-sheet-del", root)?.addEventListener("click", async () => {
        if (S.data.state.groups.length <= 1) {
          S.toast("至少保留一个策略组", "warn");
          return;
        }
        S.data.state.groups.splice(idx, 1);
        closeGroupInspector();
        try {
          await S.saveAndApply("删除策略组");
          S.toast("策略组已删除并生效");
          renderCurrentPage();
        } catch (e) {
          S.toast(e.message, "err");
        }
      });

      $("#btn-sheet-save", root)?.addEventListener("click", async (e) => {
        if (!draft.name) {
          S.toast("策略组名称不能为空", "warn");
          return;
        }
        const btn = e.currentTarget;
        btn.disabled = true;
        S.data.state.groups[idx] = draft;
        try {
          await S.saveAndApply(`更新策略组 ${draft.name}`);
          closeGroupInspector();
          S.toast(`策略组「${draft.name}」已保存并生效`);
          renderCurrentPage();
        } catch (err) {
          S.toast(err.message, "err");
          btn.disabled = false;
        }
      });
    };

    renderSheet();
  }

  function closeGroupInspector() {
    S.data.editingGroupIndex = -1;
    $("#sheet-root").innerHTML = "";
    renderCurrentPage();
  }

  // ==================== 3. Routing (3 Clean Sub-tabs, Zero Nested Cards) ====================
  function renderRouting(root) {
    const subTab = S.data.routingSubTab;
    root.innerHTML = `
      <div class="page-head">
        <div>
          <h1 class="page-title">分流</h1>
          <p class="page-sub">常用场景一键开关，自定义规则与加密 DNS 独立分页</p>
        </div>
        <div class="head-right">
          <div class="segmented" role="tablist">
            <button class="seg-btn ${subTab === "presets" ? "active" : ""}" data-rt-sub="presets" type="button">常用场景</button>
            <button class="seg-btn ${subTab === "rules" ? "active" : ""}" data-rt-sub="rules" type="button">自定义规则</button>
            <button class="seg-btn ${subTab === "dns" ? "active" : ""}" data-rt-sub="dns" type="button">DNS</button>
          </div>
          ${subTab === "rules" ? `<button class="btn btn-primary" id="btn-add-rule" type="button">+ 添加规则</button>` : ""}
        </div>
      </div>
      <div id="rt-sub-body" style="display:flex;flex-direction:column;gap:16px"></div>
    `;

    $$("[data-rt-sub]", root).forEach((b) => {
      b.addEventListener("click", () => {
        S.data.routingSubTab = b.dataset.rtSub;
        renderRouting(root);
      });
    });

    $("#btn-add-rule")?.addEventListener("click", openAddRuleModal);

    const body = $("#rt-sub-body", root);
    if (subTab === "presets") renderRoutingPresets(body);
    else if (subTab === "rules") renderRoutingRules(body);
    else renderRoutingDNS(body);
  }

  function renderRoutingPresets(container) {
    const st = S.data.state;
    const r = st.routing;
    const groupOpts = (sel) =>
      (st.groups || [])
        .map((g) => `<option value="${P.escapeHTML(g.name)}" ${g.name === sel ? "selected" : ""}>${P.escapeHTML(g.name)}</option>`)
        .join("");

    container.innerHTML = `
      <div class="sheet-flush">
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">默认兜底出口</div>
            <div class="row-sub">未命中任何专项规则的海外流量将走此策略组</div>
          </div>
          <div class="row-right">
            <select id="rt-fallback" class="inline-select">${groupOpts(r.fallback)}</select>
          </div>
        </div>
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">局域网与私有地址直连</div>
            <div class="row-sub">自动放行内网设备与 :2027 面板端口，防止环路失联</div>
          </div>
          <div class="row-right">
            <label class="switch"><input type="checkbox" id="rt-private" ${r.privateDirect ? "checked" : ""} /><span class="switch-slider"></span></label>
          </div>
        </div>
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">中国大陆直连</div>
            <div class="row-sub">国内网站与 IP 自动走本地宽带直连</div>
          </div>
          <div class="row-right">
            <label class="switch"><input type="checkbox" id="rt-cn" ${r.chinaDirect ? "checked" : ""} /><span class="switch-slider"></span></label>
          </div>
        </div>
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">AI 服务专用分流</div>
            <div class="row-sub">OpenAI、Claude、Gemini 走指定非受限地区策略组</div>
          </div>
          <div class="row-right">
            <select id="rt-ai-grp" class="inline-select">${groupOpts(r.aiGroup)}</select>
            <label class="switch"><input type="checkbox" id="rt-ai" ${r.aiSplit ? "checked" : ""} /><span class="switch-slider"></span></label>
          </div>
        </div>
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">国际流媒体解锁</div>
            <div class="row-sub">Netflix、YouTube、Disney+ 走指定流媒体策略组</div>
          </div>
          <div class="row-right">
            <select id="rt-media-grp" class="inline-select">${groupOpts(r.mediaGroup)}</select>
            <label class="switch"><input type="checkbox" id="rt-media" ${r.mediaSplit ? "checked" : ""} /><span class="switch-slider"></span></label>
          </div>
        </div>
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">Steam 游戏下载直连</div>
            <div class="row-sub">Steam 国区 CDN 直连，不消耗节点流量</div>
          </div>
          <div class="row-right">
            <label class="switch"><input type="checkbox" id="rt-steam" ${r.steamDirect ? "checked" : ""} /><span class="switch-slider"></span></label>
          </div>
        </div>
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">广告域名拦截</div>
            <div class="row-sub">屏蔽常见追踪器与广告域名（geosite:category-ads-all）</div>
          </div>
          <div class="row-right">
            <label class="switch"><input type="checkbox" id="rt-ads" ${r.blockAds ? "checked" : ""} /><span class="switch-slider"></span></label>
          </div>
        </div>
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">屏蔽海外 UDP 443（QUIC）</div>
            <div class="row-sub">迫使浏览器回退 TCP，提升视频加载稳定性</div>
          </div>
          <div class="row-right">
            <label class="switch"><input type="checkbox" id="rt-quic" ${r.blockQuic ? "checked" : ""} /><span class="switch-slider"></span></label>
          </div>
        </div>
      </div>
    `;

    const bindChk = (id, key) => {
      $(`#${id}`, container)?.addEventListener("change", (e) => {
        S.data.state.routing[key] = e.target.checked;
        S.markDirty();
      });
    };
    const bindSel = (id, key) => {
      $(`#${id}`, container)?.addEventListener("change", (e) => {
        S.data.state.routing[key] = e.target.value;
        S.markDirty();
      });
    };

    bindSel("rt-fallback", "fallback");
    bindSel("rt-ai-grp", "aiGroup");
    bindSel("rt-media-grp", "mediaGroup");
    bindChk("rt-private", "privateDirect");
    bindChk("rt-cn", "chinaDirect");
    bindChk("rt-ai", "aiSplit");
    bindChk("rt-media", "mediaSplit");
    bindChk("rt-steam", "steamDirect");
    bindChk("rt-ads", "blockAds");
    bindChk("rt-quic", "blockQuic");
  }

  function renderRoutingRules(container) {
    const rules = S.data.state.routing.customRules || [];
    const rows = rules.length
      ? rules
          .map(
            (rule, idx) => `
          <div class="list-row">
            <div class="row-main">
              <div class="row-title">
                <span class="tag">${P.escapeHTML(rule.match)}</span>
                <span class="mono">${P.escapeHTML(rule.value)}</span>
                <span class="tag tag-accent">→ ${P.escapeHTML(rule.outbound)}</span>
              </div>
              ${rule.note ? `<div class="row-sub">${P.escapeHTML(rule.note)}</div>` : ""}
            </div>
            <div class="row-right">
              <label class="switch"><input type="checkbox" data-rule-toggle="${idx}" ${rule.enabled ? "checked" : ""} /><span class="switch-slider"></span></label>
              <button class="btn btn-ghost btn-sm row-hover-btn" data-rule-del="${idx}" type="button">删除</button>
            </div>
          </div>`
          )
          .join("")
      : `<div class="empty-state">
           <h3>暂无自定义规则</h3>
           <p>自定义规则优先级高于内置场景，适合为特定域名、内网 IP 或本机进程指定独立出口。</p>
         </div>`;

    container.innerHTML = `<div class="sheet-flush">${rows}</div>`;

    $$("[data-rule-toggle]", container).forEach((chk) => {
      chk.addEventListener("change", () => {
        S.data.state.routing.customRules[Number(chk.dataset.ruleToggle)].enabled = chk.checked;
        S.markDirty();
      });
    });
    $$("[data-rule-del]", container).forEach((b) => {
      b.addEventListener("click", () => {
        S.data.state.routing.customRules.splice(Number(b.dataset.ruleDel), 1);
        S.markDirty();
        renderRoutingRules(container);
      });
    });
  }

  function renderRoutingDNS(container) {
    const d = S.data.state.dns;
    container.innerHTML = `
      <section class="sheet">
        <div class="sheet-head">
          <span class="section-label">加密 DNS 上游（DoH）</span>
          <button class="text-action" id="btn-dns-preview" type="button">预览 config.dae</button>
        </div>
        <div class="form-grid">
          <label class="field">
            <span>国内 DoH 上游</span>
            <input type="text" id="dns-dom" value="${P.escapeHTML(d.domesticUpstream)}" />
          </label>
          <label class="field">
            <span>海外 DoH 上游</span>
            <input type="text" id="dns-over" value="${P.escapeHTML(d.overseasUpstream)}" />
          </label>
          <label class="field">
            <span>本机回退 DNS</span>
            <input type="text" id="dns-local" value="${P.escapeHTML(d.localUpstream)}" />
          </label>
          <label class="field">
            <span>EDNS Client Subnet</span>
            <input type="text" id="dns-ecs" value="${P.escapeHTML(d.clientSubnet || "auto")}" />
          </label>
        </div>
      </section>
    `;

    $("#btn-dns-preview", container)?.addEventListener("click", openPreviewDAEModal);
    const bind = (id, key) => {
      $(`#${id}`, container)?.addEventListener("change", (e) => {
        S.data.state.dns[key] = e.target.value.trim();
        S.markDirty();
      });
    };
    bind("dns-dom", "domesticUpstream");
    bind("dns-over", "overseasUpstream");
    bind("dns-local", "localUpstream");
    bind("dns-ecs", "clientSubnet");
  }

  // ==================== 4. Settings (3 Crisp Sub-tabs — One Screen Each) ====================
  async function renderSettings(root) {
    const subTab = S.data.settingsSubTab;
    const doc = S.data.doctor || { checks: [], interfaces: [] };

    root.innerHTML = `
      <div class="page-head">
        <div>
          <h1 class="page-title">设置</h1>
          <p class="page-sub">${P.escapeHTML(doc.os || "Linux")} · ${P.escapeHTML(doc.arch || "")} · 内核 ${P.escapeHTML(doc.kernel || "-")}</p>
        </div>
        <div class="head-right">
          <div class="segmented" role="tablist">
            <button class="seg-btn ${subTab === "doctor" ? "active" : ""}" data-set-sub="doctor" type="button">系统体检</button>
            <button class="seg-btn ${subTab === "advanced" ? "active" : ""}" data-set-sub="advanced" type="button">高级选项</button>
            <button class="seg-btn ${subTab === "history" ? "active" : ""}" data-set-sub="history" type="button">快照与日志</button>
          </div>
        </div>
      </div>
      <div id="set-sub-body" style="display:flex;flex-direction:column;gap:18px"></div>
    `;

    $$("[data-set-sub]", root).forEach((b) => {
      b.addEventListener("click", () => {
        S.data.settingsSubTab = b.dataset.setSub;
        renderSettings(root);
      });
    });

    const body = $("#set-sub-body", root);
    if (subTab === "doctor") renderSettingsDoctor(body);
    else if (subTab === "advanced") renderSettingsAdvanced(body);
    else await renderSettingsHistory(body);
  }

  function renderSettingsDoctor(container) {
    const doc = S.data.doctor || { checks: [] };
    const checks = doc.checks || [];
    const issueCount = checks.filter((c) => c.status !== "ok").length;

    const rows = checks
      .map(
        (c) => `
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">${P.escapeHTML(c.title)}</div>
            ${c.hint ? `<div class="row-sub">${P.escapeHTML(c.hint)}</div>` : ""}
            ${
              c.fixCmd
                ? `<div class="fix-inline"><span>${P.escapeHTML(c.fixCmd)}</span><button class="text-action" style="padding:2px 5px" data-copy="${P.escapeHTML(c.fixCmd)}" type="button">复制</button></div>`
                : ""
            }
          </div>
          <div class="doctor-row-right">
            <span class="small ${c.status === "ok" ? "muted" : ""}" style="${c.status === "warn" ? "color:var(--warn)" : c.status === "err" ? "color:var(--err)" : ""}">${P.escapeHTML(c.value)}</span>
            <span class="status-dot ${c.status === "err" ? "err" : c.status === "warn" ? "warn" : "ok"}"></span>
          </div>
        </div>`
      )
      .join("");

    container.innerHTML = `
      <div class="sheet-head" style="margin-bottom:-6px;padding:0 4px">
        <span class="section-label">${issueCount === 0 ? "全部检查通过，运行环境健康" : `发现 ${issueCount} 项需要注意的环境提示`}</span>
        <div style="display:flex;gap:10px">
          <button class="text-action" id="btn-set-restart" type="button">重启核心</button>
          <button class="text-action" id="btn-rerun-doctor" type="button">重新体检</button>
        </div>
      </div>
      <div class="sheet-flush">${rows}</div>
    `;

    $("#btn-set-restart", container)?.addEventListener("click", () => runRuntimeAction("restart", "Honk 核心已重启"));
    $("#btn-rerun-doctor", container)?.addEventListener("click", async () => {
      try {
        S.data.doctor = await S.request("/api/v1/doctor");
        S.toast("系统体检已更新");
        renderCurrentPage();
      } catch (e) {
        S.toast(e.message, "err");
      }
    });
    $$("[data-copy]", container).forEach((b) => {
      b.addEventListener("click", async () => {
        try {
          await navigator.clipboard.writeText(b.dataset.copy);
          S.toast("已复制修复命令");
        } catch {
          S.toast("请手动复制命令", "warn");
        }
      });
    });
  }

  function renderSettingsAdvanced(container) {
    const st = S.data.state;
    const g = st.global;
    const doc = S.data.doctor || { interfaces: ["br-lan"] };

    container.innerHTML = `
      <section class="sheet">
        <div class="sheet-head">
          <span class="section-label">Honk 核心与网络接口</span>
          <button class="text-action" id="btn-adv-preview" type="button">预览 config.dae</button>
        </div>
        <div class="form-grid">
          <label class="field">
            <span>LAN 接口（检测到 ${(doc.interfaces || ["br-lan"]).join(", ")}）</span>
            <input type="text" id="g-lan" value="${P.escapeHTML((g.lanInterfaces || []).join(", "))}" />
          </label>
          <label class="field">
            <span>WAN 接口</span>
            <input type="text" id="g-wan" value="${P.escapeHTML(g.wanInterface || "auto")}" />
          </label>
          <label class="field">
            <span>拨号模式</span>
            <select id="g-dial">
              ${P.dialModes.map((m) => `<option value="${m.value}" ${g.dialMode === m.value ? "selected" : ""}>${P.escapeHTML(m.label)}</option>`).join("")}
            </select>
          </label>
          <label class="field">
            <span>日志级别</span>
            <select id="g-log">
              ${P.logLevels.map((lv) => `<option value="${lv}" ${g.logLevel === lv ? "selected" : ""}>${lv}</option>`).join("")}
            </select>
          </label>
          <label class="field">
            <span>Clash API 监听地址</span>
            <input type="text" id="g-clash-listen" value="${P.escapeHTML(g.clashApiListen || "127.0.0.1:9090")}" />
          </label>
          <label class="field">
            <span>Clash API 密钥（独立写入 secrets.dae）</span>
            <input type="password" id="g-clash-secret" value="${P.escapeHTML(g.clashApiSecret || "")}" placeholder="留空表示无密钥" />
          </label>
          <label class="field">
            <span>Native API (Doona) 监听</span>
            <input type="text" id="g-native-listen" value="${P.escapeHTML(g.nativeApiListen || "127.0.0.1:9527")}" />
          </label>
          <label class="field">
            <span>断网自动回滚倒计时（秒，0 为关闭）</span>
            <input type="number" min="0" max="180" id="g-rollback" value="${g.deadmanRollbackSeconds ?? 60}" />
          </label>
        </div>
        <div class="list-row" style="padding:14px 0 0;margin-top:14px;border-top:1px solid var(--divider);border-bottom:none">
          <div class="row-main">
            <div class="row-title">启用 NFQUEUE</div>
            <div class="row-sub">若精简内核缺少 nft_queue 模块，可关闭此项以顺利启动</div>
          </div>
          <label class="switch"><input type="checkbox" id="g-nfq" ${g.nfqueueEnable ? "checked" : ""} /><span class="switch-slider"></span></label>
        </div>
      </section>

      <section class="sheet">
        <div class="sheet-head">
          <span class="section-label">面板登录保护（PBKDF2-SHA256）</span>
          <button class="btn btn-primary btn-sm" id="btn-save-auth" type="button">保存鉴权</button>
        </div>
        <div class="form-grid">
          <label class="field">
            <span>登录保护状态</span>
            <select id="auth-enabled">
              <option value="false" ${!st.auth.enabled ? "selected" : ""}>关闭（局域网免密直进）</option>
              <option value="true" ${st.auth.enabled ? "selected" : ""}>开启（访问 :2027 需登录）</option>
            </select>
          </label>
          <label class="field">
            <span>管理员用户名</span>
            <input type="text" id="auth-user" value="${P.escapeHTML(st.auth.username || "admin")}" />
          </label>
          <label class="field full">
            <span>新密码（至少 6 位，留空保持不变）</span>
            <input type="password" id="auth-pass" placeholder="首次开启鉴权必须填写" />
          </label>
        </div>
      </section>
    `;

    $("#btn-adv-preview", container)?.addEventListener("click", openPreviewDAEModal);
    $("#g-lan", container)?.addEventListener("change", (e) => {
      S.data.state.global.lanInterfaces = e.target.value.split(/[,，]/).map((s) => s.trim()).filter(Boolean);
      S.markDirty();
    });
    const bindG = (id, key, parseNum = false) => {
      $(`#${id}`, container)?.addEventListener("change", (e) => {
        S.data.state.global[key] = parseNum ? Math.max(0, parseInt(e.target.value, 10) || 0) : e.target.value.trim();
        S.markDirty();
      });
    };
    bindG("g-wan", "wanInterface");
    bindG("g-dial", "dialMode");
    bindG("g-log", "logLevel");
    bindG("g-clash-listen", "clashApiListen");
    bindG("g-clash-secret", "clashApiSecret");
    bindG("g-native-listen", "nativeApiListen");
    bindG("g-rollback", "deadmanRollbackSeconds", true);
    $("#g-nfq", container)?.addEventListener("change", (e) => {
      S.data.state.global.nfqueueEnable = e.target.checked;
      S.markDirty();
    });

    $("#btn-save-auth", container)?.addEventListener("click", async () => {
      const enabled = $("#auth-enabled", container).value === "true";
      const username = $("#auth-user", container).value.trim() || "admin";
      const password = $("#auth-pass", container).value;
      try {
        await S.request("/api/v1/auth/settings", { method: "POST", body: JSON.stringify({ enabled, username, password }) });
        await S.checkAuth();
        S.data.state.auth.enabled = enabled;
        S.data.state.auth.username = username;
        S.toast(enabled ? "已开启面板密码保护" : "已关闭面板密码保护");
        renderCurrentPage();
      } catch (e) {
        S.toast(e.message, "err");
      }
    });
  }

  async function renderSettingsHistory(container) {
    try {
      const logRes = await S.request("/api/v1/logs");
      S.data.logs = logRes.logs || [];
    } catch {
      // ignore transient error
    }

    const snaps = S.data.state.snapshots || [];
    const snapRows = snaps.length
      ? snaps
          .map(
            (sn) => `
          <div class="list-row">
            <div class="row-main">
              <div class="row-title">
                <span>${P.escapeHTML(sn.reason)}</span>
                <span class="tag num">${sn.nodeCount} 节点</span>
              </div>
              <div class="row-sub mono num">${P.escapeHTML(sn.id)} · ${new Date(sn.createdAt).toLocaleString("zh-CN")}</div>
            </div>
            <button class="btn btn-secondary btn-sm" data-snap-restore="${P.escapeHTML(sn.id)}" type="button">恢复此版本</button>
          </div>`
          )
          .join("")
      : `<div class="empty-state"><p>暂无历史快照</p></div>`;

    const logLines = (S.data.logs || [])
      .slice(-80)
      .reverse()
      .map(
        (l) => `
        <div class="log-line ${P.escapeHTML(l.level)}">
          <span class="log-time num">${P.escapeHTML(l.time)}</span>
          <span class="log-src">[${P.escapeHTML(l.source)}]</span>
          <span class="log-msg">${P.escapeHTML(l.message)}</span>
        </div>`
      )
      .join("");

    container.innerHTML = `
      <div>
        <div class="sheet-head" style="margin-bottom:8px;padding:0 4px">
          <span class="section-label">配置快照（自动保留最近 15 份）</span>
          <button class="text-action" id="btn-his-preview" type="button">查看当前 config.dae</button>
        </div>
        <div class="sheet-flush">${snapRows}</div>
      </div>

      <section class="sheet">
        <div class="sheet-head">
          <span class="section-label">实时运行日志</span>
          <button class="text-action" id="btn-refresh-logs" type="button">刷新</button>
        </div>
        <div class="log-box">${logLines || `<div class="muted">暂无日志</div>`}</div>
      </section>
    `;

    $("#btn-his-preview", container)?.addEventListener("click", openPreviewDAEModal);
    $("#btn-refresh-logs", container)?.addEventListener("click", () => renderSettingsHistory(container));
    $$("[data-snap-restore]", container).forEach((b) => {
      b.addEventListener("click", async () => {
        try {
          const res = await S.request("/api/v1/snapshots/restore", { method: "POST", body: JSON.stringify({ id: b.dataset.snapRestore }) });
          S.data.runtime = res.runtime;
          S.toast("已恢复配置快照并重启核心");
          renderCurrentPage();
        } catch (e) {
          S.toast(e.message, "err");
        }
      });
    });
  }

  // ==================== Shared Modals & Actions ====================
  async function runRuntimeAction(action, okMsg) {
    try {
      const res = await S.request(`/api/v1/runtime/${action}`, { method: "POST" });
      S.data.runtime = res.runtime;
      S.toast(okMsg);
      renderCurrentPage();
    } catch (e) {
      S.toast(e.message, "err");
    }
  }

  async function runNodeSpeedtest() {
    S.toast("正在并发测速…");
    try {
      const res = await S.request("/api/v1/probe/nodes", { method: "POST" });
      S.data.state = res.state;
      S.toast("全节点测速已完成");
      renderCurrentPage();
    } catch (e) {
      S.toast(e.message, "err");
    }
  }

  function openImportModal() {
    openModal(
      "添加订阅或单节点",
      `
        <div class="form-grid">
          <label class="field">
            <span>名称 / 备注</span>
            <input type="text" id="imp-name" placeholder="例如：主力机场" />
          </label>
          <label class="field">
            <span>User-Agent</span>
            <select id="imp-ua">
              ${P.userAgents.map((u) => `<option value="${u.value}">${P.escapeHTML(u.label)}</option>`).join("")}
            </select>
          </label>
          <label class="field full">
            <span>订阅链接 URL</span>
            <input type="url" id="imp-url" placeholder="https://example.com/subscribe?token=..." />
          </label>
          <label class="field full">
            <span>或直接粘贴节点内容（Clash YAML / Sing-box JSON / Base64 / 分享链接）</span>
            <textarea id="imp-raw" placeholder="vless://...&#10;trojan://...&#10;hysteria2://..."></textarea>
          </label>
        </div>
        <div class="small muted">自动过滤到期/流量信息节点，自动跳过 Honk 不支持的 SSR 与 Snell。</div>
      `,
      `
        <button class="btn btn-ghost" data-close-modal type="button">取消</button>
        <button class="btn btn-primary" id="btn-do-import" type="button">解析并导入</button>
      `
    );

    $("#btn-do-import")?.addEventListener("click", async (e) => {
      const btn = e.currentTarget;
      const name = $("#imp-name").value.trim() || "自定义导入";
      const url = $("#imp-url").value.trim();
      const rawText = $("#imp-raw").value.trim();
      const userAgent = $("#imp-ua").value;
      if (!url && !rawText) {
        S.toast("请填写订阅链接，或直接粘贴节点内容", "warn");
        return;
      }
      btn.disabled = true;
      btn.textContent = "解析中…";
      try {
        const res = await S.request("/api/v1/subs/import", {
          method: "POST",
          body: JSON.stringify({ name, url, userAgent, rawText })
        });
        S.data.state = res.state;
        closeModal();
        S.toast(`导入成功：新增 ${res.added} 个节点`);
        renderCurrentPage();
      } catch (err) {
        S.toast(err.message, "err");
        btn.disabled = false;
        btn.textContent = "解析并导入";
      }
    });
  }

  function openAddRuleModal() {
    const outbounds = [...(S.data.state.groups || []).map((g) => g.name), "direct", "direct(must)", "block"];
    openModal(
      "添加自定义规则",
      `
        <div class="form-grid">
          <label class="field">
            <span>匹配类型</span>
            <select id="rule-match">
              ${P.ruleMatches.map((m) => `<option value="${m.value}">${P.escapeHTML(m.label)}</option>`).join("")}
            </select>
          </label>
          <label class="field">
            <span>出口策略</span>
            <select id="rule-outbound">
              ${outbounds.map((o) => `<option value="${P.escapeHTML(o)}">${P.escapeHTML(o)}</option>`).join("")}
            </select>
          </label>
          <label class="field full">
            <span>匹配内容</span>
            <input type="text" id="rule-value" placeholder="例如：openai.com 或 192.168.10.0/24" />
          </label>
          <label class="field full">
            <span>备注（可选）</span>
            <input type="text" id="rule-note" placeholder="简要说明用途" />
          </label>
        </div>
      `,
      `
        <button class="btn btn-ghost" data-close-modal type="button">取消</button>
        <button class="btn btn-primary" id="btn-save-rule" type="button">添加</button>
      `
    );

    $("#btn-save-rule")?.addEventListener("click", () => {
      const value = $("#rule-value").value.trim();
      if (!value) {
        S.toast("请填写匹配内容", "warn");
        return;
      }
      S.data.state.routing.customRules.push({
        id: `rule-${Date.now()}`,
        enabled: true,
        match: $("#rule-match").value,
        value,
        outbound: $("#rule-outbound").value,
        note: $("#rule-note").value.trim()
      });
      S.markDirty();
      closeModal();
      renderCurrentPage();
    });
  }

  async function openPreviewDAEModal() {
    try {
      if (S.data.dirty) await S.saveState();
      const res = await S.request("/api/v1/preview-dae");
      openModal(
        "生成的 config.dae 实时预览",
        `
          <pre class="code-preview">${P.escapeHTML(res.configDae || "")}</pre>
          ${res.secretsDae ? `<div class="small muted">密钥已自动隔离写入独立文件 <span class="mono">secrets.dae</span>（0600）。</div>` : ""}
        `,
        `
          <button class="btn btn-secondary" id="btn-copy-dae" type="button">复制配置</button>
          <button class="btn btn-primary" data-close-modal type="button">关闭</button>
        `,
        true
      );
      $("#btn-copy-dae")?.addEventListener("click", async () => {
        try {
          await navigator.clipboard.writeText(res.configDae || "");
          S.toast("已复制 config.dae");
        } catch {
          S.toast("复制失败", "warn");
        }
      });
    } catch (e) {
      S.toast(e.message, "err");
    }
  }

  function openModal(title, bodyHTML, footHTML, wide = false) {
    const root = $("#modal-root");
    root.innerHTML = `
      <div class="modal-backdrop" id="active-modal">
        <div class="modal-dialog ${wide ? "wide" : ""}">
          <div class="modal-head">
            <h3 class="modal-title">${P.escapeHTML(title)}</h3>
            <button class="icon-close" data-close-modal type="button" aria-label="关闭">✕</button>
          </div>
          <div>${bodyHTML}</div>
          <div class="modal-foot">${footHTML}</div>
        </div>
      </div>
    `;
    $$("[data-close-modal]", root).forEach((b) => b.addEventListener("click", closeModal));
    $("#active-modal")?.addEventListener("click", (e) => {
      if (e.target.id === "active-modal") closeModal();
    });
  }

  function closeModal() {
    $("#modal-root").innerHTML = "";
  }

  function switchTab(tab) {
    S.data.tab = tab;
    renderCurrentPage();
  }

  // ==================== Command Palette (⌘K) ====================
  const cmdItems = [
    { label: "前往：总览", hint: "页面", run: () => switchTab("overview") },
    { label: "前往：节点与分组", hint: "页面", run: () => switchTab("nodes") },
    { label: "前往：分流规则与 DNS", hint: "页面", run: () => switchTab("routing") },
    { label: "前往：系统体检与设置", hint: "页面", run: () => switchTab("settings") },
    { label: "添加机场订阅或节点", hint: "操作", run: () => { switchTab("nodes"); openImportModal(); } },
    { label: "全节点并发测速", hint: "操作", run: () => runNodeSpeedtest() },
    { label: "预览生成的 config.dae", hint: "配置", run: () => openPreviewDAEModal() },
    { label: "保存并应用当前配置", hint: "⌘S", run: () => triggerApply() },
    { label: "切换浅色 / 深色 / 跟随系统", hint: "外观", run: () => S.cycleTheme() }
  ];

  function openCmdK() {
    $("#cmdk-backdrop").classList.remove("hidden");
    const inp = $("#cmdk-input");
    inp.value = "";
    renderCmdKList("");
    inp.focus();
  }

  function closeCmdK() {
    $("#cmdk-backdrop").classList.add("hidden");
  }

  function renderCmdKList(q) {
    const query = q.trim().toLowerCase();
    const matched = cmdItems.filter((it) => !query || it.label.toLowerCase().includes(query) || it.hint.toLowerCase().includes(query));
    const list = $("#cmdk-list");
    list.innerHTML = matched
      .map((it, idx) => `<button class="cmdk-item" data-cmd-idx="${idx}" type="button"><span>${P.escapeHTML(it.label)}</span><span class="tag">${P.escapeHTML(it.hint)}</span></button>`)
      .join("");
    $$("[data-cmd-idx]", list).forEach((b, i) => {
      b.addEventListener("click", () => {
        closeCmdK();
        matched[i].run();
      });
    });
  }

  async function triggerApply() {
    const btn = $("#btn-apply");
    if (btn) btn.disabled = true;
    try {
      await S.saveAndApply();
      S.toast("配置已校验写入并生效");
      renderCurrentPage();
    } catch (e) {
      S.toast(e.message, "err");
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  function bindGlobalEvents() {
    $$(".nav-item, .mobile-tab").forEach((b) => b.addEventListener("click", () => switchTab(b.dataset.tab)));
    $("#btn-theme")?.addEventListener("click", () => S.cycleTheme());
    $("#btn-cmdk")?.addEventListener("click", openCmdK);
    $("#btn-apply")?.addEventListener("click", triggerApply);
    $("#btn-discard")?.addEventListener("click", async () => {
      await S.bootstrap();
      S.toast("已放弃未保存的更改");
      renderCurrentPage();
    });

    $("#btn-confirm-rollback")?.addEventListener("click", async () => {
      try {
        const res = await S.request("/api/v1/rollback/confirm", { method: "POST" });
        S.data.runtime = res.runtime;
        renderRailAndOverlays();
        S.toast("已确认回连正常，解除自动回滚保护");
      } catch (e) {
        S.toast(e.message, "err");
      }
    });

    $("#btn-logout")?.addEventListener("click", async () => {
      await S.logout();
      showAuthGate();
    });

    $("#login-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      const errEl = $("#login-error");
      errEl.classList.add("hidden");
      try {
        await S.login($("#login-user").value.trim(), $("#login-pass").value);
        $("#auth-overlay").classList.add("hidden");
        await loadApp();
      } catch (err) {
        errEl.textContent = err.message;
        errEl.classList.remove("hidden");
      }
    });

    $("#cmdk-backdrop")?.addEventListener("click", (e) => {
      if (e.target.id === "cmdk-backdrop") closeCmdK();
    });
    $("#cmdk-input")?.addEventListener("input", (e) => renderCmdKList(e.target.value));

    document.addEventListener("keydown", (e) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        openCmdK();
      } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        triggerApply();
      } else if (e.key === "Escape") {
        closeCmdK();
        closeModal();
        if (S.data.editingGroupIndex >= 0) closeGroupInspector();
      }
    });
  }

  function showAuthGate() {
    $("#auth-overlay").classList.remove("hidden");
    $("#login-user").value = S.data.auth.username || "admin";
    $("#login-pass").value = "";
    $("#login-pass").focus();
  }

  async function loadApp() {
    await S.bootstrap();
    try {
      const siteRes = await S.request("/api/v1/probe/connectivity");
      S.data.sites = siteRes.sites || [];
    } catch {
      // non-fatal
    }
    renderCurrentPage();
    if (pollTimer) clearInterval(pollTimer);
    pollTimer = setInterval(async () => {
      try {
        await S.refreshRuntimeOnly();
        renderRailAndOverlays();
      } catch {
        // silent background poll
      }
    }, 3000);
  }

  async function init() {
    S.applyTheme();
    bindGlobalEvents();
    try {
      const auth = await S.checkAuth();
      if (auth.enabled && !auth.authenticated) {
        showAuthGate();
        return;
      }
      await loadApp();
    } catch (e) {
      S.toast(e.message, "err");
    }
  }

  init();
})();
