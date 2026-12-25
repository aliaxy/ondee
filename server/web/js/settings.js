import { api } from "./api.js";
import { t } from "./i18n.js";
import { downloadExportBundle, openImportModal } from "./import-modal.js";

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
    onSaveGeneral,
    onLangChange,
    onRefresh,
    onCheckUpdates,
    toast,
    rerender,
  } = ctx;

  const activeLang = currentLang || draft.ui?.lang || "zh";
  const validTabs = ["general", "sensors", "logs"];
  const tab = validTabs.includes(uiState.settingsTab) ? uiState.settingsTab : "general";
  uiState.settingsTab = tab;
  const diag = uiState.diagnostics || null;
  const logsData = uiState.logsData || null;
  const logLines = uiState.logLines || 200;
  const hostOS = diag?.os || status?.os || "";
  const isDarwin = hostOS === "darwin";
  const isWindows = hostOS === "windows";

  const tabsHTML = `
    <div class="sub-tabs" role="tablist">
      ${validTabs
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
          <label class="field">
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
        </div>
        ${
          status?.autostart_supported
            ? `<div class="list-row" style="padding:10px 12px;margin-top:2px">
                <div class="stack" style="gap:2px">
                  <strong style="font-size:13px">${esc(t("topbar.autostart"))}</strong>
                  <span class="hint" style="margin:0">${esc(t("settings.autostartHint"))}</span>
                </div>
                <label class="switch-inline">
                  <input type="checkbox" id="st-autostart" ${status.autostart_enabled ? "checked" : ""} />
                </label>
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

        ${
          isDarwin || diag?.accessibility_supported
            ? `<div class="field" style="margin-top:6px">
                <span>${esc(t("settings.hotkeyPerm"))}</span>
                <div class="list-row" style="padding:10px 12px">
                  <div class="row-main">
                    <span class="badge ${diag?.accessibility_granted ? "ok" : "warn"}">${esc(t(diag?.accessibility_granted ? "settings.hotkeyGranted" : "settings.hotkeyMissing"))}</span>
                    <span class="hint" style="margin:0">${esc(diag?.accessibility_detail || "—")}</span>
                  </div>
                  ${
                    isDarwin
                      ? `<button type="button" class="btn small primary" id="st-open-accessibility">${esc(t("settings.openAccessibility"))}</button>`
                      : ""
                  }
                </div>
              </div>`
            : ""
        }

        ${
          isWindows
            ? `<div class="field" style="margin-top:6px">
                <span>${esc(t("settings.lhmLabel"))}</span>
                <div class="btn-group" style="width:100%">
                  <input type="text" id="st-lhm-url" value="${esc(lhmVal)}" placeholder="http://127.0.0.1:8085/data.json" style="flex:1;min-width:220px" />
                  <button type="button" class="btn small" id="st-lhm-default">${esc(t("settings.lhmDefault"))}</button>
                  <button type="button" class="btn small" id="st-lhm-off">${esc(t("settings.lhmDisable"))}</button>
                  <button type="button" class="btn small primary" id="st-lhm-save">${esc(t("settings.lhmSave"))}</button>
                </div>
              </div>`
            : ""
        }
      </section>`;
  } else {
    const logText =
      logsData?.lines && logsData.lines.length > 0
        ? logsData.lines.join("\n")
        : t("settings.logsEmpty");
    bodyHTML = `
      <div class="logs-shell">
        <section class="card stack" style="flex:1;min-height:0">
          <div class="card-head" style="margin-bottom:0">
            <div>
              <h2>${esc(t("settings.logs"))}</h2>
              <p class="hint mono">${esc(logsData?.path || diag?.log_path || "ondee.log")}</p>
            </div>
            <div class="btn-group">
              <select id="st-log-lines" class="compact-select">
                ${[100, 200, 500].map((n) => `<option value="${n}" ${logLines === n ? "selected" : ""}>${n} lines</option>`).join("")}
              </select>
              <button type="button" class="btn small" id="st-copy-logs">${esc(t("settings.copyLogs"))}</button>
              <button type="button" class="btn small" id="st-refresh-logs">${esc(t("common.refresh"))}</button>
            </div>
          </div>
          <pre class="log-box mono" id="st-log-box">${esc(logText)}</pre>
        </section>
      </div>`;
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
  root.querySelector("#st-autostart")?.addEventListener("change", async (e) => {
    const enabled = e.target.checked;
    try {
      await api.setAutostart(enabled);
      if (status) status.autostart_enabled = enabled;
      toast(t("common.saved"));
    } catch (err) {
      e.target.checked = !enabled;
      toast(err.message, true);
    }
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
  root.querySelector("#st-open-accessibility")?.addEventListener("click", async () => {
    try {
      await api.openAccessibility();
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
    onSaveGeneral({
      host_name: hostName,
      interval_ms: interval,
      ping_target: pingTarget,
      lhm_url: draft.windows?.lhm_url ?? "",
      lang,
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
    });
  });

  root.querySelector("#st-refresh-diag")?.addEventListener("click", refreshDiag);
  root.querySelector("#st-refresh-logs")?.addEventListener("click", refreshLogs);
  root.querySelector("#st-copy-logs")?.addEventListener("click", async () => {
    const text = logsData?.lines?.join("\n") || "";
    if (!text) return;
    await navigator.clipboard.writeText(text);
    toast(t("common.copied"));
  });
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
