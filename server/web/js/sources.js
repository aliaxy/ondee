import { api } from "./api.js";
import { t } from "./i18n.js";
import { renderNotifications } from "./notifications.js";
import { renderPush } from "./push.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

export function renderSources(root, ctx) {
  const {
    draft,
    uiState,
    pushItems = [],
    notifications = [],
    unreadNotifications = 0,
    onSaveWeather,
    onSaveMedia,
    toast,
    rerender,
  } = ctx;

  const validTabs = ["weather", "media", "push", "notifications"];
  const tab = validTabs.includes(uiState.sourcesTab) ? uiState.sourcesTab : "weather";
  uiState.sourcesTab = tab;

  const pushCount = pushItems.length;
  const notifCount = notifications.length;
  const notifBadge = unreadNotifications > 0 ? `${unreadNotifications}/${notifCount}` : notifCount;

  root.innerHTML = `
    <div class="sub-tabs" role="tablist">
      <button type="button" class="sub-tab ${tab === "weather" ? "active" : ""}" data-src-tab="weather">${esc(t("sources.tab.weather"))}</button>
      <button type="button" class="sub-tab ${tab === "media" ? "active" : ""}" data-src-tab="media">${esc(t("sources.tab.media"))}</button>
      <button type="button" class="sub-tab ${tab === "push" ? "active" : ""}" data-src-tab="push">
        ${esc(t("sources.tab.push"))} <span class="mono" style="opacity:.72">(${pushCount})</span>
      </button>
      <button type="button" class="sub-tab ${tab === "notifications" ? "active" : ""}" data-src-tab="notifications">
        ${esc(t("sources.tab.notifications"))} <span class="mono" style="opacity:.72">(${notifBadge})</span>
      </button>
    </div>
    <div id="src-tab-body" class="stack" style="gap:16px"></div>
  `;

  root.querySelectorAll("[data-src-tab]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.sourcesTab = btn.dataset.srcTab;
      rerender();
    });
  });

  const body = root.querySelector("#src-tab-body");
  if (tab === "push") {
    renderPush(body, ctx);
    return;
  }
  if (tab === "notifications") {
    renderNotifications(body, ctx);
    return;
  }
  if (tab === "media") {
    const lyricsEnabled = draft.media?.lyrics_enabled !== false;
    body.innerHTML = `
      <section class="card stack" style="gap:14px">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("sources.mediaTitle"))}</h2>
            <p class="hint">${esc(t("sources.mediaHint"))}</p>
          </div>
          <div class="btn-group">
            <button type="button" class="btn small" id="md-open-dir">${esc(t("settings.openConfigDir"))}</button>
            <button type="button" class="btn small primary" id="md-save">${esc(t("common.save"))}</button>
          </div>
        </div>
        <label class="switch-inline" style="color:var(--text);font-weight:550">
          <input type="checkbox" id="md-lyrics-enabled" ${lyricsEnabled ? "checked" : ""} />
          <span>${esc(t("settings.lyricsEnabled"))}</span>
        </label>
        <div class="list-row" style="padding:10px 12px">
          <div class="stack" style="gap:4px">
            <strong style="font-size:13px">${esc(t("sources.mediaPlayersTitle"))}</strong>
            <span class="hint" style="margin:0">${esc(t("sources.mediaPlayersHint"))}</span>
          </div>
        </div>
      </section>
    `;
    body.querySelector("#md-open-dir")?.addEventListener("click", async () => {
      try {
        await api.openDir("config");
      } catch (err) {
        toast(err.message, true);
      }
    });
    body.querySelector("#md-save")?.addEventListener("click", () => {
      const enabled = Boolean(body.querySelector("#md-lyrics-enabled")?.checked);
      onSaveMedia?.({ lyrics_enabled: enabled });
    });
    return;
  }

  // Weather Source Tab
  const wx = draft.weather || {
    enabled: false,
    city: "",
    lat: 0,
    lon: 0,
    unit: "c",
    interval_min: 20,
  };
  const geoResults = uiState.weatherGeoResults || [];
  const geoHTML =
    geoResults.length > 0
      ? `<div class="geo-results">
          ${geoResults
            .map(
              (g, i) => `
            <button type="button" class="geo-item" data-geo-idx="${i}">
              <strong>${esc(g.name)}</strong>
              <span class="muted">${esc([g.admin1, g.country].filter(Boolean).join(", "))}</span>
              <span class="mono muted">${esc(g.lat)}, ${esc(g.lon)}</span>
            </button>`,
            )
            .join("")}
        </div>`
      : "";

  body.innerHTML = `
    <section class="card stack" style="gap:12px">
      <div class="card-head" style="margin-bottom:0">
        <div>
          <h2>${esc(t("weather.title"))}</h2>
          <p class="hint">${esc(t("weather.hint"))}</p>
        </div>
        <div class="btn-group">
          <button type="button" class="btn small" id="wx-test">${esc(t("weather.testFetch"))}</button>
          <button type="button" class="btn small primary" id="wx-save">${esc(t("common.save"))}</button>
        </div>
      </div>
      <label class="switch-inline" style="color:var(--text);font-weight:550">
        <input type="checkbox" id="wx-enabled" ${wx.enabled ? "checked" : ""} />
        <span>${esc(t("weather.enabled"))}</span>
      </label>
      <div class="stack ${wx.enabled ? "" : "form-group-muted"}" id="wx-fields" style="gap:12px">
        <div class="field">
          <span>${esc(t("weather.searchLabel"))}</span>
          <div class="btn-group" style="width:100%">
            <input type="text" id="wx-search-q" value="${esc(uiState.weatherSearchQ || "")}" placeholder="${esc(t("weather.searchPlaceholder"))}" style="flex:1;min-width:200px" ${wx.enabled ? "" : "disabled"} />
            <button type="button" class="btn small" id="wx-search-btn" ${wx.enabled ? "" : "disabled"}>${esc(t("weather.searchBtn"))}</button>
          </div>
        </div>
        ${geoHTML}
        <div class="grid-2">
          <label class="field">
            <span>${esc(t("weather.city"))}</span>
            <input type="text" id="wx-city" value="${esc(wx.city || "")}" maxlength="64" ${wx.enabled ? "" : "disabled"} />
          </label>
          <label class="field">
            <span>${esc(t("weather.unit"))}</span>
            <select id="wx-unit" ${wx.enabled ? "" : "disabled"}>
              <option value="c" ${(wx.unit || "c") === "c" ? "selected" : ""}>°C (Celsius)</option>
              <option value="f" ${wx.unit === "f" ? "selected" : ""}>°F (Fahrenheit)</option>
            </select>
          </label>
          <label class="field">
            <span>${esc(t("weather.lat"))}</span>
            <input type="number" id="wx-lat" step="0.0001" min="-90" max="90" value="${esc(wx.lat ?? 0)}" ${wx.enabled ? "" : "disabled"} />
          </label>
          <label class="field">
            <span>${esc(t("weather.lon"))}</span>
            <input type="number" id="wx-lon" step="0.0001" min="-180" max="180" value="${esc(wx.lon ?? 0)}" ${wx.enabled ? "" : "disabled"} />
          </label>
          <label class="field">
            <span>${esc(t("weather.interval"))}</span>
            <input type="number" id="wx-interval" min="15" max="60" value="${esc(wx.interval_min ?? 20)}" ${wx.enabled ? "" : "disabled"} />
          </label>
        </div>
      </div>
    </section>
  `;

  body.querySelector("#wx-enabled")?.addEventListener("change", (e) => {
    const on = e.target.checked;
    const wrap = body.querySelector("#wx-fields");
    wrap?.classList.toggle("form-group-muted", !on);
    wrap?.querySelectorAll("input, select, button").forEach((ctrl) => {
      ctrl.disabled = !on;
    });
  });

  const readWeatherForm = () => ({
    enabled: Boolean(body.querySelector("#wx-enabled")?.checked),
    city: body.querySelector("#wx-city")?.value.trim() || "",
    lat: Number(body.querySelector("#wx-lat")?.value) || 0,
    lon: Number(body.querySelector("#wx-lon")?.value) || 0,
    unit: body.querySelector("#wx-unit")?.value || "c",
    interval_min: Number(body.querySelector("#wx-interval")?.value) || 20,
  });

  const runWeatherSearch = async () => {
    const q = body.querySelector("#wx-search-q")?.value.trim() || "";
    uiState.weatherSearchQ = q;
    if (!q) return;
    try {
      uiState.weatherGeoResults = await api.searchWeather(q, draft.ui?.lang || "zh");
      rerender();
    } catch (err) {
      toast(err.message, true);
    }
  };

  body.querySelector("#wx-search-btn")?.addEventListener("click", runWeatherSearch);
  body.querySelector("#wx-search-q")?.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      runWeatherSearch();
    }
  });

  body.querySelectorAll("[data-geo-idx]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const g = (uiState.weatherGeoResults || [])[Number(btn.dataset.geoIdx)];
      if (!g) return;
      draft.weather = {
        ...(draft.weather || {}),
        ...readWeatherForm(),
        city: g.name,
        lat: g.lat,
        lon: g.lon,
      };
      uiState.weatherGeoResults = [];
      rerender();
    });
  });

  body.querySelector("#wx-test")?.addEventListener("click", async () => {
    const form = readWeatherForm();
    try {
      const info = await api.refreshWeather({
        lat: form.lat,
        lon: form.lon,
        unit: form.unit,
        city: form.city,
      });
      toast(
        t("weather.testOk", {
          temp: info.temp,
          unit: (info.unit || "c").toUpperCase(),
          cond: info.condition || "",
        }),
      );
    } catch (err) {
      toast(err.message, true);
    }
  });

  body.querySelector("#wx-save")?.addEventListener("click", () => {
    onSaveWeather?.(readWeatherForm());
  });
}
