window.HonkStore = (() => {
  const THEME_KEY = "honkloom-theme";
  const COLLAPSE_KEY = "honkloom-collapsed";

  function loadCollapsed() {
    try {
      const parsed = JSON.parse(localStorage.getItem(COLLAPSE_KEY) || "{}");
      if (parsed && typeof parsed === "object") return parsed;
    } catch {
      // ignore malformed storage
    }
    return {};
  }

  const data = {
    tab: "overview",
    overviewGroupId: "",
    nodesSubTab: "subs",       // subs | groups
    routingSubTab: "presets",  // presets | devices | rules | dns | source
    settingsSubTab: "doctor",  // doctor | updates | advanced | history
    trafficWindow: "30m",      // 5m | 30m | 1h
    editingGroupIndex: -1,
    editingScenarioId: "",
    auth: { enabled: false, username: "admin", authenticated: true },
    state: null,
    runtime: null,
    doctor: null,
    traffic: null,
    geo: null,
    geoDetailsOpen: false,
    updates: null,
    previewDae: "",
    sites: [],
    sitesLoading: false,
    logs: [],
    dirty: false,
    nodeRegionFilter: "ALL",
    nodeSearch: "",
    regionsExpanded: false,
    collapsed: loadCollapsed()
  };

  function isCollapsed(key) {
    return Boolean(data.collapsed[key]);
  }

  function setCollapsed(key, val) {
    data.collapsed[key] = Boolean(val);
    try {
      localStorage.setItem(COLLAPSE_KEY, JSON.stringify(data.collapsed));
    } catch {
      // ignore quota errors
    }
    return data.collapsed[key];
  }

  function toggleCollapse(key) {
    return setCollapsed(key, !isCollapsed(key));
  }

  async function request(path, opts = {}) {
    const res = await fetch(path, {
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", ...(opts.headers || {}) },
      ...opts
    });
    const text = await res.text();
    let json = {};
    try {
      json = text ? JSON.parse(text) : {};
    } catch {
      json = { error: text || `HTTP ${res.status}` };
    }
    if (!res.ok) {
      const err = new Error(json.error || `请求失败 (${res.status})`);
      err.status = res.status;
      err.payload = json;
      throw err;
    }
    return json;
  }

  function toast(message, kind = "ok") {
    const root = document.getElementById("toast-root");
    if (!root) return;
    const el = document.createElement("div");
    el.className = "toast";
    const dotClass = kind === "err" ? "err" : kind === "warn" ? "warn" : "ok";
    el.innerHTML = `<span class="status-dot ${dotClass}"></span><span>${HonkPresets.escapeHTML(message)}</span>`;
    root.appendChild(el);
    setTimeout(() => {
      el.style.opacity = "0";
      el.style.transition = "opacity 0.2s ease";
      setTimeout(() => el.remove(), 220);
    }, 2800);
  }

  function getThemePref() {
    return localStorage.getItem(THEME_KEY) || "system";
  }

  function applyTheme(pref = getThemePref()) {
    localStorage.setItem(THEME_KEY, pref);
    const prefersDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
    const resolved = pref === "system" ? (prefersDark ? "dark" : "light") : pref;
    document.documentElement.setAttribute("data-theme", resolved);

    const icon = document.getElementById("icon-theme");
    const btn = document.getElementById("btn-theme");
    if (icon) {
      if (pref === "dark") {
        icon.innerHTML = `<path d="M15.8 12.6A6.5 6.5 0 0 1 7.4 4.2a6.5 6.5 0 1 0 8.4 8.4Z" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/>`;
      } else if (pref === "light") {
        icon.innerHTML = `<circle cx="10" cy="10" r="3.4" stroke="currentColor" stroke-width="1.6"/><path d="M10 2.5V4.2M10 15.8V17.5M2.5 10H4.2M15.8 10H17.5M4.7 4.7L5.9 5.9M14.1 14.1L15.3 15.3M15.3 4.7L14.1 5.9M5.9 14.1L4.7 15.3" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/>`;
      } else {
        icon.innerHTML = `<circle cx="10" cy="10" r="6.5" stroke="currentColor" stroke-width="1.6"/><path d="M10 3.5V16.5A6.5 6.5 0 0 0 10 3.5Z" fill="currentColor"/>`;
      }
    }
    if (btn) {
      const names = { system: "外观：跟随系统", light: "外观：浅色", dark: "外观：深色" };
      btn.title = names[pref] || names.system;
    }
  }

  function cycleTheme() {
    const order = ["system", "light", "dark"];
    const next = order[(order.indexOf(getThemePref()) + 1) % order.length];
    applyTheme(next);
    const label = next === "system" ? "跟随系统" : next === "light" ? "浅色模式" : "深色模式";
    toast(`已切换至${label}`);
  }

  async function checkAuth() {
    const res = await request("/api/v1/auth/status");
    data.auth = res;
    return res;
  }

  async function login(username, password) {
    await request("/api/v1/auth/login", { method: "POST", body: JSON.stringify({ username, password }) });
    return checkAuth();
  }

  async function logout() {
    await request("/api/v1/auth/logout", { method: "POST" });
    return checkAuth();
  }

  async function bootstrap() {
    const res = await request("/api/v1/bootstrap");
    data.state = res.state;
    data.runtime = res.runtime;
    data.doctor = res.doctor;
    data.foreignConfig = res.foreignConfig || null;
    if (!data.overviewGroupId && res.state?.groups?.length) {
      data.overviewGroupId = res.state.groups[0].id;
    }
    clearDirty();
    return res;
  }

  async function refreshRuntimeOnly() {
    if (!data.auth.authenticated) return;
    const res = await request("/api/v1/bootstrap");
    data.runtime = res.runtime;
    data.foreignConfig = res.foreignConfig || null;
    if (!data.dirty && data.editingGroupIndex < 0 && !data.editingScenarioId && !document.getElementById("active-modal")) {
      data.state = res.state;
      data.doctor = res.doctor;
    }
  }

  function markDirty() {
    data.dirty = true;
    document.getElementById("dirty-pill")?.classList.remove("hidden");
  }

  function clearDirty() {
    data.dirty = false;
    document.getElementById("dirty-pill")?.classList.add("hidden");
  }

  async function saveState() {
    const res = await request("/api/v1/state", { method: "PUT", body: JSON.stringify(data.state) });
    data.state = res.state;
    if (res.runtime) data.runtime = res.runtime;
    if (res.doctor) data.doctor = res.doctor;
    data.updates = null;
    data.previewDae = "";
    clearDirty();
    return res;
  }

  async function saveAndApply(reason = "面板保存并应用") {
    await saveState();
    const guardSec = Number(data.state?.global?.deadmanRollbackSeconds || 0);
    const apply = (overwriteForeign) => request("/api/v1/apply", {
      method: "POST",
      body: JSON.stringify({ reason, guardSeconds: guardSec, overwriteForeign })
    });
    let res;
    try {
      res = await apply(false);
    } catch (e) {
      if (e.payload?.code !== "foreign_config") throw e;
      if (!window.confirm(`${e.payload.path} 不是 HonkLoom 生成的，应用后会被替换。\n原文件会先备份到同目录的 backup 文件夹。\n\n继续吗？`)) {
        throw new Error("已取消，面板设置已保存，配置文件没有改动");
      }
      res = await apply(true);
    }
    data.foreignConfig = null;
    data.state = res.state;
    data.runtime = res.runtime;
    data.previewDae = "";
    clearDirty();
    return res;
  }

  return {
    data,
    isCollapsed,
    setCollapsed,
    toggleCollapse,
    request,
    toast,
    applyTheme,
    cycleTheme,
    checkAuth,
    login,
    logout,
    bootstrap,
    refreshRuntimeOnly,
    markDirty,
    clearDirty,
    saveState,
    saveAndApply
  };
})();
