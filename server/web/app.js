import { api } from "./js/api.js";
import { renderDevices } from "./js/devices.js";
import { patchHomePreview, renderHome } from "./js/home.js";
import { getLang, setLang, t } from "./js/i18n.js";
import { renderLauncher } from "./js/launcher.js";
import { patchMonitorPreview, renderMonitor } from "./js/monitor.js";
import { patchOverviewPulse, renderOverview } from "./js/overview.js";
import { renderPush } from "./js/push.js";
import { renderSettings } from "./js/settings.js";

const ROUTES = ["overview", "home", "monitor", "launcher", "push", "devices", "settings"];

const state = {
  route: "overview",
  status: null,
  savedConfig: null,
  draftConfig: null,
  pending: [],
  devices: [],
  pushItems: [],
  preview: null,
  selectedPage: 0,
  selectedSlot: 0,
  themePref: localStorage.getItem("ondee_theme") || "dark",
  uiState: {
    launcherPage: 0,
    logLines: 200,
    diagnostics: null,
    logsData: null,
  },
};

let eventsES = null;
let previewES = null;
let toastTimer = null;

const el = {
  sidebar: document.getElementById("sidebar"),
  menuToggle: document.getElementById("menu-toggle"),
  statusDot: document.getElementById("status-dot"),
  sidebarOS: document.getElementById("sidebar-os"),
  sidebarHost: document.getElementById("sidebar-host"),
  sidebarClients: document.getElementById("sidebar-clients"),
  sidebarVersion: document.getElementById("sidebar-version"),
  sidebarAddr: document.getElementById("sidebar-addr"),
  pageTitle: document.getElementById("page-title"),
  previewPill: document.getElementById("preview-pill"),
  toast: document.getElementById("toast"),
  autostartWrap: document.getElementById("autostart-wrap"),
  autostartToggle: document.getElementById("autostart-toggle"),
  themeSwitch: document.getElementById("theme-switch"),
  langToggle: document.getElementById("lang-toggle"),
  workspace: document.getElementById("workspace"),
  navPending: document.getElementById("nav-pending-badge"),
  navPush: document.getElementById("nav-push-badge"),
  navHomeDirty: document.getElementById("nav-home-dirty"),
  navMonitorDirty: document.getElementById("nav-monitor-dirty"),
  navLauncherDirty: document.getElementById("nav-launcher-dirty"),
};

function deepClone(v) {
  return JSON.parse(JSON.stringify(v));
}

function isHomeDirty() {
  if (!state.savedConfig || !state.draftConfig) return false;
  return JSON.stringify(state.savedConfig.home) !== JSON.stringify(state.draftConfig.home);
}

function isMonitorDirty() {
  if (!state.savedConfig || !state.draftConfig) return false;
  return (
    JSON.stringify(state.savedConfig.monitor) !== JSON.stringify(state.draftConfig.monitor) ||
    JSON.stringify(state.savedConfig.thresholds) !== JSON.stringify(state.draftConfig.thresholds)
  );
}

function isLauncherDirty() {
  if (!state.savedConfig || !state.draftConfig) return false;
  return (
    JSON.stringify(state.savedConfig.actions) !== JSON.stringify(state.draftConfig.actions) ||
    JSON.stringify(state.savedConfig.launcher) !== JSON.stringify(state.draftConfig.launcher)
  );
}

function toast(msg, isError = false) {
  el.toast.textContent = msg;
  el.toast.classList.toggle("error", Boolean(isError));
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    el.toast.textContent = "";
    el.toast.classList.remove("error");
  }, 3200);
}

function applyTheme(pref) {
  state.themePref = pref === "light" || pref === "system" ? pref : "dark";
  localStorage.setItem("ondee_theme", state.themePref);
  let resolved = state.themePref;
  if (resolved === "system") {
    resolved = window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  }
  document.documentElement.dataset.theme = resolved;
  el.themeSwitch.querySelectorAll(".seg-btn").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.themeVal === state.themePref);
  });
}

function translateStaticChrome() {
  document.title = t("app.title");
  document.querySelectorAll("[data-i18n]").forEach((node) => {
    node.textContent = t(node.dataset.i18n);
  });
  el.langToggle.textContent = getLang() === "zh" ? "EN" : "中文";
  el.pageTitle.textContent = t(`nav.${state.route}`);
  updateSidebarChrome();
}

function updateSidebarChrome() {
  const st = state.status;
  el.statusDot.classList.toggle("online", Boolean(st));
  el.sidebarOS.textContent = st?.os || "—";
  el.sidebarHost.textContent = st?.host_name || "—";
  const count = st?.connected_clients ?? 0;
  el.sidebarClients.textContent =
    count > 0 ? t("common.clientsConnected", { n: count }) : t("common.noClients");
  el.sidebarVersion.textContent = st?.version || "";
  el.sidebarAddr.textContent = st?.console_addr || "127.0.0.1";

  if (st?.autostart_supported) {
    el.autostartWrap.hidden = false;
    el.autostartToggle.checked = Boolean(st.autostart_enabled);
  } else {
    el.autostartWrap.hidden = true;
  }

  el.navPending.hidden = state.pending.length === 0;
  el.navPending.textContent = String(state.pending.length);
  if (el.navPush) {
    el.navPush.hidden = state.pushItems.length === 0;
    el.navPush.textContent = String(state.pushItems.length);
  }
  if (el.navHomeDirty) el.navHomeDirty.hidden = !isHomeDirty();
  el.navMonitorDirty.hidden = !isMonitorDirty();
  el.navLauncherDirty.hidden = !isLauncherDirty();

  document.querySelectorAll(".nav-item").forEach((a) => {
    a.classList.toggle("active", a.dataset.route === state.route);
  });
}

function reconcilePreviewStream() {
  const needPreview =
    (state.route === "overview" || state.route === "home" || state.route === "monitor") &&
    !document.hidden;
  el.previewPill.hidden = !needPreview;

  if (needPreview && !previewES) {
    previewES = new EventSource("/api/console/preview");
    previewES.addEventListener("preview", (ev) => {
      try {
        state.preview = JSON.parse(ev.data);
      } catch {
        return;
      }
      if (state.route === "overview") {
        patchOverviewPulse(el.workspace, state.preview, state.status);
      } else if (state.route === "home") {
        patchHomePreview(el.workspace, buildHomeCtx());
      } else if (state.route === "monitor") {
        patchMonitorPreview(el.workspace, buildMonitorCtx());
      }
    });
  } else if (!needPreview && previewES) {
    previewES.close();
    previewES = null;
  }
}

function routeFromHash() {
  const raw = (location.hash || "#/overview").replace(/^#\/?/, "").split("?")[0];
  return ROUTES.includes(raw) ? raw : "overview";
}

function navigate(route) {
  if (!ROUTES.includes(route)) route = "overview";
  if (location.hash !== `#/${route}`) {
    location.hash = `#/${route}`;
    return;
  }
  state.route = route;
  el.sidebar.classList.remove("open");
  translateStaticChrome();
  reconcilePreviewStream();
  if (route === "settings") {
    loadDiagnosticsAndLogs();
  }
  renderActivePage();
}

async function loadDiagnosticsAndLogs() {
  try {
    const [diag, logsData] = await Promise.all([
      api.diagnostics(),
      api.logs(state.uiState.logLines || 200),
    ]);
    state.uiState.diagnostics = diag;
    state.uiState.logsData = logsData;
    if (state.route === "settings") renderActivePage();
  } catch {
    // Non-fatal
  }
}

async function refreshServerState(preserveDraft = true) {
  try {
    const [status, cfg, pending, devices, pushItems] = await Promise.all([
      api.status(),
      api.getConfig(),
      api.pairing(),
      api.devices(),
      api.listPush(),
    ]);
    const hadDirty = isHomeDirty() || isMonitorDirty() || isLauncherDirty();
    state.status = status;
    state.savedConfig = deepClone(cfg);
    if (!state.draftConfig || !preserveDraft || !hadDirty) {
      state.draftConfig = deepClone(cfg);
    }
    state.pending = pending || [];
    state.devices = devices || [];
    state.pushItems = pushItems || [];

    if (!localStorage.getItem("ondee_lang") && cfg.ui?.lang) {
      setLang(cfg.ui.lang);
    }
    if (!localStorage.getItem("ondee_theme") && cfg.ui?.theme) {
      applyTheme(cfg.ui.theme);
    }
    translateStaticChrome();
    renderActivePage();
  } catch (err) {
    toast(err.message, true);
  }
}

async function saveDraftConfig(nextCfg = state.draftConfig) {
  try {
    const saved = await api.saveConfig(nextCfg);
    state.savedConfig = deepClone(saved);
    state.draftConfig = deepClone(saved);
    updateSidebarChrome();
    renderActivePage();
    toast(t("common.saved"));
  } catch (err) {
    toast(err.message, true);
  }
}

async function handleApprove(id) {
  try {
    await api.approvePairing(id);
    toast(t("common.approve"));
    await refreshServerState(true);
  } catch (err) {
    toast(err.message, true);
  }
}

async function handleReject(id) {
  try {
    await api.rejectPairing(id);
    await refreshServerState(true);
  } catch (err) {
    toast(err.message, true);
  }
}

async function handleRevoke(id) {
  try {
    await api.revokeDevice(id);
    await refreshServerState(true);
  } catch (err) {
    toast(err.message, true);
  }
}

function buildHomeCtx() {
  return {
    draft: state.draftConfig,
    dirty: isHomeDirty(),
    preview: state.preview,
    getPreview: () => state.preview,
    pushItems: state.pushItems,
    status: state.status,
    uiState: state.uiState,
    toast,
    rerender: renderActivePage,
    onMutate: (fn) => {
      fn(state.draftConfig);
      updateSidebarChrome();
      renderActivePage();
    },
    onSave: () => saveDraftConfig(state.draftConfig),
    onRevert: () => {
      state.draftConfig.home = deepClone(state.savedConfig.home);
      updateSidebarChrome();
      renderActivePage();
    },
  };
}

function buildMonitorCtx() {
  return {
    draft: state.draftConfig,
    dirty: isMonitorDirty(),
    selectedPage: state.selectedPage,
    selectedSlot: state.selectedSlot,
    preview: state.preview,
    getPreview: () => state.preview,
    status: state.status,
    uiState: state.uiState,
    rerender: renderActivePage,
    onSelectPage: (idx) => {
      state.selectedPage = idx;
      state.selectedSlot = 0;
      renderActivePage();
    },
    onSelectSlot: (idx) => {
      state.selectedSlot = idx;
      renderActivePage();
    },
    onMutate: (fn) => {
      fn(state.draftConfig);
      updateSidebarChrome();
      renderActivePage();
    },
    onSave: () => saveDraftConfig(state.draftConfig),
    onRevert: () => {
      state.draftConfig.monitor = deepClone(state.savedConfig.monitor);
      state.draftConfig.thresholds = deepClone(state.savedConfig.thresholds);
      updateSidebarChrome();
      renderActivePage();
    },
  };
}

function renderActivePage() {
  if (!state.draftConfig) return;
  updateSidebarChrome();

  switch (state.route) {
    case "overview":
      renderOverview(el.workspace, {
        status: state.status,
        pending: state.pending,
        preview: state.preview,
        uiState: state.uiState,
        navigate,
        toast,
        rerender: renderActivePage,
        onApprove: handleApprove,
        onReject: handleReject,
      });
      break;
    case "home":
      renderHome(el.workspace, buildHomeCtx());
      break;
    case "monitor":
      renderMonitor(el.workspace, buildMonitorCtx());
      break;
    case "launcher":
      renderLauncher(el.workspace, {
        draft: state.draftConfig,
        dirty: isLauncherDirty(),
        status: state.status,
        uiState: state.uiState,
        toast,
        rerender: renderActivePage,
        onMutate: (fn) => {
          fn(state.draftConfig);
          updateSidebarChrome();
          renderActivePage();
        },
        onSave: () => saveDraftConfig(state.draftConfig),
        onRevert: () => {
          state.draftConfig.actions = deepClone(state.savedConfig.actions);
          state.draftConfig.launcher = deepClone(state.savedConfig.launcher);
          updateSidebarChrome();
          renderActivePage();
        },
      });
      break;
    case "push":
      renderPush(el.workspace, {
        pushItems: state.pushItems,
        status: state.status,
        draft: state.draftConfig,
        onRefresh: () => refreshServerState(true),
        toast,
      });
      break;
    case "devices":
      renderDevices(el.workspace, {
        pending: state.pending,
        devices: state.devices,
        status: state.status,
        onApprove: handleApprove,
        onReject: handleReject,
        onRevoke: handleRevoke,
        toast,
      });
      break;
    case "settings":
      renderSettings(el.workspace, {
        draft: state.draftConfig,
        status: state.status,
        uiState: state.uiState,
        toast,
        rerender: renderActivePage,
        onLangChange: (lang) => {
          setLang(lang);
          state.draftConfig.ui = { ...(state.draftConfig.ui || {}), lang };
          translateStaticChrome();
          renderActivePage();
        },
        onThemeChange: (theme) => {
          applyTheme(theme);
          state.draftConfig.ui = { ...(state.draftConfig.ui || {}), theme };
        },
        onSaveGeneral: async ({ host_name, interval_ms, ping_target, lhm_url, lang, theme }) => {
          const next = deepClone(state.savedConfig);
          next.host_name = host_name;
          next.interval_ms = interval_ms;
          if (ping_target !== undefined) next.ping_target = ping_target;
          next.windows = { ...(next.windows || {}), lhm_url };
          next.ui = { lang, theme };
          setLang(lang);
          applyTheme(theme);
          await saveDraftConfig(next);
          await loadDiagnosticsAndLogs();
        },
        onSaveWeather: async (weather) => {
          const next = deepClone(state.savedConfig);
          next.weather = weather;
          await saveDraftConfig(next);
        },
        onSaveStandby: async (standby) => {
          const next = deepClone(state.savedConfig);
          next.standby = standby;
          await saveDraftConfig(next);
        },
      });
      break;
  }
}

function initEventsSSE() {
  if (eventsES) eventsES.close();
  eventsES = new EventSource("/api/console/events");
  eventsES.addEventListener("update", () => {
    refreshServerState(true);
  });
}

// Bootstrap
setLang(localStorage.getItem("ondee_lang") || "zh");
applyTheme(state.themePref);

el.menuToggle?.addEventListener("click", () => el.sidebar.classList.toggle("open"));

el.langToggle.addEventListener("click", () => {
  const next = getLang() === "zh" ? "en" : "zh";
  setLang(next);
  if (state.draftConfig) {
    state.draftConfig.ui = { ...(state.draftConfig.ui || {}), lang: next };
  }
  translateStaticChrome();
  renderActivePage();
});

el.themeSwitch.querySelectorAll(".seg-btn").forEach((btn) => {
  btn.addEventListener("click", () => {
    const next = btn.dataset.themeVal;
    applyTheme(next);
    if (state.draftConfig) {
      state.draftConfig.ui = { ...(state.draftConfig.ui || {}), theme: next };
    }
  });
});

window.matchMedia("(prefers-color-scheme: light)").addEventListener("change", () => {
  if (state.themePref === "system") applyTheme("system");
});

el.autostartToggle.addEventListener("change", async (e) => {
  const enabled = e.target.checked;
  try {
    await api.setAutostart(enabled);
    toast(t("common.saved"));
  } catch (err) {
    e.target.checked = !enabled;
    toast(err.message, true);
  }
});

window.addEventListener("hashchange", () => navigate(routeFromHash()));
document.addEventListener("visibilitychange", reconcilePreviewStream);

state.route = routeFromHash();
translateStaticChrome();
reconcilePreviewStream();
initEventsSSE();
refreshServerState(false);
if (state.route === "settings") {
  loadDiagnosticsAndLogs();
}
