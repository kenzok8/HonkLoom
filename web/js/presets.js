window.HonkPresets = {
  policies: [
    { value: "score", label: "score · 智能评分（Honk 推荐）" },
    { value: "urltest", label: "urltest · 自动测速选优" },
    { value: "selector", label: "selector · 手动指定出口" },
    { value: "fallback", label: "fallback · 顺序故障切换" },
    { value: "loadbalance", label: "loadbalance · 负载均衡" }
  ],

  regions: [
    { code: "HK", label: "HK · 香港", cn: "香港" },
    { code: "TW", label: "TW · 台湾", cn: "台湾" },
    { code: "JP", label: "JP · 日本", cn: "日本" },
    { code: "SG", label: "SG · 新加坡", cn: "新加坡" },
    { code: "US", label: "US · 美国", cn: "美国" },
    { code: "KR", label: "KR · 韩国", cn: "韩国" },
    { code: "DE", label: "DE · 德国", cn: "德国" },
    { code: "UK", label: "UK · 英国", cn: "英国" },
    { code: "FR", label: "FR · 法国", cn: "法国" },
    { code: "NL", label: "NL · 荷兰", cn: "荷兰" },
    { code: "CA", label: "CA · 加拿大", cn: "加拿大" },
    { code: "AU", label: "AU · 澳大利亚", cn: "澳大利亚" },
    { code: "IN", label: "IN · 印度", cn: "印度" },
    { code: "RU", label: "RU · 俄罗斯", cn: "俄罗斯" },
    { code: "TR", label: "TR · 土耳其", cn: "土耳其" },
    { code: "MY", label: "MY · 马来西亚", cn: "马来西亚" },
    { code: "TH", label: "TH · 泰国", cn: "泰国" },
    { code: "VN", label: "VN · 越南", cn: "越南" },
    { code: "PH", label: "PH · 菲律宾", cn: "菲律宾" },
    { code: "ID", label: "ID · 印尼", cn: "印尼" },
    { code: "CH", label: "CH · 瑞士", cn: "瑞士" },
    { code: "IT", label: "IT · 意大利", cn: "意大利" },
    { code: "ES", label: "ES · 西班牙", cn: "西班牙" },
    { code: "BR", label: "BR · 巴西", cn: "巴西" },
    { code: "AR", label: "AR · 阿根廷", cn: "阿根廷" },
    { code: "NZ", label: "NZ · 新西兰", cn: "新西兰" },
    { code: "IE", label: "IE · 爱尔兰", cn: "爱尔兰" },
    { code: "SE", label: "SE · 瑞典", cn: "瑞典" },
    { code: "PL", label: "PL · 波兰", cn: "波兰" },
    { code: "AE", label: "AE · 阿联酋", cn: "阿联酋" },
    { code: "FI", label: "FI · 芬兰", cn: "芬兰" },
    { code: "NO", label: "NO · 挪威", cn: "挪威" },
    { code: "DK", label: "DK · 丹麦", cn: "丹麦" },
    { code: "AT", label: "AT · 奥地利", cn: "奥地利" },
    { code: "BE", label: "BE · 比利时", cn: "比利时" },
    { code: "PT", label: "PT · 葡萄牙", cn: "葡萄牙" },
    { code: "UA", label: "UA · 乌克兰", cn: "乌克兰" },
    { code: "MX", label: "MX · 墨西哥", cn: "墨西哥" },
    { code: "ZA", label: "ZA · 南非", cn: "南非" },
    { code: "EG", label: "EG · 埃及", cn: "埃及" },
    { code: "KH", label: "KH · 柬埔寨", cn: "柬埔寨" },
    { code: "MO", label: "MO · 澳门", cn: "澳门" }
  ],

  coreRegions: ["HK", "TW", "JP", "SG", "US", "KR", "DE", "UK"],

  regionLabel(code) {
    const raw = String(code || "OTHER").trim();
    const up = raw.toUpperCase();
    if (up === "OTHER") return "其他";
    const hit = this.regions.find((r) => r.code === up);
    return hit ? hit.label : raw;
  },

  ruleMatches: [
    { value: "geosite", label: "服务集 (geosite)" },
    { value: "suffix", label: "域名后缀 (suffix)" },
    { value: "domain", label: "完整域名 (full)" },
    { value: "keyword", label: "域名关键词 (keyword)" },
    { value: "dip", label: "目标 IP/CIDR (dip)" },
    { value: "pname", label: "本机进程名 (pname)" },
    { value: "raw", label: "原始 dae 表达式" }
  ],

  ruleMatchLabel(match) {
    const map = {
      geosite: "服务集",
      suffix: "域名后缀",
      domain: "完整域名",
      keyword: "关键词",
      dip: "目标 IP",
      pname: "进程名",
      raw: "原始规则"
    };
    return map[match] || match || "规则";
  },

  serviceRuleCatalog: [
    {
      id: "media",
      title: "影音流媒体",
      items: [
        { id: "youtube", name: "YouTube", match: "geosite", value: "youtube", scenario: "media" },
        { id: "netflix", name: "Netflix", match: "geosite", value: "netflix", scenario: "media" },
        { id: "disney", name: "Disney+", match: "geosite", value: "disney", scenario: "media" },
        { id: "spotify", name: "Spotify", match: "geosite", value: "spotify", scenario: "media" },
        { id: "tiktok", name: "TikTok", match: "geosite", value: "tiktok" },
        { id: "twitch", name: "Twitch", match: "geosite", value: "twitch" },
        { id: "bilibili", name: "Bilibili", match: "geosite", value: "bilibili" },
        { id: "bahamut", name: "Bahamut", match: "geosite", value: "bahamut", scenario: "media" }
      ]
    },
    {
      id: "social",
      title: "社交与通讯",
      items: [
        { id: "telegram", name: "Telegram", match: "geosite", value: "telegram" },
        { id: "twitter", name: "X (Twitter)", match: "geosite", value: "twitter" },
        { id: "discord", name: "Discord", match: "geosite", value: "discord" },
        { id: "instagram", name: "Instagram", match: "geosite", value: "instagram" },
        { id: "whatsapp", name: "WhatsApp", match: "geosite", value: "whatsapp" },
        { id: "line", name: "LINE", match: "geosite", value: "line" },
        { id: "reddit", name: "Reddit", match: "geosite", value: "reddit" }
      ]
    },
    {
      id: "ai",
      title: "AI 服务",
      items: [
        { id: "openai", name: "OpenAI", match: "geosite", value: "openai", scenario: "ai" },
        { id: "anthropic", name: "Anthropic", match: "geosite", value: "anthropic", scenario: "ai" },
        { id: "google-gemini", name: "Google Gemini", match: "geosite", value: "google-gemini", scenario: "ai" },
        { id: "perplexity", name: "Perplexity", match: "geosite", value: "perplexity" },
        { id: "cursor", name: "Cursor", match: "suffix", value: "cursor.sh", scenario: "ai" }
      ]
    },
    {
      id: "game",
      title: "游戏平台",
      items: [
        { id: "steam", name: "Steam", match: "geosite", value: "steam" },
        { id: "epicgames", name: "Epic Games", match: "geosite", value: "epicgames" },
        { id: "playstation", name: "PlayStation", match: "geosite", value: "playstation" },
        { id: "xbox", name: "Xbox", match: "geosite", value: "xbox" },
        { id: "nintendo", name: "Nintendo", match: "geosite", value: "nintendo" },
        { id: "blizzard", name: "Blizzard", match: "geosite", value: "blizzard" }
      ]
    },
    {
      id: "dev",
      title: "开发与平台",
      items: [
        { id: "github", name: "GitHub", match: "geosite", value: "github" },
        { id: "docker", name: "Docker", match: "geosite", value: "docker" },
        { id: "google", name: "Google", match: "geosite", value: "google" },
        { id: "microsoft", name: "Microsoft", match: "geosite", value: "microsoft" },
        { id: "apple", name: "Apple", match: "geosite", value: "apple" },
        { id: "cloudflare", name: "Cloudflare", match: "geosite", value: "cloudflare" }
      ]
    }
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

  async copyText(text) {
    const value = String(text ?? "");
    if (!value) throw new Error("没有可复制的内容");
    if (navigator.clipboard && window.isSecureContext) {
      try {
        await navigator.clipboard.writeText(value);
        return;
      } catch {
        // Fallback to execCommand below for HTTP LAN panels.
      }
    }
    const ta = document.createElement("textarea");
    ta.value = value;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.top = "-9999px";
    ta.style.left = "-9999px";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    ta.setSelectionRange(0, value.length);
    const ok = document.execCommand("copy");
    ta.remove();
    if (!ok) throw new Error("浏览器拒绝写入剪贴板");
  },

  flagSVG(region, size = 16) {
    const raw = String(region || "OTHER").trim();
    const code = raw.toUpperCase();
    const h = Math.round(size * 0.72);
    const clipId = "fc-" + code.replace(/[^A-Z0-9]/g, "X");
    const wrap = (inner) =>
      `<svg class="flag-svg" width="${size}" height="${h}" viewBox="0 0 24 17" fill="none" aria-hidden="true"><clipPath id="${clipId}"><rect width="24" height="17" rx="2.5"/></clipPath><g clip-path="url(#${clipId})">${inner}</g><rect x="0.35" y="0.35" width="23.3" height="16.3" rx="2.3" stroke="rgba(128,128,128,0.22)" stroke-width="0.7"/></svg>`;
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
      case "FR":
        return wrap(`<rect width="8" height="17" fill="#002395"/><rect x="8" width="8" height="17" fill="#FFFFFF"/><rect x="16" width="8" height="17" fill="#ED2939"/>`);
      case "NL":
        return wrap(`<rect width="24" height="5.7" fill="#AE1C28"/><rect y="5.7" width="24" height="5.7" fill="#FFFFFF"/><rect y="11.4" width="24" height="5.6" fill="#21468B"/>`);
      case "CA":
        return wrap(`<rect width="6" height="17" fill="#FF0000"/><rect x="6" width="12" height="17" fill="#FFFFFF"/><rect x="18" width="6" height="17" fill="#FF0000"/><path d="M12 4.3L13.2 7.2L15.4 6.8L14.1 9.1L15.5 10.3L12.7 10.5L12.4 13H11.6L11.3 10.5L8.5 10.3L9.9 9.1L8.6 6.8L10.8 7.2Z" fill="#FF0000"/>`);
      case "AU":
        return wrap(`<rect width="24" height="17" fill="#00008B"/><rect width="10" height="7" fill="#012169"/><path d="M0 3.5h10M5 0v7" stroke="#fff" stroke-width="1.7"/><path d="M0 3.5h10M5 0v7" stroke="#C8102E" stroke-width="0.9"/><circle cx="18" cy="5" r="1" fill="#fff"/><circle cx="15" cy="9" r="0.9" fill="#fff"/><circle cx="20" cy="9.5" r="0.9" fill="#fff"/><circle cx="17.5" cy="13" r="1.1" fill="#fff"/>`);
      case "IN":
        return wrap(`<rect width="24" height="5.7" fill="#FF9933"/><rect y="5.7" width="24" height="5.7" fill="#FFFFFF"/><rect y="11.4" width="24" height="5.6" fill="#138808"/><circle cx="12" cy="8.5" r="2.1" stroke="#000080" stroke-width="0.8"/>`);
      case "RU":
        return wrap(`<rect width="24" height="5.7" fill="#FFFFFF"/><rect y="5.7" width="24" height="5.7" fill="#0039A6"/><rect y="11.4" width="24" height="5.6" fill="#D52B1E"/>`);
      case "TR":
        return wrap(`<rect width="24" height="17" fill="#E30A17"/><circle cx="10" cy="8.5" r="4" fill="#fff"/><circle cx="11.4" cy="8.5" r="3.2" fill="#E30A17"/><circle cx="15.2" cy="8.5" r="1.2" fill="#fff"/>`);
      case "MY":
        return wrap(`<rect width="24" height="17" fill="#FFFFFF"/><path d="M0 1.4h24M0 4.3h24M0 7.2h24M0 10.1h24M0 13h24M0 15.8h24" stroke="#CC0001" stroke-width="1.4"/><rect width="11.5" height="9" fill="#010066"/><circle cx="5.2" cy="4.5" r="2.5" fill="#FFCC00"/><circle cx="6.2" cy="4.5" r="2.1" fill="#010066"/><circle cx="8.2" cy="4.5" r="1" fill="#FFCC00"/>`);
      case "TH":
        return wrap(`<rect width="24" height="17" fill="#A51931"/><rect y="2.8" width="24" height="11.4" fill="#FFFFFF"/><rect y="5.6" width="24" height="5.8" fill="#2D2A4A"/>`);
      case "VN":
        return wrap(`<rect width="24" height="17" fill="#DA251D"/><path d="M12 4.2L13.1 7.5H16.6L13.8 9.5L14.9 12.8L12 10.8L9.1 12.8L10.2 9.5L7.4 7.5H10.9Z" fill="#FFFF00"/>`);
      case "PH":
        return wrap(`<rect width="24" height="8.5" fill="#0038A8"/><rect y="8.5" width="24" height="8.5" fill="#CE1126"/><path d="M0 0L10.5 8.5L0 17Z" fill="#FFFFFF"/><circle cx="3.8" cy="8.5" r="1.8" fill="#FCD116"/>`);
      case "ID":
        return wrap(`<rect width="24" height="8.5" fill="#CE1126"/><rect y="8.5" width="24" height="8.5" fill="#FFFFFF"/>`);
      case "CH":
        return wrap(`<rect width="24" height="17" fill="#D52B1E"/><path d="M12 4V13M7.5 8.5H16.5" stroke="#FFFFFF" stroke-width="2.8"/>`);
      case "IT":
        return wrap(`<rect width="8" height="17" fill="#009246"/><rect x="8" width="8" height="17" fill="#FFFFFF"/><rect x="16" width="8" height="17" fill="#CE2B37"/>`);
      case "ES":
        return wrap(`<rect width="24" height="4.2" fill="#AA151B"/><rect y="4.2" width="24" height="8.6" fill="#F1BF00"/><rect y="12.8" width="24" height="4.2" fill="#AA151B"/>`);
      case "BR":
        return wrap(`<rect width="24" height="17" fill="#009C3B"/><path d="M12 2.2L21.5 8.5L12 14.8L2.5 8.5Z" fill="#FFDF00"/><circle cx="12" cy="8.5" r="3.4" fill="#002776"/>`);
      case "AR":
        return wrap(`<rect width="24" height="5.7" fill="#74ACDF"/><rect y="5.7" width="24" height="5.7" fill="#FFFFFF"/><rect y="11.4" width="24" height="5.6" fill="#74ACDF"/><circle cx="12" cy="8.5" r="1.7" fill="#F6B40E"/>`);
      case "NZ":
        return wrap(`<rect width="24" height="17" fill="#00247D"/><rect width="10" height="7" fill="#012169"/><path d="M0 3.5h10M5 0v7" stroke="#fff" stroke-width="1.6"/><path d="M0 3.5h10M5 0v7" stroke="#CC142B" stroke-width="0.9"/><circle cx="18" cy="4.8" r="1" fill="#CC142B"/><circle cx="20.2" cy="8.4" r="0.9" fill="#CC142B"/><circle cx="15.8" cy="8.4" r="0.9" fill="#CC142B"/><circle cx="18" cy="12.6" r="1.1" fill="#CC142B"/>`);
      case "IE":
        return wrap(`<rect width="8" height="17" fill="#169B62"/><rect x="8" width="8" height="17" fill="#FFFFFF"/><rect x="16" width="8" height="17" fill="#FF883E"/>`);
      case "SE":
        return wrap(`<rect width="24" height="17" fill="#006AA7"/><path d="M8.5 0V17M0 8.5H24" stroke="#FECC00" stroke-width="3.2"/>`);
      case "PL":
        return wrap(`<rect width="24" height="8.5" fill="#FFFFFF"/><rect y="8.5" width="24" height="8.5" fill="#DC143C"/>`);
      case "AE":
        return wrap(`<rect width="24" height="5.7" fill="#00732F"/><rect y="5.7" width="24" height="5.7" fill="#FFFFFF"/><rect y="11.4" width="24" height="5.6" fill="#000000"/><rect width="6.5" height="17" fill="#FF0000"/>`);
      case "FI":
        return wrap(`<rect width="24" height="17" fill="#FFFFFF"/><path d="M8.5 0V17M0 8.5H24" stroke="#003580" stroke-width="3.4"/>`);
      case "NO":
        return wrap(`<rect width="24" height="17" fill="#BA0C2F"/><path d="M8.5 0V17M0 8.5H24" stroke="#FFFFFF" stroke-width="4.2"/><path d="M8.5 0V17M0 8.5H24" stroke="#00205B" stroke-width="2.2"/>`);
      case "DK":
        return wrap(`<rect width="24" height="17" fill="#C60C30"/><path d="M8.5 0V17M0 8.5H24" stroke="#FFFFFF" stroke-width="2.8"/>`);
      case "AT":
        return wrap(`<rect width="24" height="5.7" fill="#ED2939"/><rect y="5.7" width="24" height="5.7" fill="#FFFFFF"/><rect y="11.4" width="24" height="5.6" fill="#ED2939"/>`);
      case "BE":
        return wrap(`<rect width="8" height="17" fill="#18181B"/><rect x="8" width="8" height="17" fill="#FAE042"/><rect x="16" width="8" height="17" fill="#ED2939"/>`);
      case "PT":
        return wrap(`<rect width="9.5" height="17" fill="#006600"/><rect x="9.5" width="14.5" height="17" fill="#FF0000"/><circle cx="9.5" cy="8.5" r="2.7" fill="#FFCC00"/>`);
      case "UA":
        return wrap(`<rect width="24" height="8.5" fill="#005BBB"/><rect y="8.5" width="24" height="8.5" fill="#FFD500"/>`);
      case "MX":
        return wrap(`<rect width="8" height="17" fill="#006847"/><rect x="8" width="8" height="17" fill="#FFFFFF"/><rect x="16" width="8" height="17" fill="#CE1126"/><circle cx="12" cy="8.5" r="1.8" fill="#8B5A2B"/>`);
      case "EG":
        return wrap(`<rect width="24" height="5.7" fill="#CE1126"/><rect y="5.7" width="24" height="5.7" fill="#FFFFFF"/><rect y="11.4" width="24" height="5.6" fill="#000000"/><circle cx="12" cy="8.5" r="1.4" fill="#C09300"/>`);
      case "MO":
        return wrap(`<rect width="24" height="17" fill="#00785E"/><circle cx="12" cy="9.5" r="3.4" fill="#FFFFFF"/>`);
      case "OTHER":
        return wrap(`<rect width="24" height="17" fill="#3B82F6" fill-opacity="0.16"/><circle cx="12" cy="8.5" r="5" stroke="#3B82F6" stroke-width="1.3"/><path d="M7 8.5h10M12 3.5c1.5 1.4 2.2 3.1 2.2 5s-.7 3.6-2.2 5c-1.5-1.4-2.2-3.1-2.2-5s.7-3.6 2.2-5z" stroke="#3B82F6" stroke-width="1"/>`);
      default: {
        // Render crisp monogram pill for less common ISO codes or user custom regions
        const badgeText = this.escapeHTML(Array.from(raw).slice(0, 2).join("").toUpperCase());
        return wrap(`<rect width="24" height="17" fill="#3B82F6" fill-opacity="0.18"/><text x="12" y="11.8" text-anchor="middle" fill="#3B82F6" font-size="8.6" font-weight="700" font-family="-apple-system,sans-serif">${badgeText}</text>`);
      }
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
      if (regSet.size && !regSet.has(String(n.region || "OTHER").trim().toUpperCase())) return false;
      const hay = `${n.name || ""} ${n.tag || ""} ${n.protocol || ""}`.toLowerCase();
      if (inc.length && !inc.some((k) => hay.includes(k))) return false;
      if (exc.length && exc.some((k) => hay.includes(k))) return false;
      return true;
    });
  }
};
