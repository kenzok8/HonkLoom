(() => {
  const S = window.HonkStore;
  const P = window.HonkPresets;
  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));
  const coreLabel = (rt = S.data.runtime) => (rt?.engine === "dae" ? "DAE" : "Honk");

  let pollTimer = null;

  const CHEVRON_SVG = `<svg class="chevron" viewBox="0 0 16 16" fill="none"><path d="M6 3.5L10.5 8L6 12.5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
  const CHECK_SVG = `<svg width="11" height="11" viewBox="0 0 12 12" fill="none"><path d="M2.5 6.3L4.9 8.7L9.5 3.5" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
  const GRIP_SVG = `<svg width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M3 5H13M3 8H13M3 11H13" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>`;

  const DEFAULT_SCENARIO_ORDER = ["private", "ads", "quic", "ai", "media", "steam", "china"];

  function attachVerticalDragReorder(listEl, rowSelector, onReorder) {
    if (!listEl) return;
    listEl.querySelectorAll(".drag-handle").forEach((handle) => {
      handle.addEventListener("pointerdown", (e) => {
        if (e.button !== 0 && e.pointerType === "mouse") return;
        const row = handle.closest(rowSelector);
        if (!row) return;
        e.preventDefault();

        const rows = Array.from(listEl.querySelectorAll(rowSelector));
        const fromIdx = rows.indexOf(row);
        if (fromIdx < 0) return;

        handle.setPointerCapture(e.pointerId);
        const startY = e.clientY;
        let toIdx = fromIdx;

        row.classList.add("dragging");

        const clearIndicators = () => {
          rows.forEach((r) => r.classList.remove("drop-before", "drop-after"));
        };

        const onMove = (ev) => {
          const dy = ev.clientY - startY;
          row.style.transform = `translateY(${dy}px) scale(1.008)`;
          clearIndicators();

          let target = fromIdx;
          for (let i = 0; i < rows.length; i++) {
            if (i === fromIdx) continue;
            const rect = rows[i].getBoundingClientRect();
            const mid = rect.top + rect.height / 2;
            if (ev.clientY < mid) {
              target = i < fromIdx ? i : i - 1;
              rows[i].classList.add("drop-before");
              break;
            }
            if (i === rows.length - 1) {
              target = rows.length - 1;
              rows[i].classList.add("drop-after");
            }
          }
          toIdx = target;
        };

        const finish = (commit) => {
          handle.removeEventListener("pointermove", onMove);
          handle.removeEventListener("pointerup", onUp);
          handle.removeEventListener("pointercancel", onCancel);
          row.classList.remove("dragging");
          row.style.transform = "";
          clearIndicators();
          if (commit && toIdx !== fromIdx) {
            onReorder(fromIdx, toIdx);
          }
        };

        const onUp = () => finish(true);
        const onCancel = () => finish(false);

        handle.addEventListener("pointermove", onMove);
        handle.addEventListener("pointerup", onUp);
        handle.addEventListener("pointercancel", onCancel);
      });
    });
  }

  function renderRailAndOverlays() {
    const rt = S.data.runtime;
    const st = S.data.state;
    const doc = S.data.doctor;

    const enabledNodes = (st?.nodes || []).filter((n) => n.enabled).length;
    $("#nav-badge-nodes").textContent = String(enabledNodes);

    if (rt) {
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

    const fc = S.data.foreignConfig;
    $("#foreign-banner").classList.toggle("hidden", !fc || S.data.tab !== "overview");
    if (fc) {
      $("#foreign-text").textContent = `${fc.path} 不是本面板生成的（${fc.subs} 个订阅、${fc.nodes} 个节点、${fc.groups} 个分组），应用配置时会先备份再替换。`;
      $("#btn-import-existing").classList.toggle("hidden", !fc.importable);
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
      case "traffic":
        renderTraffic(root);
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

  function siteLogoSVG(id) {
    switch (id) {
      case "bytedance":
        return `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" aria-hidden="true"><rect x="3" y="7" width="3" height="10" rx="1.5" fill="#325AB4"/><rect x="8.5" y="10" width="3" height="8" rx="1.5" fill="#2E86DE"/><rect x="14" y="6" width="3" height="11" rx="1.5" fill="#00C2D1"/><rect x="19" y="4" width="3" height="14" rx="1.5" fill="#38E4C7"/></svg>`;
      case "cloudflare":
        return `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M17.6 15.8H6.5a3.5 3.5 0 0 1-.4-7A5.2 5.2 0 0 1 16 7.5a3.8 3.8 0 0 1 1.6 8.3Z" fill="#F38020"/><path d="M18.2 15.8h1.3a2.4 2.4 0 0 0 .2-4.8" stroke="#FAAE40" stroke-width="1.6" stroke-linecap="round"/></svg>`;
      case "youtube":
        return `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"><rect x="2" y="5" width="20" height="14" rx="4.2" fill="#FF0033"/><path d="M10 9.2L15.4 12L10 14.8V9.2Z" fill="#FFFFFF"/></svg>`;
      case "claude":
        return `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" aria-hidden="true"><g stroke="#D97757" stroke-width="2.1" stroke-linecap="round"><path d="M12 3.2V20.8"/><path d="M3.2 12H20.8"/><path d="M5.8 5.8L18.2 18.2"/><path d="M18.2 5.8L5.8 18.2"/></g><circle cx="12" cy="12" r="2.2" fill="#D97757"/></svg>`;
      default:
        return `<svg width="14" height="14" viewBox="0 0 20 20" fill="none" aria-hidden="true"><circle cx="10" cy="10" r="7" stroke="currentColor" stroke-width="1.5"/></svg>`;
    }
  }

  function collapseBtnHTML(key) {
    const collapsed = S.isCollapsed(key);
    const label = collapsed ? "展开" : "收起";
    return `
      <button class="collapse-btn ${collapsed ? "is-collapsed" : ""}" data-collapse-key="${key}" type="button" aria-expanded="${collapsed ? "false" : "true"}" aria-label="${label}" title="${label}">
        <svg class="collapse-chevron" width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true">
          <path d="M4.2 6.2L8 10L11.8 6.2" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"/>
        </svg>
      </button>`;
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
    const hostMap = { bytedance: "国内直连", cloudflare: "1.1.1.1", youtube: "youtube.com", claude: "anthropic.com" };
    const defaultSites = [
      { id: "bytedance", name: "字节跳动", pending: true },
      { id: "cloudflare", name: "Cloudflare", pending: true },
      { id: "youtube", name: "YouTube", pending: true },
      { id: "claude", name: "Claude", pending: true }
    ];
    const displaySites = sites.length ? sites : defaultSites;

    const probeHTML = displaySites
      .map((s) => {
        const pending = Boolean(s.pending);
        const cls = pending ? "muted" : !s.ok ? "err" : s.ms <= 120 ? "ok" : "warn";
        const bars = pending ? "" : !s.ok ? "s1" : s.ms <= 60 ? "s4" : s.ms <= 125 ? "s3" : "s2";
        const valText = pending ? (S.data.sitesLoading ? "探测中…" : "待测") : s.ok ? `${s.ms} ms` : "超时";
        return `
          <div class="probe-cell">
            <div class="probe-top">
              <div class="probe-title-wrap">
                <span class="site-logo">${siteLogoSVG(s.id)}</span>
                <span class="probe-name">${P.escapeHTML(s.name)}</span>
              </div>
              <div class="signal-bars ${bars}" aria-hidden="true"><span></span><span></span><span></span><span></span></div>
            </div>
            <div class="probe-bottom">
              <span class="probe-ms mono num ${cls}">${valText}</span>
              <span class="probe-host mono">${hostMap[s.id] || ""}</span>
            </div>
          </div>`;
      })
      .join("");

    const groupTabsHTML = groups
      .map((g) => {
        const cnt = P.matchNodesLocally(g, nodes).length;
        const active = activeGroup && g.id === activeGroup.id;
        return `<button class="group-tab num ${active ? "active" : ""}" data-ov-group="${P.escapeHTML(g.id)}" type="button">${P.escapeHTML(g.name)} · ${cnt}</button>`;
      })
      .join("");

    const ovCollapsed = S.isCollapsed("overviewNodes");
    const matchesSel = (sel, n) => Boolean(sel) && (sel === n.id || sel === n.tag || sel === n.name);
    const activeNode = matched.length
      ? matched.find((n) => matchesSel(activeGroup.selectedNode, n)) || matched[0]
      : null;

    const nodeTilesHTML = matched.length
      ? matched
          .map((n) => {
            const isSel = activeNode ? n.id === activeNode.id : false;
            const latText = n.udpOnly ? "UDP" : n.alive && n.latencyMs > 0 ? `${n.latencyMs} ms` : n.latencyMs === 0 ? "超时" : "未测";
            const latCls = n.udpOnly ? "" : n.alive ? (n.latencyMs <= 100 ? "ok" : "warn") : n.latencyMs === 0 ? "err" : "";
            const dispName = P.displayNodeName(n.name || n.tag);
            return `
              <button class="node-tile ${isSel ? "selected" : ""}" data-select-group="${P.escapeHTML(activeGroup.id)}" data-select-node="${P.escapeHTML(n.id || n.tag)}" type="button">
                <div class="node-tile-left">
                  <span class="radio-mark" aria-hidden="true">${CHECK_SVG}</span>
                  <div class="node-tile-info">
                    <div class="node-tile-name">${P.flagSVG(n.region, 16)}<span>${P.escapeHTML(dispName)}</span></div>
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

    const ovCollapsedHTML = activeNode
      ? (() => {
          const latText = activeNode.udpOnly ? "UDP" : activeNode.alive && activeNode.latencyMs > 0 ? `${activeNode.latencyMs} ms` : activeNode.latencyMs === 0 ? "超时" : "未测";
          const latCls = activeNode.udpOnly ? "" : activeNode.alive ? (activeNode.latencyMs <= 100 ? "ok" : "warn") : activeNode.latencyMs === 0 ? "err" : "";
          return `
            <button class="collapsed-summary" id="btn-ov-expand-summary" type="button">
              <div class="collapsed-summary-left">
                ${P.flagSVG(activeNode.region, 16)}
                <span class="collapsed-summary-label">当前出口</span>
                <span class="collapsed-summary-val">${P.escapeHTML(P.displayNodeName(activeNode.name || activeNode.tag))}</span>
                <span class="lat-badge mono num ${latCls}">${latText}</span>
              </div>
              <span class="collapsed-summary-meta num">已折叠 · 共 ${matched.length} 个节点</span>
            </button>`;
        })()
      : `<div class="collapsed-summary static"><span class="collapsed-summary-meta">当前策略组暂无可用节点</span></div>`;

    const cName = coreLabel(rt);
    const coreFallbackVer = rt.engine === "dae" ? "dae" : "honk-core";
    root.innerHTML = `
      <div class="page-head">
        <div>
          <h1 class="page-title">总览</h1>
          <p class="page-sub">透明代理状态与出口路由控制</p>
        </div>
        <button class="version-pill mono" id="btn-engine-pill" type="button" title="点击前往设置切换内核" style="cursor:pointer">
          <span class="status-dot ${rt.running ? "ok" : "err"}"></span>
          <span>${P.escapeHTML(rt.coreVersion || coreFallbackVer)}</span>
        </button>
      </div>

      <!-- Hero Control Surface -->
      <section class="sheet">
        <div class="hero-row">
          <div class="hero-left">
            <button class="power-switch ${rt.running ? "on" : ""}" id="btn-power-toggle" role="switch" aria-checked="${rt.running ? "true" : "false"}" aria-label="启停 ${cName} 服务" type="button">
              <span class="power-knob"></span>
            </button>
            <div>
              <div class="hero-title-line">
                <span class="hero-title">${rt.running ? `${cName} 加速已开启` : `${cName} 加速已暂停`}</span>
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
        <div class="sheet-head ov-group-head ${ovCollapsed ? "compact" : ""}">
          <div class="group-tabs">${groupTabsHTML}</div>
          <div class="sheet-actions ov-group-actions">
            <span class="section-label ov-mobile-label">出口节点</span>
            <div class="ov-action-btns">
              <button class="text-action" id="btn-ov-speedtest" type="button">
                <svg width="14" height="14" viewBox="0 0 20 20" fill="none"><path d="M11 2.5L4.5 11H10L9 17.5L15.5 9H10L11 2.5Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg>
                <span>测速</span>
              </button>
              ${collapseBtnHTML("overviewNodes")}
            </div>
          </div>
        </div>
        ${ovCollapsed ? ovCollapsedHTML : `<div class="node-grid">${nodeTilesHTML}</div>`}
      </section>

      ${renderRoutingFlowHTML(st)}
    `;

    bindRoutingFlowInteractions(root);

    $("#btn-engine-pill")?.addEventListener("click", () => {
      S.data.settingsSubTab = "advanced";
      switchTab("settings");
    });

    $("#btn-power-toggle")?.addEventListener("click", async () => {
      const action = rt.running ? "stop" : "start";
      await runRuntimeAction(action, rt.running ? `${cName} 已暂停` : `${cName} 已开启`);
    });

    $$("[data-mode]", root).forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          const res = await S.request("/api/v1/runtime/mode", {
            method: "POST",
            body: JSON.stringify({ mode: btn.dataset.mode })
          });
          S.data.runtime = res.runtime;
          if (S.data.tab === "overview") renderOverview(root);
          S.toast(`已切换至${btn.textContent}模式`);
        } catch (e) {
          S.toast(e.message, "err");
        }
      });
    });

    $("#btn-retest-sites")?.addEventListener("click", async () => {
      S.data.sitesLoading = true;
      S.data.sites = [];
      renderOverview(root);
      try {
        const res = await S.request("/api/v1/probe/connectivity");
        S.data.sites = res.sites || [];
        S.toast("连通性探测已刷新");
      } catch (e) {
        S.toast(e.message, "err");
      } finally {
        S.data.sitesLoading = false;
        if (S.data.tab === "overview") renderOverview(root);
      }
    });

    $("#btn-ov-speedtest")?.addEventListener("click", runNodeSpeedtest);
    $("#btn-ov-go-nodes")?.addEventListener("click", () => switchTab("nodes"));
    $("[data-collapse-key='overviewNodes']", root)?.addEventListener("click", () => {
      S.toggleCollapse("overviewNodes");
      renderOverview(root);
    });
    $("#btn-ov-expand-summary", root)?.addEventListener("click", () => {
      S.setCollapsed("overviewNodes", false);
      renderOverview(root);
    });

    $$("[data-ov-group]", root).forEach((btn) => {
      btn.addEventListener("click", () => {
        S.data.overviewGroupId = btn.dataset.ovGroup;
        renderOverview(root);
      });
    });

    $$("[data-select-group]", root).forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          const picked = (S.data.state?.nodes || []).find((n) => n.id === btn.dataset.selectNode || n.tag === btn.dataset.selectNode);
          const res = await S.request("/api/v1/runtime/select", {
            method: "POST",
            body: JSON.stringify({ groupId: btn.dataset.selectGroup, nodeName: btn.dataset.selectNode })
          });
          S.data.state = res.state;
          S.toast(`出口已切换至 ${P.displayNodeName(picked?.name || btn.dataset.selectNode)}`);
          if (S.data.tab === "overview") renderOverview(root);
        } catch (e) {
          S.toast(e.message, "err");
        }
      });
    });
  }

  // ==================== 1.5 Traffic (Minimalist SVG Sparkline + Top Rankings) ====================
  function buildSmoothPath(pts) {
    if (!pts.length) return "";
    if (pts.length === 1) return `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`;
    let d = `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`;
    for (let i = 0; i < pts.length - 1; i++) {
      const p0 = pts[Math.max(0, i - 1)];
      const p1 = pts[i];
      const p2 = pts[i + 1];
      const p3 = pts[Math.min(pts.length - 1, i + 2)];
      const cp1x = p1.x + (p2.x - p0.x) / 6;
      const cp1y = p1.y + (p2.y - p0.y) / 6;
      const cp2x = p2.x - (p3.x - p1.x) / 6;
      const cp2y = p2.y - (p3.y - p1.y) / 6;
      d += ` C ${cp1x.toFixed(1)} ${cp1y.toFixed(1)}, ${cp2x.toFixed(1)} ${cp2y.toFixed(1)}, ${p2.x.toFixed(1)} ${p2.y.toFixed(1)}`;
    }
    return d;
  }

  function renderSparklineSVG(samples) {
    const W = 760;
    const H = 184;
    const padL = 68;
    const padR = 14;
    const padT = 14;
    const padB = 26;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;
    const baseY = padT + plotH;

    if (!samples || samples.length < 2) {
      return `<div class="empty-state" style="padding:36px 16px"><p>正在采集实时速率样本…</p></div>`;
    }

    const maxVal = Math.max(
      128 * 1024,
      ...samples.map((s) => Math.max(s.down || 0, s.up || 0))
    ) * 1.12;

    const toPts = (key) =>
      samples.map((s, i) => ({
        x: padL + (i / (samples.length - 1)) * plotW,
        y: baseY - ((s[key] || 0) / maxVal) * plotH
      }));

    const dlPts = toPts("down");
    const ulPts = toPts("up");
    const dlPath = buildSmoothPath(dlPts);
    const ulPath = buildSmoothPath(ulPts);
    const dlArea = `${dlPath} L ${dlPts[dlPts.length - 1].x.toFixed(1)} ${baseY} L ${dlPts[0].x.toFixed(1)} ${baseY} Z`;

    const yTicks = [1, 0.5, 0].map((frac) => {
      const y = padT + (1 - frac) * plotH;
      const label = frac === 0 ? "0" : P.formatSpeed(maxVal * frac);
      return `
        <line class="spark-grid-line" x1="${padL}" y1="${y.toFixed(1)}" x2="${W - padR}" y2="${y.toFixed(1)}" />
        <text class="spark-axis-label" x="${padL - 8}" y="${(y + 3.5).toFixed(1)}" text-anchor="end">${P.escapeHTML(label)}</text>
      `;
    }).join("");

    const xTickIndices = [0, Math.floor(samples.length / 2), samples.length - 1];
    const xTicks = xTickIndices.map((idx, pos) => {
      const x = padL + (idx / (samples.length - 1)) * plotW;
      const anchor = pos === 0 ? "start" : pos === 2 ? "end" : "middle";
      return `<text class="spark-axis-label" x="${x.toFixed(1)}" y="${H - 6}" text-anchor="${anchor}">${P.escapeHTML(samples[idx]?.time || "")}</text>`;
    }).join("");

    const lastDl = dlPts[dlPts.length - 1];
    const lastUl = ulPts[ulPts.length - 1];

    return `
      <svg class="spark-svg" viewBox="0 0 ${W} ${H}" role="img" aria-label="实时下载上传速率走势图">
        <defs>
          <linearGradient id="spark-dl-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="var(--accent)" stop-opacity="0.22" />
            <stop offset="100%" stop-color="var(--accent)" stop-opacity="0.01" />
          </linearGradient>
        </defs>
        ${yTicks}
        ${xTicks}
        <path d="${dlArea}" fill="url(#spark-dl-fill)" />
        <path d="${dlPath}" fill="none" stroke="var(--accent)" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" />
        <path d="${ulPath}" fill="none" stroke="#7c6ef6" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" opacity="0.88" />
        <circle cx="${lastDl.x.toFixed(1)}" cy="${lastDl.y.toFixed(1)}" r="3.4" fill="var(--accent)" />
        <circle cx="${lastUl.x.toFixed(1)}" cy="${lastUl.y.toFixed(1)}" r="2.8" fill="#7c6ef6" />
      </svg>
    `;
  }

  function renderRankListHTML(items, showFlags) {
    if (!items || !items.length) {
      return `<div class="empty-state" style="padding:26px 12px"><p>暂无活跃流量记录</p></div>`;
    }
    const maxTotal = Math.max(1, ...items.map((it) => (it.down || 0) + (it.up || 0)));
    return `<div class="rank-list">${items
      .map((it) => {
        const total = (it.down || 0) + (it.up || 0);
        const dlPct = Math.max(1, Math.min(100, ((it.down || 0) / maxTotal) * 100));
        const ulPct = Math.max(0, Math.min(100 - dlPct, ((it.up || 0) / maxTotal) * 100));
        const icon = showFlags
          ? it.region
            ? P.flagSVG(it.region, 15)
            : `<span class="status-dot ok"></span>`
          : "";
        const rankLabel = showFlags ? P.displayNodeName(it.name) : it.name;
        return `
          <div class="rank-row">
            <div class="rank-row-top">
              <div class="rank-name ${showFlags ? "" : "mono"}">${icon}<span title="${P.escapeHTML(it.name)}">${P.escapeHTML(rankLabel)}</span></div>
              <div class="rank-vals mono num">
                <span>↓ ${P.formatBytes(it.down || 0)}</span>
                <span>↑ ${P.formatBytes(it.up || 0)}</span>
                <span class="rank-share">${(it.share || 0).toFixed(1)}%</span>
              </div>
            </div>
            <div class="rank-bar-track">
              <div class="rank-bar-dl" style="width:${dlPct.toFixed(1)}%"></div>
              <div class="rank-bar-ul" style="width:${ulPct.toFixed(1)}%"></div>
            </div>
          </div>`;
      })
      .join("")}</div>`;
  }

  async function renderTraffic(root) {
    if (window.HonkTraffic) {
      await window.HonkTraffic.render(root, { S, P });
    }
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
              ? `<button class="btn btn-secondary" id="btn-open-import-nodes" type="button">+ 导入节点</button>
                 <button class="btn btn-primary" id="btn-open-import-sub" type="button">+ 添加订阅</button>`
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

    $("#btn-open-import-sub")?.addEventListener("click", () => openImportModal("sub"));
    $("#btn-open-import-nodes")?.addEventListener("click", () => openImportModal("nodes"));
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
    const ownNodes = nodes.filter((n) => !n.subId);

    if (!subs.length && !nodes.length) {
      container.innerHTML = `
        <section class="sheet empty-state">
          <h3>还没有添加机场订阅或自有节点</h3>
          <p>支持 Clash YAML、Surge INI、Sing-box JSON、Base64 与分享链接。系统会自动过滤到期信息节点，并跳过${S.data.runtime?.engine === "dae" ? "不支持的 Snell" : " Honk 不支持的 SSR / Snell"}。</p>
          <div style="display:flex;gap:10px;margin-top:4px">
            <button class="btn btn-secondary" id="btn-empty-import-nodes" type="button">+ 导入自有节点</button>
            <button class="btn btn-primary" id="btn-empty-import-sub" type="button">+ 添加机场订阅</button>
          </div>
        </section>
      `;
      $("#btn-empty-import-sub", container)?.addEventListener("click", () => openImportModal("sub"));
      $("#btn-empty-import-nodes", container)?.addEventListener("click", () => openImportModal("nodes"));
      return;
    }

    const PLANE_SVG = `<svg width="17" height="17" viewBox="0 0 24 24" fill="currentColor"><path d="M21 16v-2l-8-5V3.5A1.5 1.5 0 0 0 11.5 2 1.5 1.5 0 0 0 10 3.5V9l-8 5v2l8-2.5V19l-2 1.5V22l3.5-1 3.5 1v-1.5L13 19v-5.5l8 2.5Z"/></svg>`;

    const subCards = subs
      .map((sub) => {
        const used = (sub.usedUploadBytes || 0) + (sub.usedDownloadBytes || 0);
        const total = sub.totalTrafficBytes || 0;
        const remain = Math.max(0, total - used);
        const remainPct = total > 0 ? Math.max(2, Math.min(100, Math.round((remain / total) * 100))) : 0;
        let host = sub.url;
        try { host = new URL(sub.url).host; } catch { /* keep raw */ }
        const daysLeft = sub.expireUnix > 0 ? Math.max(0, Math.ceil((sub.expireUnix * 1000 - Date.now()) / 86400000)) : -1;
        const updatedText = sub.updatedAt ? new Date(sub.updatedAt).toLocaleString("zh-CN") : "-";
        return `
          <div class="sub-tower-card">
            <div class="sub-tower-top">
              <div class="sub-tower-id">
                <div class="plane-badge" aria-hidden="true">${PLANE_SVG}</div>
                <div>
                  <div class="row-title">
                    <span>${P.escapeHTML(sub.name)}</span>
                    <span class="tag num">${sub.nodeCount || 0} 个节点</span>
                    <span class="tag" style="background:var(--ok-soft);color:var(--ok)">已启用</span>
                  </div>
                  <div class="row-sub mono">${P.escapeHTML(host)}${sub.userAgent ? ` · ${P.escapeHTML(sub.userAgent)}` : ""}</div>
                </div>
              </div>
              <div class="row-right">
                <button class="btn btn-secondary btn-sm" data-sub-edit="${P.escapeHTML(sub.id)}" type="button">编辑</button>
                <button class="btn btn-secondary btn-sm" data-sub-copy="${P.escapeHTML(sub.url)}" type="button">复制链接</button>
                <button class="btn btn-secondary btn-sm" data-sub-refresh="${P.escapeHTML(sub.id)}" type="button">更新</button>
                <button class="btn btn-danger-text btn-sm" data-sub-del="${P.escapeHTML(sub.id)}" type="button">删除</button>
              </div>
            </div>
            ${
              total > 0
                ? `<div>
                     <div class="sub-tower-bar-meta num">
                       <span>剩余 ${P.formatBytes(remain)}</span>
                       <span>总流量 ${P.formatBytes(total)}</span>
                     </div>
                     <div class="sub-tower-track"><div class="sub-tower-fill" style="width:${remainPct}%"></div></div>
                   </div>`
                : ""
            }
            <div class="sub-tower-foot num">
              <span>最近更新：${P.escapeHTML(updatedText)}</span>
              <span>${daysLeft >= 0 ? `还剩 ${daysLeft} 天` : "长期有效"}</span>
            </div>
          </div>`;
      })
      .join("");

    const ownCards = ownNodes
      .map((n) => {
        const pb = P.protoBadge(n.protocol);
        const lat = n.udpOnly
          ? `<span class="lat-badge">UDP</span>`
          : n.alive && n.latencyMs > 0
          ? `<span class="lat-badge mono num ${n.latencyMs <= 100 ? "ok" : "warn"}">${n.latencyMs} ms</span>`
          : n.latencyMs === 0
          ? `<span class="lat-badge err">超时</span>`
          : "";
        return `
          <div class="own-node-card">
            <div class="own-node-left">
              <span class="proto-badge ${pb.cls}">${pb.letter}</span>
              <div class="own-node-meta">
                <div class="own-node-title">${P.flagSVG(n.region, 16)}<span>${P.escapeHTML(P.displayNodeName(n.name))}</span><button class="tag tag-region ${n.regionCustom ? "custom" : ""}" data-edit-region="${P.escapeHTML(n.id)}" type="button" title="点击自定义地区">${P.escapeHTML(n.region || "OTHER")}</button></div>
                <div class="own-node-sub mono">${P.escapeHTML((n.protocol || "").toUpperCase())} · ${P.escapeHTML(n.address)}:${n.port}</div>
              </div>
            </div>
            <div class="row-right" style="gap:6px">
              ${lat}
              <button class="btn btn-secondary btn-sm" data-node-edit="${P.escapeHTML(n.id)}" type="button">编辑</button>
              <button class="btn btn-ghost btn-sm" data-node-del="${P.escapeHTML(n.id)}" type="button" title="移除节点">✕</button>
            </div>
          </div>`;
      })
      .join("");

    const regionCounts = { ALL: nodes.length };
    const regionDisplay = { ALL: "全部", OTHER: "其他" };
    nodes.forEach((n) => {
      const raw = String(n.region || "OTHER").trim() || "OTHER";
      const key = raw.toUpperCase();
      regionCounts[key] = (regionCounts[key] || 0) + 1;
      if (!regionDisplay[key]) regionDisplay[key] = raw;
    });
    const coreSet = new Set(P.coreRegions);
    const otherRegions = Object.keys(regionCounts)
      .filter((k) => k !== "ALL" && k !== "OTHER" && !coreSet.has(k))
      .sort((a, b) => (regionCounts[b] - regionCounts[a]) || a.localeCompare(b));
    const regionKeys = [
      "ALL",
      ...P.coreRegions.filter((c) => regionCounts[c]),
      ...otherRegions,
      ...(regionCounts.OTHER ? ["OTHER"] : [])
    ];
    if (S.data.nodeRegionFilter !== "ALL" && !regionCounts[S.data.nodeRegionFilter]) {
      S.data.nodeRegionFilter = "ALL";
    }
    const maxCompactPills = 10;
    const hasMoreRegions = regionKeys.length > maxCompactPills;
    let visibleRegionKeys = regionKeys;
    if (hasMoreRegions && !S.data.regionsExpanded) {
      visibleRegionKeys = regionKeys.slice(0, maxCompactPills);
      if (!visibleRegionKeys.includes(S.data.nodeRegionFilter)) {
        visibleRegionKeys = [...visibleRegionKeys.slice(0, maxCompactPills - 1), S.data.nodeRegionFilter];
      }
    }
    const regionPills =
      visibleRegionKeys
        .map((code) => {
          const label = code === "ALL" ? "全部" : code === "OTHER" ? "其他" : regionDisplay[code] || code;
          return `<button class="filter-pill num ${S.data.nodeRegionFilter === code ? "active" : ""}" data-region-pill="${P.escapeHTML(code)}" title="${P.escapeHTML(P.regionLabel(label))}" type="button">${P.escapeHTML(label)} ${regionCounts[code] || 0}</button>`;
        })
        .join("") +
      (hasMoreRegions
        ? `<button class="filter-pill more-pill num" id="btn-toggle-more-regions" type="button">${S.data.regionsExpanded ? "收起地区" : `+${regionKeys.length - visibleRegionKeys.length} 地区`}</button>`
        : "");

    const filteredNodes = nodes.filter((n) => {
      if (S.data.nodeRegionFilter !== "ALL" && String(n.region || "OTHER").trim().toUpperCase() !== S.data.nodeRegionFilter) return false;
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
            const sourceTag = n.subId ? "" : `<span class="tag tag-accent">自有</span>`;
            return `
              <div class="list-row">
                <div class="row-main">
                  <div class="row-title">
                    ${P.flagSVG(n.region, 16)}
                    <span>${P.escapeHTML(P.displayNodeName(n.name))}</span>
                    <span class="tag">${P.escapeHTML((n.protocol || "").toUpperCase())}</span>
                    <button class="tag tag-region ${n.regionCustom ? "custom" : ""}" data-edit-region="${P.escapeHTML(n.id)}" type="button" title="点击自定义地区">${P.escapeHTML(n.region || "OTHER")}</button>
                    ${sourceTag}
                  </div>
                  <div class="row-sub mono">${P.escapeHTML(n.address)}:${n.port}</div>
                </div>
                <div class="row-right">
                  ${lat}
                  <label class="switch">
                    <input type="checkbox" data-node-toggle="${P.escapeHTML(n.id)}" ${n.enabled ? "checked" : ""} />
                    <span class="switch-slider"></span>
                  </label>
                  <button class="btn btn-ghost btn-sm row-hover-btn" data-node-edit="${P.escapeHTML(n.id)}" type="button">编辑</button>
                  <button class="btn btn-ghost btn-sm row-hover-btn" data-node-del="${P.escapeHTML(n.id)}" type="button">移除</button>
                </div>
              </div>`;
          })
          .join("")
      : `<div class="empty-state"><p>当前筛选下没有匹配的节点</p></div>`;

    const subsCollapsed = S.isCollapsed("subsList");
    const ownCollapsed = S.isCollapsed("ownNodes");
    const allCollapsed = S.isCollapsed("allNodes");
    const subNamesSummary = subs.map((s) => `${s.name} (${s.nodeCount || 0})`).join(" · ");

    container.innerHTML = `
      ${
        subs.length
          ? `<div>
               <div class="sheet-head" style="margin-bottom:${subsCollapsed ? "6px" : "8px"};padding:0 4px">
                 <span class="section-label">机场订阅</span>
                 <div class="sheet-actions">
                   <span class="small muted num">${subs.length} 个来源</span>
                   ${collapseBtnHTML("subsList")}
                 </div>
               </div>
               ${
                 subsCollapsed
                   ? `<button class="collapsed-summary sheet-like" data-expand-key="subsList" type="button">
                        <span class="collapsed-summary-val">${P.escapeHTML(subNamesSummary)}</span>
                        <span class="collapsed-summary-meta num">已折叠 · 点击展开</span>
                      </button>`
                   : `<div class="sheet-flush">${subCards}</div>`
               }
             </div>`
          : ""
      }

      ${
        ownNodes.length
          ? `<div>
               <div class="sheet-head" style="margin-bottom:${ownCollapsed ? "6px" : "8px"};padding:0 4px">
                 <span class="section-label">自有节点</span>
                 <div class="sheet-actions">
                   <span class="small muted num">${ownNodes.length} 个</span>
                   ${collapseBtnHTML("ownNodes")}
                 </div>
               </div>
               ${
                 ownCollapsed
                   ? `<button class="collapsed-summary sheet-like" data-expand-key="ownNodes" type="button">
                        <span class="collapsed-summary-val">共 ${ownNodes.length} 个自有节点</span>
                        <span class="collapsed-summary-meta num">已折叠 · 点击展开</span>
                      </button>`
                   : `<div class="own-node-grid">${ownCards}</div>`
               }
             </div>`
          : ""
      }

      <div>
        <div class="sheet-head" style="margin-bottom:${allCollapsed ? "6px" : "10px"};padding:0 4px">
          <div class="filter-pills">${regionPills}</div>
          <div class="sheet-actions">
            <input type="text" id="node-search-input" style="width:190px;min-height:32px;padding:5px 10px" placeholder="搜索节点、协议或地址…" value="${P.escapeHTML(S.data.nodeSearch)}" />
            <button class="text-action" id="btn-nodes-speedtest" type="button">测速</button>
            ${collapseBtnHTML("allNodes")}
          </div>
        </div>
        ${
          allCollapsed
            ? `<button class="collapsed-summary sheet-like" data-expand-key="allNodes" type="button">
                 <span class="collapsed-summary-val">当前筛选共 ${filteredNodes.length} 个节点</span>
                 <span class="collapsed-summary-meta num">已折叠 · 点击展开</span>
               </button>`
            : `<div class="sheet-flush">${nodeRows}</div>`
        }
      </div>
    `;

    $$("[data-collapse-key]", container).forEach((b) => {
      b.addEventListener("click", () => {
        S.toggleCollapse(b.dataset.collapseKey);
        renderSubsSubTab(container);
      });
    });
    $$("[data-expand-key]", container).forEach((b) => {
      b.addEventListener("click", () => {
        S.setCollapsed(b.dataset.expandKey, false);
        renderSubsSubTab(container);
      });
    });

    $("#btn-nodes-speedtest", container)?.addEventListener("click", runNodeSpeedtest);
    $("#node-search-input", container)?.addEventListener("input", (e) => {
      S.data.nodeSearch = e.target.value;
      if (S.data.nodeSearch.trim() && S.isCollapsed("allNodes")) {
        S.setCollapsed("allNodes", false);
      }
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

    $("#btn-toggle-more-regions", container)?.addEventListener("click", () => {
      S.data.regionsExpanded = !S.data.regionsExpanded;
      renderSubsSubTab(container);
    });

    $$("[data-edit-region]", container).forEach((b) => {
      b.addEventListener("click", () => openNodeRegionModal(b.dataset.editRegion));
    });

    $$("[data-sub-edit]", container).forEach((b) => {
      b.addEventListener("click", () => openEditSubModal(b.dataset.subEdit));
    });

    $$("[data-sub-copy]", container).forEach((b) => {
      b.addEventListener("click", async () => {
        try {
          await P.copyText(b.dataset.subCopy);
          S.toast("已复制订阅链接");
        } catch {
          S.toast("复制失败", "warn");
        }
      });
    });

    $$("[data-node-edit]", container).forEach((b) => {
      b.addEventListener("click", () => openEditNodeModal(b.dataset.nodeEdit));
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
        const removedNodeIds = new Set(S.data.state.nodes.filter((n) => n.subId === id).map((n) => n.id));
        S.data.state.subscriptions = S.data.state.subscriptions.filter((s) => s.id !== id);
        S.data.state.nodes = S.data.state.nodes.filter((n) => n.subId !== id);
        (S.data.state.groups || []).forEach((g) => {
          if (g.filter && Array.isArray(g.filter.subIds)) {
            g.filter.subIds = g.filter.subIds.filter((sid) => sid !== id);
          }
          if (removedNodeIds.has(g.selectedNode)) {
            g.selectedNode = "";
          }
        });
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

  function openNodeRegionModal(nodeId) {
    const nodes = S.data.state?.nodes || [];
    const node = nodes.find((n) => n.id === nodeId);
    if (!node) return;

    const currentRegion = String(node.region || "OTHER").trim() || "OTHER";
    const presetSet = new Set(P.regions.map((r) => r.code));
    const existingCustom = [];
    const seenCustom = new Set();
    nodes.forEach((n) => {
      if (!n.regionCustom) return;
      const r = String(n.region || "").trim();
      const up = r.toUpperCase();
      if (r && up !== "OTHER" && !presetSet.has(up) && !seenCustom.has(up)) {
        seenCustom.add(up);
        existingCustom.push(r);
      }
    });

    const quickChoices = [
      ...existingCustom.map((c) => ({ code: c, label: c })),
      ...P.regions.slice(0, 20).map((r) => ({ code: r.code, label: r.label })),
      { code: "OTHER", label: "OTHER · 其他" }
    ];

    const pillsHTML = quickChoices
      .map((item) => {
        const active = item.code.toUpperCase() === currentRegion.toUpperCase();
        return `<button class="filter-pill ${active ? "active" : ""}" data-pick-region="${P.escapeHTML(item.code)}" type="button">${P.escapeHTML(item.label)}</button>`;
      })
      .join("");

    openModal(
      "自定义节点地区",
      `
        <div class="region-modal-node">
          ${P.flagSVG(currentRegion, 18)}
          <div style="min-width:0">
            <div class="region-modal-name">${P.escapeHTML(P.displayNodeName(node.name))}</div>
            <div class="small muted">当前地区：${P.escapeHTML(P.regionLabel(currentRegion))}${node.regionCustom ? "（已自定义）" : "（自动识别）"}</div>
          </div>
        </div>
        <label class="field">
          <span>自定义地区标签（支持国家码或中文，如 MY、家宽、IPLC）</span>
          <input type="text" id="m-region-input" maxlength="16" value="${P.escapeHTML(currentRegion === "OTHER" ? "" : currentRegion)}" placeholder="输入自定义地区，或点击下方快捷选择" />
        </label>
        <div class="field" style="margin-top:14px">
          <span>快捷选择</span>
          <div class="filter-pills" style="max-height:176px;overflow-y:auto">${pillsHTML}</div>
        </div>
      `,
      `
        <button class="btn btn-ghost btn-sm" id="btn-m-region-auto" type="button">恢复自动识别</button>
        <div style="flex:1"></div>
        <button class="btn btn-secondary btn-sm" data-close-modal type="button">取消</button>
        <button class="btn btn-primary btn-sm" id="btn-m-region-save" type="button">保存地区</button>
      `
    );

    const submitRegion = async (regionVal, auto = false) => {
      try {
        const res = await S.request("/api/v1/nodes/region", {
          method: "POST",
          body: JSON.stringify({ id: node.id, region: regionVal, auto })
        });
        S.data.state = res.state;
        S.markDirty();
        closeModal();
        S.toast(auto ? `已恢复自动识别：${res.node?.region || "OTHER"}` : `地区已设为 ${res.node?.region || regionVal}`);
        renderCurrentPage();
      } catch (e) {
        S.toast(e.message, "err");
      }
    };

    const inp = $("#m-region-input");
    inp?.focus();
    inp?.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        const v = inp.value.trim();
        if (v) submitRegion(v, false);
      }
    });

    $("#btn-m-region-save")?.addEventListener("click", () => {
      const v = inp?.value.trim() || "";
      if (!v) {
        S.toast("请输入地区标签或点选快捷地区", "warn");
        return;
      }
      submitRegion(v, false);
    });

    $("#btn-m-region-auto")?.addEventListener("click", () => submitRegion("", true));

    $$("[data-pick-region]").forEach((btn) => {
      btn.addEventListener("click", () => submitRegion(btn.dataset.pickRegion, false));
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
    let sheetRegionsExpanded = false;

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

      const availRegions = [];
      const seenReg = new Set();
      const pushReg = (code) => {
        const raw = String(code || "").trim();
        const up = raw.toUpperCase();
        if (!raw || seenReg.has(up)) return;
        seenReg.add(up);
        availRegions.push(raw);
      };
      P.coreRegions.forEach(pushReg);
      const nodeRegCounts = {};
      (st.nodes || []).forEach((n) => {
        const raw = String(n.region || "OTHER").trim() || "OTHER";
        const up = raw.toUpperCase();
        nodeRegCounts[up] = (nodeRegCounts[up] || 0) + 1;
      });
      (st.nodes || [])
        .map((n) => String(n.region || "OTHER").trim() || "OTHER")
        .filter((r) => r.toUpperCase() !== "OTHER")
        .sort((a, b) => (nodeRegCounts[b.toUpperCase()] || 0) - (nodeRegCounts[a.toUpperCase()] || 0))
        .forEach(pushReg);
      (draft.filter.regions || []).forEach(pushReg);
      if (nodeRegCounts.OTHER) pushReg("OTHER");

      const draftRegSet = new Set((draft.filter.regions || []).map((r) => String(r).trim().toUpperCase()));
      const maxSheetRegs = 12;
      const hasMoreSheetRegs = availRegions.length > maxSheetRegs;
      let shownSheetRegs = availRegions;
      if (hasMoreSheetRegs && !sheetRegionsExpanded) {
        const base = availRegions.slice(0, maxSheetRegs);
        const baseSet = new Set(base.map((r) => r.toUpperCase()));
        const extraSelected = availRegions.filter((r) => draftRegSet.has(r.toUpperCase()) && !baseSet.has(r.toUpperCase()));
        shownSheetRegs = [...base, ...extraSelected];
      }
      const regPills =
        shownSheetRegs
          .map((code) => {
            const on = draftRegSet.has(code.toUpperCase());
            const cnt = nodeRegCounts[code.toUpperCase()] || 0;
            const label = code.toUpperCase() === "OTHER" ? "其他" : code;
            return `<button class="filter-pill num ${on ? "active" : ""}" data-sh-reg="${P.escapeHTML(code)}" title="${P.escapeHTML(P.regionLabel(code))}" type="button">${P.escapeHTML(label)}${cnt ? ` · ${cnt}` : ""}</button>`;
          })
          .join("") +
        (hasMoreSheetRegs
          ? `<button class="filter-pill more-pill num" id="btn-sh-more-regs" type="button">${sheetRegionsExpanded ? "收起地区" : `+${availRegions.length - shownSheetRegs.length} 地区`}</button>`
          : "");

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
                <span>调度策略（${coreLabel()} 适配）</span>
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

      $("#btn-sh-more-regs", root)?.addEventListener("click", () => {
        sheetRegionsExpanded = !sheetRegionsExpanded;
        renderSheet();
      });

      $$("[data-sh-reg]", root).forEach((b) => {
        b.addEventListener("click", () => {
          const target = b.dataset.shReg;
          const up = target.toUpperCase();
          const list = (draft.filter.regions || []).filter(Boolean);
          const exists = list.some((x) => String(x).trim().toUpperCase() === up);
          draft.filter.regions = exists
            ? list.filter((x) => String(x).trim().toUpperCase() !== up)
            : [...list, target];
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

  // ==================== 3. Routing (5 Clean Sub-tabs, Drag-to-Reorder + Source) ====================
  function renderRouting(root) {
    const subTab = S.data.routingSubTab;
    root.innerHTML = `
      <div class="page-head">
        <div>
          <h1 class="page-title">分流</h1>
          <p class="page-sub">常用场景、设备分流与自定义规则均支持拖拽排序，支持导入配置与附加源码片段</p>
        </div>
        <div class="head-right">
          <div class="segmented" role="tablist">
            <button class="seg-btn ${subTab === "presets" ? "active" : ""}" data-rt-sub="presets" type="button">常用场景</button>
            <button class="seg-btn ${subTab === "devices" ? "active" : ""}" data-rt-sub="devices" type="button">设备</button>
            <button class="seg-btn ${subTab === "rules" ? "active" : ""}" data-rt-sub="rules" type="button">自定义规则</button>
            <button class="seg-btn ${subTab === "dns" ? "active" : ""}" data-rt-sub="dns" type="button">DNS</button>
            <button class="seg-btn ${subTab === "source" ? "active" : ""}" data-rt-sub="source" type="button">导入与源码</button>
          </div>
          ${subTab === "devices" ? `<button class="btn btn-primary" id="btn-add-device" type="button">+ 添加设备</button>` : ""}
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

    $("#btn-add-device")?.addEventListener("click", () => openDeviceRuleModal(-1));
    $("#btn-add-rule")?.addEventListener("click", () => openRuleModal(-1));

    const body = $("#rt-sub-body", root);
    if (subTab === "presets") renderRoutingPresets(body);
    else if (subTab === "devices") renderRoutingDevices(body);
    else if (subTab === "rules") renderRoutingRules(body);
    else if (subTab === "dns") renderRoutingDNS(body);
    else renderRoutingSource(body);
  }

  function resolveActiveNodeForGroup(group, nodes) {
    const matched = P.matchNodesLocally(group, nodes);
    if (!matched.length) return null;
    if (group.selectedNode) {
      const hit = matched.find((n) => n.tag === group.selectedNode || n.name === group.selectedNode);
      if (hit) return hit;
    }
    const alive = matched.filter((n) => n.alive && n.latencyMs > 0).sort((a, b) => a.latencyMs - b.latencyMs);
    return alive[0] || matched[0];
  }

  function renderRoutingFlowHTML(st) {
    const r = st.routing || {};
    const groups = st.groups || [];
    const nodes = st.nodes || [];

    const chains = [];
    const pushProxyChain = (id, label, sub, groupName, badge) => {
      const g = groups.find((x) => x.name === groupName) || groups[0];
      const gName = g ? g.name : groupName || "proxy";
      const matchedCount = g ? P.matchNodesLocally(g, nodes).length : 0;
      const act = g ? resolveActiveNodeForGroup(g, nodes) : null;
      const exitTitle = act ? P.displayNodeName(act.name || act.tag) : "未匹配节点";
      const exitSub = act ? `${(act.protocol || "node").toUpperCase()} · ${act.alive && act.latencyMs > 0 ? act.latencyMs + " ms" : act.udpOnly ? "UDP" : "待测"}` : "请导入节点";
      chains.push({
        id,
        label,
        sub,
        ruleBadge: badge,
        kind: "proxy",
        groupId: `grp:${gName}`,
        groupTitle: gName,
        groupSub: g ? `${g.policy} · ${matchedCount} 节点` : "策略组",
        groupIndex: g ? groups.indexOf(g) : -1,
        exitId: act ? `exit:${act.id}` : `exit:none:${gName}`,
        exitTitle,
        exitSub,
        exitRegion: act ? act.region : "OTHER",
        exitPill: "PROXY"
      });
    };

    if (r.aiSplit) {
      pushProxyChain("sc-ai", "AI 专项服务", "OpenAI · Claude · Gemini", r.aiGroup || "ai_service", "AI");
    }
    if (r.mediaSplit) {
      pushProxyChain("sc-media", "国际流媒体", "Netflix · YouTube · Disney+", r.mediaGroup || "streaming", "流媒体");
    }
    if (r.fallback === "direct") {
      chains.push({
        id: "sc-fallback",
        label: "其余流量",
        sub: "未命中规则时直连",
        ruleBadge: "兜底",
        kind: "direct",
        groupId: "grp:DIRECT",
        groupTitle: "DIRECT",
        groupSub: "原生直连策略",
        groupIndex: -1,
        exitId: "exit:wan-direct",
        exitTitle: "本地宽带直连",
        exitSub: `WAN · ${st.global?.wanInterface || "auto"}`,
        exitRegion: "",
        exitPill: "DIRECT"
      });
    } else {
      pushProxyChain("sc-fallback", "默认海外流量", "全局规则兜底出口", r.fallback || "proxy", "兜底");
    }
    if (r.chinaDirect || r.privateDirect) {
      chains.push({
        id: "sc-direct",
        label: "国内与局域网",
        sub: [r.chinaDirect ? "大陆直连" : "", r.privateDirect ? "局域网" : "", r.steamDirect ? "Steam" : ""].filter(Boolean).join(" · "),
        ruleBadge: "CN",
        kind: "direct",
        groupId: "grp:DIRECT",
        groupTitle: "DIRECT",
        groupSub: "原生直连策略",
        groupIndex: -1,
        exitId: "exit:wan-direct",
        exitTitle: "本地宽带直连",
        exitSub: `WAN · ${st.global?.wanInterface || "auto"}`,
        exitRegion: "",
        exitPill: "DIRECT"
      });
    }
    if (r.blockAds) {
      chains.push({
        id: "sc-block",
        label: "广告与追踪",
        sub: "geosite:category-ads-all",
        ruleBadge: "ADS",
        kind: "block",
        groupId: "grp:BLOCK",
        groupTitle: "BLOCK",
        groupSub: "内核级拦截",
        groupIndex: -1,
        exitId: "exit:drop",
        exitTitle: "静默丢弃",
        exitSub: "零延迟拦截",
        exitRegion: "",
        exitPill: "BLOCK"
      });
    }

    const col1 = chains.map((c) => ({ id: c.id, title: c.label, sub: c.sub, badge: c.ruleBadge, kind: c.kind, chains: [c.id] }));
    const grpMap = new Map();
    const exitMap = new Map();
    chains.forEach((c) => {
      if (!grpMap.has(c.groupId)) {
        grpMap.set(c.groupId, {
          id: c.groupId,
          title: c.groupTitle,
          sub: c.groupSub,
          kind: c.kind,
          groupIndex: c.groupIndex,
          chains: []
        });
      }
      grpMap.get(c.groupId).chains.push(c.id);

      if (!exitMap.has(c.exitId)) {
        exitMap.set(c.exitId, {
          id: c.exitId,
          title: c.exitTitle,
          sub: c.exitSub,
          region: c.exitRegion,
          pill: c.exitPill,
          kind: c.kind,
          chains: []
        });
      }
      exitMap.get(c.exitId).chains.push(c.id);
    });

    const col2 = Array.from(grpMap.values());
    const col3 = Array.from(exitMap.values());

    const maxRows = Math.max(col1.length, col2.length, col3.length, 2);
    const cardH = 44;
    const gapY = 12;
    const topPad = 32;
    const botPad = 12;
    const svgH = topPad + maxRows * cardH + (maxRows - 1) * gapY + botPad;
    const svgW = 1080;
    const cardW = 272;
    const x1 = 20;
    const x2 = 404;
    const x3 = 788;

    const layoutCol = (items, x) => {
      const totalH = items.length * cardH + (items.length - 1) * gapY;
      const startY = topPad + (svgH - topPad - botPad - totalH) / 2;
      const map = new Map();
      items.forEach((it, idx) => {
        const y = startY + idx * (cardH + gapY);
        map.set(it.id, { ...it, x, y, cy: y + cardH / 2 });
      });
      return map;
    };

    const pos1 = layoutCol(col1, x1);
    const pos2 = layoutCol(col2, x2);
    const pos3 = layoutCol(col3, x3);

    const cubic = (ax, ay, bx, by) => {
      const mx = (ax + bx) / 2;
      return `M ${ax} ${ay} C ${mx} ${ay}, ${mx} ${by}, ${bx} ${by}`;
    };

    const edges = [];
    const seen23 = new Set();
    let edgeSeq = 0;
    chains.forEach((c) => {
      const a = pos1.get(c.id);
      const b = pos2.get(c.groupId);
      const e = pos3.get(c.exitId);
      if (a && b) {
        edgeSeq++;
        const edgeCls = c.kind === "direct" ? "direct-edge" : c.kind === "block" ? "block-edge" : "rule-edge";
        const pColor = c.kind === "direct" ? "#f59e0b" : c.kind === "block" ? "#ef4444" : "#7c6ef6";
        edges.push({ id: `fe-${edgeSeq}`, path: cubic(a.x + cardW, a.cy, b.x, b.cy), edgeCls, pColor, chains: [c.id], dur: 1.2 + (edgeSeq % 3) * 0.14 });
      }
      const k23 = `${c.groupId}|${c.exitId}`;
      if (b && e && !seen23.has(k23)) {
        seen23.add(k23);
        edgeSeq++;
        const sharedChains = chains.filter((x) => x.groupId === c.groupId && x.exitId === c.exitId).map((x) => x.id);
        const edgeCls = c.kind === "direct" ? "direct-edge" : c.kind === "block" ? "block-edge" : "proxy-edge";
        const pColor = c.kind === "direct" ? "#f59e0b" : c.kind === "block" ? "#ef4444" : "#10b981";
        edges.push({ id: `fe-${edgeSeq}`, path: cubic(b.x + cardW, b.cy, e.x, e.cy), edgeCls, pColor, chains: sharedChains, dur: 1.15 + (edgeSeq % 3) * 0.14 });
      }
    });

    const trunc = (s, max) => (s && s.length > max ? s.slice(0, max - 1) + "…" : s || "");

    const miniFlagSVG = (region, x, y) => {
      const c = String(region || "").toUpperCase();
      const map = {
        HK: `<rect x="${x}" y="${y}" width="15" height="10.5" rx="2" fill="#DE2910"/><circle cx="${x + 7.5}" cy="${y + 5.25}" r="2.2" fill="#fff"/>`,
        TW: `<rect x="${x}" y="${y}" width="15" height="10.5" rx="2" fill="#FE0000"/><rect x="${x}" y="${y}" width="7.5" height="5.25" rx="1" fill="#000095"/><circle cx="${x + 3.75}" cy="${y + 2.6}" r="1.4" fill="#fff"/>`,
        JP: `<rect x="${x}" y="${y}" width="15" height="10.5" rx="2" fill="#fff" stroke="rgba(128,128,128,0.28)" stroke-width="0.6"/><circle cx="${x + 7.5}" cy="${y + 5.25}" r="2.8" fill="#BC002D"/>`,
        SG: `<rect x="${x}" y="${y}" width="15" height="5.25" rx="1" fill="#EF3340"/><rect x="${x}" y="${y + 5.25}" width="15" height="5.25" rx="1" fill="#fff"/><circle cx="${x + 4.2}" cy="${y + 2.7}" r="1.6" fill="#fff"/>`,
        US: `<rect x="${x}" y="${y}" width="15" height="10.5" rx="2" fill="#B22234"/><rect x="${x}" y="${y + 2.5}" width="15" height="1.5" fill="#fff"/><rect x="${x}" y="${y + 5.5}" width="15" height="1.5" fill="#fff"/><rect x="${x}" y="${y + 8.5}" width="15" height="1.5" fill="#fff"/><rect x="${x}" y="${y}" width="7" height="5.5" rx="1" fill="#3C3B6E"/>`,
        KR: `<rect x="${x}" y="${y}" width="15" height="10.5" rx="2" fill="#fff" stroke="rgba(128,128,128,0.28)" stroke-width="0.6"/><circle cx="${x + 7.5}" cy="${y + 5.25}" r="2.5" fill="#CD2E3A"/>`,
        DE: `<rect x="${x}" y="${y}" width="15" height="3.5" fill="#18181B"/><rect x="${x}" y="${y + 3.5}" width="15" height="3.5" fill="#DD0000"/><rect x="${x}" y="${y + 7}" width="15" height="3.5" fill="#FFCE00"/>`,
        UK: `<rect x="${x}" y="${y}" width="15" height="10.5" rx="2" fill="#012169"/><path d="M${x + 7.5} ${y}v10.5M${x} ${y + 5.25}h15" stroke="#fff" stroke-width="2.4"/><path d="M${x + 7.5} ${y}v10.5M${x} ${y + 5.25}h15" stroke="#C8102E" stroke-width="1.2"/>`
      };
      return map[c] || "";
    };

    const drawNodes = (posMap, colNum) =>
      Array.from(posMap.values())
        .map((n) => {
          let cls = "rule-node";
          let iconBg = "rgba(124,110,246,0.16)";
          let iconFg = "#7c6ef6";
          let iconPath = `<circle cx="${n.x + 19}" cy="${n.y + 19.5}" r="2.1" stroke="#7c6ef6" stroke-width="1.4"/><circle cx="${n.x + 24}" cy="${n.y + 24.5}" r="2.1" stroke="#7c6ef6" stroke-width="1.4"/>`;

          if (colNum === 2) {
            cls = n.kind === "direct" ? "direct-node" : n.kind === "block" ? "block-node" : "group-node";
            iconBg = n.kind === "direct" ? "rgba(245,158,11,0.16)" : n.kind === "block" ? "rgba(239,68,68,0.16)" : "rgba(59,130,246,0.16)";
            iconFg = n.kind === "direct" ? "#f59e0b" : n.kind === "block" ? "#ef4444" : "#3b82f6";
            iconPath = `<path d="M${n.x + 16} ${n.y + 19.5}l5-2.6 5 2.6-5 2.6-5-2.6zm0 3.6l5 2.6 5-2.6" stroke="${iconFg}" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" fill="none"/>`;
          } else if (colNum === 3) {
            cls = n.kind === "direct" ? "direct-node" : n.kind === "block" ? "block-node" : "proxy-node";
            iconBg = n.kind === "direct" ? "rgba(245,158,11,0.16)" : n.kind === "block" ? "rgba(239,68,68,0.16)" : "rgba(16,185,129,0.16)";
            iconFg = n.kind === "direct" ? "#f59e0b" : n.kind === "block" ? "#ef4444" : "#10b981";
            iconPath = `<rect x="${n.x + 16}" y="${n.y + 16.5}" width="10" height="4.2" rx="1.2" stroke="${iconFg}" stroke-width="1.3" fill="none"/><rect x="${n.x + 16}" y="${n.y + 22.5}" width="10" height="4.2" rx="1.2" stroke="${iconFg}" stroke-width="1.3" fill="none"/>`;
          }

          let topPill = "";
          if (colNum === 1 && n.badge) {
            const pw = Math.max(24, n.badge.length * 10 + 11);
            topPill = `<rect x="${n.x + cardW - pw - 6}" y="${n.y - 7}" width="${pw}" height="14" rx="7" fill="#7c6ef6"/>
              <text x="${n.x + cardW - pw / 2 - 6}" y="${n.y + 2.8}" text-anchor="middle" class="flow-pill-text" fill="#ffffff">${P.escapeHTML(n.badge)}</text>`;
          } else if (colNum === 3 && n.pill) {
            const pw = 44;
            topPill = `<rect x="${n.x + (cardW - pw) / 2}" y="${n.y - 7}" width="${pw}" height="14" rx="7" fill="${iconFg}"/>
              <text x="${n.x + cardW / 2}" y="${n.y + 2.8}" text-anchor="middle" class="flow-pill-text" fill="#ffffff">${P.escapeHTML(n.pill)}</text>`;
          }

          const hasFlag = colNum === 3 && n.region && miniFlagSVG(n.region, 0, 0);
          const flagEl = hasFlag ? miniFlagSVG(n.region, n.x + 38, n.y + 10.5) : "";
          const titleX = hasFlag ? n.x + 57 : n.x + 38;
          const maxTitle = hasFlag ? 19 : 21;
          const groupAttr = colNum === 2 && n.groupIndex >= 0 ? `data-flow-edit-group="${n.groupIndex}"` : "";
          const portLeft = colNum > 1 ? `<circle cx="${n.x}" cy="${n.cy}" r="2.8" fill="${iconFg}"/>` : "";
          const portRight = colNum < 3 ? `<circle cx="${n.x + cardW}" cy="${n.cy}" r="2.8" fill="${iconFg}"/>` : "";

          return `
            <g class="flow-node ${cls}" data-flow-chains="${P.escapeHTML(n.chains.join(","))}" ${groupAttr}>
              <rect class="flow-node-rect" x="${n.x}" y="${n.y}" width="${cardW}" height="${cardH}" rx="10" />
              <rect x="${n.x + 10}" y="${n.y + 11}" width="22" height="22" rx="6.5" fill="${iconBg}" />
              ${iconPath}
              ${flagEl}
              <text class="flow-node-title" x="${titleX}" y="${n.y + 19.5}">${P.escapeHTML(trunc(n.title, maxTitle))}</text>
              <text class="flow-node-sub" x="${n.x + 38}" y="${n.y + 34}">${P.escapeHTML(trunc(n.sub, 32))}</text>
              ${portLeft}
              ${portRight}
              ${topPill}
            </g>`;
        })
        .join("");

    const edgesHTML = edges
      .map(
        (ed) => `
          <path id="${ed.id}" class="flow-fiber-glow ${ed.edgeCls}" d="${ed.path}" data-flow-chains="${P.escapeHTML(ed.chains.join(","))}" />
          <path class="flow-fiber-line ${ed.edgeCls}" d="${ed.path}" data-flow-chains="${P.escapeHTML(ed.chains.join(","))}" />
          <circle class="flow-particle" r="2.7" fill="${ed.pColor}" filter="url(#flow-glow)" data-flow-chains="${P.escapeHTML(ed.chains.join(","))}">
            <animateMotion dur="${ed.dur.toFixed(2)}s" repeatCount="indefinite" rotate="auto">
              <mpath href="#${ed.id}" />
            </animateMotion>
          </circle>
          <circle class="flow-particle" r="1.9" fill="${ed.pColor}" opacity="0.68" data-flow-chains="${P.escapeHTML(ed.chains.join(","))}">
            <animateMotion dur="${ed.dur.toFixed(2)}s" begin="${(ed.dur / 2).toFixed(2)}s" repeatCount="indefinite" rotate="auto">
              <mpath href="#${ed.id}" />
            </animateMotion>
          </circle>`
      )
      .join("");

    return `
      <section class="flow-card">
        <div class="sheet-head" style="margin-bottom:0">
          <div>
            <span class="section-label" style="color:var(--ink)">节点流向拓扑</span>
            <span class="small muted" style="margin-left:8px">悬停任意节点高亮完整链路，点击策略组直接编辑</span>
          </div>
          <div class="flow-legend">
            <span class="flow-legend-item"><span class="status-dot" style="background:#7c6ef6"></span>规则匹配</span>
            <span class="flow-legend-item"><span class="status-dot" style="background:#10b981"></span>代理出口</span>
            <span class="flow-legend-item"><span class="status-dot" style="background:#f59e0b"></span>本地直连</span>
            ${r.blockAds ? `<span class="flow-legend-item"><span class="status-dot err"></span>拦截</span>` : ""}
          </div>
        </div>
        <div class="flow-canvas">
          <svg class="flow-svg" id="routing-flow-svg" viewBox="0 0 ${svgW} ${svgH}" role="img" aria-label="${coreLabel()} 分流节点流向图">
            <defs>
              <filter id="flow-glow" x="-80%" y="-80%" width="260%" height="260%">
                <feGaussianBlur stdDeviation="2.2" result="blur" />
                <feMerge>
                  <feMergeNode in="blur" />
                  <feMergeNode in="SourceGraphic" />
                </feMerge>
              </filter>
            </defs>
            <text class="flow-col-title" x="${x1 + 4}" y="15">流量场景</text>
            <text class="flow-col-title" x="${x2 + 4}" y="15">策略分组</text>
            <text class="flow-col-title" x="${x3 + 4}" y="15">当前出口节点</text>
            ${edgesHTML}
            ${drawNodes(pos1, 1)}
            ${drawNodes(pos2, 2)}
            ${drawNodes(pos3, 3)}
          </svg>
        </div>
      </section>
    `;
  }

  function bindRoutingFlowInteractions(container) {
    const svg = $("#routing-flow-svg", container);
    if (!svg) return;
    const allItems = $$("[data-flow-chains]", svg);

    const setFocus = (chainSet) => {
      if (!chainSet || chainSet.size === 0) {
        svg.classList.remove("has-focus");
        allItems.forEach((el) => el.classList.remove("active"));
        return;
      }
      svg.classList.add("has-focus");
      allItems.forEach((el) => {
        const ids = (el.dataset.flowChains || "").split(",");
        const hit = ids.some((id) => chainSet.has(id));
        el.classList.toggle("active", hit);
      });
    };

    $$(".flow-node", svg).forEach((node) => {
      const chains = new Set((node.dataset.flowChains || "").split(",").filter(Boolean));
      node.addEventListener("mouseenter", () => setFocus(chains));
      node.addEventListener("mouseleave", () => setFocus(null));
      node.addEventListener("click", () => {
        if (node.dataset.flowEditGroup !== undefined) {
          const idx = Number(node.dataset.flowEditGroup);
          S.data.tab = "nodes";
          S.data.nodesSubTab = "groups";
          openGroupInspector(idx);
        }
      });
    });
  }

  function getNormalizedScenarioOrder(r) {
    const raw = Array.isArray(r.scenarioOrder) && r.scenarioOrder.length ? r.scenarioOrder : DEFAULT_SCENARIO_ORDER;
    const seen = new Set();
    const out = [];
    raw.forEach((k) => {
      if (DEFAULT_SCENARIO_ORDER.includes(k) && !seen.has(k)) {
        seen.add(k);
        out.push(k);
      }
    });
    DEFAULT_SCENARIO_ORDER.forEach((k) => {
      if (!seen.has(k)) out.push(k);
    });
    return out;
  }

  const SCENARIO_META = {
    private: {
      title: "局域网与私有地址直连",
      sub: "自动放行内网设备与面板端口，防止环路失联",
      key: "privateDirect",
      defaultOutbound: "direct",
      defaultDomains: ["geosite:private"],
      defaultRawLines: [],
      ipHint: "保留内网 IP 段（geoip:private）强制直连保护，避免局域网设备断联。",
      suggestions: ["local", "lan", "home.arpa"]
    },
    ads: {
      title: "广告域名拦截",
      sub: "屏蔽常见追踪器与广告请求，保持页面清爽",
      key: "blockAds",
      defaultOutbound: "block",
      defaultDomains: ["geosite:category-ads-all"],
      defaultRawLines: [],
      suggestions: ["doubleclick.net", "googlesyndication.com", "adservice.google.com"]
    },
    quic: {
      title: "屏蔽海外 UDP 443（QUIC）",
      sub: "迫使浏览器回退 TCP，提升视频加载稳定性",
      key: "blockQuic",
      defaultOutbound: "block",
      defaultDomains: [],
      defaultRawLines: ["l4proto(udp) && dport(443) && !dip(geoip: cn) -> block"],
      suggestions: []
    },
    ai: {
      title: "AI 服务专用分流",
      sub: "OpenAI、Claude、Gemini 等大模型走指定非受限策略组",
      key: "aiSplit",
      groupKey: "aiGroup",
      defaultOutbound: "ai_service",
      defaultDomains: [
        "openai.com",
        "chatgpt.com",
        "claude.ai",
        "claude.com",
        "anthropic.com",
        "gemini.google.com",
        "cursor.sh",
        "cursor.com",
        "geosite:openai",
        "geosite:anthropic",
        "geosite:google-gemini",
        "geosite:category-ai-!cn"
      ],
      defaultRawLines: [],
      suggestions: ["grok.com", "perplexity.ai", "copilot.microsoft.com", "poe.com"]
    },
    media: {
      title: "国际流媒体解锁",
      sub: "Netflix、YouTube、Disney+、Spotify 走指定流媒体策略组",
      key: "mediaSplit",
      groupKey: "mediaGroup",
      defaultOutbound: "streaming",
      defaultDomains: ["geosite:netflix", "geosite:disney", "geosite:youtube", "geosite:spotify", "geosite:bahamut"],
      defaultRawLines: [],
      suggestions: ["hbo.com", "twitch.tv", "tiktok.com", "primevideo.com"]
    },
    steam: {
      title: "Steam 游戏下载直连",
      sub: "Steam 国区 CDN 直连，不消耗节点流量",
      key: "steamDirect",
      defaultOutbound: "direct",
      defaultDomains: ["geosite:steam@cn", "steamcontent.com"],
      defaultRawLines: [],
      suggestions: ["steampowered.com", "epicgames.com", "ea.com"]
    },
    china: {
      title: "中国大陆直连",
      sub: "国内网站、主流应用与大陆 IP 自动走本地宽带直连",
      key: "chinaDirect",
      defaultOutbound: "direct",
      defaultDomains: [
        "geosite:cn",
        "geosite:apple-cn",
        "geosite:category-games@cn",
        "geosite:category-ai-cn",
        "geosite:onedrive"
      ],
      defaultRawLines: [],
      ipHint: "保留国内 IP 段（geoip:cn）直连兜底，保障微信通话与纯 IP 流量直连。",
      suggestions: ["bilibili.com", "douyin.com", "xiaohongshu.com"]
    }
  };

  function hasScenarioOverride(r, id) {
    const ov = r?.scenarioOverrides?.[id];
    if (!ov) return false;
    return (Array.isArray(ov.domains) && ov.domains.length > 0) ||
      (Array.isArray(ov.rawLines) && ov.rawLines.length > 0) ||
      Boolean(ov.outbound && ov.outbound.trim());
  }

  function renderRoutingPresets(container) {
    const st = S.data.state;
    const r = st.routing;
    const groupOpts = (sel) =>
      (st.groups || [])
        .map((g) => `<option value="${P.escapeHTML(g.name)}" ${g.name === sel ? "selected" : ""}>${P.escapeHTML(g.name)}</option>`)
        .join("");

    const order = getNormalizedScenarioOrder(r);
    const scenarioRows = order
      .map((id, idx) => {
        const m = SCENARIO_META[id];
        if (!m) return "";
        const isCustomized = hasScenarioOverride(r, id);
        const isEditing = S.data.editingScenarioId === id;
        const selVal = m.groupKey ? (r.scenarioOverrides?.[id]?.outbound || r[m.groupKey]) : "";
        const selHTML = m.groupKey
          ? `<select data-sc-grp="${m.groupKey}" data-sc-id="${id}" class="inline-select sc-inline-select">${groupOpts(selVal)}</select>`
          : "";
        return `
          <div class="list-row clickable ${isEditing ? "selected-row" : ""}" data-sc-row="${id}">
            <span class="drag-handle" title="按住上下拖动调整优先级" aria-label="拖动排序">${GRIP_SVG}</span>
            <span class="rank-idx num">${idx + 1}</span>
            <div class="row-main">
              <div class="row-title">
                <span>${P.escapeHTML(m.title)}</span>
                ${isCustomized ? `<span class="tag tag-accent">已自定义</span>` : ""}
              </div>
              <div class="row-sub">${P.escapeHTML(m.sub)}</div>
            </div>
            <div class="row-right">
              ${selHTML}
              <label class="switch"><input type="checkbox" data-sc-chk="${m.key}" ${r[m.key] ? "checked" : ""} /><span class="switch-slider"></span></label>
              ${CHEVRON_SVG}
            </div>
          </div>`;
      })
      .join("");

    container.innerHTML = `
      <div>
        <div class="sheet-head" style="margin-bottom:8px;padding:0 4px">
          <span class="section-label">匹配优先级（按住 ≡ 拖动排序，点击任意场景编辑包含的域名与规则）</span>
          <span class="small muted">自定义规则始终优先于下方场景</span>
        </div>
        <div class="sheet-flush" id="scenario-drag-list">${scenarioRows}</div>
      </div>

      <div class="sheet-flush">
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">默认兜底出口</div>
            <div class="row-sub">未命中以上规则的流量走这里；选「直连」后，没有规则的海外网站可能打不开</div>
          </div>
          <div class="row-right">
            <select id="rt-fallback" class="inline-select"><option value="direct" ${r.fallback === "direct" ? "selected" : ""}>直连</option>${groupOpts(r.fallback)}</select>
          </div>
        </div>
      </div>
    `;

    $("#rt-fallback", container)?.addEventListener("change", (e) => {
      S.data.state.routing.fallback = e.target.value;
      S.markDirty();
    });
    $$("[data-sc-chk]", container).forEach((chk) => {
      chk.addEventListener("change", () => {
        S.data.state.routing[chk.dataset.scChk] = chk.checked;
        S.markDirty();
      });
    });
    $$("[data-sc-grp]", container).forEach((sel) => {
      sel.addEventListener("change", () => {
        const val = sel.value;
        S.data.state.routing[sel.dataset.scGrp] = val;
        const sid = sel.dataset.scId;
        if (sid && S.data.state.routing.scenarioOverrides?.[sid]) {
          S.data.state.routing.scenarioOverrides[sid].outbound = val;
        }
        S.markDirty();
      });
    });

    $$("[data-sc-row]", container).forEach((row) => {
      row.addEventListener("click", (e) => {
        if (e.target.closest(".drag-handle, .switch, select, button")) return;
        openScenarioInspector(row.dataset.scRow);
      });
    });

    attachVerticalDragReorder($("#scenario-drag-list", container), "[data-sc-row]", (from, to) => {
      const next = getNormalizedScenarioOrder(S.data.state.routing).slice();
      const [moved] = next.splice(from, 1);
      next.splice(to, 0, moved);
      S.data.state.routing.scenarioOrder = next;
      S.markDirty();
      renderRoutingPresets(container);
      S.toast("场景匹配顺序已调整，点击「保存并应用」生效");
    });
  }

  // Right Slide-Over Inspector Sheet for Editing Any Built-In Routing Scenario (Stitch-Calibrated)
  function openScenarioInspector(id) {
    const m = SCENARIO_META[id];
    if (!m) return;
    const st = S.data.state;
    const r = st.routing;
    S.data.editingScenarioId = id;
    renderCurrentPage();

    const existingOv = (r.scenarioOverrides && r.scenarioOverrides[id]) || {};
    const currentOut = existingOv.outbound || (m.groupKey ? r[m.groupKey] : m.defaultOutbound) || m.defaultOutbound;
    const draft = {
      enabled: Boolean(r[m.key]),
      outbound: currentOut,
      domains: Array.isArray(existingOv.domains) && existingOv.domains.length
        ? existingOv.domains.slice()
        : (Array.isArray(existingOv.rawLines) && existingOv.rawLines.length ? [] : m.defaultDomains.slice()),
      rawLines: Array.isArray(existingOv.rawLines) && existingOv.rawLines.length
        ? existingOv.rawLines.slice()
        : m.defaultRawLines.slice(),
      bulkMode: false,
      advOpen: Boolean((Array.isArray(existingOv.rawLines) && existingOv.rawLines.length > 0) || (id === "quic" && m.defaultDomains.length === 0))
    };

    const outbounds = [...(st.groups || []).map((g) => g.name), "direct", "direct(must)", "block"];
    if (draft.outbound && !outbounds.includes(draft.outbound)) outbounds.unshift(draft.outbound);

    const renderSheet = () => {
      const root = $("#sheet-root");
      const chipsHTML = draft.domains.length
        ? draft.domains
            .map(
              (d, i) => `
                <span class="domain-chip">
                  <span>${P.escapeHTML(d)}</span>
                  <button class="chip-del" data-sc-del-dom="${i}" type="button" aria-label="移除 ${P.escapeHTML(d)}">×</button>
                </span>`
            )
            .join("")
        : `<span class="small muted">当前未配置域名项${draft.rawLines.length ? "（使用下方原生表达式）" : ""}</span>`;

      const availSuggestions = (m.suggestions || []).filter((s) => !draft.domains.includes(s));
      const suggestHTML = availSuggestions.length
        ? `<div class="quick-add-row">
             <span>快捷添加：</span>
             ${availSuggestions.map((s) => `<button class="quick-chip" data-sc-quick="${P.escapeHTML(s)}" type="button">+ ${P.escapeHTML(s)}</button>`).join("")}
           </div>`
        : "";

      root.innerHTML = `
        <div class="sheet-backdrop" id="sc-inspector-backdrop">
          <aside class="inspector-sheet" role="dialog" aria-modal="true" aria-label="编辑场景规则">
            <div class="inspector-head">
              <div>
                <h3 class="inspector-title">
                  <span class="status-dot" style="background:var(--accent)"></span>
                  <span>编辑场景 · ${P.escapeHTML(m.title)}</span>
                </h3>
                <p class="inspector-sub">配置此场景包含的服务范围与出口策略，主列表不暴露代码</p>
              </div>
              <button class="icon-close" id="btn-sc-close" type="button" aria-label="关闭">✕</button>
            </div>

            <div class="inspector-body">
              <div>
                <div class="inspector-section-head">
                  <span class="section-label">基础属性</span>
                </div>
                <div class="inspector-group">
                  <div class="inspector-row">
                    <div>
                      <div class="inspector-row-title">启用此场景</div>
                      <div class="inspector-row-sub">关闭后规则将被跳过，继续向下匹配</div>
                    </div>
                    <label class="switch"><input type="checkbox" id="sc-ed-enabled" ${draft.enabled ? "checked" : ""} /><span class="switch-slider"></span></label>
                  </div>
                  <div class="inspector-row">
                    <div>
                      <div class="inspector-row-title">出口策略</div>
                      <div class="inspector-row-sub">命中此场景流量后的出站目标</div>
                    </div>
                    <select id="sc-ed-outbound" class="inline-select">
                      ${outbounds.map((o) => `<option value="${P.escapeHTML(o)}" ${draft.outbound === o ? "selected" : ""}>${P.escapeHTML(o)}</option>`).join("")}
                    </select>
                  </div>
                </div>
              </div>

              <div>
                <div class="inspector-section-head">
                  <span class="section-label">包含的服务与域名（共 ${draft.domains.length} 项）</span>
                  <button class="text-action" id="btn-sc-toggle-bulk" type="button">${draft.bulkMode ? "标签视图" : "批量编辑"}</button>
                </div>
                ${
                  draft.bulkMode
                    ? `<textarea id="sc-ed-bulk" class="code-editor" style="min-height:140px" placeholder="每行一个域名或 geosite 规则集，例如：&#10;openai.com&#10;claude.ai&#10;geosite:anthropic">${P.escapeHTML(draft.domains.join("\n"))}</textarea>
                       <div class="adv-disclosure-hint">每行一项，支持普通域名（如 grok.com）或 geosite 规则集（如 geosite:openai）。</div>`
                    : `<div class="domain-chips">${chipsHTML}</div>
                       <div class="inline-add-bar">
                         <input type="text" id="sc-ed-new-dom" placeholder="输入域名，如 grok.com 或 geosite:openai" />
                         <button class="btn btn-primary btn-sm" id="btn-sc-add-dom" type="button" style="height:36px;padding:0 16px">添加</button>
                       </div>
                       ${suggestHTML}`
                }
                ${m.ipHint ? `<div class="adv-disclosure-hint" style="margin-top:8px">${P.escapeHTML(m.ipHint)}</div>` : ""}
              </div>

              <div>
                <details class="adv-disclosure" id="sc-adv-details" ${draft.advOpen ? "open" : ""}>
                  <summary>
                    <span>${draft.advOpen ? "▾" : "▸"} 高级：原生 DAE 表达式（仅进阶使用）</span>
                    <span class="small muted">${draft.advOpen ? "已展开" : "隐藏"}</span>
                  </summary>
                  <div class="adv-disclosure-body">
                    <textarea id="sc-ed-raw" class="code-editor" style="min-height:92px" placeholder="可选，每行一条原生 Honk / DAE 语句，例如：&#10;l4proto(udp) && dport(443) && !dip(geoip: cn) -> block">${P.escapeHTML(draft.rawLines.join("\n"))}</textarea>
                    <div class="adv-disclosure-hint">日常无需接触代码语法；填写后将随此场景一并编译（若省略箭头，会自动指向所选出口）。</div>
                  </div>
                </details>
              </div>
            </div>

            <div class="inspector-foot">
              <button class="btn btn-danger-text btn-sm" id="btn-sc-reset" type="button">恢复默认规则</button>
              <div style="display:flex;gap:8px">
                <button class="btn btn-ghost btn-sm" id="btn-sc-cancel" type="button">取消</button>
                <button class="btn btn-primary btn-sm" id="btn-sc-save" type="button">保存并生效</button>
              </div>
            </div>
          </aside>
        </div>
      `;

      const close = () => closeScenarioInspector();
      $("#btn-sc-close", root)?.addEventListener("click", close);
      $("#btn-sc-cancel", root)?.addEventListener("click", close);
      $("#sc-inspector-backdrop", root)?.addEventListener("click", (e) => {
        if (e.target.id === "sc-inspector-backdrop") close();
      });

      $("#sc-ed-enabled", root)?.addEventListener("change", (e) => { draft.enabled = e.target.checked; });
      $("#sc-ed-outbound", root)?.addEventListener("change", (e) => { draft.outbound = e.target.value; });

      $("#btn-sc-toggle-bulk", root)?.addEventListener("click", () => {
        draft.bulkMode = !draft.bulkMode;
        renderSheet();
      });

      $("#sc-ed-bulk", root)?.addEventListener("input", (e) => {
        draft.domains = e.target.value
          .split(/[\r\n,，]+/)
          .map((s) => s.trim())
          .filter(Boolean);
      });

      const addNewDomains = () => {
        const inp = $("#sc-ed-new-dom", root);
        const raw = (inp?.value || "").trim();
        if (!raw) return;
        const items = raw.split(/[\s,，]+/).map((s) => s.trim()).filter(Boolean);
        let added = 0;
        items.forEach((it) => {
          if (!draft.domains.includes(it)) {
            draft.domains.push(it);
            added++;
          }
        });
        if (added > 0) renderSheet();
        else if (inp) inp.value = "";
      };

      $("#btn-sc-add-dom", root)?.addEventListener("click", addNewDomains);
      $("#sc-ed-new-dom", root)?.addEventListener("keydown", (e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          addNewDomains();
        }
      });

      $$("[data-sc-del-dom]", root).forEach((b) => {
        b.addEventListener("click", () => {
          draft.domains.splice(Number(b.dataset.scDelDom), 1);
          renderSheet();
        });
      });

      $$("[data-sc-quick]", root).forEach((b) => {
        b.addEventListener("click", () => {
          const val = b.dataset.scQuick;
          if (val && !draft.domains.includes(val)) {
            draft.domains.push(val);
            renderSheet();
          }
        });
      });

      $("#sc-adv-details", root)?.addEventListener("toggle", (e) => {
        draft.advOpen = e.currentTarget.open;
        const label = e.currentTarget.querySelector("summary span:first-child");
        const stateTag = e.currentTarget.querySelector("summary span:last-child");
        if (label) label.textContent = `${draft.advOpen ? "▾" : "▸"} 高级：原生 DAE 表达式（仅进阶使用）`;
        if (stateTag) stateTag.textContent = draft.advOpen ? "已展开" : "隐藏";
      });

      $("#sc-ed-raw", root)?.addEventListener("input", (e) => {
        draft.rawLines = e.target.value
          .split(/\r?\n/)
          .map((s) => s.trim())
          .filter(Boolean);
      });

      $("#btn-sc-reset", root)?.addEventListener("click", async () => {
        if (S.data.state.routing.scenarioOverrides) {
          delete S.data.state.routing.scenarioOverrides[id];
        }
        if (m.groupKey) {
          S.data.state.routing[m.groupKey] = m.defaultOutbound;
        }
        try {
          S.data.previewDae = "";
          await S.saveAndApply(`恢复场景默认规则：${m.title}`);
          closeScenarioInspector();
          S.toast(`「${m.title}」已恢复出厂默认规则`);
        } catch (err) {
          S.toast(err.message, "err");
        }
      });

      $("#btn-sc-save", root)?.addEventListener("click", async (e) => {
        const btn = e.currentTarget;
        btn.disabled = true;
        S.data.state.routing[m.key] = draft.enabled;
        if (m.groupKey) {
          S.data.state.routing[m.groupKey] = draft.outbound;
        }
        if (!S.data.state.routing.scenarioOverrides) {
          S.data.state.routing.scenarioOverrides = {};
        }

        const sameDomains =
          draft.domains.length === m.defaultDomains.length &&
          draft.domains.every((v, i) => v === m.defaultDomains[i]);
        const sameRaw =
          draft.rawLines.length === m.defaultRawLines.length &&
          draft.rawLines.every((v, i) => v === m.defaultRawLines[i]);
        const sameOut = draft.outbound === (m.groupKey ? S.data.state.routing[m.groupKey] : m.defaultOutbound);

        if (sameDomains && sameRaw && sameOut) {
          delete S.data.state.routing.scenarioOverrides[id];
        } else {
          S.data.state.routing.scenarioOverrides[id] = {
            domains: draft.domains,
            rawLines: draft.rawLines,
            outbound: draft.outbound
          };
        }

        try {
          S.data.previewDae = "";
          await S.saveAndApply(`更新分流场景：${m.title}`);
          closeScenarioInspector();
          S.toast(`场景「${m.title}」已保存并生效`);
        } catch (err) {
          S.toast(err.message, "err");
          btn.disabled = false;
        }
      });
    };

    renderSheet();
  }

  function closeScenarioInspector() {
    S.data.editingScenarioId = "";
    $("#sheet-root").innerHTML = "";
    renderCurrentPage();
  }

  function isValidDeviceTarget(raw) {
    const s = String(raw || "").trim();
    if (!s || /\s/.test(s)) return false;
    const slash = s.indexOf("/");
    const ip = slash >= 0 ? s.slice(0, slash) : s;
    const prefixStr = slash >= 0 ? s.slice(slash + 1) : null;
    if (prefixStr !== null && !/^\d+$/.test(prefixStr)) return false;

    const v4Parts = ip.split(".");
    if (v4Parts.length === 4 && v4Parts.every((p) => /^\d+$/.test(p) && Number(p) >= 0 && Number(p) <= 255)) {
      return prefixStr === null || (Number(prefixStr) >= 0 && Number(prefixStr) <= 32);
    }
    if (ip.includes(":") && /^[0-9a-fA-F:]+$/.test(ip)) {
      return prefixStr === null || (Number(prefixStr) >= 0 && Number(prefixStr) <= 128);
    }
    return false;
  }

  function renderRoutingDevices(container) {
    const r = S.data.state.routing;
    if (!Array.isArray(r.deviceRules)) r.deviceRules = [];
    const rules = r.deviceRules;
    const defPolicy = r.deviceDefaultPolicy === "direct" ? "direct" : "route";

    const rows = rules.length
      ? rules
          .map((rule, idx) => {
            const pol = rule.policy === "route" ? "route" : "direct";
            return `
          <div class="list-row" data-dev-row="${idx}">
            <span class="drag-handle" title="按住上下拖动调整优先级" aria-label="拖动排序">${GRIP_SVG}</span>
            <span class="rank-idx num">${idx + 1}</span>
            <div class="row-main">
              <div class="row-title">
                <span class="mono">${P.escapeHTML(rule.target)}</span>
                <span class="tag ${pol === "route" ? "tag-accent" : ""}">${pol === "route" ? "走分流" : "直连"}</span>
              </div>
              ${rule.note ? `<div class="row-sub">${P.escapeHTML(rule.note)}</div>` : ""}
            </div>
            <div class="row-right">
              <select class="inline-select" data-dev-policy="${idx}">
                <option value="direct" ${pol === "direct" ? "selected" : ""}>直连</option>
                <option value="route" ${pol === "route" ? "selected" : ""}>走分流</option>
              </select>
              <label class="switch"><input type="checkbox" data-dev-toggle="${idx}" ${rule.enabled ? "checked" : ""} /><span class="switch-slider"></span></label>
              <button class="btn btn-secondary btn-sm" data-dev-edit="${idx}" type="button">编辑</button>
              <button class="btn btn-danger-text btn-sm" data-dev-del="${idx}" type="button">删除</button>
            </div>
          </div>`;
          })
          .join("")
      : `<div class="empty-state">
           <h3>暂未配置设备规则</h3>
           <p>按局域网设备 IP 或 CIDR 指定直连或走分流。可将电视、NAS 等设为直连，或将上方默认策略设为直连后仅放行指定设备走分流。</p>
         </div>`;

    container.innerHTML = `
      <div class="sheet-flush">
        <div class="list-row">
          <div class="row-main">
            <div class="row-title">其它 LAN 设备默认</div>
            <div class="row-sub">未命中下方列表的内网设备策略；默认直连匹配私有内网段，公网 IPv6 设备可手动添加前缀</div>
          </div>
          <div class="row-right">
            <select id="rt-device-default" class="inline-select">
              <option value="route" ${defPolicy === "route" ? "selected" : ""}>跟随分流规则</option>
              <option value="direct" ${defPolicy === "direct" ? "selected" : ""}>直连</option>
            </select>
          </div>
        </div>
      </div>

      <div>
        ${
          rules.length
            ? `<div class="sheet-head" style="margin-bottom:8px;padding:0 4px">
                 <span class="section-label">设备策略（优先于域名与场景规则，自上而下匹配，按住 ≡ 上下拖动排序）</span>
                 <span class="small muted num">共 ${rules.length} 条</span>
               </div>`
            : ""
        }
        <div class="sheet-flush" id="device-rules-drag-list">${rows}</div>
      </div>
    `;

    $("#rt-device-default", container)?.addEventListener("change", (e) => {
      S.data.state.routing.deviceDefaultPolicy = e.target.value;
      S.markDirty();
    });
    $$("[data-dev-policy]", container).forEach((sel) => {
      sel.addEventListener("change", () => {
        S.data.state.routing.deviceRules[Number(sel.dataset.devPolicy)].policy = sel.value;
        S.markDirty();
        renderRoutingDevices(container);
      });
    });
    $$("[data-dev-toggle]", container).forEach((chk) => {
      chk.addEventListener("change", () => {
        S.data.state.routing.deviceRules[Number(chk.dataset.devToggle)].enabled = chk.checked;
        S.markDirty();
      });
    });
    $$("[data-dev-edit]", container).forEach((b) => {
      b.addEventListener("click", () => openDeviceRuleModal(Number(b.dataset.devEdit)));
    });
    $$("[data-dev-del]", container).forEach((b) => {
      b.addEventListener("click", () => {
        S.data.state.routing.deviceRules.splice(Number(b.dataset.devDel), 1);
        S.markDirty();
        renderRoutingDevices(container);
      });
    });

    attachVerticalDragReorder($("#device-rules-drag-list", container), "[data-dev-row]", (from, to) => {
      const list = S.data.state.routing.deviceRules;
      const [moved] = list.splice(from, 1);
      list.splice(to, 0, moved);
      S.markDirty();
      renderRoutingDevices(container);
      S.toast("设备策略顺序已调整");
    });
  }

  function renderRoutingRules(container) {
    const rules = S.data.state.routing.customRules || [];
    const rows = rules.length
      ? rules
          .map(
            (rule, idx) => `
          <div class="list-row" data-rule-row="${idx}">
            <span class="drag-handle" title="按住上下拖动调整优先级" aria-label="拖动排序">${GRIP_SVG}</span>
            <span class="rank-idx num">${idx + 1}</span>
            <div class="row-main">
              <div class="row-title">
                <span class="tag ${rule.match === "geosite" ? "tag-service" : ""}">${P.escapeHTML(P.ruleMatchLabel(rule.match))}</span>
                <span class="mono">${P.escapeHTML(rule.value)}</span>
                <span class="tag tag-accent">→ ${P.escapeHTML(rule.outbound)}</span>
              </div>
              ${rule.note ? `<div class="row-sub">${P.escapeHTML(rule.note)}</div>` : ""}
            </div>
            <div class="row-right">
              <label class="switch"><input type="checkbox" data-rule-toggle="${idx}" ${rule.enabled ? "checked" : ""} /><span class="switch-slider"></span></label>
              <button class="btn btn-secondary btn-sm" data-rule-edit="${idx}" type="button">编辑</button>
              <button class="btn btn-danger-text btn-sm" data-rule-del="${idx}" type="button">删除</button>
            </div>
          </div>`
          )
          .join("")
      : `<div class="empty-state">
           <h3>暂无自定义规则</h3>
           <p>自定义规则优先级高于内置场景。点击右上角「+ 添加规则」，可一键勾选常见服务或编写自定义条件。</p>
         </div>`;

    container.innerHTML = `
      <div>
        ${
          rules.length
            ? `<div class="sheet-head" style="margin-bottom:8px;padding:0 4px">
                 <span class="section-label">自定义规则（自上而下优先匹配，按住 ≡ 上下拖动排序）</span>
                 <span class="small muted num">共 ${rules.length} 条</span>
               </div>`
            : ""
        }
        <div class="sheet-flush" id="custom-rules-drag-list">${rows}</div>
      </div>
    `;

    $$("[data-rule-toggle]", container).forEach((chk) => {
      chk.addEventListener("change", () => {
        S.data.state.routing.customRules[Number(chk.dataset.ruleToggle)].enabled = chk.checked;
        S.markDirty();
      });
    });
    $$("[data-rule-edit]", container).forEach((b) => {
      b.addEventListener("click", () => openRuleModal(Number(b.dataset.ruleEdit)));
    });
    $$("[data-rule-del]", container).forEach((b) => {
      b.addEventListener("click", () => {
        S.data.state.routing.customRules.splice(Number(b.dataset.ruleDel), 1);
        S.markDirty();
        renderRoutingRules(container);
      });
    });

    attachVerticalDragReorder($("#custom-rules-drag-list", container), "[data-rule-row]", (from, to) => {
      const list = S.data.state.routing.customRules;
      const [moved] = list.splice(from, 1);
      list.splice(to, 0, moved);
      S.markDirty();
      renderRoutingRules(container);
      S.toast("自定义规则顺序已调整");
    });
  }

  async function renderRoutingSource(container) {
    const r = S.data.state.routing;
    if (!S.data.previewDae) {
      try {
        const res = await S.request("/api/v1/preview-dae");
        S.data.previewDae = res.configDae || "";
      } catch {
        // non-fatal
      }
    }

    container.innerHTML = `
      <section class="sheet">
        <div class="sheet-head">
          <span class="section-label">导入配置与备份恢复</span>
          <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap">
            <input type="file" id="cfg-file-input" accept=".dae,.json,.txt" class="hidden" />
            <button class="btn btn-secondary btn-sm" id="btn-cfg-pick" type="button">选择 .dae / .json 文件</button>
            <button class="btn btn-secondary btn-sm" id="btn-cfg-export" type="button">导出备份 (.json)</button>
            <button class="btn btn-primary btn-sm" id="btn-cfg-import" type="button">执行导入</button>
          </div>
        </div>
        <div class="import-bar">
          <span class="source-file-name" id="cfg-file-label">导入 .dae 时仅安全提取订阅与自有节点，不覆盖现有分流开关；导入 .json 可恢复完整备份。</span>
        </div>
        <textarea id="cfg-import-text" class="code-editor" style="min-height:96px" placeholder="可直接点击上方选择文件，或在此粘贴 .dae 配置 / HonkLoom JSON 备份内容…"></textarea>
      </section>

      <section class="sheet">
        <div class="sheet-head">
          <div>
            <span class="section-label">自定义附加 DAE 分流片段</span>
            <span class="small muted" style="margin-left:8px">注入在内置场景之前，切换界面开关不会被覆盖</span>
          </div>
          <div style="display:flex;align-items:center;gap:8px">
            <button class="btn btn-secondary btn-sm" id="btn-src-validate" type="button">校验配置</button>
          </div>
        </div>
        <textarea id="raw-routing-snippet" class="code-editor" placeholder="# 示例（每行一条原生 Honk / DAE 分流语句）：&#10;domain(suffix:example.org) -> proxy&#10;dip(10.8.0.0/24) -> direct">${P.escapeHTML(r.rawRoutingSnippet || "")}</textarea>
      </section>

      <section class="sheet">
        <div class="sheet-head">
          <span class="section-label">实时生成的完整 config.dae（只读）</span>
          <div style="display:flex;align-items:center;gap:8px">
            <button class="text-action" id="btn-src-refresh" type="button">刷新预览</button>
            <button class="btn btn-secondary btn-sm" id="btn-src-copy" type="button">复制配置</button>
          </div>
        </div>
        <pre class="code-preview" id="src-dae-preview">${P.escapeHTML(S.data.previewDae || "# 点击「刷新预览」查看完整编译结果")}</pre>
      </section>
    `;

    $("#btn-cfg-pick", container)?.addEventListener("click", () => $("#cfg-file-input", container)?.click());
    $("#cfg-file-input", container)?.addEventListener("change", async (e) => {
      const file = e.target.files?.[0];
      if (!file) return;
      const text = await file.text();
      $("#cfg-import-text", container).value = text;
      $("#cfg-file-label", container).textContent = `已载入文件：${file.name}（${P.formatBytes(file.size)}），点击「执行导入」生效`;
    });

    $("#btn-cfg-export", container)?.addEventListener("click", () => {
      window.location.href = "/api/v1/config/export";
      S.toast("已开始下载 JSON 备份");
    });

    $("#btn-cfg-import", container)?.addEventListener("click", async (e) => {
      const content = ($("#cfg-import-text", container)?.value || "").trim();
      if (!content) {
        S.toast("请先选择文件或粘贴配置内容", "warn");
        return;
      }
      const btn = e.currentTarget;
      btn.disabled = true;
      try {
        await importConfig({ kind: "auto", content });
      } catch (err) {
        S.toast(err.message, "err");
        btn.disabled = false;
      }
    });

    $("#raw-routing-snippet", container)?.addEventListener("input", (e) => {
      S.data.state.routing.rawRoutingSnippet = e.target.value;
      S.markDirty();
    });

    $("#btn-src-validate", container)?.addEventListener("click", runConfigValidate);

    $("#btn-src-refresh", container)?.addEventListener("click", async () => {
      try {
        if (S.data.dirty) await S.saveState();
        const res = await S.request("/api/v1/preview-dae");
        S.data.previewDae = res.configDae || "";
        const pre = $("#src-dae-preview", container);
        if (pre) pre.textContent = S.data.previewDae;
        S.toast("config.dae 预览已更新");
      } catch (e) {
        S.toast(e.message, "err");
      }
    });

    $("#btn-src-copy", container)?.addEventListener("click", async () => {
      try {
        await P.copyText(S.data.previewDae || "");
        S.toast("已复制 config.dae");
      } catch {
        S.toast("复制失败", "warn");
      }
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

  // ==================== 4. Settings (4 Crisp Sub-tabs — One Screen Each) ====================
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
            <button class="seg-btn ${subTab === "updates" ? "active" : ""}" data-set-sub="updates" type="button">数据与更新</button>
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
    else if (subTab === "updates") renderSettingsUpdates(body);
    else if (subTab === "advanced") renderSettingsAdvanced(body);
    else await renderSettingsHistory(body);
  }

  function renderSettingsDoctor(container) {
    const doc = S.data.doctor || { checks: [] };
    const rt = S.data.runtime || {};
    const allChecks = doc.checks || [];
    const coreCheck = allChecks.find((c) => c.id === "core");
    const gridChecks = allChecks.filter((c) => c.id !== "core").slice(0, 6);

    const tiles = gridChecks
      .map(
        (c) => `
        <div class="doctor-tile ${c.status === "warn" ? "warn" : c.status === "err" ? "err" : ""}">
          <div class="doctor-tile-head">
            <span class="status-dot ${c.status === "err" ? "err" : c.status === "warn" ? "warn" : "ok"}"></span>
            <span>${P.escapeHTML(c.title)}</span>
          </div>
          <div class="doctor-tile-val">${P.escapeHTML(c.value)}</div>
          ${c.hint ? `<div class="doctor-tile-hint">${P.escapeHTML(c.hint)}</div>` : ""}
          ${
            c.fixCmd
              ? `<div class="fix-inline"><span>${P.escapeHTML(c.fixCmd)}</span><button class="text-action" style="padding:1px 4px" data-copy="${P.escapeHTML(c.fixCmd)}" type="button">复制</button></div>`
              : ""
          }
        </div>`
      )
      .join("");

    container.innerHTML = `
      <section class="sheet">
        <div class="sheet-head">
          <div>
            <div class="section-label" style="color:var(--ink);font-size:14.5px">系统检查与配置校验</div>
            <div class="small muted mono" style="margin-top:3px">
              核心版本 ${P.escapeHTML(coreCheck ? coreCheck.value : rt.coreVersion || "honk-core")} · 面板 ${P.escapeHTML(rt.panelVersion || "v0.1.0")}
            </div>
          </div>
          <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap">
            <button class="btn btn-secondary btn-sm" id="btn-rerun-doctor" type="button">运行系统检查</button>
            <button class="btn btn-secondary btn-sm" id="btn-doc-validate" type="button">校验配置</button>
            <button class="btn btn-ghost btn-sm" id="btn-set-restart" type="button">重启核心</button>
          </div>
        </div>

        <div class="doctor-grid">${tiles}</div>

        <div class="doctor-foot">
          <span>检查 ${rt.engine === "dae" ? "DAE" : "Honk"} 系统组件并校验配置，不改写文件。</span>
        </div>
      </section>
    `;

    $("#btn-set-restart", container)?.addEventListener("click", () => runRuntimeAction("restart", `${rt.engine === "dae" ? "DAE" : "Honk"} 核心已重启`));
    $("#btn-doc-validate", container)?.addEventListener("click", runConfigValidate);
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
          await P.copyText(b.dataset.copy);
          S.toast("已复制修复命令");
        } catch {
          S.toast("请手动复制命令", "warn");
        }
      });
    });
  }

  let updatesFetching = false;

  function renderSettingsUpdates(container) {
    if (!container || !container.isConnected) return;
    if ((!S.data.geo || !S.data.updates) && !updatesFetching) {
      updatesFetching = true;
      const tasks = [];
      if (!S.data.geo) {
        tasks.push(
          S.request("/api/v1/geodata/status")
            .then((g) => {
              S.data.geo = g;
            })
            .catch(() => {})
        );
      }
      if (!S.data.updates) {
        tasks.push(
          S.request("/api/v1/updates/check")
            .then((u) => {
              S.data.updates = u;
            })
            .catch(() => {})
        );
      }
      Promise.all(tasks).finally(() => {
        updatesFetching = false;
        if (S.data.tab === "settings" && S.data.settingsSubTab === "updates") {
          const liveBody = $("#set-sub-body");
          if (liveBody && liveBody.isConnected) renderSettingsUpdates(liveBody);
        }
      });
    }

    const geoCfg = S.data.state.geoData || (S.data.state.geoData = { preset: "loyalsoldier", autoUpdate: true, autoUpdateHours: 168 });
    const geo = S.data.geo || { dir: "/usr/share/v2ray", geoip: { name: "geoip.dat" }, geosite: { name: "geosite.dat" } };
    const rt = S.data.runtime || {};
    const avail = Array.isArray(rt.availableEngines) && rt.availableEngines.length ? rt.availableEngines : [rt.engine || "honk"];
    const fallbackCores = avail.map((eng) =>
      eng === "dae"
        ? {
            id: "dae",
            name: "dae",
            installed: rt.engine === "dae" ? rt.coreVersion || "dae" : "已安装",
            latest: updatesFetching ? "检测中…" : "-",
            hasUpdate: false,
            active: rt.engine === "dae",
            canUpgrade: false,
            channelNote: "openwrt-daede · 支持 Linux 5.17+ / 6.6 / 6.12"
          }
        : {
            id: "honk",
            name: "honk-core",
            installed: rt.engine !== "dae" ? rt.coreVersion || "honk-core" : "已安装",
            latest: updatesFetching ? "检测中…" : "-",
            hasUpdate: false,
            active: rt.engine !== "dae",
            canUpgrade: false,
            channelNote: "Linux 6.12+ 官方通道（6.6 兼容核由发行版包提供）"
          }
    );
    const upd = S.data.updates || {
      checkedAt: updatesFetching ? "检测中…" : "-",
      panel: {
        id: "panel",
        name: "HonkLoom",
        installed: rt.panelVersion || "v0.2.0",
        latest: updatesFetching ? "检测中…" : rt.panelVersion || "v0.2.0",
        hasUpdate: false,
        canUpgrade: true,
        channelNote: "支持在线检测与一键在线升级"
      },
      cores: fallbackCores
    };
    const coreCards = Array.isArray(upd.cores) && upd.cores.length ? upd.cores : upd.core ? [upd.core] : fallbackCores;

    const platformNoteMap = {
      "openwrt-apk": "OpenWrt 25.12 · R2 软件源",
      "openwrt-opkg": "OpenWrt 24.10 · R2 软件源",
      debian: "Debian / Ubuntu · SHA-256 校验升级",
      linux: "Linux · SHA-256 校验升级",
      mock: "本地预览模式"
    };
    const updateSubtitle = [
      platformNoteMap[upd.platform] || "在线检测与升级",
      upd.checkedAt && upd.checkedAt !== "-" ? `上次检测 ${upd.checkedAt}` : ""
    ]
      .filter(Boolean)
      .join(" · ");

    const renderCompRow = (c, title, desc) => {
      const hasUpd = Boolean(c.hasUpdate);
      const verText = hasUpd && c.latest && c.latest !== c.installed
        ? `${c.installed || "-"} → ${c.latest}`
        : c.installed || "-";
      const badgeHTML = hasUpd
        ? `<span class="tag tag-accent">可升级</span>`
        : `<span class="tag" style="background:var(--ok-soft);color:var(--ok)">已是最新</span>`;
      const activeBadge = c.active
        ? `<span class="tag" style="background:var(--accent-soft);color:var(--accent)">当前使用</span>`
        : "";
      const actionHTML = c.canUpgrade
        ? `<button class="btn ${hasUpd ? "btn-primary" : "btn-secondary"} btn-sm" data-upgrade-target="${P.escapeHTML(c.id)}" type="button">${hasUpd ? "立即升级" : "在线升级"}</button>`
        : `<span class="small muted">系统包管理升级</span>`;
      return `
      <div class="list-row">
        <div class="row-main">
          <div class="row-title">
            <span class="status-dot ${hasUpd ? "warn" : "ok"}"></span>
            <span>${P.escapeHTML(title)}</span>
            ${activeBadge}
            ${badgeHTML}
          </div>
          <div class="row-sub">${P.escapeHTML(desc)}</div>
        </div>
        <div class="row-right" style="gap:12px">
          <span class="small mono num" style="color:${hasUpd ? "var(--ink)" : "var(--ink-2)"};white-space:nowrap">${P.escapeHTML(verText)}</span>
          ${actionHTML}
        </div>
      </div>`;
    };

    const renderGeoRow = (file, target, desc) => `
      <div class="list-row">
        <div class="row-main">
          <div class="row-title">
            <span class="status-dot ${file.exists ? "ok" : "err"}"></span>
            <span class="mono">${P.escapeHTML(file.name)}</span>
            <span class="tag">${file.exists ? "已就绪" : "缺失"}</span>
            ${file.sizeBytes ? `<span class="tag num">${P.formatBytes(file.sizeBytes)}</span>` : ""}
          </div>
          <div class="row-sub">${P.escapeHTML(desc)}${file.updatedAt ? ` · 更新于 ${P.escapeHTML(file.updatedAt)}` : ""}</div>
        </div>
        <div class="row-right">
          <button class="btn btn-secondary btn-sm" data-geo-upd="${target}" type="button">更新</button>
        </div>
      </div>`;

    container.innerHTML = `
      <section class="sheet">
        <div class="sheet-head">
          <div>
            <div class="section-label" style="color:var(--ink);font-size:14px">软件与内核更新</div>
            <div class="small muted" style="margin-top:2px">${P.escapeHTML(updateSubtitle)}</div>
          </div>
          <button class="btn btn-secondary btn-sm" data-check-updates type="button">检测更新</button>
        </div>

        <div class="sheet-flush" style="box-shadow:none;border:1px solid var(--divider)">
          ${renderCompRow(upd.panel, "HonkLoom 面板", "控制面板主程序")}
          ${coreCards
            .map((c) =>
              renderCompRow(
                c,
                `${c.name || c.id} 内核`,
                c.id === "dae" ? "openwrt-daede · Linux 5.17+ / 6.6 / 6.12" : "openwrt-honk · Linux 6.12+ / 6.6 兼容"
              )
            )
            .join("")}
        </div>
      </section>

      <section class="sheet">
        <div class="sheet-head">
          <div>
            <div class="section-label" style="color:var(--ink);font-size:14px">GeoIP / GeoSite 分流数据库</div>
            <div class="small muted mono" style="margin-top:2px">目录：${P.escapeHTML(geo.dir || "/usr/share/v2ray")}</div>
          </div>
          <button class="btn btn-primary btn-sm" data-geo-upd="all" type="button">立即更新全部</button>
        </div>

        <div class="sheet-flush" style="box-shadow:none;border:1px solid var(--divider)">
          ${renderGeoRow(geo.geoip || { name: "geoip.dat" }, "geoip", "中国大陆与海外 IP 段归属库")}
          ${renderGeoRow(geo.geosite || { name: "geosite.dat" }, "geosite", "流媒体、AI、广告与国内域名分流库")}
        </div>

        <details class="geo-details" id="geo-details" ${S.data.geoDetailsOpen ? "open" : ""}>
          <summary class="geo-summary">数据源与自动更新设置 ▾</summary>
          <div class="geo-details-body">
            <div class="form-grid">
              <label class="field">
                <span>规则数据源</span>
                <select id="geo-preset">
                  <option value="loyalsoldier" ${geoCfg.preset === "loyalsoldier" ? "selected" : ""}>Loyalsoldier 增强规则库（推荐）</option>
                  <option value="v2fly" ${geoCfg.preset === "v2fly" ? "selected" : ""}>v2fly 官方规则库</option>
                  <option value="custom" ${geoCfg.preset === "custom" ? "selected" : ""}>自定义下载地址</option>
                </select>
              </label>
              <label class="field">
                <span>自动更新周期</span>
                <select id="geo-interval">
                  <option value="24" ${Number(geoCfg.autoUpdateHours) === 24 ? "selected" : ""}>每 24 小时</option>
                  <option value="168" ${Number(geoCfg.autoUpdateHours || 168) === 168 ? "selected" : ""}>每 7 天（推荐）</option>
                  <option value="336" ${Number(geoCfg.autoUpdateHours) === 336 ? "selected" : ""}>每 14 天</option>
                  <option value="0" ${Number(geoCfg.autoUpdateHours) === 0 ? "selected" : ""}>仅手动更新</option>
                </select>
              </label>
              ${
                geoCfg.preset === "custom"
                  ? `<label class="field full">
                       <span>自定义 geoip.dat 下载地址</span>
                       <input type="url" id="geo-ip-url" value="${P.escapeHTML(geoCfg.geoipUrl || "")}" placeholder="https://.../geoip.dat" />
                     </label>
                     <label class="field full">
                       <span>自定义 geosite.dat 下载地址</span>
                       <input type="url" id="geo-site-url" value="${P.escapeHTML(geoCfg.geositeUrl || "")}" placeholder="https://.../geosite.dat" />
                     </label>`
                  : ""
              }
            </div>
          </div>
        </details>
      </section>
    `;

    const doCheckUpdates = async (btn) => {
      if (btn) {
        btn.disabled = true;
        btn.textContent = "检测中…";
      }
      try {
        S.data.updates = await S.request("/api/v1/updates/check?refresh=1");
        S.toast("版本检测已完成");
        renderSettingsUpdates(container);
      } catch (e) {
        S.toast(e.message, "err");
        if (btn) {
          btn.disabled = false;
          btn.textContent = "检测更新";
        }
      }
    };
    $$("[data-check-updates]", container).forEach((b) => {
      b.addEventListener("click", (e) => doCheckUpdates(e.currentTarget));
    });

    const waitPanelReconnect = () => {
      let tries = 0;
      const timer = setInterval(async () => {
        tries++;
        if (tries > 25) {
          clearInterval(timer);
          return;
        }
        try {
          const r = await fetch("/api/v1/auth/status", { cache: "no-store" });
          if (r.ok) {
            clearInterval(timer);
            location.reload();
          }
        } catch {
          // still restarting
        }
      }, 1500);
    };

    $$("[data-upgrade-target]", container).forEach((b) => {
      b.addEventListener("click", async () => {
        const target = b.dataset.upgradeTarget;
        b.disabled = true;
        const oldText = b.textContent;
        b.textContent = "升级中…";
        try {
          const res = await S.request("/api/v1/updates/upgrade", {
            method: "POST",
            body: JSON.stringify({ target })
          });
          S.toast(res.message || "升级请求已执行");
          if (res.restarting) {
            setTimeout(waitPanelReconnect, 2500);
            return;
          }
          S.data.updates = await S.request("/api/v1/updates/check");
          renderSettingsUpdates(container);
        } catch (e) {
          S.toast(e.message, "err");
          b.disabled = false;
          b.textContent = oldText;
        }
      });
    });

    $$("[data-geo-upd]", container).forEach((b) => {
      b.addEventListener("click", async () => {
        const target = b.dataset.geoUpd;
        b.disabled = true;
        const origText = b.textContent;
        b.textContent = "更新中…";
        try {
          if (S.data.dirty) await S.saveState();
          const res = await S.request("/api/v1/geodata/update", {
            method: "POST",
            body: JSON.stringify({ target })
          });
          S.data.geo = res.geo;
          S.data.state = res.state;
          S.toast(target === "all" ? "GeoIP / GeoSite 已全部更新" : `${target}.dat 已更新`);
          renderSettingsUpdates(container);
        } catch (e) {
          S.toast(e.message, "err");
          b.disabled = false;
          b.textContent = origText;
        }
      });
    });

    $("#geo-details", container)?.addEventListener("toggle", (e) => {
      S.data.geoDetailsOpen = e.currentTarget.open;
    });

    $("#geo-preset", container)?.addEventListener("change", (e) => {
      S.data.state.geoData.preset = e.target.value;
      S.data.geoDetailsOpen = true;
      S.markDirty();
      renderSettingsUpdates(container);
    });
    $("#geo-interval", container)?.addEventListener("change", (e) => {
      const hrs = parseInt(e.target.value, 10) || 0;
      S.data.state.geoData.autoUpdateHours = hrs;
      S.data.state.geoData.autoUpdate = hrs > 0;
      S.markDirty();
    });
    $("#geo-ip-url", container)?.addEventListener("change", (e) => {
      S.data.state.geoData.geoipUrl = e.target.value.trim();
      S.markDirty();
    });
    $("#geo-site-url", container)?.addEventListener("change", (e) => {
      S.data.state.geoData.geositeUrl = e.target.value.trim();
      S.markDirty();
    });
  }

  function renderSettingsAdvanced(container) {
    const st = S.data.state;
    const g = st.global;
    const doc = S.data.doctor || { interfaces: ["br-lan"], netInterfaces: [] };
    const netIfaces =
      Array.isArray(doc.netInterfaces) && doc.netInterfaces.length
        ? doc.netInterfaces
        : (doc.interfaces || ["br-lan"]).map((name) => ({ name, ipv4: "", up: true, kind: name.startsWith("br-") ? "bridge" : "ethernet" }));

    const currentLans = (g.lanInterfaces || []).map((s) => s.trim()).filter(Boolean);
    const inferredRole = g.deployRole || (currentLans.length === 0 ? "local" : currentLans.includes("br-lan") ? "router" : "gateway");
    const role = inferredRole;
    const wanVal = (g.wanInterface || "auto").trim() || "auto";

    const knownNames = new Set(netIfaces.map((x) => x.name));
    const extraLans = currentLans.filter((n) => !knownNames.has(n));
    const allLanChoices = [
      ...netIfaces,
      ...extraLans.map((name) => ({ name, ipv4: "自定义", up: true, kind: "other" }))
    ];

    const wanOpts = [
      `<option value="auto" ${wanVal === "auto" ? "selected" : ""}>auto · 自动识别默认出口（推荐）</option>`,
      ...netIfaces.map((ni) => {
        const meta = [ni.ipv4 || (ni.up ? "已连接" : "未连接")].filter(Boolean).join(" · ");
        return `<option value="${P.escapeHTML(ni.name)}" ${wanVal === ni.name ? "selected" : ""}>${P.escapeHTML(ni.name)} · ${P.escapeHTML(meta)}</option>`;
      }),
      ...(wanVal !== "auto" && !knownNames.has(wanVal)
        ? [`<option value="${P.escapeHTML(wanVal)}" selected>${P.escapeHTML(wanVal)}（自定义）</option>`]
        : [])
    ].join("");

    const roleDefs = [
      { id: "router", title: "主路由 / 软路由", sub: "OpenWrt 路由模式，默认接管 br-lan" },
      { id: "gateway", title: "旁路由 / 单臂网关", sub: "Debian / Ubuntu 网关，绑定物理主网卡" },
      { id: "local", title: "仅本机代理", sub: "不绑定 LAN 口，只代理本机发出流量" }
    ];

    const lanSectionHTML =
      role === "local"
        ? `<div class="preview-strip">当前为<strong>仅本机代理</strong>模式，编译 <span class="mono">config.dae</span> 时将自动省略 <span class="mono">lan_interface</span>，只接管本机流量，避免旁路环路。</div>`
        : `
          <div class="nic-chips">
            ${allLanChoices
              .map((ni) => {
                const active = currentLans.includes(ni.name);
                return `
                  <button class="nic-chip ${active ? "active" : ""}" data-lan-chip="${P.escapeHTML(ni.name)}" type="button">
                    <span class="status-dot ${ni.up ? "ok" : ""}"></span>
                    <span class="mono">${P.escapeHTML(ni.name)}</span>
                    ${ni.ipv4 ? `<span class="nic-chip-ip mono">${P.escapeHTML(ni.ipv4)}</span>` : `<span class="nic-chip-ip">${ni.up ? "UP" : "未连接"}</span>`}
                  </button>`;
              })
              .join("")}
          </div>
          <div class="inline-add-bar" style="margin-top:8px;max-width:360px">
            <input type="text" id="g-lan-custom" placeholder="手动补充其他接口名，如 eth0.10" />
            <button class="btn btn-secondary btn-sm" id="btn-lan-add" type="button" style="height:36px">添加</button>
          </div>
        `;

    const rt = S.data.runtime || {};
    const availEngines = new Set(Array.isArray(rt.availableEngines) ? rt.availableEngines : ["honk"]);
    const engineChoice = g.engine || "auto";
    const activeEngine = engineChoice === "auto" ? (rt.engine || "honk") : engineChoice;
    const isDae = activeEngine === "dae";
    const engineDefs = [
      { id: "auto", title: "自动识别", sub: `优先识别运行中核心，当前生效：${(rt.engine || "honk").toUpperCase()}` },
      { id: "honk", title: "Honk", sub: `${availEngines.has("honk") ? "已安装" : "未安装"} · Rust eBPF（6.12+ / 6.6 兼容）` },
      { id: "dae", title: "DAE", sub: `${availEngines.has("dae") ? "已安装" : "未安装"} · openwrt-daede / 官方 eBPF（5.17+）` }
    ];

    container.innerHTML = `
      <section class="sheet">
        <div class="sheet-head">
          <span class="section-label">代理内核与网络接口</span>
          <div style="display:flex;align-items:center;gap:10px">
            <button class="text-action" id="btn-refresh-nics" type="button">刷新网卡</button>
            <button class="text-action" id="btn-adv-preview" type="button">预览 config.dae</button>
          </div>
        </div>

        <div class="field" style="margin-bottom:14px">
          <span>代理内核（切换并保存后生效，自动停用另一内核防冲突）</span>
          <div class="role-grid">
            ${engineDefs
              .map(
                (ed) => `
              <button class="role-card ${engineChoice === ed.id ? "active" : ""}" data-engine-choice="${ed.id}" type="button">
                <span class="role-card-title">
                  <span class="status-dot ${engineChoice === ed.id ? "ok" : ""}"></span>
                  <span>${P.escapeHTML(ed.title)}</span>
                </span>
                <span class="role-card-sub">${P.escapeHTML(ed.sub)}</span>
              </button>`
              )
              .join("")}
          </div>
        </div>

        <div class="field" style="margin-bottom:14px">
          <span>部署场景（自动匹配推荐网卡）</span>
          <div class="role-grid">
            ${roleDefs
              .map(
                (rd) => `
              <button class="role-card ${role === rd.id ? "active" : ""}" data-deploy-role="${rd.id}" type="button">
                <span class="role-card-title">
                  <span class="status-dot ${role === rd.id ? "ok" : ""}"></span>
                  <span>${P.escapeHTML(rd.title)}</span>
                </span>
                <span class="role-card-sub">${P.escapeHTML(rd.sub)}</span>
              </button>`
              )
              .join("")}
          </div>
        </div>

        <div class="field" style="margin-bottom:16px">
          <span>LAN 接口（点击选择，已检测到 ${netIfaces.length} 张真实网卡）</span>
          ${lanSectionHTML}
        </div>

        <form class="form-grid" onsubmit="return false">
          <label class="field">
            <span>WAN 接口</span>
            <select id="g-wan">${wanOpts}</select>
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
            <span>断网自动回滚倒计时（秒，0 为关闭）</span>
            <input type="number" min="0" max="180" id="g-rollback" value="${g.deadmanRollbackSeconds ?? 60}" />
          </label>
          ${
            isDae
              ? ""
              : `
          <label class="field">
            <span>Clash API 监听地址</span>
            <input type="text" id="g-clash-listen" value="${P.escapeHTML(g.clashApiListen || "127.0.0.1:9090")}" />
          </label>`
          }
          <label class="field">
            <span>${isDae ? "原生 API 密钥（本机监听可留空）" : "Clash API 密钥（独立写入 secrets.dae）"}</span>
            <input type="password" id="g-clash-secret" autocomplete="new-password" value="${P.escapeHTML(g.clashApiSecret || "")}" placeholder="留空表示无密钥" />
          </label>
          <label class="field">
            <span>${isDae ? "DAE 原生 API 监听（流量监控数据源）" : "Native API (Doona) 监听"}</span>
            <input type="text" id="g-native-listen" value="${P.escapeHTML(g.nativeApiListen || "127.0.0.1:9527")}" />
          </label>
        </form>
        ${
          isDae
            ? ""
            : `
        <div class="list-row" style="padding:14px 0 0;margin-top:14px;border-top:1px solid var(--divider);border-bottom:none">
          <div class="row-main">
            <div class="row-title">启用 NFQUEUE</div>
            <div class="row-sub">若精简内核缺少 nft_queue 模块，可关闭此项以顺利启动</div>
          </div>
          <label class="switch"><input type="checkbox" id="g-nfq" ${g.nfqueueEnable ? "checked" : ""} /><span class="switch-slider"></span></label>
        </div>`
        }
      </section>

      <section class="sheet">
        <div class="sheet-head">
          <span class="section-label">面板登录保护（PBKDF2-SHA256）</span>
          <button class="btn btn-primary btn-sm" id="btn-save-auth" type="button">保存鉴权</button>
        </div>
        <form class="form-grid" onsubmit="return false">
          <label class="field">
            <span>登录保护状态</span>
            <select id="auth-enabled">
              <option value="false" ${!st.auth.enabled ? "selected" : ""}>关闭（局域网免密直进）</option>
              <option value="true" ${st.auth.enabled ? "selected" : ""}>开启（访问面板需登录）</option>
            </select>
          </label>
          <label class="field">
            <span>管理员用户名</span>
            <input type="text" id="auth-user" autocomplete="username" value="${P.escapeHTML(st.auth.username || "admin")}" />
          </label>
          <label class="field full">
            <span>新密码（至少 6 位，留空保持不变）</span>
            <input type="password" id="auth-pass" autocomplete="new-password" placeholder="首次开启鉴权必须填写" />
          </label>
        </form>
      </section>
    `;

    $("#btn-adv-preview", container)?.addEventListener("click", openPreviewDAEModal);
    $("#btn-refresh-nics", container)?.addEventListener("click", async () => {
      try {
        S.data.doctor = await S.request("/api/v1/doctor");
        S.toast("已刷新本机网卡列表");
        renderSettingsAdvanced(container);
      } catch (e) {
        S.toast(e.message, "err");
      }
    });

    $$("[data-engine-choice]", container).forEach((b) => {
      b.addEventListener("click", () => {
        S.data.state.global.engine = b.dataset.engineChoice;
        S.markDirty();
        renderSettingsAdvanced(container);
      });
    });

    $$("[data-deploy-role]", container).forEach((b) => {
      b.addEventListener("click", () => {
        const nextRole = b.dataset.deployRole;
        S.data.state.global.deployRole = nextRole;
        if (nextRole === "local") {
          S.data.state.global.lanInterfaces = [];
        } else if (nextRole === "router") {
          const br = netIfaces.find((x) => x.name === "br-lan");
          const firstUp = netIfaces.find((x) => x.up) || netIfaces[0];
          S.data.state.global.lanInterfaces = [br ? br.name : firstUp ? firstUp.name : "br-lan"];
        } else {
          const phys = netIfaces.find((x) => x.up && x.kind === "ethernet") || netIfaces.find((x) => x.up) || netIfaces[0];
          S.data.state.global.lanInterfaces = phys ? [phys.name] : [];
        }
        S.data.state.global.wanInterface = "auto";
        S.markDirty();
        renderSettingsAdvanced(container);
      });
    });

    $$("[data-lan-chip]", container).forEach((b) => {
      b.addEventListener("click", () => {
        const name = b.dataset.lanChip;
        const set = new Set((S.data.state.global.lanInterfaces || []).map((s) => s.trim()).filter(Boolean));
        set.has(name) ? set.delete(name) : set.add(name);
        S.data.state.global.lanInterfaces = Array.from(set);
        S.markDirty();
        renderSettingsAdvanced(container);
      });
    });

    const addCustomLan = () => {
      const inp = $("#g-lan-custom", container);
      const val = (inp?.value || "").trim();
      if (!val) return;
      const set = new Set((S.data.state.global.lanInterfaces || []).map((s) => s.trim()).filter(Boolean));
      set.add(val);
      S.data.state.global.lanInterfaces = Array.from(set);
      S.markDirty();
      renderSettingsAdvanced(container);
    };
    $("#btn-lan-add", container)?.addEventListener("click", addCustomLan);
    $("#g-lan-custom", container)?.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        addCustomLan();
      }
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
          S.toast(res.restarted ? "已恢复配置快照并重启核心" : "已恢复配置快照（核心保持暂停状态）");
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
    S.toast("正在执行端到端并发测速…");
    try {
      const res = await S.request("/api/v1/probe/nodes", { method: "POST" });
      S.data.state = res.state;
      S.toast(res.probeMode === "proxy" ? "真代理端到端测速已完成" : "核心未运行，已使用 TCP 握手测速（仅供参考）");
      renderCurrentPage();
    } catch (e) {
      S.toast(e.message, "err");
    }
  }

  function openImportModal(mode = "sub") {
    const isNodes = mode === "nodes";
    openModal(
      isNodes ? "导入自有节点" : "添加机场订阅",
      isNodes
        ? `
        <div class="form-grid">
          <label class="field full">
            <span>粘贴节点配置（支持 Clash YAML、Surge INI、Sing-box JSON、Base64 或分享链接）</span>
            <textarea id="imp-raw" style="min-height:150px" placeholder="vless://...&#10;hysteria2://...&#10;&#10;[Proxy]&#10;SG-Trojan = trojan, example.com, 443, password=xxx, sni=example.com"></textarea>
          </label>
        </div>
        <div class="small muted">导入后将归类为「自有节点」；自动过滤到期/流量信息节点，自动跳过${S.data.runtime?.engine === "dae" ? "不支持的 Snell" : " Honk 不支持的 SSR 与 Snell"}。</div>
      `
        : `
        <div class="form-grid">
          <label class="field">
            <span>订阅名称</span>
            <input type="text" id="imp-name" placeholder="例如：MYING 主力机场" />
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
        </div>
        <div class="small muted">自动解析 Clash YAML、Surge INI、Sing-box JSON 与 Base64 订阅，自动过滤信息节点并跳过 SSR / Snell。</div>
      `,
      `
        <button class="btn btn-ghost" data-close-modal type="button">取消</button>
        <button class="btn btn-primary" id="btn-do-import" type="button">${isNodes ? "解析并导入" : "抓取并添加"}</button>
      `
    );

    $("#btn-do-import")?.addEventListener("click", async (e) => {
      const btn = e.currentTarget;
      const name = ($("#imp-name")?.value || "").trim() || (isNodes ? "自有节点" : "机场订阅");
      const url = ($("#imp-url")?.value || "").trim();
      const rawText = ($("#imp-raw")?.value || "").trim();
      const userAgent = $("#imp-ua")?.value || "clash.meta";
      if (!url && !rawText) {
        S.toast(isNodes ? "请粘贴节点内容" : "请填写订阅链接", "warn");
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
        btn.textContent = isNodes ? "解析并导入" : "抓取并添加";
      }
    });
  }

  function openEditNodeModal(nodeId) {
    const node = (S.data.state.nodes || []).find((n) => n.id === nodeId);
    if (!node) return;
    const isSubNode = Boolean(node.subId);
    openModal(
      "编辑节点",
      `
        <div class="form-grid">
          <label class="field">
            <span>节点名称</span>
            <input type="text" id="enode-name" value="${P.escapeHTML(node.name || "")}" placeholder="节点显示名称" />
          </label>
          <label class="field">
            <span>地区标签</span>
            <input type="text" id="enode-region" value="${P.escapeHTML(!node.regionCustom && node.region === "OTHER" ? "" : (node.region || ""))}" placeholder="留空按名称自动识别，或填 HK / SG / 家宽" />
          </label>
          <label class="field full">
            <span>节点链接（URI）</span>
            <textarea id="enode-uri" class="code-editor" style="min-height:92px">${P.escapeHTML(node.uri || "")}</textarea>
          </label>
        </div>
        ${
          isSubNode
            ? `<div class="list-row" style="padding:10px 0 0;border-bottom:none">
                 <div class="row-main">
                   <div class="row-title" style="font-size:13px">修改链接后转为自有节点</div>
                   <div class="row-sub">防止下次刷新订阅时覆盖自定义参数；仅改名称和地区会自动保留</div>
                 </div>
                 <label class="switch"><input type="checkbox" id="enode-detach" checked /><span class="switch-slider"></span></label>
               </div>`
            : ""
        }
      `,
      `
        <button class="btn btn-ghost" id="btn-enode-copy" type="button" style="margin-right:auto">复制链接</button>
        <button class="btn btn-ghost" data-close-modal type="button">取消</button>
        <button class="btn btn-primary" id="btn-enode-save" type="button">保存修改</button>
      `
    );

    $("#btn-enode-copy")?.addEventListener("click", async () => {
      const uri = ($("#enode-uri")?.value || node.uri || "").trim();
      if (!uri) return;
      try {
        await P.copyText(uri);
        S.toast("已复制节点链接");
      } catch {
        S.toast("复制失败", "warn");
      }
    });

    $("#btn-enode-save")?.addEventListener("click", async (e) => {
      const btn = e.currentTarget;
      const name = ($("#enode-name")?.value || "").trim();
      const region = ($("#enode-region")?.value || "").trim();
      const uri = ($("#enode-uri")?.value || "").trim();
      const detachFromSub = Boolean($("#enode-detach")?.checked);
      if (!uri) {
        S.toast("节点链接不能为空", "warn");
        return;
      }
      btn.disabled = true;
      try {
        const res = await S.request("/api/v1/nodes/update", {
          method: "POST",
          body: JSON.stringify({ id: node.id, name, region, uri, detachFromSub })
        });
        S.data.state = res.state;
        S.markDirty();
        closeModal();
        S.toast("节点已更新（点击保存并应用生效）");
        renderCurrentPage();
      } catch (err) {
        S.toast(err.message, "err");
        btn.disabled = false;
      }
    });
  }

  function openEditSubModal(subId) {
    const sub = (S.data.state.subscriptions || []).find((s) => s.id === subId);
    if (!sub) return;
    const curUA = sub.userAgent || "clash.meta";
    const hasPresetUA = P.userAgents.some((u) => u.value === curUA);
    const uaOpts = [
      ...P.userAgents.map((u) => `<option value="${P.escapeHTML(u.value)}" ${curUA === u.value ? "selected" : ""}>${P.escapeHTML(u.label)}</option>`),
      ...(hasPresetUA ? [] : [`<option value="${P.escapeHTML(curUA)}" selected>${P.escapeHTML(curUA)}（当前）</option>`])
    ].join("");
    openModal(
      "编辑机场订阅",
      `
        <div class="form-grid">
          <label class="field">
            <span>订阅名称</span>
            <input type="text" id="esub-name" value="${P.escapeHTML(sub.name || "")}" placeholder="如：主力机场" />
          </label>
          <label class="field">
            <span>请求 User-Agent</span>
            <select id="esub-ua">${uaOpts}</select>
          </label>
          <label class="field full">
            <span>订阅链接 (URL)</span>
            <input type="url" id="esub-url" value="${P.escapeHTML(sub.url || "")}" placeholder="https://..." />
          </label>
        </div>
      `,
      `
        <button class="btn btn-ghost" data-close-modal type="button">取消</button>
        <button class="btn btn-secondary" id="btn-esub-save" type="button">仅保存</button>
        <button class="btn btn-primary" id="btn-esub-refresh" type="button">保存并更新</button>
      `
    );

    const submitEdit = async (andRefresh, btn) => {
      const name = ($("#esub-name")?.value || "").trim() || "airport";
      const url = ($("#esub-url")?.value || "").trim();
      const userAgent = $("#esub-ua")?.value || "clash.meta";
      if (!url) {
        S.toast("请填写订阅链接", "warn");
        return;
      }
      btn.disabled = true;
      const oldText = btn.textContent;
      btn.textContent = andRefresh ? "更新中…" : "保存中…";
      try {
        const res = await S.request("/api/v1/subs/update", {
          method: "POST",
          body: JSON.stringify({ id: sub.id, name, url, userAgent })
        });
        S.data.state = res.state;
        if (andRefresh) {
          const ref = await S.request("/api/v1/subs/refresh", {
            method: "POST",
            body: JSON.stringify({ id: sub.id })
          });
          S.data.state = ref.state;
          closeModal();
          S.toast(`订阅已保存并更新（${ref.added || 0} 个节点）`);
        } else {
          closeModal();
          S.toast("订阅设置已保存");
        }
        renderCurrentPage();
      } catch (err) {
        S.toast(err.message, "err");
        btn.disabled = false;
        btn.textContent = oldText;
      }
    };

    $("#btn-esub-save")?.addEventListener("click", (e) => submitEdit(false, e.currentTarget));
    $("#btn-esub-refresh")?.addEventListener("click", (e) => submitEdit(true, e.currentTarget));
  }

  async function runConfigValidate() {
    try {
      if (S.data.dirty) await S.saveState();
      const res = await S.request("/api/v1/config/validate", { method: "POST" });
      S.data.previewDae = res.configDae || S.data.previewDae;
      S.toast(res.message || "配置语法校验通过，未改写系统文件");
    } catch (e) {
      S.toast(e.message || "配置校验失败", "err");
    }
  }

  function openDeviceRuleModal(editIdx = -1) {
    if (!Array.isArray(S.data.state.routing.deviceRules)) S.data.state.routing.deviceRules = [];
    const list = S.data.state.routing.deviceRules;
    const isEdit = editIdx >= 0 && list[editIdx];
    const defaultPolicy = S.data.state.routing.deviceDefaultPolicy === "direct" ? "route" : "direct";
    const existing = isEdit ? list[editIdx] : { target: "", policy: defaultPolicy, note: "" };
    openModal(
      isEdit ? "编辑设备规则" : "添加设备规则",
      `
        <div class="form-grid">
          <label class="field full">
            <span>设备 IP 或 CIDR</span>
            <input type="text" id="dev-target" value="${P.escapeHTML(existing.target || "")}" placeholder="例如：192.168.1.23 或 192.168.1.0/24" />
          </label>
          <label class="field full">
            <span>策略</span>
            <select id="dev-policy">
              <option value="direct" ${existing.policy === "direct" ? "selected" : ""}>直连（不走代理分流）</option>
              <option value="route" ${existing.policy === "route" ? "selected" : ""}>走分流（跟随域名与场景规则）</option>
            </select>
          </label>
          <label class="field full">
            <span>备注（可选）</span>
            <input type="text" id="dev-note" value="${P.escapeHTML(existing.note || "")}" placeholder="例如：客厅电视 / NAS / 工作电脑" />
          </label>
        </div>
      `,
      `
        <button class="btn btn-ghost" data-close-modal type="button">取消</button>
        <button class="btn btn-primary" id="btn-save-device" type="button">${isEdit ? "保存修改" : "添加"}</button>
      `
    );

    $("#btn-save-device")?.addEventListener("click", () => {
      const target = $("#dev-target").value.trim();
      if (!isValidDeviceTarget(target)) {
        S.toast("请填写有效的 IP 或 CIDR，例如 192.168.1.23 或 192.168.1.0/24", "warn");
        return;
      }
      const policy = $("#dev-policy").value === "route" ? "route" : "direct";
      const note = $("#dev-note").value.trim();
      // Always read the live state array in case background refresh replaced S.data.state.
      if (!Array.isArray(S.data.state.routing.deviceRules)) S.data.state.routing.deviceRules = [];
      const liveList = S.data.state.routing.deviceRules;
      if (isEdit && liveList[editIdx]) {
        const cur = liveList[editIdx];
        cur.target = target;
        cur.policy = policy;
        cur.note = note;
      } else {
        liveList.push({
          id: `dev-${Date.now()}`,
          enabled: true,
          target,
          policy,
          note
        });
      }
      S.markDirty();
      closeModal();
      renderCurrentPage();
    });
  }

  let modalCleanupFn = null;

  function detectExistingServiceOutbound(svc, routing) {
    const r = routing || {};
    const normVal = (m, v) => {
      const s = String(v || "").trim().toLowerCase();
      return m === "geosite" ? s.replace(/^geosite:\s*/, "") : s;
    };
    const targetVal = normVal(svc.match, svc.value);

    for (const rule of r.customRules || []) {
      if (rule.enabled === false) continue;
      if (svc.match === "geosite" && rule.match === "geosite" && normVal("geosite", rule.value) === targetVal) {
        return rule.outbound || "proxy";
      }
      if (svc.match === "suffix" && (rule.match === "suffix" || rule.match === "domain") && normVal(rule.match, rule.value) === targetVal) {
        return rule.outbound || "proxy";
      }
    }

    const overrides = r.scenarioOverrides || {};
    const overrideHas = (ov) => {
      if (!ov || !Array.isArray(ov.domains) || !ov.domains.length) return null;
      return ov.domains.some((d) => {
        const s = String(d || "").trim().toLowerCase();
        if (svc.match === "geosite") {
          return s === `geosite:${targetVal}` || s === `geosite: ${targetVal}`;
        }
        return s === targetVal || s === `suffix:${targetVal}` || s === `suffix: ${targetVal}`;
      });
    };

    if (svc.scenario === "ai" && r.aiSplit) {
      const ov = overrides.ai;
      const customHit = overrideHas(ov);
      if (customHit === null || customHit === true) {
        return ov?.outbound || r.aiGroup || "proxy";
      }
    }
    if (svc.scenario === "media" && r.mediaSplit) {
      const ov = overrides.media;
      const customHit = overrideHas(ov);
      if (customHit === null || customHit === true) {
        return ov?.outbound || r.mediaGroup || "proxy";
      }
    }
    return "";
  }

  function ruleValuePlaceholder(match) {
    const map = {
      geosite: "例如：github、netflix 或 telegram",
      suffix: "例如：openai.com 或 apple.com",
      domain: "例如：api.openai.com",
      keyword: "例如：google",
      dip: "例如：192.168.10.0/24",
      pname: "例如：qbittorrent",
      raw: "例如：domain(geosite: github) -> proxy"
    };
    return map[match] || "填写匹配内容";
  }

  function openRuleModal(editIdx = -1) {
    const liveRules = S.data.state.routing.customRules || [];
    const isEdit = editIdx >= 0 && liveRules[editIdx];
    const defaultOutbound = S.data.state.groups?.[0]?.name || "direct";
    const existing = isEdit
      ? liveRules[editIdx]
      : { match: "suffix", value: "", outbound: defaultOutbound, note: "" };

    let activeTab = isEdit ? "custom" : "service";
    let svcOutbound = defaultOutbound;
    let svcQuery = "";
    const selectedSvcIds = new Set();

    let customState = {
      match: existing.match || "suffix",
      outbound: existing.outbound || defaultOutbound,
      value: existing.value || "",
      note: existing.note || ""
    };

    const builtinOutbounds = [
      { value: "direct", label: "direct", sub: "直连" },
      { value: "direct(must)", label: "direct(must)", sub: "强制直连" },
      { value: "block", label: "block", sub: "拦截" }
    ];
    const groupOutbounds = (S.data.state.groups || []).map((g) => ({
      value: g.name,
      label: g.name,
      sub: g.policy || "策略组"
    }));
    const allOutboundNames = new Set([
      ...builtinOutbounds.map((x) => x.value),
      ...groupOutbounds.map((x) => x.value)
    ]);
    if (customState.outbound && !allOutboundNames.has(customState.outbound)) {
      groupOutbounds.push({ value: customState.outbound, label: customState.outbound, sub: "自定义" });
    }

    const catalogById = new Map();
    for (const cat of P.serviceRuleCatalog || []) {
      for (const item of cat.items) catalogById.set(item.id, item);
    }

    let dropdownOpen = false;
    let dropdownFilter = "";

    const renderOutboundPickerHTML = (currentVal) => {
      const isBuiltin = builtinOutbounds.some((x) => x.value === currentVal);
      const q = dropdownFilter.trim().toLowerCase();
      const matchFn = (x) => !q || x.label.toLowerCase().includes(q) || x.sub.toLowerCase().includes(q);
      const fBuiltin = builtinOutbounds.filter(matchFn);
      const fGroups = groupOutbounds.filter(matchFn);

      const renderItems = (list) =>
        list
          .map(
            (it) => `
              <button class="svc-ob-option ${it.value === currentVal ? "active" : ""}" data-ob-val="${P.escapeHTML(it.value)}" type="button">
                <span class="svc-ob-check">${it.value === currentVal ? "✓" : ""}</span>
                <span class="svc-ob-name mono">${P.escapeHTML(it.label)}</span>
                <span class="svc-ob-sub">${P.escapeHTML(it.sub)}</span>
              </button>`
          )
          .join("");

      const emptyMenu = !fBuiltin.length && !fGroups.length ? `<div class="svc-ob-empty">无匹配出站</div>` : "";

      return `
        <div class="svc-ob-picker ${dropdownOpen ? "open" : ""}" id="rule-ob-picker">
          <button class="svc-ob-trigger" id="rule-ob-trigger" type="button" aria-expanded="${dropdownOpen}">
            <span class="svc-ob-trigger-left">
              <span class="mono">${P.escapeHTML(currentVal)}</span>
              <span class="svc-ob-kind">${isBuiltin ? "内置" : "策略组"}</span>
            </span>
            <svg class="svc-ob-caret" width="14" height="14" viewBox="0 0 20 20" fill="none"><path d="M5.5 7.5L10 12L14.5 7.5" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>
          </button>
          ${
            dropdownOpen
              ? `
            <div class="svc-ob-menu" id="rule-ob-menu">
              <div class="svc-ob-search-wrap">
                <svg width="14" height="14" viewBox="0 0 20 20" fill="none"><circle cx="9" cy="9" r="5.5" stroke="currentColor" stroke-width="1.6"/><path d="M13.5 13.5L17 17" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>
                <input type="text" id="rule-ob-search" value="${P.escapeHTML(dropdownFilter)}" placeholder="筛选出站策略…" autocomplete="off" />
              </div>
              <div class="svc-ob-scroll">
                ${fBuiltin.length ? `<div class="svc-ob-group-label">内置</div>${renderItems(fBuiltin)}` : ""}
                ${fGroups.length ? `<div class="svc-ob-group-label">策略组</div>${renderItems(fGroups)}` : ""}
                ${emptyMenu}
              </div>
            </div>`
              : ""
          }
        </div>
      `;
    };

    const renderServiceBodyHTML = () => {
      const q = svcQuery.trim().toLowerCase();
      const routing = S.data.state.routing;
      let totalShown = 0;

      const catsHTML = (P.serviceRuleCatalog || [])
        .map((cat) => {
          const items = cat.items.filter(
            (it) => !q || it.name.toLowerCase().includes(q) || it.value.toLowerCase().includes(q) || cat.title.includes(q)
          );
          if (!items.length) return "";
          totalShown += items.length;
          return `
            <div class="svc-cat">
              <div class="svc-cat-title">${P.escapeHTML(cat.title)}</div>
              <div class="svc-cat-grid">
                ${items
                  .map((it) => {
                    const existingOut = detectExistingServiceOutbound(it, routing);
                    const disabled = Boolean(existingOut);
                    const checked = !disabled && selectedSvcIds.has(it.id);
                    return `
                      <button class="svc-item ${checked ? "selected" : ""} ${disabled ? "disabled" : ""}" data-svc-id="${P.escapeHTML(it.id)}" type="button" ${disabled ? "disabled" : ""}>
                        <span class="svc-checkbox" aria-hidden="true">${checked ? `<svg width="11" height="11" viewBox="0 0 12 12" fill="none"><path d="M2.2 6.2L4.8 8.8L9.8 3.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>` : ""}</span>
                        <span class="svc-item-text">
                          <span class="svc-item-name">${P.escapeHTML(it.name)}</span>
                          ${
                            disabled
                              ? `<span class="svc-item-sub">已有规则：${P.escapeHTML(existingOut)}</span>`
                              : `<span class="svc-item-tag mono">${P.escapeHTML(it.match === "geosite" ? it.value : `suffix: ${it.value}`)}</span>`
                          }
                        </span>
                      </button>`;
                  })
                  .join("")}
              </div>
            </div>`;
        })
        .join("");

      return `
        <div class="svc-hint-box">
          新规则将置于国内直连、游戏等内置场景之前，流量优先命中；「暂存」后可在页面底部统一生效，点「应用」立即校验并写入。
        </div>
        <div class="svc-top-bar">
          <div class="field">
            <span>出站策略</span>
            <div id="rule-ob-slot">${renderOutboundPickerHTML(svcOutbound)}</div>
          </div>
          <label class="field">
            <span>筛选服务</span>
            <input type="text" id="svc-filter-input" value="${P.escapeHTML(svcQuery)}" placeholder="搜索如 GitHub、Netflix、Telegram…" autocomplete="off" />
          </label>
        </div>
        <div class="svc-catalog-scroll" id="svc-catalog-scroll">
          ${totalShown ? catsHTML : `<div class="svc-empty">没有匹配「${P.escapeHTML(svcQuery)}」的服务，可切换到「自定义条件」手动填写。</div>`}
        </div>
      `;
    };

    const renderCustomBodyHTML = () => `
      <div class="form-grid">
        <label class="field">
          <span>匹配类型</span>
          <select id="rule-match">
            ${P.ruleMatches.map((m) => `<option value="${m.value}" ${customState.match === m.value ? "selected" : ""}>${P.escapeHTML(m.label)}</option>`).join("")}
          </select>
        </label>
        <div class="field">
          <span>出站策略</span>
          <div id="rule-ob-slot">${renderOutboundPickerHTML(customState.outbound)}</div>
        </div>
        <label class="field full">
          <span>匹配内容</span>
          <input type="text" id="rule-value" value="${P.escapeHTML(customState.value)}" placeholder="${P.escapeHTML(ruleValuePlaceholder(customState.match))}" />
        </label>
        <label class="field full">
          <span>备注（可选）</span>
          <input type="text" id="rule-note" value="${P.escapeHTML(customState.note)}" placeholder="简要说明用途" />
        </label>
      </div>
    `;

    const buildBodyHTML = () => `
      ${
        isEdit
          ? ""
          : `
        <div class="svc-mode-switch">
          <div class="segmented" role="tablist" aria-label="添加规则方式">
            <button class="seg-btn ${activeTab === "service" ? "active" : ""}" data-rule-mode="service" type="button" role="tab">常用服务</button>
            <button class="seg-btn ${activeTab === "custom" ? "active" : ""}" data-rule-mode="custom" type="button" role="tab">自定义条件</button>
          </div>
        </div>`
      }
      <div id="rule-modal-panel">
        ${activeTab === "service" ? renderServiceBodyHTML() : renderCustomBodyHTML()}
      </div>
    `;

    const buildFootHTML = () => {
      const selCount = selectedSvcIds.size;
      const svcDisabled = activeTab === "service" && selCount === 0 ? "disabled" : "";
      const leftHint =
        activeTab === "service"
          ? selCount > 0
            ? `<span class="svc-foot-count">已选 <b>${selCount}</b> 项 <button class="text-action" id="btn-svc-clear" type="button" style="margin-left:6px">清空</button></span>`
            : `<span class="svc-foot-count muted">勾选需要单独分流的服务</span>`
          : `<span class="svc-foot-count muted">优先级高于内置场景</span>`;
      return `
        <div class="svc-foot-row">
          ${leftHint}
          <div class="svc-foot-actions">
            <button class="btn btn-ghost" data-close-modal type="button">取消</button>
            <button class="btn btn-secondary" id="btn-stage-rule" type="button" ${svcDisabled}>${isEdit ? "暂存修改" : "暂存"}</button>
            <button class="btn btn-primary" id="btn-apply-rule" type="button" ${svcDisabled}>应用</button>
          </div>
        </div>
      `;
    };

    const syncCustomInputs = () => {
      const mEl = $("#rule-match");
      const vEl = $("#rule-value");
      const nEl = $("#rule-note");
      if (mEl) customState.match = mEl.value;
      if (vEl) customState.value = vEl.value;
      if (nEl) customState.note = nEl.value;
    };

    const commitRuleChange = () => {
      if (!Array.isArray(S.data.state.routing.customRules)) S.data.state.routing.customRules = [];
      const rules = S.data.state.routing.customRules;
      if (activeTab === "service") {
        if (selectedSvcIds.size === 0) {
          S.toast("请至少勾选一项常用服务", "warn");
          return 0;
        }
        const now = Date.now();
        let added = 0;
        for (const id of selectedSvcIds) {
          const svc = catalogById.get(id);
          if (!svc) continue;
          if (detectExistingServiceOutbound(svc, S.data.state.routing)) continue;
          rules.push({
            id: `rule-${now}-${added}`,
            enabled: true,
            match: svc.match,
            value: svc.value,
            outbound: svcOutbound,
            note: svc.name
          });
          added++;
        }
        if (added === 0) {
          S.toast("所选服务已存在规则", "warn");
          return 0;
        }
        return added;
      }

      syncCustomInputs();
      const value = customState.value.trim();
      if (!value) {
        S.toast("请填写匹配内容", "warn");
        return 0;
      }
      if (isEdit && rules[editIdx]) {
        const cur = rules[editIdx];
        cur.match = customState.match;
        cur.value = value;
        cur.outbound = customState.outbound;
        cur.note = customState.note.trim();
      } else {
        rules.push({
          id: `rule-${Date.now()}`,
          enabled: true,
          match: customState.match,
          value,
          outbound: customState.outbound,
          note: customState.note.trim()
        });
      }
      return 1;
    };

    const bindOutboundPicker = () => {
      const slot = $("#rule-ob-slot");
      if (!slot) return;
      const curVal = activeTab === "service" ? svcOutbound : customState.outbound;
      slot.innerHTML = renderOutboundPickerHTML(curVal);

      $("#rule-ob-trigger", slot)?.addEventListener("click", (e) => {
        e.stopPropagation();
        dropdownOpen = !dropdownOpen;
        if (dropdownOpen) dropdownFilter = "";
        bindOutboundPicker();
        if (dropdownOpen) {
          const inp = $("#rule-ob-search", slot);
          inp?.focus();
        }
      });

      const searchEl = $("#rule-ob-search", slot);
      searchEl?.addEventListener("click", (e) => e.stopPropagation());
      searchEl?.addEventListener("input", (e) => {
        dropdownFilter = e.target.value;
        const pos = e.target.selectionStart;
        bindOutboundPicker();
        const nextInp = $("#rule-ob-search", slot);
        if (nextInp) {
          nextInp.focus();
          try { nextInp.setSelectionRange(pos, pos); } catch {}
        }
      });

      $$("[data-ob-val]", slot).forEach((btn) => {
        btn.addEventListener("click", (e) => {
          e.stopPropagation();
          const val = btn.dataset.obVal;
          if (activeTab === "service") svcOutbound = val;
          else customState.outbound = val;
          dropdownOpen = false;
          dropdownFilter = "";
          bindOutboundPicker();
        });
      });
    };

    const refreshFooter = () => {
      const foot = $(".modal-foot", $("#modal-root"));
      if (!foot) return;
      foot.innerHTML = buildFootHTML();
      $$("[data-close-modal]", foot).forEach((b) => b.addEventListener("click", closeModal));
      $("#btn-svc-clear", foot)?.addEventListener("click", () => {
        selectedSvcIds.clear();
        rerenderPanel();
      });
      $("#btn-stage-rule", foot)?.addEventListener("click", () => {
        const count = commitRuleChange();
        if (!count) return;
        S.markDirty();
        closeModal();
        renderCurrentPage();
        S.toast(isEdit ? "已暂存规则修改" : activeTab === "service" ? `已暂存 ${count} 条服务规则` : "已暂存自定义规则");
      });
      $("#btn-apply-rule", foot)?.addEventListener("click", async () => {
        const count = commitRuleChange();
        if (!count) return;
        const applyBtn = $("#btn-apply-rule", foot);
        const stageBtn = $("#btn-stage-rule", foot);
        if (applyBtn) {
          applyBtn.disabled = true;
          applyBtn.textContent = "应用中…";
        }
        if (stageBtn) stageBtn.disabled = true;
        try {
          const reason = isEdit ? "更新自定义规则" : activeTab === "service" ? "新增常用服务规则" : "新增自定义规则";
          const res = await S.saveAndApply(reason);
          closeModal();
          renderCurrentPage();
          S.toast(res?.restarted === false ? "规则已校验写入（核心保持暂停状态）" : "规则已写入并生效");
        } catch (err) {
          S.markDirty();
          renderCurrentPage();
          S.toast(err.message, "err");
          if (applyBtn) {
            applyBtn.disabled = false;
            applyBtn.textContent = "应用";
          }
          if (stageBtn) stageBtn.disabled = false;
        }
      });
    };

    const bindServiceCatalog = () => {
      const panel = $("#rule-modal-panel");
      if (!panel) return;
      $$("[data-svc-id]", panel).forEach((btn) => {
        btn.addEventListener("click", () => {
          const id = btn.dataset.svcId;
          if (!id || btn.disabled) return;
          if (selectedSvcIds.has(id)) selectedSvcIds.delete(id);
          else selectedSvcIds.add(id);
          const scrollTop = $("#svc-catalog-scroll", panel)?.scrollTop || 0;
          const scrollBox = $("#svc-catalog-scroll", panel);
          btn.classList.toggle("selected", selectedSvcIds.has(id));
          const box = $(".svc-checkbox", btn);
          if (box) {
            box.innerHTML = selectedSvcIds.has(id)
              ? `<svg width="11" height="11" viewBox="0 0 12 12" fill="none"><path d="M2.2 6.2L4.8 8.8L9.8 3.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`
              : "";
          }
          if (scrollBox) scrollBox.scrollTop = scrollTop;
          refreshFooter();
        });
      });

      const filterInp = $("#svc-filter-input", panel);
      filterInp?.addEventListener("input", (e) => {
        svcQuery = e.target.value;
        const pos = e.target.selectionStart;
        rerenderPanel(false);
        const nextInp = $("#svc-filter-input");
        if (nextInp) {
          nextInp.focus();
          try { nextInp.setSelectionRange(pos, pos); } catch {}
        }
      });
    };

    const bindCustomForm = () => {
      const panel = $("#rule-modal-panel");
      if (!panel) return;
      $("#rule-match", panel)?.addEventListener("change", (e) => {
        customState.match = e.target.value;
        const valInp = $("#rule-value", panel);
        if (valInp) valInp.placeholder = ruleValuePlaceholder(customState.match);
      });
      $("#rule-value", panel)?.addEventListener("input", (e) => {
        customState.value = e.target.value;
      });
      $("#rule-note", panel)?.addEventListener("input", (e) => {
        customState.note = e.target.value;
      });
    };

    const rerenderPanel = (resetDropdown = true) => {
      if (resetDropdown) dropdownOpen = false;
      const panel = $("#rule-modal-panel");
      if (!panel) return;
      panel.innerHTML = activeTab === "service" ? renderServiceBodyHTML() : renderCustomBodyHTML();
      bindOutboundPicker();
      if (activeTab === "service") bindServiceCatalog();
      else bindCustomForm();
      refreshFooter();
    };

    openModal(isEdit ? "编辑分流规则" : "添加分流规则", buildBodyHTML(), buildFootHTML(), !isEdit);

    $$("[data-rule-mode]", $("#modal-root")).forEach((b) => {
      b.addEventListener("click", () => {
        const next = b.dataset.ruleMode;
        if (next === activeTab) return;
        if (activeTab === "custom") syncCustomInputs();
        activeTab = next;
        $$("[data-rule-mode]", $("#modal-root")).forEach((x) => x.classList.toggle("active", x.dataset.ruleMode === activeTab));
        rerenderPanel(true);
      });
    });

    const onOutsideClick = (e) => {
      if (!dropdownOpen) return;
      if (!e.target.closest("#rule-ob-picker")) {
        dropdownOpen = false;
        bindOutboundPicker();
      }
    };
    document.addEventListener("click", onOutsideClick);
    modalCleanupFn = () => document.removeEventListener("click", onOutsideClick);

    bindOutboundPicker();
    if (activeTab === "service") bindServiceCatalog();
    else bindCustomForm();
    refreshFooter();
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
          await P.copyText(res.configDae || "");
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
    if (typeof modalCleanupFn === "function") {
      modalCleanupFn();
      modalCleanupFn = null;
    }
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
    if (typeof modalCleanupFn === "function") {
      modalCleanupFn();
      modalCleanupFn = null;
    }
    $("#modal-root").innerHTML = "";
  }

  function switchTab(tab) {
    window.HonkTraffic?.closePanorama?.();
    S.data.tab = tab;
    renderCurrentPage();
  }

  // ==================== Command Palette (⌘K) ====================
  const cmdItems = [
    { label: "前往：总览", hint: "页面", run: () => switchTab("overview") },
    { label: "前往：实时流量与排行", hint: "页面", run: () => switchTab("traffic") },
    { label: "前往：节点与分组", hint: "页面", run: () => switchTab("nodes") },
    { label: "前往：分流规则与导入", hint: "页面", run: () => switchTab("routing") },
    { label: "前往：Geo 数据与软件更新", hint: "设置", run: () => { S.data.settingsSubTab = "updates"; switchTab("settings"); } },
    { label: "前往：系统体检与设置", hint: "页面", run: () => { S.data.settingsSubTab = "doctor"; switchTab("settings"); } },
    { label: "添加机场订阅或节点", hint: "操作", run: () => { switchTab("nodes"); openImportModal(); } },
    { label: "全节点并发测速", hint: "操作", run: () => runNodeSpeedtest() },
    { label: "校验当前配置语法", hint: "配置", run: () => runConfigValidate() },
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
      const res = await S.saveAndApply();
      S.toast(res?.restarted === false ? "配置已校验写入（核心保持暂停状态）" : "配置已校验写入并生效");
      renderCurrentPage();
    } catch (e) {
      S.toast(e.message, "err");
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function importConfig(body) {
    const res = await S.request("/api/v1/config/import", { method: "POST", body: JSON.stringify(body) });
    S.data.state = res.state;
    S.data.previewDae = "";
    if (S.data.foreignConfig && body.kind === "existing") S.data.foreignConfig.importable = false;
    S.toast(res.summary || "导入成功");
    renderCurrentPage();
    let failed = 0;
    for (const id of res.addedSubIds || []) {
      try {
        const ref = await S.request("/api/v1/subs/refresh", { method: "POST", body: JSON.stringify({ id }) });
        S.data.state = ref.state;
      } catch {
        failed++;
      }
    }
    if (failed) S.toast(`${failed} 个订阅更新失败，请到「节点」页查看`, "warn");
    if (res.addedSubIds?.length) renderCurrentPage();
  }

  function bindGlobalEvents() {
    $("#btn-import-existing")?.addEventListener("click", async (e) => {
      const btn = e.currentTarget;
      btn.disabled = true;
      try {
        await importConfig({ kind: "existing" });
      } catch (err) {
        S.toast(err.message, "err");
      } finally {
        btn.disabled = false;
      }
    });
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
      if (pollTimer) {
        clearInterval(pollTimer);
        pollTimer = null;
      }
      window.HonkTraffic?.closePanorama?.();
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
        if (S.data.editingScenarioId) closeScenarioInspector();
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
    S.data.sitesLoading = true;
    renderCurrentPage();
    S.request("/api/v1/probe/connectivity")
      .then((siteRes) => {
        S.data.sites = siteRes.sites || [];
      })
      .catch(() => {
        // non-fatal
      })
      .finally(() => {
        S.data.sitesLoading = false;
        if (S.data.tab === "overview") renderOverview($("#page-root"));
      });
    if (pollTimer) clearInterval(pollTimer);
    let polling = false;
    pollTimer = setInterval(async () => {
      if (polling) return;
      if (S.data.auth?.enabled && !S.data.auth?.authenticated) return;
      polling = true;
      try {
        await S.refreshRuntimeOnly();
        renderRailAndOverlays();
        const modalOpen = Boolean($("#active-modal") || $("#nk-pano-modal"));
        if (S.data.tab === "traffic" && !modalOpen && document.activeElement?.id !== "tf-domain-search") {
          const win = S.data.trafficWindow || "30m";
          const fresh = await S.request(`/api/v1/traffic?window=${encodeURIComponent(win)}`);
          if (S.data.tab === "traffic" && (S.data.trafficWindow || "30m") === win && !$("#active-modal") && !$("#nk-pano-modal") && document.activeElement?.id !== "tf-domain-search") {
            S.data.traffic = fresh;
            renderTraffic($("#page-root"));
          }
        }
      } catch {
        // silent background poll
      } finally {
        polling = false;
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
