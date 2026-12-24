import { api } from "./api.js";
import { t } from "./i18n.js";
import { downloadExportBundle, openImportModal } from "./import-modal.js";
import { NIGHT_THEME_IDS, normalizeThemeId, THEMES } from "./themes.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

export function renderSettings(root, ctx) {
  const {
    draft,
    status,
    uiState,
    currentLang,
    currentTheme,
    onSaveGeneral,
    onSaveWeather,
    onSaveStandby,
    onThemeChange,
    onPanelThemeChange,
    onLangChange,
    onRefresh,
    onCheckUpdates,
    toast,
    rerender,
  } = ctx;
  const activeLang = currentLang || draft.ui?.lang || "zh";
  const activeTheme = normalizeThemeId(currentTheme || draft.ui?.theme || "lueur");
  const panelThemeRaw = draft.ui?.panel_theme || "";
  const syncTheme = !panelThemeRaw;
  const activePanelTheme = panelThemeRaw ? normalizeThemeId(panelThemeRaw) : activeTheme;
  const tab = uiState.settingsTab || "general";
  const diag = uiState.diagnostics || null;
  const logsData = uiState.logsData || null;
  const logLines = uiState.logLines || 200;

  const tabsHTML = `
    <div class="sub-tabs" role="tablist">
      ${["general", "weather", "standby", "sensors", "logs"]
        .map(
          (id) =>
            `<button type="button" class="sub-tab ${tab === id ? "active" : ""}" data-st-tab="${id}">${esc(t(`settings.tab.${id}`))}</button>`,
        )
        .join("")}
    </div>`;

  let bodyHTML = "";
  if (tab === "general") {
    bodyHTML = `
      <section class="card stack">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("settings.general"))}</h2>
          <button type="button" class="btn small primary" id="st-save">${esc(t("common.save"))}</button>
        </div>
        <div class="grid-2">
          <label class="field">
            <span>${esc(t("settings.hostName"))}</span>
            <input type="text" id="st-hostname" value="${esc(draft.host_name || "")}" maxlength="64" />
          </label>
          <label class="field">
            <span>${esc(t("settings.interval"))}</span>
            <input type="number" id="st-interval" min="250" max="10000" step="50" value="${esc(draft.interval_ms ?? 1000)}" />
          </label>
          <label class="field" style="grid-column:1 / -1">
            <span>${esc(t("settings.pingTarget"))}</span>
            <input type="text" id="st-ping-target" value="${esc(draft.ping_target || "")}" placeholder="223.5.5.5:53" maxlength="64" />
          </label>
          <label class="field">
            <span>${esc(t("settings.lang"))}</span>
            <select id="st-lang">
              <option value="zh" ${activeLang === "zh" ? "selected" : ""}>简体中文</option>
              <option value="en" ${activeLang === "en" ? "selected" : ""}>English</option>
            </select>
          </label>
          <label class="switch-inline" style="align-self:end;margin-bottom:8px;color:var(--text);font-weight:550">
            <input type="checkbox" id="st-lyrics-enabled" ${draft.media?.lyrics_enabled !== false ? "checked" : ""} />
            <span>${esc(t("settings.lyricsEnabled"))}</span>
          </label>
        </div>
      </section>

      <section class="card stack" style="gap:14px">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("settings.themeGallery"))}</h2>
            <p class="hint">${esc(t("settings.themeGalleryHint"))}</p>
          </div>
          <label class="switch-inline" style="color:var(--text);font-weight:550">
            <input type="checkbox" id="st-sync-panel-theme" ${syncTheme ? "checked" : ""} />
            <span>${esc(t("settings.syncPanelTheme"))}</span>
          </label>
        </div>

        <div class="theme-gallery" id="st-theme-gallery">
          ${THEMES.map(
            (th) => `
            <button type="button" class="theme-swatch-card ${activeTheme === th.id ? "active" : ""}" data-select-theme="${th.id}">
              <div class="theme-swatch-preview" style="background:${th.swatchBg}">
                <div class="theme-swatch-pane" style="background:${th.swatchGlass};border-color:${th.swatchRim}">
                  <span class="theme-swatch-bar" style="background:${th.swatchAccent}"></span>
                  <span class="theme-swatch-lines">
                    <i style="background:${th.swatchText};opacity:0.82"></i>
                    <i style="background:${th.swatchText};opacity:0.34;width:62%"></i>
                  </span>
                </div>
                <span class="theme-swatch-mode ${th.isLight ? "light" : "dark"}">${esc(t(th.isLight ? "theme.badge.light" : th.id === "serein" ? "theme.badge.oled" : "theme.badge.dark"))}</span>
              </div>
              <div class="theme-swatch-meta">
                <div class="theme-swatch-title">
                  <strong>${esc(th.french)}</strong>
                  <span class="theme-swatch-sub">${esc(t(`theme.${th.id}.name`))}</span>
                </div>
                <div class="theme-swatch-caption">${esc(t(`theme.${th.id}.caption`))}</div>
              </div>
            </button>`,
          ).join("")}
        </div>

        ${
          !syncTheme
            ? `<div class="panel-theme-row">
                <label class="field" style="max-width:340px">
                  <span>${esc(t("settings.panelTheme"))}</span>
                  <select id="st-panel-theme">
                    ${THEMES.map(
                      (th) =>
                        `<option value="${th.id}" ${activePanelTheme === th.id ? "selected" : ""}>${esc(th.french)} · ${esc(t(`theme.${th.id}.name`))}</option>`,
                    ).join("")}
                  </select>
                </label>
                <p class="hint" style="align-self:end;margin-bottom:6px">${esc(t("settings.panelThemeHint"))}</p>
              </div>`
            : ""
        }
      </section>

      <section class="card stack" style="gap:10px">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("bundle.sectionTitle"))}</h2>
            <p class="hint">${esc(t("bundle.sectionHint"))}</p>
          </div>
          <div class="btn-group">
            <button type="button" class="btn small" id="st-export-full">${esc(t("bundle.exportFull"))}</button>
            <button type="button" class="btn small primary" id="st-import-bundle">${esc(t("bundle.importBtn"))}</button>
          </div>
        </div>
      </section>

      <section class="card stack" style="gap:10px">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("settings.desktopTools"))}</h2>
            <p class="hint">${esc(t("settings.desktopToolsHint"))}</p>
          </div>
          <div class="btn-group">
            <button type="button" class="btn small" id="st-open-config-dir">${esc(t("settings.openConfigDir"))}</button>
            <button type="button" class="btn small" id="st-open-logs-dir">${esc(t("settings.openLogsDir"))}</button>
            <button type="button" class="btn small primary" id="st-check-updates">${esc(t("update.checkNow"))}</button>
          </div>
        </div>
        ${
          uiState.updateInfo
            ? `<div class="hint mono" style="margin:0">${esc(
                uiState.updateInfo.update_available
                  ? t("update.serverBanner", {
                      latest: uiState.updateInfo.latest_version,
                      current: uiState.updateInfo.current_version,
                    })
                  : `${t("update.upToDate")} (${uiState.updateInfo.current_version || status?.version || ""})`,
              )}${uiState.updateInfo.android_outdated ? ` · ${t("update.androidLagBanner")}` : ""}</div>`
            : ""
        }
      </section>`;
  } else if (tab === "weather") {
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
    bodyHTML = `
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
        <div class="field">
          <span>${esc(t("weather.searchLabel"))}</span>
          <div class="btn-group" style="width:100%">
            <input type="text" id="wx-search-q" value="${esc(uiState.weatherSearchQ || "")}" placeholder="${esc(t("weather.searchPlaceholder"))}" style="flex:1;min-width:200px" />
            <button type="button" class="btn small" id="wx-search-btn">${esc(t("weather.searchBtn"))}</button>
          </div>
        </div>
        ${geoHTML}
        <div class="grid-2">
          <label class="field">
            <span>${esc(t("weather.city"))}</span>
            <input type="text" id="wx-city" value="${esc(wx.city || "")}" maxlength="64" />
          </label>
          <label class="field">
            <span>${esc(t("weather.unit"))}</span>
            <select id="wx-unit">
              <option value="c" ${(wx.unit || "c") === "c" ? "selected" : ""}>°C (Celsius)</option>
              <option value="f" ${wx.unit === "f" ? "selected" : ""}>°F (Fahrenheit)</option>
            </select>
          </label>
          <label class="field">
            <span>${esc(t("weather.lat"))}</span>
            <input type="number" id="wx-lat" step="0.0001" min="-90" max="90" value="${esc(wx.lat ?? 0)}" />
          </label>
          <label class="field">
            <span>${esc(t("weather.lon"))}</span>
            <input type="number" id="wx-lon" step="0.0001" min="-180" max="180" value="${esc(wx.lon ?? 0)}" />
          </label>
          <label class="field">
            <span>${esc(t("weather.interval"))}</span>
            <input type="number" id="wx-interval" min="15" max="60" value="${esc(wx.interval_min ?? 20)}" />
          </label>
        </div>
      </section>`;
  } else if (tab === "standby") {
    const sb = draft.standby || {
      style: "minimal",
      night: { enabled: false, start: "23:00", end: "07:00", mode: "dim", brightness: 5 },
    };
    const night = sb.night || {
      enabled: false,
      start: "23:00",
      end: "07:00",
      mode: "dim",
      brightness: 5,
    };
    const bright = night.brightness ?? 5;
    bodyHTML = `
      <section class="card stack" style="gap:12px">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("standby.title"))}</h2>
            <p class="hint">${esc(t("standby.hint"))}</p>
          </div>
          <button type="button" class="btn small primary" id="sb-save">${esc(t("common.savePush"))}</button>
        </div>
        <div>
          <div class="kpi-label" style="margin-bottom:6px">${esc(t("standby.style"))}</div>
          <div class="seg-control" id="sb-style-seg">
            ${["minimal", "flip", "info"]
              .map(
                (st) =>
                  `<button type="button" class="seg-btn ${(sb.style || "minimal") === st ? "active" : ""}" data-sb-style="${st}">${esc(t(`standby.style.${st}`))}</button>`,
              )
              .join("")}
          </div>
        </div>
        <label class="switch-inline" style="color:var(--text);font-weight:550">
          <input type="checkbox" id="sb-night-enabled" ${night.enabled ? "checked" : ""} />
          <span>${esc(t("standby.nightEnabled"))}</span>
        </label>
        <div class="grid-2">
          <label class="field">
            <span>${esc(t("standby.nightStart"))}</span>
            <input type="time" id="sb-night-start" value="${esc(night.start || "23:00")}" />
          </label>
          <label class="field">
            <span>${esc(t("standby.nightEnd"))}</span>
            <input type="time" id="sb-night-end" value="${esc(night.end || "07:00")}" />
          </label>
          <label class="field">
            <span>${esc(t("standby.nightMode"))}</span>
            <select id="sb-night-mode">
              <option value="dim" ${(night.mode || "dim") === "dim" ? "selected" : ""}>${esc(t("standby.mode.dim"))}</option>
              <option value="sleep" ${night.mode === "sleep" ? "selected" : ""}>${esc(t("standby.mode.sleep"))}</option>
            </select>
          </label>
          <label class="field">
            <span>${esc(t("standby.brightness"))}: <strong class="mono" id="sb-bright-lbl">${esc(bright)}%</strong></span>
            <input type="range" id="sb-night-bright" min="1" max="100" value="${esc(bright)}" />
          </label>
          <label class="field" style="grid-column:1 / -1">
            <span>${esc(t("standby.nightTheme"))}</span>
            <select id="sb-night-theme">
              <option value="" ${!night.theme ? "selected" : ""}>${esc(t("standby.nightTheme.unchanged"))}</option>
              ${NIGHT_THEME_IDS.map((tid) => {
                const th = THEMES.find((item) => item.id === tid);
                const rec = tid === "serein" ? ` (${t("common.recommended")})` : "";
                return `<option value="${tid}" ${night.theme === tid ? "selected" : ""}>${esc(th.french)} · ${esc(t(`theme.${tid}.name`))}${esc(rec)}</option>`;
              }).join("")}
            </select>
          </label>
        </div>
      </section>`;
  } else if (tab === "sensors") {
    const sources = diag?.sources || [];
    const sourceRowsHTML =
      sources.length === 0
        ? `<tr><td colspan="4" class="muted">—</td></tr>`
        : sources
            .map(
              (s) => `
            <tr>
              <td class="mono" style="font-weight:600">${esc(s.key)}</td>
              <td class="mono">${esc(s.source)}</td>
              <td><span class="badge ${s.available ? "ok" : ""}">${esc(t(s.available ? "common.available" : "common.unavailable"))}</span></td>
              <td class="muted mono" style="font-size:12px">${esc(s.detail || "—")}</td>
            </tr>`,
            )
            .join("");
    const lhmVal = draft.windows?.lhm_url || "";
    bodyHTML = `
      <section class="card stack">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("settings.sensors"))}</h2>
            <p class="hint">${esc(t("settings.sensorsHint"))}</p>
          </div>
          <div class="btn-group">
            <button type="button" class="btn small" id="st-refresh-diag">${esc(t("common.refresh"))}</button>
            <button type="button" class="btn small" id="st-copy-diag">${esc(t("settings.copyDiag"))}</button>
          </div>
        </div>

        <div style="overflow-x:auto">
          <table class="diag-table">
            <thead>
              <tr>
                <th>${esc(t("settings.col.domain"))}</th>
                <th>${esc(t("settings.col.source"))}</th>
                <th>${esc(t("settings.col.status"))}</th>
                <th>${esc(t("settings.col.detail"))}</th>
              </tr>
            </thead>
            <tbody>${sourceRowsHTML}</tbody>
          </table>
        </div>

        <div class="field" style="margin-top:6px">
          <span>${esc(t("settings.hotkeyPerm"))}</span>
          <div class="list-row" style="padding:8px 12px">
            <div class="row-main">
              <span class="badge ${diag?.accessibility_granted ? "ok" : "warn"}">${esc(t(diag?.accessibility_granted ? "settings.hotkeyGranted" : "settings.hotkeyMissing"))}</span>
              <span class="hint" style="margin:0">${esc(diag?.accessibility_detail || "—")}</span>
            </div>
          </div>
        </div>

        <div class="field" style="margin-top:6px">
          <span>${esc(t("settings.lhmLabel"))}</span>
          <div class="btn-group" style="width:100%">
            <input type="text" id="st-lhm-url" value="${esc(lhmVal)}" placeholder="http://127.0.0.1:8085/data.json" style="flex:1;min-width:220px" />
            <button type="button" class="btn small" id="st-lhm-default">${esc(t("settings.lhmDefault"))}</button>
            <button type="button" class="btn small" id="st-lhm-off">${esc(t("settings.lhmDisable"))}</button>
            <button type="button" class="btn small primary" id="st-lhm-save">${esc(t("settings.lhmSave"))}</button>
          </div>
        </div>
      </section>`;
  } else {
    const logText =
      logsData?.lines && logsData.lines.length > 0
        ? logsData.lines.join("\n")
        : t("settings.logsEmpty");
    bodyHTML = `
      <section class="card stack" style="flex:1;min-height:0">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("settings.logs"))}</h2>
            <p class="hint mono">${esc(logsData?.path || diag?.log_path || "ondee.log")}</p>
          </div>
          <div class="btn-group">
            <select id="st-log-lines" style="background:var(--surface-2);border:1px solid var(--border);color:var(--text);border-radius:7px;padding:4px 8px;font-size:12px">
              ${[100, 200, 500].map((n) => `<option value="${n}" ${logLines === n ? "selected" : ""}>${n} lines</option>`).join("")}
            </select>
            <button type="button" class="btn small" id="st-refresh-logs">${esc(t("common.refresh"))}</button>
          </div>
        </div>
        <pre class="log-box mono" id="st-log-box">${esc(logText)}</pre>
      </section>`;
  }

  root.innerHTML = `${tabsHTML}${bodyHTML}`;

  const box = root.querySelector("#st-log-box");
  if (box) box.scrollTop = box.scrollHeight;

  const refreshDiag = async () => {
    try {
      uiState.diagnostics = await api.diagnostics();
      rerender();
    } catch (err) {
      toast(err.message, true);
    }
  };
  const refreshLogs = async () => {
    try {
      uiState.logsData = await api.logs(uiState.logLines || 200);
      rerender();
    } catch (err) {
      toast(err.message, true);
    }
  };

  root.querySelectorAll("[data-st-tab]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.settingsTab = btn.dataset.stTab;
      rerender();
      if (uiState.settingsTab === "sensors") refreshDiag();
      if (uiState.settingsTab === "logs") refreshLogs();
    });
  });

  root.querySelector("#st-lang")?.addEventListener("change", (e) => onLangChange(e.target.value));
  root.querySelectorAll("[data-select-theme]").forEach((btn) => {
    btn.addEventListener("click", () => onThemeChange(btn.dataset.selectTheme));
  });
  root.querySelector("#st-sync-panel-theme")?.addEventListener("change", (e) => {
    onPanelThemeChange?.(e.target.checked ? "" : activePanelTheme);
  });
  root.querySelector("#st-panel-theme")?.addEventListener("change", (e) => {
    onPanelThemeChange?.(e.target.value);
  });
  root.querySelector("#st-export-full")?.addEventListener("click", () => {
    downloadExportBundle({ mode: "full", toast });
  });
  root.querySelector("#st-import-bundle")?.addEventListener("click", () => {
    openImportModal({
      toast,
      onImported: () => onRefresh?.(),
    });
  });
  root.querySelector("#st-open-config-dir")?.addEventListener("click", async () => {
    try {
      await api.openDir("config");
    } catch (err) {
      toast(err.message, true);
    }
  });
  root.querySelector("#st-open-logs-dir")?.addEventListener("click", async () => {
    try {
      await api.openDir("logs");
    } catch (err) {
      toast(err.message, true);
    }
  });
  root.querySelector("#st-check-updates")?.addEventListener("click", () => {
    onCheckUpdates?.();
  });

  root.querySelector("#st-save")?.addEventListener("click", () => {
    const hostName = root.querySelector("#st-hostname")?.value.trim();
    const interval = Number(root.querySelector("#st-interval")?.value);
    const pingTarget = root.querySelector("#st-ping-target")?.value.trim() ?? "";
    const lang = root.querySelector("#st-lang")?.value || activeLang;
    const synced = Boolean(root.querySelector("#st-sync-panel-theme")?.checked ?? syncTheme);
    const panelTheme = synced
      ? ""
      : root.querySelector("#st-panel-theme")?.value || activePanelTheme;
    const lyricsEnabled = Boolean(root.querySelector("#st-lyrics-enabled")?.checked ?? true);
    onSaveGeneral({
      host_name: hostName,
      interval_ms: interval,
      ping_target: pingTarget,
      lhm_url: draft.windows?.lhm_url ?? "",
      lang,
      theme: activeTheme,
      panel_theme: panelTheme,
      lyrics_enabled: lyricsEnabled,
    });
  });

  root.querySelector("#st-lhm-default")?.addEventListener("click", () => {
    const inp = root.querySelector("#st-lhm-url");
    if (inp) inp.value = "";
  });
  root.querySelector("#st-lhm-off")?.addEventListener("click", () => {
    const inp = root.querySelector("#st-lhm-url");
    if (inp) inp.value = "off";
  });
  root.querySelector("#st-lhm-save")?.addEventListener("click", () => {
    const lhmURL = root.querySelector("#st-lhm-url")?.value.trim() ?? "";
    onSaveGeneral({
      host_name: draft.host_name,
      interval_ms: draft.interval_ms,
      ping_target: draft.ping_target ?? "",
      lhm_url: lhmURL,
      lang: activeLang,
      theme: activeTheme,
      panel_theme: panelThemeRaw,
    });
  });

  // Weather handlers
  const readWeatherForm = () => ({
    enabled: Boolean(root.querySelector("#wx-enabled")?.checked),
    city: root.querySelector("#wx-city")?.value.trim() || "",
    lat: Number(root.querySelector("#wx-lat")?.value) || 0,
    lon: Number(root.querySelector("#wx-lon")?.value) || 0,
    unit: root.querySelector("#wx-unit")?.value || "c",
    interval_min: Number(root.querySelector("#wx-interval")?.value) || 20,
  });

  root.querySelector("#wx-search-btn")?.addEventListener("click", async () => {
    const q = root.querySelector("#wx-search-q")?.value.trim() || "";
    uiState.weatherSearchQ = q;
    if (!q) return;
    try {
      uiState.weatherGeoResults = await api.searchWeather(q, draft.ui?.lang || "zh");
      rerender();
    } catch (err) {
      toast(err.message, true);
    }
  });

  root.querySelectorAll("[data-geo-idx]").forEach((btn) => {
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

  root.querySelector("#wx-test")?.addEventListener("click", async () => {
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

  root.querySelector("#wx-save")?.addEventListener("click", () => {
    onSaveWeather?.(readWeatherForm());
  });

  // Standby & Night Schedule handlers
  let selectedStandbyStyle = draft.standby?.style || "minimal";
  root.querySelectorAll("[data-sb-style]").forEach((btn) => {
    btn.addEventListener("click", () => {
      selectedStandbyStyle = btn.dataset.sbStyle;
      root.querySelectorAll("[data-sb-style]").forEach((b) => {
        b.classList.toggle("active", b.dataset.sbStyle === selectedStandbyStyle);
      });
    });
  });

  root.querySelector("#sb-night-bright")?.addEventListener("input", (e) => {
    const lbl = root.querySelector("#sb-bright-lbl");
    if (lbl) lbl.textContent = `${e.target.value}%`;
  });

  root.querySelector("#sb-save")?.addEventListener("click", () => {
    const start = root.querySelector("#sb-night-start")?.value || "23:00";
    const end = root.querySelector("#sb-night-end")?.value || "07:00";
    const mode = root.querySelector("#sb-night-mode")?.value || "dim";
    const brightness = Math.max(
      1,
      Math.min(100, Number(root.querySelector("#sb-night-bright")?.value) || 5),
    );
    const nightTheme = root.querySelector("#sb-night-theme")?.value || "";
    onSaveStandby?.({
      style: selectedStandbyStyle,
      night: {
        enabled: Boolean(root.querySelector("#sb-night-enabled")?.checked),
        start,
        end,
        mode,
        brightness,
        theme: nightTheme,
      },
    });
  });

  root.querySelector("#st-refresh-diag")?.addEventListener("click", refreshDiag);
  root.querySelector("#st-refresh-logs")?.addEventListener("click", refreshLogs);
  root.querySelector("#st-log-lines")?.addEventListener("change", (e) => {
    uiState.logLines = Number(e.target.value) || 200;
    refreshLogs();
  });

  root.querySelector("#st-copy-diag")?.addEventListener("click", async () => {
    const summary = JSON.stringify(
      {
        version: diag?.version || status?.version,
        os: diag?.os || status?.os,
        arch: diag?.arch,
        go_version: diag?.go_version,
        uptime_sec: diag?.uptime_sec,
        connected_clients: status?.connected_clients,
        sources: diag?.sources || [],
      },
      null,
      2,
    );
    await navigator.clipboard.writeText(summary);
    toast(t("common.copied"));
  });
}
