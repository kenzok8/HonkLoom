window.HonkPresets = {
  policies: [
    { value: "score", label: "score · 智能评分（Honk 推荐）" },
    { value: "urltest", label: "urltest · 自动测速选优" },
    { value: "selector", label: "selector · 手动指定出口" },
    { value: "fallback", label: "fallback · 顺序故障切换" },
    { value: "loadbalance", label: "loadbalance · 负载均衡" }
  ],

  regions: [
    { code: "HK", label: "HK · 香港" },
    { code: "TW", label: "TW · 台湾" },
    { code: "JP", label: "JP · 日本" },
    { code: "SG", label: "SG · 新加坡" },
    { code: "US", label: "US · 美国" },
    { code: "KR", label: "KR · 韩国" },
    { code: "DE", label: "DE · 德国" },
    { code: "UK", label: "UK · 英国" }
  ],

  ruleMatches: [
    { value: "suffix", label: "域名后缀 (suffix)" },
    { value: "domain", label: "完整域名 (full)" },
    { value: "keyword", label: "域名关键词 (keyword)" },
    { value: "dip", label: "目标 IP/CIDR (dip)" },
    { value: "pname", label: "本机进程名 (pname)" },
    { value: "raw", label: "原始 dae 表达式" }
  ],

  userAgents: [
    { value: "clash.meta", label: "clash.meta（推荐）" },
    { value: "honk/0.1.0-beta.7", label: "honk/0.1.0-beta.7" },
    { value: "sing-box", label: "sing-box" },
    { value: "v2rayN/6.0", label: "v2rayN/6.0" }
  ],

  dialModes: [
    { value: "domain", label: "domain（推荐，减少 DNS 泄漏）" },
    { value: "domain+", label: "domain+（强制域名拨号）" },
    { value: "domain++", label: "domain++（双栈域名拨号）" },
    { value: "ip", label: "ip（按解析 IP 拨号）" }
  ],

  logLevels: ["error", "warn", "info", "debug"],

  formatBytes(bytes) {
    if (!bytes || bytes <= 0) return "0 B";
    const units = ["B", "KB", "MB", "GB", "TB"];
    let idx = 0;
    let v = bytes;
    while (v >= 1024 && idx < units.length - 1) {
      v /= 1024;
      idx++;
    }
    return `${v >= 100 ? v.toFixed(0) : v.toFixed(1)} ${units[idx]}`;
  },

  formatSpeed(bps) {
    if (!bps || bps <= 0) return "0 KB/s";
    if (bps < 1024 * 1024) return `${(bps / 1024).toFixed(0)} KB/s`;
    return `${(bps / (1024 * 1024)).toFixed(2)} MB/s`;
  },

  formatUptime(sec) {
    if (!sec || sec <= 0) return "未运行";
    const d = Math.floor(sec / 86400);
    const h = Math.floor((sec % 86400) / 3600);
    const m = Math.floor((sec % 3600) / 60);
    const s = sec % 60;
    if (d > 0) return `${d} 天 ${h} 小时`;
    if (h > 0) return `${h} 小时 ${m} 分`;
    if (m > 0) return `${m} 分 ${s} 秒`;
    return `${s} 秒`;
  },

  maskURL(raw) {
    try {
      const u = new URL(raw);
      return `${u.protocol}//${u.host}/••••••`;
    } catch {
      return raw ? "已隐藏订阅链接" : "-";
    }
  },

  escapeHTML(str) {
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  },

  displayNodeName(name) {
    const raw = String(name || "").trim();
    // Strip leading regional-indicator flag emoji so it does not duplicate the SVG flag icon.
    const stripped = raw.replace(/^(?:[\u{1F1E6}-\u{1F1FF}]{2}\s*)+/u, "").trim();
    return stripped || raw;
  },

  flagSVG(region, size = 16) {
    const code = String(region || "OTHER").toUpperCase();
    const h = Math.round(size * 0.72);
    const wrap = (inner) =>
      `<svg class="flag-svg" width="${size}" height="${h}" viewBox="0 0 24 17" fill="none" aria-hidden="true"><clipPath id="fc-${code}"><rect width="24" height="17" rx="2.5"/></clipPath><g clip-path="url(#fc-${code})">${inner}</g><rect x="0.35" y="0.35" width="23.3" height="16.3" rx="2.3" stroke="rgba(128,128,128,0.22)" stroke-width="0.7"/></svg>`;
    switch (code) {
      case "HK":
        return wrap(`<rect width="24" height="17" fill="#DE2910"/><g transform="translate(12 8.5)" fill="#fff"><circle r="1.4"/><circle cx="0" cy="-3.4" r="1.3"/><circle cx="3.2" cy="-1.1" r="1.3"/><circle cx="2" cy="2.8" r="1.3"/><circle cx="-2" cy="2.8" r="1.3"/><circle cx="-3.2" cy="-1.1" r="1.3"/></g>`);
      case "TW":
        return wrap(`<rect width="24" height="17" fill="#FE0000"/><rect width="12" height="8.5" fill="#000095"/><circle cx="6" cy="4.25" r="2.3" fill="#fff"/>`);
      case "JP":
        return wrap(`<rect width="24" height="17" fill="#FFFFFF"/><circle cx="12" cy="8.5" r="4.5" fill="#BC002D"/>`);
      case "SG":
        return wrap(`<rect width="24" height="8.5" fill="#EF3340"/><rect y="8.5" width="24" height="8.5" fill="#FFFFFF"/><circle cx="6.2" cy="4.3" r="2.7" fill="#fff"/><circle cx="7.4" cy="4.3" r="2.3" fill="#EF3340"/><circle cx="9.6" cy="4.3" r="0.7" fill="#fff"/>`);
      case "US":
        return wrap(`<rect width="24" height="17" fill="#FFFFFF"/><path d="M0 1h24M0 3.7h24M0 6.4h24M0 9.1h24M0 11.8h24M0 14.5h24" stroke="#B22234" stroke-width="1.4"/><rect width="10.5" height="9.2" fill="#3C3B6E"/><circle cx="3" cy="2.6" r="0.6" fill="#fff"/><circle cx="5.4" cy="2.6" r="0.6" fill="#fff"/><circle cx="7.8" cy="2.6" r="0.6" fill="#fff"/><circle cx="4.2" cy="4.6" r="0.6" fill="#fff"/><circle cx="6.6" cy="4.6" r="0.6" fill="#fff"/><circle cx="3" cy="6.6" r="0.6" fill="#fff"/><circle cx="5.4" cy="6.6" r="0.6" fill="#fff"/><circle cx="7.8" cy="6.6" r="0.6" fill="#fff"/>`);
      case "KR":
        return wrap(`<rect width="24" height="17" fill="#FFFFFF"/><path d="M12 4.5a4 4 0 0 1 0 8 2 2 0 0 1 0-4 2 2 0 0 0 0-4z" fill="#CD2E3A"/><path d="M12 12.5a4 4 0 0 1 0-8 2 2 0 0 1 0 4 2 2 0 0 0 0 4z" fill="#0047A0"/>`);
      case "DE":
        return wrap(`<rect width="24" height="5.7" fill="#18181B"/><rect y="5.7" width="24" height="5.7" fill="#DD0000"/><rect y="11.4" width="24" height="5.6" fill="#FFCE00"/>`);
      case "UK":
        return wrap(`<rect width="24" height="17" fill="#012169"/><path d="M0 0L24 17M24 0L0 17" stroke="#fff" stroke-width="2.6"/><path d="M0 0L24 17M24 0L0 17" stroke="#C8102E" stroke-width="1.2"/><path d="M12 0V17M0 8.5H24" stroke="#fff" stroke-width="4.2"/><path d="M12 0V17M0 8.5H24" stroke="#C8102E" stroke-width="2.2"/>`);
      default:
        return wrap(`<rect width="24" height="17" fill="#3B82F6" fill-opacity="0.18"/><circle cx="12" cy="8.5" r="5" stroke="#3B82F6" stroke-width="1.3"/><path d="M7 8.5h10M12 3.5c1.5 1.4 2.2 3.1 2.2 5s-.7 3.6-2.2 5c-1.5-1.4-2.2-3.1-2.2-5s.7-3.6 2.2-5z" stroke="#3B82F6" stroke-width="1"/>`);
    }
  },

  protoBadge(proto) {
    const p = String(proto || "").toLowerCase();
    const map = {
      vless: { letter: "V", cls: "pb-blue" },
      vmess: { letter: "V", cls: "pb-indigo" },
      trojan: { letter: "T", cls: "pb-sky" },
      hysteria2: { letter: "H", cls: "pb-teal" },
      hy2: { letter: "H", cls: "pb-teal" },
      tuic: { letter: "T", cls: "pb-cyan" },
      ss: { letter: "S", cls: "pb-slate" },
      anytls: { letter: "A", cls: "pb-blue" },
      juicity: { letter: "J", cls: "pb-indigo" },
      socks5: { letter: "S", cls: "pb-slate" }
    };
    return map[p] || { letter: (p[0] || "N").toUpperCase(), cls: "pb-slate" };
  },

  matchNodesLocally(group, nodes) {
    const enabled = (nodes || []).filter((n) => n.enabled);
    const f = group.filter || {};
    const subSet = new Set(f.subIds || []);
    const regSet = new Set((f.regions || []).map((r) => r.toUpperCase()));
    const inc = (f.includeKeywords || []).map((s) => s.trim().toLowerCase()).filter(Boolean);
    const exc = (f.excludeKeywords || []).map((s) => s.trim().toLowerCase()).filter(Boolean);
    const manual = new Set(f.manualNodeTags || []);
    const hasFilter = subSet.size || regSet.size || inc.length || exc.length || manual.size;
    if (!hasFilter) return enabled;

    return enabled.filter((n) => {
      if (manual.size && manual.has(n.tag)) return true;
      if (subSet.size && !subSet.has(n.subId)) return false;
      if (regSet.size && !regSet.has((n.region || "").toUpperCase())) return false;
      const hay = `${n.name || ""} ${n.tag || ""} ${n.protocol || ""}`.toLowerCase();
      if (inc.length && !inc.some((k) => hay.includes(k))) return false;
      if (exc.length && exc.some((k) => hay.includes(k))) return false;
      return true;
    });
  }
};
