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
