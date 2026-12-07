window.HonkTraffic = (() => {
  const PALETTE = [
    "#3b82f6", "#8b5cf6", "#06b6d4", "#10b981", "#f59e0b",
    "#ef4444", "#ec4899", "#6366f1", "#14b8a6", "#f97316"
  ];

  const ui = {
    subTab: "overview",      // overview | rules | devices | proxies | domains
    chartMetric: "speed",    // speed | bytes
    rankSort: { domains: "bytes", proxies: "bytes", devices: "bytes" },
    selectedRule: "",        // active rule for Top Domains bar chart
    chainRuleFilter: "",     // "" = 全部策略, non-empty = focused single rule
    selectedDevice: "",
    selectedProxy: "",
    chainZoom: 1,
    panoOpen: false,
    panoZoom: 1,
    domainQuery: "",
    domainSort: "down",      // down | up | conns
    domainLimit: 10
  };

  let activePanoCleanup = null;

  function closePanorama() {
    if (typeof activePanoCleanup === "function") {
      const fn = activePanoCleanup;
      activePanoCleanup = null;
      fn();
    } else {
      ui.panoOpen = false;
      document.querySelector("#nk-pano-modal")?.remove();
    }
  }

  function esc(s) {
    return window.HonkPresets.escapeHTML(s);
  }

  function ico(name, size = 15, cls = "") {
    const map = {
      barChart: `<path d="M3 3v18h18"/><path d="M8 17v-5"/><path d="M12 17V9"/><path d="M16 17v-3"/>`,
      workflow: `<rect x="3" y="3" width="6" height="6" rx="1.5"/><rect x="15" y="15" width="6" height="6" rx="1.5"/><path d="M9 6h3a2 2 0 0 1 2 2v8a2 2 0 0 0 2 2h-1"/>`,
      activity: `<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>`,
      eye: `<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/>`,
      download: `<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>`,
      upload: `<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/>`,
      server: `<rect x="2" y="3" width="20" height="7" rx="2"/><rect x="2" y="14" width="20" height="7" rx="2"/><line x1="6" y1="6.5" x2="6.01" y2="6.5"/><line x1="6" y1="17.5" x2="6.01" y2="17.5"/>`,
      globe: `<circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8"/><path d="M12 3a14 14 0 0 0 0 18M12 3a14 14 0 0 1 0 18"/>`,
      monitor: `<rect x="3" y="4" width="18" height="12" rx="2"/><line x1="8" y1="20" x2="16" y2="20"/><line x1="12" y1="16" x2="12" y2="20"/>`,
      route: `<circle cx="6" cy="18" r="2.5"/><circle cx="18" cy="6" r="2.5"/><path d="M8.5 18H14a3 3 0 0 0 0-6h-4a3 3 0 0 1 0-6h5.5"/>`,
      link: `<path d="M10 13a5 5 0 0 0 7.07 0l2.12-2.12a5 5 0 0 0-7.07-7.07L10.5 5.4"/><path d="M14 11a5 5 0 0 0-7.07 0L4.8 13.12a5 5 0 0 0 7.07 7.07l1.62-1.62"/>`,
      clock: `<circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15.5 13.5"/>`,
      close: `<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>`
    };
    return `<svg class="nk-ico ${cls}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${map[name] || ""}</svg>`;
  }

  function sortRankItems(items, by) {
    const arr = Array.isArray(items) ? items.slice() : [];
    arr.sort((a, b) => {
      if (by === "conns") {
        if ((b.conns || 0) !== (a.conns || 0)) return (b.conns || 0) - (a.conns || 0);
      }
      return ((b.down || 0) + (b.up || 0)) - ((a.down || 0) + (a.up || 0));
    });
    return arr;
  }

  function formatCount(n) {
    const v = Number(n || 0);
    if (v >= 10000) return `${(v / 1000).toFixed(1)}K`;
    if (v >= 1000) return `${(v / 1000).toFixed(1)}K`;
    return String(v);
  }

  function formatSampleLabel(sample) {
    if (sample && sample.ts) {
      const d = new Date(sample.ts * 1000);
      if (!Number.isNaN(d.getTime())) {
        return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
      }
    }
    return sample?.time || "";
  }

  function formatLastSeen(d) {
    if (d && d.lastSeenTs) {
      const dt = new Date(d.lastSeenTs * 1000);
      if (!Number.isNaN(dt.getTime())) {
        return `${String(dt.getHours()).padStart(2, "0")}:${String(dt.getMinutes()).padStart(2, "0")}:${String(dt.getSeconds()).padStart(2, "0")}`;
      }
    }
    return d?.lastSeen || "-";
  }

  function buildSmoothPath(pts) {
    if (!pts.length) return "";
    if (pts.length === 1) return `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`;
    let d = `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`;
    for (let i = 1; i < pts.length; i++) {
      const prev = pts[i - 1];
      const cur = pts[i];
      const cx = ((prev.x + cur.x) / 2).toFixed(1);
      d += ` C ${cx} ${prev.y.toFixed(1)}, ${cx} ${cur.y.toFixed(1)}, ${cur.x.toFixed(1)} ${cur.y.toFixed(1)}`;
    }
    return d;
  }

  function renderTrendSVG(samples, metric, P) {
    const W = 760, H = 210, padL = 62, padR = 16, padT = 16, padB = 26;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;
    const baseY = padT + plotH;

    if (!samples || samples.length < 2) {
      return `<div class="empty-state" style="padding:44px 12px"><p>正在积累实时流量采样，数秒后显示趋势曲线…</p></div>`;
    }

    const dlKey = metric === "bytes" ? "downBytes" : "down";
    const ulKey = metric === "bytes" ? "upBytes" : "up";
    const fmtVal = metric === "bytes" ? (v) => P.formatBytes(v) : (v) => P.formatSpeed(v);

    const maxVal = Math.max(
      metric === "bytes" ? 1024 * 64 : 1024 * 32,
      ...samples.map((s) => Math.max(s[dlKey] || 0, s[ulKey] || 0))
    );

    const toPts = (key) =>
      samples.map((s, i) => ({
        x: padL + (i / (samples.length - 1)) * plotW,
        y: baseY - ((s[key] || 0) / maxVal) * plotH
      }));

    const dlPts = toPts(dlKey);
    const ulPts = toPts(ulKey);
    const dlPath = buildSmoothPath(dlPts);
    const ulPath = buildSmoothPath(ulPts);
    const dlArea = `${dlPath} L ${dlPts[dlPts.length - 1].x.toFixed(1)} ${baseY} L ${dlPts[0].x.toFixed(1)} ${baseY} Z`;
    const ulArea = `${ulPath} L ${ulPts[ulPts.length - 1].x.toFixed(1)} ${baseY} L ${ulPts[0].x.toFixed(1)} ${baseY} Z`;

    const yTicks = [1, 0.75, 0.5, 0.25, 0].map((frac) => {
      const y = padT + (1 - frac) * plotH;
      const label = frac === 0 ? "0" : fmtVal(maxVal * frac);
      return `
        <line class="spark-grid-line" x1="${padL}" y1="${y.toFixed(1)}" x2="${W - padR}" y2="${y.toFixed(1)}" />
        <text class="spark-axis-label" x="${padL - 8}" y="${(y + 3.5).toFixed(1)}" text-anchor="end">${esc(label)}</text>`;
    }).join("");

    const step = Math.max(1, Math.floor((samples.length - 1) / 5));
    const xIndices = [];
    for (let i = 0; i < samples.length; i += step) xIndices.push(i);
    if (xIndices[xIndices.length - 1] !== samples.length - 1) {
      if ((samples.length - 1) - xIndices[xIndices.length - 1] < step * 0.55 && xIndices.length > 1) {
        xIndices[xIndices.length - 1] = samples.length - 1;
      } else {
        xIndices.push(samples.length - 1);
      }
    }
    const xTicks = xIndices.map((idx, pos) => {
      const x = padL + (idx / (samples.length - 1)) * plotW;
      const anchor = pos === 0 ? "start" : pos === xIndices.length - 1 ? "end" : "middle";
      return `<text class="spark-axis-label" x="${x.toFixed(1)}" y="${H - 6}" text-anchor="${anchor}">${esc(formatSampleLabel(samples[idx]))}</text>`;
    }).join("");

    const lastDl = dlPts[dlPts.length - 1];
    const lastUl = ulPts[ulPts.length - 1];

    return `
      <svg class="spark-svg" viewBox="0 0 ${W} ${H}" role="img" aria-label="流量趋势图">
        <defs>
          <linearGradient id="tf-dl-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="var(--accent)" stop-opacity="0.26" />
            <stop offset="100%" stop-color="var(--accent)" stop-opacity="0.01" />
          </linearGradient>
          <linearGradient id="tf-ul-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="#8b5cf6" stop-opacity="0.18" />
            <stop offset="100%" stop-color="#8b5cf6" stop-opacity="0.01" />
          </linearGradient>
        </defs>
        ${yTicks}
        ${xTicks}
        <path d="${dlArea}" fill="url(#tf-dl-fill)" />
        <path d="${ulArea}" fill="url(#tf-ul-fill)" />
        <path d="${dlPath}" fill="none" stroke="var(--accent)" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" />
        <path d="${ulPath}" fill="none" stroke="#8b5cf6" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" opacity="0.9" />
        <circle cx="${lastDl.x.toFixed(1)}" cy="${lastDl.y.toFixed(1)}" r="3.4" fill="var(--accent)" />
        <circle cx="${lastUl.x.toFixed(1)}" cy="${lastUl.y.toFixed(1)}" r="2.8" fill="#8b5cf6" />
      </svg>`;
  }

  function renderNekoRankCard(title, items, opts, P) {
    const { key, showFlags, targetTab } = opts;
    const sortBy = ui.rankSort[key] || "bytes";
    const sorted = sortRankItems(items, sortBy).slice(0, 5);
    const maxVal = Math.max(1, ...sorted.map((it) => (sortBy === "conns" ? it.conns || 0 : (it.down || 0) + (it.up || 0))));

    const rows = sorted.length
      ? sorted
          .map((it, i) => {
            const total = (it.down || 0) + (it.up || 0);
            const ratio = sortBy === "conns" ? ((it.conns || 0) / maxVal) * 100 : (total / maxVal) * 100;
            const dlFrac = total > 0 ? (it.down || 0) / total : 0.7;
            const dlW = Math.max(1, ratio * dlFrac);
            const ulW = Math.max(0, ratio * (1 - dlFrac));
            const icon = showFlags
              ? it.region
                ? P.flagSVG(it.region, 15)
                : `<span class="status-dot ok"></span>`
              : "";
            const label = showFlags ? P.displayNodeName(it.name) : it.name;
            const badgeCls = i === 0 ? "r1" : i === 1 ? "r2" : i === 2 ? "r3" : "";
            return `
              <div class="nk-rank-card">
                <div class="nk-rank-head">
                  <span class="nk-badge ${badgeCls}">${i + 1}</span>
                  <div class="nk-rank-title ${showFlags ? "" : "mono"}" title="${esc(it.name)}">${icon}<span>${esc(label)}</span></div>
                  <span class="nk-rank-total mono num">${esc(P.formatBytes(total))}</span>
                </div>
                <div class="rank-bar-track" style="height:5px;margin:7px 0 6px">
                  <div class="rank-bar-dl" style="width:${dlW.toFixed(1)}%"></div>
                  <div class="rank-bar-ul" style="width:${ulW.toFixed(1)}%"></div>
                </div>
                <div class="nk-rank-meta mono num">
                  <span><i style="color:var(--accent)">↓ ${esc(P.formatBytes(it.down || 0))}</i> · <i style="color:#8b5cf6">↑ ${esc(P.formatBytes(it.up || 0))}</i> · ↔ ${formatCount(it.conns || 0)}</span>
                  <span>${(it.share || 0).toFixed(1)}%</span>
                </div>
              </div>`;
          })
          .join("")
      : `<div class="empty-state" style="padding:26px 10px"><p>暂无记录</p></div>`;

    const headIco = opts.icon ? ico(opts.icon, 15, "nk-ico-muted") : "";
    return `
      <section class="sheet nk-rank-col">
        <div class="sheet-head" style="margin-bottom:10px">
          <span class="nk-title-row">${headIco}<span class="section-label" style="color:var(--ink)">${esc(title)}</span></span>
          <div class="nk-sort-pills">
            <button class="nk-pill nk-pill-ico ${sortBy === "bytes" ? "active" : ""}" data-nk-sort="${key}:bytes" type="button" title="按流量排序">${ico("barChart", 13)}</button>
            <button class="nk-pill nk-pill-ico ${sortBy === "conns" ? "active" : ""}" data-nk-sort="${key}:conns" type="button" title="按连接数排序">${ico("link", 13)}</button>
          </div>
        </div>
        <div class="nk-rank-list">${rows}</div>
        <button class="nk-more-btn" data-tf-sub="${targetTab}" type="button">查看全部 →</button>
      </section>`;
  }

  function renderDonutSVG(items, P, activeName = "") {
    if (!items || !items.length) {
      return `
        <div class="nk-empty-box">
          ${ico("barChart", 22, "nk-ico-muted")}
          <div class="nk-empty-title">暂无流量分布</div>
          <div class="nk-empty-sub">产生连接后，这里会显示各维度占比。</div>
        </div>`;
    }
    const R = 66, C = 2 * Math.PI * R;
    const total = Math.max(1, items.reduce((acc, it) => acc + (it.down || 0) + (it.up || 0), 0));
    let offset = 0;
    const segs = items.slice(0, 14).map((it, idx) => {
      const val = (it.down || 0) + (it.up || 0);
      const frac = val / total;
      const len = Math.max(1.2, frac * C - 1.6);
      const color = PALETTE[idx % PALETTE.length];
      const disp = P.displayNodeName(it.name);
      const seg = `<circle class="nk-donut-seg" data-donut-name="${esc(disp)}" data-donut-val="${esc(P.formatBytes(val))}" cx="96" cy="96" r="${R}" fill="none" stroke="${color}" stroke-width="22" stroke-dasharray="${len.toFixed(2)} ${(C - len).toFixed(2)}" stroke-dashoffset="${(-offset).toFixed(2)}" transform="rotate(-90 96 96)" />`;
      offset += frac * C;
      return seg;
    }).join("");

    const focusItem = items.find((it) => it.name === activeName) || items[0];
    const focusName = P.displayNodeName(focusItem.name);
    const focusVal = P.formatBytes((focusItem.down || 0) + (focusItem.up || 0));

    const legend = items.slice(0, 4).map((it, idx) => `
      <div class="nk-legend-item">
        <span class="nk-badge" style="background:${PALETTE[idx % PALETTE.length]}22;color:${PALETTE[idx % PALETTE.length]}">${idx + 1}</span>
        <span class="nk-legend-pill" style="background:${PALETTE[idx % PALETTE.length]}">${esc(P.displayNodeName(it.name))}</span>
      </div>`).join("");

    return `
      <div class="nk-donut-wrap">
        <div class="nk-donut-stage">
          <svg class="nk-donut" width="192" height="192" viewBox="0 0 192 192" role="img" aria-label="流量占比环形图">
            <circle cx="96" cy="96" r="${R}" fill="none" stroke="var(--bg-soft)" stroke-width="22" />
            ${segs}
          </svg>
          <div class="nk-donut-tip">
            <span class="nk-donut-tip-name" title="${esc(focusName)}">${esc(focusName)}</span>
            <span class="nk-donut-tip-val mono num">${esc(focusVal)}</span>
          </div>
        </div>
        <div class="nk-donut-cap">TOP ${Math.min(4, items.length)}</div>
        <div class="nk-legend-list">${legend}</div>
      </div>`;
  }

  function renderHorizBarChart(items, P, maxRows = 10, emptySub = "开始采集后，这里会显示流量明细。", compact = false) {
    const list = (items || []).slice(0, maxRows);
    if (!list.length) {
      return `
        <div class="nk-empty-box">
          ${ico("barChart", 22, "nk-ico-muted")}
          <div class="nk-empty-title">暂无域名数据</div>
          <div class="nk-empty-sub">${esc(emptySub)}</div>
        </div>`;
    }
    const maxVal = Math.max(1, ...list.map((it) => (it.down || 0) + (it.up || 0)));
    const fracs = compact ? [0, 0.5, 1] : [0, 0.25, 0.5, 0.75, 1];
    const ticks = fracs.map((f) => (f === 0 ? "0 B" : P.formatBytes(maxVal * f)));
    return `
      <div class="nk-hbar-wrap ${compact ? "compact" : ""}">
        <div class="nk-hbar-list">${list
          .map((it, idx) => {
            const tot = (it.down || 0) + (it.up || 0);
            const pct = Math.max(1.5, Math.min(compact ? 70 : 86, (tot / maxVal) * (compact ? 70 : 86)));
            const color = PALETTE[idx % PALETTE.length];
            return `
              <div class="nk-hbar-row">
                <span class="nk-hbar-label mono" title="${esc(it.name)}">${esc(it.name)}</span>
                <div class="nk-hbar-plot">
                  <div class="nk-hbar-fill" style="width:${pct.toFixed(1)}%;background:${color}"></div>
                  <span class="nk-hbar-inline-val mono num">${esc(P.formatBytes(tot))}</span>
                </div>
              </div>`;
          })
          .join("")}</div>
        <div class="nk-hbar-axis">
          <span></span>
          <div class="nk-hbar-ticks mono num">${ticks.map((t) => `<span>${esc(t)}</span>`).join("")}</div>
        </div>
      </div>`;
  }

  function renderRuleChainFlowSVG(edges, ruleFilter, panorama, zoom, P) {
    const filtered = !ruleFilter
      ? edges
      : edges.filter((e) => e.rule === ruleFilter);

    if (!filtered.length) {
      return `<div class="empty-state" style="padding:52px 12px"><p>暂无规则链路流量记录，产生真实代理连接后自动生成</p></div>`;
    }

    // Aggregate 3 columns: rules -> groups -> proxies
    const ruleMap = new Map();
    const groupMap = new Map();
    const proxyMap = new Map();
    const rgLinks = new Map();
    const gpLinks = new Map();

    for (const e of filtered) {
      const tot = (e.down || 0) + (e.up || 0);
      const r = ruleMap.get(e.rule) || { name: e.rule, down: 0, up: 0, conns: 0 };
      r.down += e.down || 0; r.up += e.up || 0; r.conns += e.conns || 0;
      ruleMap.set(e.rule, r);

      const g = groupMap.get(e.group) || { name: e.group, down: 0, up: 0, conns: 0 };
      g.down += e.down || 0; g.up += e.up || 0; g.conns += e.conns || 0;
      groupMap.set(e.group, g);

      const p = proxyMap.get(e.proxy) || { name: e.proxy, region: e.region || "", down: 0, up: 0, conns: 0 };
      p.down += e.down || 0; p.up += e.up || 0; p.conns += e.conns || 0;
      if (!p.region && e.region) p.region = e.region;
      proxyMap.set(e.proxy, p);

      const rgk = `${e.rule}\x00${e.group}`;
      rgLinks.set(rgk, (rgLinks.get(rgk) || 0) + Math.max(1, tot));
      const gpk = `${e.group}\x00${e.proxy}`;
      gpLinks.set(gpk, (gpLinks.get(gpk) || 0) + Math.max(1, tot));
    }

    const byTotal = (a, b) => (b.down + b.up) - (a.down + a.up) || b.conns - a.conns;
    const maxPerCol = panorama ? 24 : 10;
    const rules = Array.from(ruleMap.values()).sort(byTotal).slice(0, maxPerCol);
    const groups = Array.from(groupMap.values()).sort(byTotal).slice(0, maxPerCol);
    const proxies = Array.from(proxyMap.values()).sort(byTotal).slice(0, maxPerCol);

    const cardW = 204, cardH = 60, gapY = 16, padX = 32, padY = 28;
    const colX = panorama ? [padX, 390, 748] : [padX, 340, 648];
    const svgW = panorama ? 984 : 884;
    const maxRows = Math.max(rules.length, groups.length, proxies.length, 1);
    const svgH = Math.max(panorama ? 420 : 268, padY * 2 + maxRows * (cardH + gapY) - gapY);

    const layoutCol = (list, x) => {
      const colH = list.length * (cardH + gapY) - gapY;
      const startY = Math.max(padY, (svgH - colH) / 2);
      const pos = new Map();
      list.forEach((item, i) => {
        pos.set(item.name, { x, y: startY + i * (cardH + gapY), item });
      });
      return pos;
    };

    const rPos = layoutCol(rules, colX[0]);
    const gPos = layoutCol(groups, colX[1]);
    const pPos = layoutCol(proxies, colX[2]);

    const maxEdge = Math.max(1, ...rgLinks.values(), ...gpLinks.values());
    let linkSeq = 0;
    const drawCurve = (x1, y1, x2, y2, val, color) => {
      linkSeq += 1;
      const dx = (x2 - x1) * 0.48;
      const d = `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`;
      const w = 1.5 + Math.min(3.2, (val / maxEdge) * 3.2);
      const op = 0.36 + Math.min(0.46, (val / maxEdge) * 0.46);
      const dur = (2.2 + (1 - Math.min(1, val / maxEdge)) * 1.4).toFixed(2);
      const delay = (-((linkSeq % 5) * 0.45)).toFixed(2);
      return `<path d="${d}" fill="none" stroke="${color}" stroke-width="${w.toFixed(1)}" opacity="${op.toFixed(2)}" />` +
        `<circle r="2.6" fill="${color}" opacity="0.92"><animateMotion dur="${dur}s" begin="${delay}s" repeatCount="indefinite" path="${d}" /></circle>` +
        `<circle cx="${x1}" cy="${y1}" r="3.2" fill="${color}" /><circle cx="${x2}" cy="${y2}" r="3.2" fill="${color}" />`;
    };

    let linksSVG = "";
    rgLinks.forEach((val, key) => {
      const [rk, gk] = key.split("\x00");
      const a = rPos.get(rk), b = gPos.get(gk);
      if (a && b) linksSVG += drawCurve(a.x + cardW, a.y + cardH / 2, b.x, b.y + cardH / 2, val, "#8b5cf6");
    });
    gpLinks.forEach((val, key) => {
      const [gk, pk] = key.split("\x00");
      const a = gPos.get(gk), b = pPos.get(pk);
      if (a && b) linksSVG += drawCurve(a.x + cardW, a.y + cardH / 2, b.x, b.y + cardH / 2, val, "#10b981");
    });

    const trunc = (s, n = 18) => (s.length > n ? s.slice(0, n - 1) + "…" : s);
    const drawNode = (x, y, item, kind) => {
      const accent = kind === "rule" ? "#8b5cf6" : kind === "group" ? "#3b82f6" : "#10b981";
      const label = kind === "proxy" ? P.displayNodeName(item.name) : item.name;
      const pill = kind === "proxy"
        ? `<rect x="${x + cardW / 2 - 22}" y="${y - 9}" width="44" height="16" rx="8" fill="#10b981" /><text x="${x + cardW / 2}" y="${y + 2}" text-anchor="middle" font-size="9" font-weight="700" fill="#fff">PROXY</text>`
        : kind === "rule" && item.conns > 0
        ? `<rect x="${x + cardW - 38}" y="${y - 9}" width="38" height="18" rx="9" fill="#8b5cf6" /><text x="${x + cardW - 19}" y="${y + 3}" text-anchor="middle" font-size="9.5" font-weight="700" fill="#fff">${esc(formatCount(item.conns))}</text>`
        : "";
      const nodeGlyph = kind === "proxy"
        ? `<rect x="${x + 14}" y="${y + 15}" width="10" height="4" rx="1" fill="none" stroke="${accent}" stroke-width="1.3"/><rect x="${x + 14}" y="${y + 21}" width="10" height="4" rx="1" fill="none" stroke="${accent}" stroke-width="1.3"/>`
        : kind === "group"
        ? `<polygon points="${x + 19},${y + 14} ${x + 25},${y + 18} ${x + 19},${y + 22} ${x + 13},${y + 18}" fill="none" stroke="${accent}" stroke-width="1.3"/><polyline points="${x + 13},${y + 22} ${x + 19},${y + 26} ${x + 25},${y + 22}" fill="none" stroke="${accent}" stroke-width="1.3"/>`
        : `<circle cx="${x + 16}" cy="${y + 23}" r="1.8" fill="none" stroke="${accent}" stroke-width="1.3"/><circle cx="${x + 22}" cy="${y + 16}" r="1.8" fill="none" stroke="${accent}" stroke-width="1.3"/><path d="M ${x + 17.5} ${y + 22} L ${x + 20.5} ${y + 17.5}" stroke="${accent}" stroke-width="1.3"/>`;
      const clickAttr = kind === "rule" ? ` style="cursor:pointer" data-chain-rule="${esc(item.name)}"` : "";
      return `
        <g class="nk-flow-node" data-chain-kind="${kind}" data-chain-name="${esc(item.name)}"${clickAttr}>
          <rect x="${x}" y="${y}" width="${cardW}" height="${cardH}" rx="12" fill="var(--bg-sheet)" stroke="${accent}" stroke-opacity="0.48" stroke-width="1.35" />
          <rect x="${x + 9}" y="${y + 10}" width="20" height="20" rx="6" fill="${accent}22" />
          ${nodeGlyph}
          <text x="${x + 36}" y="${y + 25}" font-size="12" font-weight="600" fill="var(--ink)">${esc(trunc(label, 16))}</text>
          <text x="${x + 14}" y="${y + 47}" font-size="10.5" fill="var(--accent)" class="mono">↓ ${esc(P.formatBytes(item.down))}</text>
          <text x="${x + 108}" y="${y + 47}" font-size="10.5" fill="#8b5cf6" class="mono">↑ ${esc(P.formatBytes(item.up))}</text>
          ${pill}
        </g>`;
    };

    let nodesSVG = "";
    rPos.forEach((v) => { nodesSVG += drawNode(v.x, v.y, v.item, "rule"); });
    gPos.forEach((v) => { nodesSVG += drawNode(v.x, v.y, v.item, "group"); });
    pPos.forEach((v) => { nodesSVG += drawNode(v.x, v.y, v.item, "proxy"); });

    const scaledW = Math.round(svgW * zoom);
    const zoomAttr = panorama ? "data-pano-zoom" : "data-chain-zoom";
    return `
      <div class="nk-chain-canvas ${panorama ? "nk-chain-canvas-pano" : ""}">
        <svg viewBox="0 0 ${svgW} ${svgH}" style="width:${scaledW}px;min-width:100%;height:auto;display:block;margin:0 auto">
          ${linksSVG}
          ${nodesSVG}
        </svg>
        <div class="nk-chain-zoom">
          <button class="btn btn-secondary btn-sm" ${zoomAttr}="in" type="button" title="放大">+</button>
          <button class="btn btn-secondary btn-sm" ${zoomAttr}="out" type="button" title="缩小">−</button>
          <button class="btn btn-secondary btn-sm" ${zoomAttr}="reset" type="button" title="重置视图">1:1</button>
        </div>
      </div>`;
  }

  function renderEntityListHTML(items, selectedName, attrName, showFlags, P, extraActionFn, emptyMeta = null) {
    if (!items || !items.length) {
      const iconName = emptyMeta?.icon || "barChart";
      const title = emptyMeta?.title || "暂无流量统计";
      const sub = emptyMeta?.sub || "产生真实连接后，这里会显示明细列表。";
      return `
        <div class="nk-empty-box">
          ${ico(iconName, 22, "nk-ico-muted")}
          <div class="nk-empty-title">${esc(title)}</div>
          <div class="nk-empty-sub">${esc(sub)}</div>
        </div>`;
    }
    const maxTot = Math.max(1, ...items.map((it) => (it.down || 0) + (it.up || 0)));
    return `<div class="nk-rank-list" style="max-height:330px;overflow-y:auto;padding-right:2px">${items
      .map((it, idx) => {
        const tot = (it.down || 0) + (it.up || 0);
        const ratio = (tot / maxTot) * 100;
        const dlFrac = tot > 0 ? (it.down || 0) / tot : 0.7;
        const active = it.name === selectedName;
        const icon = showFlags ? (it.region ? P.flagSVG(it.region, 15) : `<span class="status-dot ok"></span>`) : "";
        const label = showFlags ? P.displayNodeName(it.name) : it.name;
        const badgeCls = idx === 0 ? "r1" : idx === 1 ? "r2" : idx === 2 ? "r3" : "";
        return `
          <div class="nk-rank-card clickable ${active ? "active" : ""}" ${attrName}="${esc(it.name)}">
            <div class="nk-rank-head">
              <span class="nk-badge ${badgeCls}">${idx + 1}</span>
              <div class="nk-rank-title ${showFlags ? "" : "mono"}" title="${esc(it.name)}">${icon}<span>${esc(label)}</span></div>
              <span class="nk-rank-total mono num">${esc(P.formatBytes(tot))}</span>
            </div>
            <div class="rank-bar-track" style="height:5px;margin:7px 0 6px">
              <div class="rank-bar-dl" style="width:${Math.max(1, ratio * dlFrac).toFixed(1)}%"></div>
              <div class="rank-bar-ul" style="width:${Math.max(0, ratio * (1 - dlFrac)).toFixed(1)}%"></div>
            </div>
            <div class="nk-rank-meta mono num">
              <span><i style="color:var(--accent)">↓ ${esc(P.formatBytes(it.down || 0))}</i> · <i style="color:#8b5cf6">↑ ${esc(P.formatBytes(it.up || 0))}</i> · ↔ ${formatCount(it.conns || 0)}</span>
              <span style="display:flex;align-items:center;gap:8px">${extraActionFn ? extraActionFn(it) : ""}${(it.share || 0).toFixed(1)}%</span>
            </div>
          </div>`;
      })
      .join("")}</div>`;
  }

  function renderDomainTable(domains, query, sortKey, P) {
    const q = (query || "").trim().toLowerCase();
    let list = (domains || []).filter((d) => {
      if (!q) return true;
      return (d.domain || "").toLowerCase().includes(q) || (d.rule || "").toLowerCase().includes(q) || (d.proxies || []).some((p) => p.toLowerCase().includes(q));
    });
    list = list.slice().sort((a, b) => {
      if (sortKey === "up") return (b.up || 0) - (a.up || 0);
      if (sortKey === "conns") return (b.conns || 0) - (a.conns || 0);
      return (b.down || 0) - (a.down || 0);
    });

    if (!list.length) {
      return `<div class="empty-state" style="padding:28px 12px"><p>${q ? "没有匹配的域名记录" : "暂无域名流量记录"}</p></div>`;
    }
    return `
      <div class="nk-table-wrap">
        <table class="nk-table">
          <thead>
            <tr>
              <th>域名</th>
              <th>代理出口</th>
              <th>命中规则</th>
              <th class="num"><button class="nk-th-btn ${sortKey === "down" ? "active" : ""}" data-dom-sort="down" type="button">下载 ↓</button></th>
              <th class="num"><button class="nk-th-btn ${sortKey === "up" ? "active" : ""}" data-dom-sort="up" type="button">上传 ↑</button></th>
              <th class="num"><button class="nk-th-btn ${sortKey === "conns" ? "active" : ""}" data-dom-sort="conns" type="button">连接</button></th>
              <th class="num">最后活跃</th>
            </tr>
          </thead>
          <tbody>
            ${list
              .slice(0, 80)
              .map((d) => {
                const proxies = d.proxies || [];
                const pLabel = proxies.length ? P.displayNodeName(proxies[0]) + (proxies.length > 1 ? ` +${proxies.length - 1}` : "") : "-";
                return `
                  <tr>
                    <td class="mono" style="max-width:280px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" title="${esc(d.domain)}">${esc(d.domain)}</td>
                    <td><span class="tag">${esc(pLabel)}</span></td>
                    <td><span class="small muted">${esc(d.rule || "-")}</span></td>
                    <td class="mono num" style="color:var(--accent)">${esc(P.formatBytes(d.down || 0))}</td>
                    <td class="mono num" style="color:#8b5cf6">${esc(P.formatBytes(d.up || 0))}</td>
                    <td class="mono num">${formatCount(d.conns || 0)}</td>
                    <td class="mono num small muted">${esc(formatLastSeen(d))}</td>
                  </tr>`;
              })
              .join("")}
          </tbody>
        </table>
      </div>`;
  }

  function renderSubBody(tf, rt, P) {
    const rules = tf.rules || [];
    const devices = tf.devices || [];
    const proxies = tf.proxies || [];
    const domains = tf.domains || [];
    const edges = tf.chainEdges || [];

    if (ui.subTab === "overview") {
      const totalTraffic = (tf.totalDownload || 0) + (tf.totalUpload || 0);
      return `
        <div class="nk-kpi-grid">
          <div class="sheet nk-kpi">
            <span class="nk-kpi-icon blue">${ico("download", 16)}</span>
            <span class="nk-kpi-label">总下载量</span>
            <span class="nk-kpi-val mono num">${esc(P.formatBytes(tf.totalDownload || 0))}</span>
            <span class="small muted mono num">实时 ↓ ${esc(P.formatSpeed(tf.downBps || rt.downloadBps || 0))}</span>
          </div>
          <div class="sheet nk-kpi">
            <span class="nk-kpi-icon purple">${ico("upload", 16)}</span>
            <span class="nk-kpi-label">总上传量</span>
            <span class="nk-kpi-val mono num">${esc(P.formatBytes(tf.totalUpload || 0))}</span>
            <span class="small muted mono num">实时 ↑ ${esc(P.formatSpeed(tf.upBps || rt.uploadBps || 0))}</span>
          </div>
          <div class="sheet nk-kpi">
            <span class="nk-kpi-icon pink">${ico("server", 16)}</span>
            <span class="nk-kpi-label">总计流量</span>
            <span class="nk-kpi-val mono num">${esc(P.formatBytes(totalTraffic))}</span>
            <span class="small muted mono num">${tf.deviceCount || devices.length} 台设备</span>
          </div>
          <div class="sheet nk-kpi">
            <span class="nk-kpi-icon green">${ico("activity", 16)}</span>
            <span class="nk-kpi-label">总连接数</span>
            <span class="nk-kpi-val mono num">${formatCount(tf.totalConns || 0)}</span>
            <span class="small muted mono num">活跃 ${tf.activeConns ?? 0}</span>
          </div>
          <div class="sheet nk-kpi">
            <span class="nk-kpi-icon cyan">${ico("globe", 16)}</span>
            <span class="nk-kpi-label">域名数</span>
            <span class="nk-kpi-val mono num">${tf.domainCount || domains.length}</span>
            <span class="small muted mono num">已记录</span>
          </div>
          <div class="sheet nk-kpi">
            <span class="nk-kpi-icon amber">${ico("route", 16)}</span>
            <span class="nk-kpi-label">规则数</span>
            <span class="nk-kpi-val mono num">${tf.ruleCount || rules.length}</span>
            <span class="small muted mono num">命中策略</span>
          </div>
        </div>

        <section class="sheet">
          <div class="sheet-head" style="margin-bottom:6px">
            <span class="nk-title-row">${ico("activity", 15, "nk-ico-muted")}<span class="section-label" style="color:var(--ink)">流量趋势</span></span>
            <div class="nk-sort-pills">
              <button class="nk-pill ${ui.chartMetric === "bytes" ? "active" : ""}" data-tf-metric="bytes" type="button">流量</button>
              <button class="nk-pill ${ui.chartMetric === "speed" ? "active" : ""}" data-tf-metric="speed" type="button">网速</button>
            </div>
          </div>
          <div class="nk-trend-sub mono num">
            <div class="nk-trend-sub-left">
              <span>${ico("clock", 13, "nk-ico-muted")} 总下载: <b style="color:var(--accent)">${esc(P.formatBytes(tf.totalDownload || 0))}</b></span>
              <span>${ico("barChart", 13, "nk-ico-muted")} 总上传: <b style="color:#8b5cf6">${esc(P.formatBytes(tf.totalUpload || 0))}</b></span>
            </div>
            <span>总计: <b style="color:var(--ink)">${esc(P.formatBytes(totalTraffic))}</b></span>
          </div>
          <div class="spark-wrap">${renderTrendSVG(tf.samples, ui.chartMetric, P)}</div>
        </section>

        <div class="nk-3col-grid">
          ${renderNekoRankCard("热门域名", tf.topDomains, { key: "domains", icon: "globe", showFlags: false, targetTab: "domains" }, P)}
          ${renderNekoRankCard("热门代理", tf.topProxies, { key: "proxies", icon: "server", showFlags: true, targetTab: "proxies" }, P)}
          ${renderNekoRankCard("热门设备", tf.topDevices, { key: "devices", icon: "monitor", showFlags: false, targetTab: "devices" }, P)}
        </div>`;
    }

    if (ui.subTab === "rules") {
      if (!ui.selectedRule || !rules.some((r) => r.name === ui.selectedRule)) {
        ui.selectedRule = rules[0]?.name || "";
      }
      if (ui.chainRuleFilter && !rules.some((r) => r.name === ui.chainRuleFilter)) {
        ui.chainRuleFilter = "";
      }
      const activeRule = rules.find((r) => r.name === ui.selectedRule) || rules[0];
      const showingAll = !ui.chainRuleFilter;
      const chainSubText = !edges.length
        ? ""
        : showingAll
        ? ""
        : `当前策略：${ui.chainRuleFilter}`;
      return `
        <div class="nk-3col-grid">
          <section class="sheet">
            <div class="sheet-head"><span class="section-label" style="color:var(--ink)">规则流量分布</span></div>
            ${renderDonutSVG(rules, P, ui.chainRuleFilter || ui.selectedRule)}
          </section>
          <section class="sheet">
            <div class="sheet-head"><span class="section-label" style="color:var(--ink)">规则列表</span><span class="small muted">点击聚焦链路</span></div>
            ${renderEntityListHTML(rules, ui.chainRuleFilter || ui.selectedRule, "data-sel-rule", false, P, null, {
              icon: "route",
              title: "暂无规则记录",
              sub: "命中分流规则后，点击条目可聚焦链路。"
            })}
          </section>
          <section class="sheet">
            <div class="sheet-head">
              <span class="nk-title-row">${ico("barChart", 15, "nk-ico-accent")}<span class="section-label" style="color:var(--ink)">热门域名</span></span>
              <span class="small muted">${esc(activeRule?.name || "-")}</span>
            </div>
            ${renderHorizBarChart(activeRule?.topDomains || [], P, 9, "开始采集后，这里会显示规则流量明细。", true)}
          </section>
        </div>

        <section class="sheet">
          <div class="sheet-head">
            <div class="nk-title-row">
              ${ico("workflow", 16, "nk-ico-accent")}
              <span class="section-label" style="color:var(--ink)">规则链路流向</span>
              ${chainSubText ? `<span class="small muted" style="margin-left:6px">${esc(chainSubText)}</span>` : ""}
            </div>
            <div style="display:flex;gap:8px">
              <button class="nk-action-pill ${showingAll ? "active" : ""}" data-chain-action="all" type="button">${ico("activity", 14)}<span>全部策略</span></button>
              <button class="nk-action-pill" data-chain-action="panorama" type="button">${ico("eye", 14)}<span>全景展示</span></button>
            </div>
          </div>
          ${renderRuleChainFlowSVG(edges, ui.chainRuleFilter, false, ui.chainZoom, P)}
        </section>`;
    }

    if (ui.subTab === "devices") {
      if (!ui.selectedDevice || !devices.some((d) => d.name === ui.selectedDevice)) {
        ui.selectedDevice = devices[0]?.name || "";
      }
      const activeDev = devices.find((d) => d.name === ui.selectedDevice) || devices[0];
      const devDomains = (activeDev?.topDomains || []).map((d) => ({
        domain: d.name,
        proxies: [],
        rule: activeDev?.name || "",
        down: d.down,
        up: d.up,
        conns: d.conns,
        lastSeen: "-"
      }));
      return `
        <div class="nk-3col-grid">
          <section class="sheet">
            <div class="sheet-head"><span class="section-label" style="color:var(--ink)">设备占比</span></div>
            ${renderDonutSVG(devices, P, ui.selectedDevice)}
          </section>
          <section class="sheet">
            <div class="sheet-head"><span class="section-label" style="color:var(--ink)">局域网设备</span><span class="small muted">${devices.length} 台</span></div>
            ${renderEntityListHTML(devices, ui.selectedDevice, "data-sel-device", false, P, null, {
              icon: "monitor",
              title: "暂无设备记录",
              sub: "局域网设备产生流量后将自动出现。"
            })}
          </section>
          <section class="sheet">
            <div class="sheet-head">
              <span class="nk-title-row">${ico("barChart", 15, "nk-ico-accent")}<span class="section-label" style="color:var(--ink)">热门域名</span></span>
              <span class="small muted mono">${esc(activeDev?.name || "-")}</span>
            </div>
            ${renderHorizBarChart(activeDev?.topDomains || [], P, 9, "开始采集后，这里会显示设备域名明细。", true)}
          </section>
        </div>

        <section class="sheet">
          <div class="sheet-head">
            <span class="nk-title-row">${ico("globe", 15, "nk-ico-muted")}<span class="section-label" style="color:var(--ink)">关联域名明细 · <span class="mono">${esc(activeDev?.name || "-")}</span></span></span>
            <span class="small muted">${devDomains.length} 个域名</span>
          </div>
          ${renderDomainTable(devDomains, "", "down", P)}
        </section>`;
    }

    if (ui.subTab === "proxies") {
      if (!ui.selectedProxy || !proxies.some((p) => p.name === ui.selectedProxy)) {
        ui.selectedProxy = proxies[0]?.name || "";
      }
      const activeProxy = proxies.find((p) => p.name === ui.selectedProxy) || proxies[0];
      const proxyDomains = domains.filter((d) => (d.proxies || []).includes(ui.selectedProxy));
      return `
        <div class="nk-3col-grid">
          <section class="sheet">
            <div class="sheet-head"><span class="section-label" style="color:var(--ink)">出口占比</span></div>
            ${renderDonutSVG(proxies, P, ui.selectedProxy)}
          </section>
          <section class="sheet">
            <div class="sheet-head"><span class="section-label" style="color:var(--ink)">代理节点</span><span class="small muted">${proxies.length} 个</span></div>
            ${renderEntityListHTML(proxies, ui.selectedProxy, "data-sel-proxy", true, P, null, {
              icon: "server",
              title: "暂无节点记录",
              sub: "产生代理出站连接后将显示节点排行。"
            })}
          </section>
          <section class="sheet">
            <div class="sheet-head">
              <span class="nk-title-row">${ico("barChart", 15, "nk-ico-accent")}<span class="section-label" style="color:var(--ink)">热门域名</span></span>
              <span class="small muted">${esc(P.displayNodeName(activeProxy?.name || "-"))}</span>
            </div>
            ${renderHorizBarChart(activeProxy?.topDomains || [], P, 9, "开始采集后，这里会显示节点域名明细。", true)}
          </section>
        </div>

        <section class="sheet">
          <div class="sheet-head">
            <span class="nk-title-row">${ico("globe", 15, "nk-ico-muted")}<span class="section-label" style="color:var(--ink)">关联域名 · ${esc(P.displayNodeName(activeProxy?.name || "-"))}</span></span>
            <span class="small muted">${proxyDomains.length} 个域名</span>
          </div>
          ${renderDomainTable(proxyDomains, "", "down", P)}
        </section>`;
    }

    // domains tab
    const topBars = domains.slice(0, ui.domainLimit).map((d) => ({ name: d.domain, down: d.down, up: d.up, conns: d.conns }));
    return `
      <section class="sheet">
        <div class="sheet-head" style="align-items:flex-start">
          <div>
            <div class="nk-title-row">
              ${ico("barChart", 16, "nk-ico-accent")}
              <span class="section-label" style="color:var(--ink);font-size:14.5px">按流量排序的热门域名</span>
            </div>
            <div class="small muted" style="margin-top:4px">最消耗带宽的域名</div>
          </div>
          <div class="nk-sort-pills">
            ${[10, 20, 50, 100].map((n) => `<button class="nk-pill ${ui.domainLimit === n ? "active" : ""}" data-dom-limit="${n}" type="button">Top ${n}</button>`).join("")}
          </div>
        </div>
        ${renderHorizBarChart(topBars, P, ui.domainLimit, "开始采集后，这里会显示域名带宽排行。")}
      </section>

      <section class="sheet">
        <div class="sheet-head">
          <div class="nk-title-row">
            ${ico("globe", 15, "nk-ico-muted")}
            <span class="section-label" style="color:var(--ink)">全部域名明细</span>
            <span class="small muted" style="margin-left:4px">${domains.length} 个域名</span>
          </div>
          <input type="search" id="tf-domain-search" class="nk-search" value="${esc(ui.domainQuery)}" placeholder="搜索域名 / 规则 / 出口…" />
        </div>
        ${renderDomainTable(domains, ui.domainQuery, ui.domainSort, P)}
      </section>`;
  }

  async function render(root, deps, skipFetch = false) {
    const { S, P } = deps;
    const win = S.data.trafficWindow || "30m";
    if (!skipFetch && (!S.data.traffic || S.data.traffic.window !== win)) {
      try {
        S.data.traffic = await S.request(`/api/v1/traffic?window=${encodeURIComponent(win)}`);
      } catch (e) {
        S.toast(e.message, "err");
      }
      if (S.data.tab !== "traffic") return;
    }
    const tf = S.data.traffic || {
      window: win, totalDownload: 0, totalUpload: 0, activeConns: 0,
      samples: [], topProxies: [], topDomains: [], topDevices: [],
      rules: [], devices: [], proxies: [], domains: [], chainEdges: []
    };
    const rt = S.data.runtime || {};

    const tabs = [
      { id: "overview", label: "概览" },
      { id: "rules", label: "规则链路" },
      { id: "devices", label: "设备" },
      { id: "proxies", label: "代理" },
      { id: "domains", label: "域名" }
    ];

    root.innerHTML = `
      <div class="page-head">
        <div>
          <h1 class="page-title">流量</h1>
          <p class="page-sub">实时速率趋势、规则链路流向与多维明细分析</p>
        </div>
        <div class="head-right" style="flex-wrap:wrap">
          <div class="segmented" role="tablist" aria-label="流量视图">
            ${tabs.map((t) => `<button class="seg-btn ${ui.subTab === t.id ? "active" : ""}" data-tf-sub="${t.id}" type="button">${t.label}</button>`).join("")}
          </div>
          <div class="segmented" role="tablist" aria-label="时间窗口">
            <button class="seg-btn ${win === "5m" ? "active" : ""}" data-tf-win="5m" type="button">5 分钟</button>
            <button class="seg-btn ${win === "30m" ? "active" : ""}" data-tf-win="30m" type="button">30 分钟</button>
            <button class="seg-btn ${win === "1h" ? "active" : ""}" data-tf-win="1h" type="button">1 小时</button>
          </div>
          <button class="btn btn-secondary btn-sm" id="btn-tf-refresh" type="button">刷新</button>
        </div>
      </div>
      <div class="nk-traffic-body">${renderSubBody(tf, rt, P)}</div>
    `;

    root.querySelectorAll("[data-tf-sub]").forEach((b) => {
      b.addEventListener("click", () => {
        ui.subTab = b.dataset.tfSub;
        render(root, deps, true);
      });
    });

    root.querySelectorAll("[data-tf-win]").forEach((b) => {
      b.addEventListener("click", async () => {
        S.data.trafficWindow = b.dataset.tfWin;
        S.data.traffic = null;
        await render(root, deps, false);
      });
    });

    root.querySelector("#btn-tf-refresh")?.addEventListener("click", async () => {
      S.data.traffic = null;
      await render(root, deps, false);
      S.toast("流量数据已刷新");
    });

    root.querySelectorAll("[data-tf-metric]").forEach((b) => {
      b.addEventListener("click", () => {
        ui.chartMetric = b.dataset.tfMetric;
        render(root, deps, true);
      });
    });

    root.querySelectorAll("[data-nk-sort]").forEach((b) => {
      b.addEventListener("click", () => {
        const [k, v] = b.dataset.nkSort.split(":");
        ui.rankSort[k] = v;
        render(root, deps, true);
      });
    });

    root.querySelectorAll("[data-sel-rule]").forEach((el) => {
      el.addEventListener("click", () => {
        const picked = el.dataset.selRule;
        ui.selectedRule = picked;
        ui.chainRuleFilter = ui.chainRuleFilter === picked ? "" : picked;
        render(root, deps, true);
      });
    });

    root.querySelectorAll("[data-chain-rule]").forEach((el) => {
      el.addEventListener("click", () => {
        const picked = el.dataset.chainRule;
        ui.selectedRule = picked;
        ui.chainRuleFilter = ui.chainRuleFilter === picked ? "" : picked;
        render(root, deps, true);
      });
    });

    root.querySelectorAll("[data-sel-device]").forEach((el) => {
      el.addEventListener("click", () => {
        ui.selectedDevice = el.dataset.selDevice;
        render(root, deps, true);
      });
    });

    root.querySelectorAll("[data-sel-proxy]").forEach((el) => {
      el.addEventListener("click", () => {
        ui.selectedProxy = el.dataset.selProxy;
        render(root, deps, true);
      });
    });

    function bindCanvasDrag(canvas) {
      if (!canvas) return;
      let dragging = false, sx = 0, sy = 0, sl = 0, st = 0;
      canvas.addEventListener("mousedown", (e) => {
        if (e.target.closest("button, [data-chain-rule]")) return;
        dragging = true;
        sx = e.clientX; sy = e.clientY;
        sl = canvas.scrollLeft; st = canvas.scrollTop;
        canvas.classList.add("dragging");
      });
      const stop = () => { dragging = false; canvas.classList.remove("dragging"); };
      canvas.addEventListener("mousemove", (e) => {
        if (!dragging) return;
        canvas.scrollLeft = sl - (e.clientX - sx);
        canvas.scrollTop = st - (e.clientY - sy);
      });
      canvas.addEventListener("mouseup", stop);
      canvas.addEventListener("mouseleave", stop);
    }

    function openPanoramaModal() {
      closePanorama();
      ui.panoOpen = true;
      const overlay = document.createElement("div");
      overlay.id = "nk-pano-modal";
      overlay.className = "nk-pano-overlay";
      const renderPano = () => {
        const edgesNow = S.data.traffic?.chainEdges || [];
        const allActive = !ui.chainRuleFilter;
        overlay.innerHTML = `
          <div class="nk-pano-shell">
            <div class="nk-pano-head">
              <div class="nk-title-row">
                ${ico("workflow", 17, "nk-ico-accent")}
                <span class="section-label" style="color:var(--ink);font-size:15px">规则链路流向 · 全景展示</span>
                <span class="small muted" style="margin-left:6px">${esc(allActive ? "拖拽画布平移，支持缩放" : `当前策略：${ui.chainRuleFilter}`)}</span>
              </div>
              <div style="display:flex;gap:8px;align-items:center">
                <button class="nk-action-pill ${allActive ? "active" : ""}" id="pano-all-btn" type="button">${ico("activity", 14)}<span>全部策略</span></button>
                <button class="nk-action-pill" id="pano-close-btn" type="button">${ico("close", 14)}<span>退出全景</span></button>
              </div>
            </div>
            ${renderRuleChainFlowSVG(edgesNow, ui.chainRuleFilter, true, ui.panoZoom, P)}
          </div>`;
        bindCanvasDrag(overlay.querySelector(".nk-chain-canvas"));
        overlay.querySelector("#pano-all-btn")?.addEventListener("click", () => {
          ui.chainRuleFilter = "";
          renderPano();
          if (S.data.tab === "traffic") render(root, deps, true);
        });
        overlay.querySelector("#pano-close-btn")?.addEventListener("click", closePanorama);
        overlay.querySelectorAll("[data-pano-zoom]").forEach((b) => {
          b.addEventListener("click", () => {
            const act = b.dataset.panoZoom;
            if (act === "in") ui.panoZoom = Math.min(2.2, +(ui.panoZoom + 0.2).toFixed(2));
            else if (act === "out") ui.panoZoom = Math.max(0.6, +(ui.panoZoom - 0.2).toFixed(2));
            else ui.panoZoom = 1;
            renderPano();
          });
        });
        overlay.querySelectorAll("[data-chain-rule]").forEach((el) => {
          el.addEventListener("click", () => {
            const picked = el.dataset.chainRule;
            ui.selectedRule = picked;
            ui.chainRuleFilter = ui.chainRuleFilter === picked ? "" : picked;
            renderPano();
            if (S.data.tab === "traffic") render(root, deps, true);
          });
        });
      };
      const onKey = (e) => { if (e.key === "Escape") closePanorama(); };
      activePanoCleanup = () => {
        ui.panoOpen = false;
        window.removeEventListener("keydown", onKey);
        overlay.remove();
      };
      overlay.addEventListener("click", (e) => { if (e.target === overlay) closePanorama(); });
      window.addEventListener("keydown", onKey);
      document.body.appendChild(overlay);
      renderPano();
    }

    bindCanvasDrag(root.querySelector(".nk-chain-canvas"));

    // Interactive donut slice hover updates center tooltip
    root.querySelectorAll(".nk-donut-stage").forEach((stage) => {
      const nameEl = stage.querySelector(".nk-donut-tip-name");
      const valEl = stage.querySelector(".nk-donut-tip-val");
      if (!nameEl || !valEl) return;
      stage.querySelectorAll(".nk-donut-seg").forEach((seg) => {
        seg.addEventListener("mouseenter", () => {
          nameEl.textContent = seg.dataset.donutName || "";
          nameEl.title = seg.dataset.donutName || "";
          valEl.textContent = seg.dataset.donutVal || "";
        });
      });
    });

    root.querySelectorAll("[data-chain-action]").forEach((b) => {
      b.addEventListener("click", () => {
        if (b.dataset.chainAction === "all") {
          ui.chainRuleFilter = "";
          render(root, deps, true);
        } else if (b.dataset.chainAction === "panorama") {
          openPanoramaModal();
        }
      });
    });

    root.querySelectorAll("[data-chain-zoom]").forEach((b) => {
      b.addEventListener("click", () => {
        const act = b.dataset.chainZoom;
        if (act === "in") ui.chainZoom = Math.min(1.8, +(ui.chainZoom + 0.15).toFixed(2));
        else if (act === "out") ui.chainZoom = Math.max(0.7, +(ui.chainZoom - 0.15).toFixed(2));
        else ui.chainZoom = 1;
        render(root, deps, true);
      });
    });

    root.querySelectorAll("[data-dom-limit]").forEach((b) => {
      b.addEventListener("click", () => {
        ui.domainLimit = parseInt(b.dataset.domLimit, 10) || 10;
        render(root, deps, true);
      });
    });

    root.querySelectorAll("[data-dom-sort]").forEach((b) => {
      b.addEventListener("click", () => {
        ui.domainSort = b.dataset.domSort;
        render(root, deps, true);
      });
    });

    const searchInp = root.querySelector("#tf-domain-search");
    if (searchInp) {
      searchInp.addEventListener("input", (e) => {
        ui.domainQuery = e.target.value;
        const pos = e.target.selectionStart || ui.domainQuery.length;
        render(root, deps, true);
        const fresh = root.querySelector("#tf-domain-search");
        if (fresh) {
          fresh.focus();
          fresh.setSelectionRange(pos, pos);
        }
      });
    }
  }

  return { render, closePanorama };
})();
