import { api } from "./api.js";
import { t } from "./i18n.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

export async function downloadExportBundle({ mode = "full", pageId = "", toast }) {
  try {
    const bundle = await api.exportBundle(mode, pageId);
    const json = JSON.stringify(bundle, null, 2);
    const blob = new Blob([json], { type: "application/json;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    const stamp = new Date().toISOString().slice(0, 10);
    const slug =
      mode === "page"
        ? `ondee-page-${pageId || "template"}-${stamp}.json`
        : `ondee-backup-${stamp}.json`;
    a.href = url;
    a.download = slug;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
    toast?.(t("bundle.exportDone"));
  } catch (err) {
    toast?.(err.message, true);
  }
}

export function openImportModal({ toast, onImported }) {
  document.querySelector("#ondee-import-modal")?.remove();

  let parsedBundle = null;
  let preview = null;
  let errorMsg = "";
  let busy = false;

  const backdrop = document.createElement("div");
  backdrop.id = "ondee-import-modal";
  backdrop.className = "modal-backdrop";

  const onKey = (e) => {
    if (e.key === "Escape") close();
  };
  const close = () => {
    window.removeEventListener("keydown", onKey);
    backdrop.remove();
  };
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });
  window.addEventListener("keydown", onKey);

  const render = () => {
    const warnings = preview?.warnings || [];
    const previewHTML = preview
      ? `
        <div class="list-row" style="flex-direction:column;align-items:stretch;gap:6px">
          <div class="row-between">
            <strong>${esc(t(preview.mode === "full" ? "bundle.modeFull" : "bundle.modePage"))}</strong>
            <span class="badge small mono">${esc(preview.source_os || "?")} → ${esc(preview.target_os || "?")}</span>
          </div>
          <div class="hint" style="margin:0">
            ${esc(t("bundle.summary", { pages: preview.pages_count, actions: preview.actions_count }))}
          </div>
          ${
            preview.will_backup
              ? `<div class="hint" style="margin:0;color:var(--ok)">✓ ${esc(t("bundle.backupNotice"))}</div>`
              : ""
          }
        </div>
        ${
          warnings.length > 0
            ? `<div class="stack" style="gap:6px">
                 <div class="kpi-label">${esc(t("bundle.warningsTitle"))} (${warnings.length})</div>
                 ${warnings
                   .map(
                     (w) => `
                   <div class="list-row" style="padding:7px 10px;border-color:var(--warn)">
                     <div style="min-width:0">
                       <div class="row-title" style="font-size:12.5px">
                         <span class="badge small warn">${esc(t(w.kind === "cross_os_hotkey" ? "bundle.warnHotkey" : "bundle.warnMissing"))}</span>
                         <span>${esc(w.label || w.action_id || "")}</span>
                       </div>
                       <div class="hint mono" style="margin:2px 0 0;font-size:11px">${esc(w.message)}</div>
                     </div>
                   </div>`,
                   )
                   .join("")}
               </div>`
            : ""
        }`
      : "";

    backdrop.innerHTML = `
      <div class="modal-card modal-wide stack" role="dialog" aria-modal="true" style="gap:12px">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("bundle.importTitle"))}</h2>
            <p class="hint">${esc(t("bundle.importHint"))}</p>
          </div>
          <button type="button" class="btn small ghost" id="imp-close">${esc(t("common.close"))}</button>
        </div>

        <label class="field">
          <span>${esc(t("bundle.chooseFile"))}</span>
          <input type="file" id="imp-file" accept=".json,application/json" />
        </label>

        ${errorMsg ? `<div class="hint" style="color:var(--crit);margin:0">${esc(errorMsg)}</div>` : ""}
        ${previewHTML}

        <div class="row-between">
          <span class="hint" style="margin:0">${esc(t("bundle.sanitizedNote"))}</span>
          <button type="button" class="btn small primary" id="imp-apply" ${!preview || busy ? "disabled" : ""}>
            ${esc(t("bundle.confirmImport"))}
          </button>
        </div>
      </div>`;

    backdrop.querySelector("#imp-close")?.addEventListener("click", close);
    backdrop.querySelector("#imp-file")?.addEventListener("change", async (e) => {
      const file = e.target.files?.[0];
      if (!file) return;
      errorMsg = "";
      preview = null;
      parsedBundle = null;
      try {
        const text = await file.text();
        const obj = JSON.parse(text);
        preview = await api.previewImport(obj);
        parsedBundle = obj;
      } catch (err) {
        errorMsg = err.message || "Invalid JSON";
      }
      render();
    });

    backdrop.querySelector("#imp-apply")?.addEventListener("click", async () => {
      if (!parsedBundle || busy) return;
      busy = true;
      render();
      try {
        await api.applyImport(parsedBundle);
        toast?.(t("bundle.importDone"));
        close();
        await onImported?.();
      } catch (err) {
        errorMsg = err.message;
        busy = false;
        render();
      }
    });
  };

  render();
  document.body.appendChild(backdrop);
}
