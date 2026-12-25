import { api } from "./js/api.js";
import { renderAppearance } from "./js/appearance.js";
import { patchCanvasPreview, renderCanvas } from "./js/canvas.js";
import { renderDevices } from "./js/devices.js";
import { initGlassOpticalEffects, initGlassSelectObserver } from "./js/glass-select.js";
import { getLang, setLang, t } from "./js/i18n.js";
import { renderLauncher } from "./js/launcher.js";
import { patchOverviewPulse, renderOverview } from "./js/overview.js";
import { renderSettings } from "./js/settings.js";
import { renderSources } from "./js/sources.js";
import { getThemeDef, normalizeThemeId, THEMES } from "./js/themes.js";

const ROUTES = ["overview", "canvas", "appearance", "actions", "sources", "devices", "settings"];

const state = {
  route: "overview",
  status: null,
  savedConfig: null,
  draftConfig: null,
  pending: [],
  devices: [],
  pushItems: [],
  notifications: [],
  unreadNotifications: 0,
  preview: null,
  themePref: normalizeThemeId(localStorage.getItem("ondee_theme") || "lueur"),
  uiState: {
    canvasPageIdx: 0,
    selectedCardId: null,
    deviceMode: "lx04",
    catalogCat: "all",
    sourcesTab: "weather",
    settingsTab: "general",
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
  toastText: document.getElementById("toast-text"),
  autostartWrap: document.getElementById("autostart-wrap"),
  autostartToggle: document.getElementById("autostart-toggle"),
  themePickerWrap: document.getElementById("theme-picker-wrap"),
  themePillBtn: document.getElementById("theme-pill-btn"),
  themePillDot: document.getElementById("theme-pill-dot"),
  themePillLabel: document.getElementById("theme-pill-label"),
  themePopover: document.getElementById("theme-popover"),
  langToggle: document.getElementById("lang-toggle"),
  updateBanner: document.getElementById("update-banner"),
  updateBannerText: document.getElementById("update-banner-text"),
  updateBannerLink: document.getElementById("update-banner-link"),
  updateBannerClose: document.getElementById("update-banner-close"),
  workspace: document.getElementById("workspace"),
  navPending: document.getElementById("nav-pending-badge"),
  navSources: document.getElementById("nav-sources-badge"),
  navCanvasDirty: document.getElementById("nav-canvas-dirty"),
  navActionsDirty: document.getElementById("nav-actions-dirty"),
};

function deepClone(v) {
  return JSON.parse(JSON.stringify(v));
}

function isCanvasDirty() {
  if (!state.savedConfig || !state.draftConfig) return false;
  return (
    JSON.stringify(state.savedConfig.pages) !== JSON.stringify(state.draftConfig.pages) ||
    JSON.stringify(state.savedConfig.thresholds) !== JSON.stringify(state.draftConfig.thresholds) ||
    JSON.stringify(state.savedConfig.actions) !== JSON.stringify(state.draftConfig.actions)
  );
}

function isActionsDirty() {
  if (!state.savedConfig || !state.draftConfig) return false;
  return JSON.stringify(state.savedConfig.actions) !== JSON.stringify(state.draftConfig.actions);
}

function toast(msg, isError = false) {
  if (!el.toast) return;
  if (el.toastText) {
    el.toastText.textContent = msg;
  } else {
    el.toast.textContent = msg;
  }
  el.toast.classList.toggle("error", Boolean(isError));
  el.toast.hidden = !msg;
  clearTimeout(toastTimer);
  if (msg) {
    toastTimer = setTimeout(() => {
      el.toast.hidden = true;
      el.toast.classList.remove("error");
    }, 3200);
  }
}

function applyTheme(pref) {
  const id = normalizeThemeId(pref);
  state.themePref = id;
  localStorage.setItem("ondee_theme", id);
  document.documentElement.dataset.theme = id;
  const def = getThemeDef(id);
  if (el.themePillDot) {
    el.themePillDot.style.background = def.swatchAccent;
  }
  if (el.themePillLabel) {
    el.themePillLabel.textContent = `${def.french} · ${t(`theme.${id}.name`)}`;
  }
  renderThemePopover();
}

function renderThemePopover() {
  if (!el.themePopover) return;
  el.themePopover.innerHTML = THEMES.map(
    (item) => `
      <button type="button" class="theme-pop-item ${item.id === state.themePref ? "active" : ""}" data-pick-theme="${item.id}" role="menuitemradio" aria-checked="${item.id === state.themePref}">
        <span class="theme-pop-chip" style="background:${item.swatchBg};border-color:${item.swatchRim}">
          <span class="theme-pop-accent" style="background:${item.swatchAccent}"></span>
        </span>
        <span class="theme-pop-meta">
          <strong>${item.french}</strong>
          <span class="theme-pop-sub">${t(`theme.${item.id}.name`)}</span>
        </span>
        ${item.id === state.themePref ? '<span class="theme-pop-check">✓</span>' : ""}
      </button>`,
  ).join("");
  el.themePopover.querySelectorAll("[data-pick-theme]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const next = normalizeThemeId(btn.dataset.pickTheme);
      closeThemePopover();
      applyTheme(next);
      if (state.draftConfig) {
        state.draftConfig.ui = { ...(state.draftConfig.ui || {}), theme: next };
      }
      if (state.savedConfig) {
        const toSave = deepClone(state.savedConfig);
        toSave.ui = { ...(toSave.ui || {}), lang: getLang(), theme: next };
        await saveDraftConfig(toSave);
      } else {
        renderActivePage();
      }
    });
  });
}

function closeThemePopover() {
  if (!el.themePopover) return;
  el.themePopover.hidden = true;
  el.themePillBtn?.setAttribute("aria-expanded", "false");
}

function renderUpdateBanner() {
  const info = state.uiState.updateInfo;
  if (!el.updateBanner || state.uiState.updateDismissed || !info) {
    if (el.updateBanner) el.updateBanner.hidden = true;
    return;
  }
  const msgs = [];
  if (info.update_available && info.latest_version) {
    msgs.push(
      t("update.serverBanner", {
        latest: info.latest_version,
        current: info.current_version || "",
      }),
    );
  }
  if (info.android_outdated) {
    msgs.push(t("update.androidLagBanner"));
  }
  if (msgs.length === 0) {
    el.updateBanner.hidden = true;
    return;
  }
  el.updateBannerText.textContent = msgs.join(" · ");
  if (el.updateBannerLink && info.release_url) {
    el.updateBannerLink.href = info.release_url;
  }
  el.updateBanner.hidden = false;
}

async function runUpdateCheck(force = false) {
  try {
    const info = await api.checkUpdates(force);
    state.uiState.updateInfo = info;
    if (force) state.uiState.updateDismissed = false;
    renderUpdateBanner();
    if (state.route === "settings") renderActivePage();
    if (force) {
      if (info.error) {
        toast(info.error, true);
      } else if (info.update_available) {
        toast(
          t("update.serverBanner", { latest: info.latest_version, current: info.current_version }),
        );
      } else {
        toast(t("update.upToDate"));
      }
    }
  } catch (err) {
    if (force) toast(err.message, true);
  }
}

function translateStaticChrome() {
  document.title = t("app.title");
  document.querySelectorAll("[data-i18n]").forEach((node) => {
    node.textContent = t(node.dataset.i18n);
  });
  el.langToggle.textContent = getLang() === "zh" ? "EN" : "中文";
  el.pageTitle.textContent = t(`nav.${state.route}`);
  applyTheme(state.themePref);
  renderUpdateBanner();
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
  if (el.navSources) {
    const feedCount = state.pushItems.length + state.unreadNotifications;
    el.navSources.hidden = feedCount === 0;
    el.navSources.textContent = String(feedCount);
  }
  if (el.navCanvasDirty) el.navCanvasDirty.hidden = !isCanvasDirty();
  if (el.navActionsDirty) el.navActionsDirty.hidden = !isActionsDirty();

  document.querySelectorAll(".nav-item").forEach((a) => {
    a.classList.toggle("active", a.dataset.route === state.route);
  });
}

function reconcilePreviewStream() {
  const needPreview = (state.route === "overview" || state.route === "canvas") && !document.hidden;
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
      } else if (state.route === "canvas") {
        patchCanvasPreview(el.workspace, buildCanvasCtx());
      }
    });
  } else if (!needPreview && previewES) {
    previewES.close();
    previewES = null;
  }
}

function routeFromHash() {
  const rawHash = (location.hash || "#/overview").replace(/^#\/?/, "");
  const [rawRoute, qs] = rawHash.split("?");
  const params = qs ? new URLSearchParams(qs) : null;
  const tab = params?.get("tab") || "";

  if (rawRoute === "home" || rawRoute === "monitor") return "canvas";
  if (rawRoute === "launcher") return "actions";
  if (rawRoute === "push") {
    state.uiState.sourcesTab = "push";
    return "sources";
  }
  if (rawRoute === "integrations") {
    if (tab === "push" || tab === "notifications") {
      state.uiState.sourcesTab = tab;
      return "sources";
    }
    return "actions";
  }
  if (rawRoute === "sources" && ["weather", "media", "push", "notifications"].includes(tab)) {
    state.uiState.sourcesTab = tab;
  }
  if (rawRoute === "settings") {
    if (tab === "weather") {
      state.uiState.sourcesTab = "weather";
      return "sources";
    }
    if (tab === "standby") return "appearance";
    if (["general", "sensors", "logs"].includes(tab)) {
      state.uiState.settingsTab = tab;
    }
  }
  return ROUTES.includes(rawRoute) ? rawRoute : "overview";
}

function navigate(route, opts = {}) {
  if (route === "integrations") {
    if (opts.tab === "push" || opts.tab === "notifications") {
      route = "sources";
    } else {
      route = "actions";
    }
  }
  if (!ROUTES.includes(route)) route = "overview";
  if (route === "sources" && opts.tab) {
    state.uiState.sourcesTab = opts.tab;
  }
  if (route === "settings" && opts.tab) {
    state.uiState.settingsTab = opts.tab;
  }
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
    const [status, cfg, pending, devices, pushItems, notifData] = await Promise.all([
      api.status(),
      api.getConfig(),
      api.pairing(),
      api.devices(),
      api.listPush(),
      api.listNotifications().catch(() => ({ notifications: [], unread_count: 0 })),
    ]);
    const hadDirty = isCanvasDirty() || isActionsDirty();
    state.status = status;
    state.savedConfig = deepClone(cfg);
    if (!state.draftConfig || !preserveDraft || !hadDirty) {
      state.draftConfig = deepClone(cfg);
    }
    state.pending = pending || [];
    state.devices = devices || [];
    state.pushItems = pushItems || [];
    state.notifications = notifData?.notifications || [];
    state.unreadNotifications = notifData?.unread_count || 0;

    if (!localStorage.getItem("ondee_lang") && cfg.ui?.lang) {
      setLang(cfg.ui.lang);
    }
    if (cfg.ui?.theme) {
      applyTheme(cfg.ui.theme);
    }
    if (state.draftConfig) {
      state.draftConfig.ui = {
        ...(state.draftConfig.ui || {}),
        lang: getLang(),
        theme: state.themePref,
      };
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
    if (state.status) state.status.migrated_from_legacy = false;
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

function buildCanvasCtx() {
  return {
    draft: state.draftConfig,
    dirty: isCanvasDirty(),
    preview: state.preview,
    pushItems: state.pushItems,
    notifications: state.notifications,
    unreadNotifications: state.unreadNotifications,
    status: state.status,
    uiState: state.uiState,
    navigate,
    toast,
    rerender: renderActivePage,
    onRefresh: () => refreshServerState(true),
    onMutate: (fn) => {
      fn(state.draftConfig);
      updateSidebarChrome();
      renderActivePage();
    },
    onSave: () => saveDraftConfig(state.draftConfig),
    onRevert: () => {
      state.draftConfig.pages = deepClone(state.savedConfig.pages);
      state.draftConfig.thresholds = deepClone(state.savedConfig.thresholds);
      state.draftConfig.actions = deepClone(state.savedConfig.actions);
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
    case "canvas":
      renderCanvas(el.workspace, buildCanvasCtx());
      break;
    case "appearance":
      renderAppearance(el.workspace, {
        draft: state.draftConfig,
        currentTheme: state.themePref,
        onThemeChange: (theme) => {
          const id = normalizeThemeId(theme);
          applyTheme(id);
          state.draftConfig.ui = { ...(state.draftConfig.ui || {}), theme: id };
          renderActivePage();
        },
        onPanelThemeChange: (panelTheme) => {
          const val = panelTheme ? normalizeThemeId(panelTheme) : "";
          state.draftConfig.ui = { ...(state.draftConfig.ui || {}), panel_theme: val };
          renderActivePage();
        },
        onSaveTheme: async ({ theme, panel_theme }) => {
          const next = deepClone(state.savedConfig);
          const normTheme = normalizeThemeId(theme);
          const normPanel = panel_theme ? normalizeThemeId(panel_theme) : "";
          next.ui = {
            ...(next.ui || {}),
            lang: getLang(),
            theme: normTheme,
            panel_theme: normPanel,
          };
          applyTheme(normTheme);
          await saveDraftConfig(next);
        },
        onSaveStandby: async (standby) => {
          const next = deepClone(state.savedConfig);
          next.standby = standby;
          await saveDraftConfig(next);
        },
      });
      break;
    case "actions":
      renderLauncher(el.workspace, {
        draft: state.draftConfig,
        dirty: isActionsDirty() || isCanvasDirty(),
        status: state.status,
        uiState: state.uiState,
        toast,
        rerender: renderActivePage,
        onRefresh: () => refreshServerState(true),
        onMutate: (fn) => {
          fn(state.draftConfig);
          updateSidebarChrome();
          renderActivePage();
        },
        onSave: () => saveDraftConfig(state.draftConfig),
        onRevert: () => {
          state.draftConfig.actions = deepClone(state.savedConfig.actions);
          state.draftConfig.pages = deepClone(state.savedConfig.pages);
          updateSidebarChrome();
          renderActivePage();
        },
      });
      break;
    case "sources":
      renderSources(el.workspace, {
        draft: state.draftConfig,
        pushItems: state.pushItems,
        notifications: state.notifications,
        unreadNotifications: state.unreadNotifications,
        status: state.status,
        uiState: state.uiState,
        toast,
        rerender: renderActivePage,
        onRefresh: () => refreshServerState(true),
        onSaveWeather: async (weather) => {
          const next = deepClone(state.savedConfig);
          next.weather = weather;
          await saveDraftConfig(next);
        },
        onSaveMedia: async (media) => {
          const next = deepClone(state.savedConfig);
          next.media = { ...(next.media || {}), lyrics_enabled: Boolean(media.lyrics_enabled) };
          await saveDraftConfig(next);
        },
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
        currentLang: getLang(),
        onRefresh: () => refreshServerState(false),
        onCheckUpdates: () => runUpdateCheck(true),
        toast,
        rerender: renderActivePage,
        onLangChange: (lang) => {
          setLang(lang);
          state.draftConfig.ui = { ...(state.draftConfig.ui || {}), lang };
          translateStaticChrome();
          renderActivePage();
        },
        onSaveGeneral: async ({ host_name, interval_ms, ping_target, lhm_url, lang }) => {
          const next = deepClone(state.savedConfig);
          next.host_name = host_name;
          next.interval_ms = interval_ms;
          if (ping_target !== undefined) next.ping_target = ping_target;
          next.windows = { ...(next.windows || {}), lhm_url };
          next.ui = { ...(next.ui || {}), lang, theme: state.themePref };
          setLang(lang);
          await saveDraftConfig(next);
          await loadDiagnosticsAndLogs();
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
initGlassSelectObserver();
initGlassOpticalEffects();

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

el.themePillBtn?.addEventListener("click", (e) => {
  e.stopPropagation();
  const nextOpen = el.themePopover.hidden;
  el.themePopover.hidden = !nextOpen;
  el.themePillBtn.setAttribute("aria-expanded", String(nextOpen));
});

document.addEventListener("click", (e) => {
  if (el.themePickerWrap && !el.themePickerWrap.contains(e.target)) {
    closeThemePopover();
  }
});

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") closeThemePopover();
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

el.updateBannerClose?.addEventListener("click", () => {
  state.uiState.updateDismissed = true;
  renderUpdateBanner();
});

window.addEventListener("hashchange", () => navigate(routeFromHash()));
document.addEventListener("visibilitychange", reconcilePreviewStream);

state.route = routeFromHash();
translateStaticChrome();
reconcilePreviewStream();
initEventsSSE();
refreshServerState(false);
runUpdateCheck(false);
if (state.route === "settings") {
  loadDiagnosticsAndLogs();
}
