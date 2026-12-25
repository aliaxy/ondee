import { t } from "./i18n.js";
import { NIGHT_THEME_IDS, normalizeThemeId, THEMES } from "./themes.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

export function renderAppearance(root, ctx) {
  const { draft, currentTheme, onSaveTheme, onSaveStandby, onThemeChange, onPanelThemeChange } =
    ctx;

  const activeTheme = normalizeThemeId(currentTheme || draft.ui?.theme || "lueur");
  const panelThemeRaw = draft.ui?.panel_theme || "";
  const syncTheme = !panelThemeRaw;
  const activePanelTheme = panelThemeRaw ? normalizeThemeId(panelThemeRaw) : activeTheme;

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

  root.innerHTML = `
    <section class="card stack" style="gap:14px">
      <div class="card-head" style="margin-bottom:0">
        <div>
          <h2>${esc(t("settings.themeGallery"))}</h2>
          <p class="hint">${esc(t("settings.themeGalleryHint"))}</p>
        </div>
        <div class="btn-group">
          <label class="switch-inline" style="color:var(--text);font-weight:550">
            <input type="checkbox" id="ap-sync-panel-theme" ${syncTheme ? "checked" : ""} />
            <span>${esc(t("settings.syncPanelTheme"))}</span>
          </label>
        </div>
      </div>

      <div class="theme-gallery" id="ap-theme-gallery">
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
                <select id="ap-panel-theme">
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
      <div class="grid-2 ${night.enabled ? "" : "form-group-muted"}" id="sb-night-fields">
        <label class="field">
          <span>${esc(t("standby.nightStart"))}</span>
          <input type="time" id="sb-night-start" value="${esc(night.start || "23:00")}" ${night.enabled ? "" : "disabled"} />
        </label>
        <label class="field">
          <span>${esc(t("standby.nightEnd"))}</span>
          <input type="time" id="sb-night-end" value="${esc(night.end || "07:00")}" ${night.enabled ? "" : "disabled"} />
        </label>
        <label class="field">
          <span>${esc(t("standby.nightMode"))}</span>
          <select id="sb-night-mode" ${night.enabled ? "" : "disabled"}>
            <option value="dim" ${(night.mode || "dim") === "dim" ? "selected" : ""}>${esc(t("standby.mode.dim"))}</option>
            <option value="sleep" ${night.mode === "sleep" ? "selected" : ""}>${esc(t("standby.mode.sleep"))}</option>
          </select>
        </label>
        <label class="field">
          <span>${esc(t("standby.brightness"))}: <strong class="mono" id="sb-bright-lbl">${esc(bright)}%</strong></span>
          <input type="range" id="sb-night-bright" min="1" max="100" value="${esc(bright)}" ${night.enabled ? "" : "disabled"} />
        </label>
        <label class="field" style="grid-column:1 / -1">
          <span>${esc(t("standby.nightTheme"))}</span>
          <select id="sb-night-theme" ${night.enabled ? "" : "disabled"}>
            <option value="" ${!night.theme ? "selected" : ""}>${esc(t("standby.nightTheme.unchanged"))}</option>
            ${NIGHT_THEME_IDS.map((tid) => {
              const th = THEMES.find((item) => item.id === tid);
              const rec = tid === "serein" ? ` (${t("common.recommended")})` : "";
              return `<option value="${tid}" ${night.theme === tid ? "selected" : ""}>${esc(th.french)} · ${esc(t(`theme.${tid}.name`))}${esc(rec)}</option>`;
            }).join("")}
          </select>
        </label>
      </div>
    </section>
  `;

  root.querySelectorAll("[data-select-theme]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const nextTheme = btn.dataset.selectTheme;
      onThemeChange?.(nextTheme);
      onSaveTheme?.({ theme: nextTheme, panel_theme: panelThemeRaw });
    });
  });
  root.querySelector("#ap-sync-panel-theme")?.addEventListener("change", (e) => {
    const nextPanel = e.target.checked ? "" : activePanelTheme;
    onPanelThemeChange?.(nextPanel);
    onSaveTheme?.({ theme: activeTheme, panel_theme: nextPanel });
  });
  root.querySelector("#ap-panel-theme")?.addEventListener("change", (e) => {
    const nextPanel = e.target.value;
    onPanelThemeChange?.(nextPanel);
    onSaveTheme?.({ theme: activeTheme, panel_theme: nextPanel });
  });

  root.querySelector("#sb-night-enabled")?.addEventListener("change", (e) => {
    const on = e.target.checked;
    const fields = root.querySelector("#sb-night-fields");
    fields?.classList.toggle("form-group-muted", !on);
    fields?.querySelectorAll("input, select, button").forEach((ctrl) => {
      ctrl.disabled = !on;
    });
  });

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
}
