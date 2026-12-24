import { api } from "./api.js";
import {
  bindHotkeyEditor,
  ensureHotkeySteps,
  renderHotkeyEditorHTML,
  summarizeHotkeySteps,
} from "./hotkey-editor.js";
import { getLang, t } from "./i18n.js";
import { renderSystemIconSVG } from "./preview.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function slugId(label, existing) {
  const base =
    String(label || "")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "") || "action";
  let id = base;
  let n = 2;
  const used = new Set((existing || []).map((a) => a.id));
  while (used.has(id)) {
    id = `${base}-${n++}`;
  }
  return id;
}

function placeholderForKind(kind, os) {
  switch (kind) {
    case "url":
      return "https://github.com/aliaxy/ondee";
    case "folder":
      return os === "windows" ? "C:\\Users\\You\\Documents" : "/Users/you/Documents";
    case "command":
      return os === "windows" ? "notepad.exe" : "open -a Terminal";
    default:
      return os === "windows" ? "C:\\Program Files\\App\\app.exe" : "/Applications/Safari.app";
  }
}

/**
 * Unified Action Picker & Creator Modal for Canvas action_grid (multi) and action_tile (single).
 * Actions are pure semantic entries (kind, label, target, icon); card styling lives on the Canvas.
 */
export function openActionPickerModal({
  mode = "multi",
  selectedIds = [],
  capacity = 12,
  status,
  draftActions,
  uiState,
  toast,
  onToggleId,
  onCreateAndBind,
}) {
  document.querySelector("#ondee-action-modal")?.remove();

  let tab = "library";
  let query = "";
  let scanQuery = "";
  let bound = [...selectedIds];
  const form = { kind: "url", label: "", target: "", steps: [{ keys: "", delay_ms: 80 }] };

  const backdrop = document.createElement("div");
  backdrop.id = "ondee-action-modal";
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
    const sysPresets = status?.system_actions || [];
    const actions = draftActions || [];
    const selectedSet = new Set(bound);

    let bodyHTML = "";
    if (tab === "library") {
      const q = query.trim().toLowerCase();
      const filteredSaved = actions.filter(
        (a) =>
          !q ||
          (a.label || "").toLowerCase().includes(q) ||
          (a.target || "").toLowerCase().includes(q),
      );
      const filteredSys = sysPresets.filter((p) => {
        const lbl = (getLang() === "zh" ? p.label_zh : p.label).toLowerCase();
        return !q || lbl.includes(q) || p.target.toLowerCase().includes(q);
      });

      const savedRows = filteredSaved
        .map((a) => {
          const isOn = selectedSet.has(a.id);
          const isSys = String(a.icon || "").startsWith("sys:");
          const ico = isSys
            ? renderSystemIconSVG(a.icon, 16)
            : a.icon
              ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
              : esc((a.label || "?").slice(0, 2).toUpperCase());
          return `
            <button type="button" class="picker-row ${isOn ? "active" : ""}" data-toggle-act="${esc(a.id)}">
              <div class="row-main">
                <div class="app-thumb" style="width:28px;height:28px;background:#1e3a5f">${ico}</div>
                <div style="min-width:0;text-align:left">
                  <div class="row-title" style="font-size:13px">${esc(a.label)}</div>
                  <div class="row-sub mono" style="font-size:11px">${esc(a.target)}</div>
                </div>
              </div>
              <span class="picker-check">${isOn ? "✓" : "+"}</span>
            </button>`;
        })
        .join("");

      const sysRows = filteredSys
        .map((p) => {
          const id = `sys:${p.target}`;
          const isOn = selectedSet.has(id);
          const lbl = getLang() === "zh" ? p.label_zh : p.label;
          return `
            <button type="button" class="picker-row ${isOn ? "active" : ""}" data-toggle-act="${esc(id)}">
              <div class="row-main">
                <div class="app-thumb" style="width:28px;height:28px;background:rgba(30,58,95,0.45);color:#7dd3fc">${renderSystemIconSVG(p.icon, 16)}</div>
                <div style="min-width:0;text-align:left">
                  <div class="row-title" style="font-size:13px">${esc(lbl)}</div>
                  <div class="row-sub mono" style="font-size:11px">${esc(id)}</div>
                </div>
              </div>
              <span class="picker-check">${isOn ? "✓" : "+"}</span>
            </button>`;
        })
        .join("");

      bodyHTML = `
        <input type="search" id="am-lib-search" value="${esc(query)}" placeholder="${esc(t("launcher.searchApps"))}" style="width:100%;background:var(--bg-subtle);border:1px solid var(--border);color:var(--text);border-radius:8px;padding:7px 10px;font-size:13px" />
        <div class="picker-scroll stack" style="gap:10px">
          <div>
            <div class="kpi-label" style="margin-bottom:6px">${esc(t("home.savedGroup"))} (${filteredSaved.length})</div>
            <div class="stack" style="gap:6px">${savedRows || `<div class="hint">${esc(t("canvas.noSavedActions"))}</div>`}</div>
          </div>
          <div>
            <div class="kpi-label" style="margin-bottom:6px">${esc(t("home.sysGroup"))}</div>
            <div class="stack" style="gap:6px">${sysRows}</div>
          </div>
        </div>`;
    } else if (tab === "scan") {
      const scanned = uiState.scannedApps || null;
      const q = scanQuery.toLowerCase();
      const filtered = scanned
        ? scanned.filter(
            (a) => a.label.toLowerCase().includes(q) || a.target.toLowerCase().includes(q),
          )
        : [];
      bodyHTML = `
        <div class="btn-group" style="width:100%">
          <button type="button" class="btn small primary" id="am-scan-btn">${esc(t(scanned ? "launcher.rescanApps" : "launcher.scanApps"))}</button>
          ${
            scanned
              ? `<input type="search" id="am-scan-search" value="${esc(scanQuery)}" placeholder="${esc(t("launcher.searchApps"))}" style="flex:1;min-width:140px;background:var(--bg-subtle);border:1px solid var(--border);color:var(--text);border-radius:7px;padding:6px 10px;font-size:13px" />`
              : ""
          }
        </div>
        ${
          scanned
            ? `<div class="picker-scroll stack" style="gap:6px">
                ${filtered
                  .map((a) => {
                    const icon = a.icon
                      ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
                      : esc(a.label.slice(0, 2).toUpperCase());
                    return `
                    <div class="list-row" style="padding:7px 10px">
                      <div class="row-main">
                        <div class="app-thumb" style="width:28px;height:28px;background:#1e3a5f">${icon}</div>
                        <div style="min-width:0">
                          <div class="row-title" style="font-size:13px">${esc(a.label)}</div>
                          <div class="row-sub mono" style="font-size:11px">${esc(a.target)}</div>
                        </div>
                      </div>
                      <button type="button" class="btn small primary" data-pick-app="${esc(a.target)}">${esc(t("canvas.addAndBind"))}</button>
                    </div>`;
                  })
                  .join("")}
              </div>`
            : `<div class="hint">${esc(t("launcher.scanPrompt"))}</div>`
        }`;
    } else {
      bodyHTML = `
        <div class="grid-2">
          <label class="field">
            <span>${esc(t("launcher.form.kind"))}</span>
            <select id="am-kind">
              ${["app", "url", "folder", "command", "hotkey"]
                .map(
                  (k) =>
                    `<option value="${k}" ${form.kind === k ? "selected" : ""}>${esc(t(`launcher.kind.${k}`))}</option>`,
                )
                .join("")}
            </select>
          </label>
          <label class="field">
            <span>${esc(t("launcher.form.label"))}</span>
            <input type="text" id="am-label" value="${esc(form.label)}" maxlength="32" />
          </label>
        </div>
        ${
          form.kind === "hotkey"
            ? renderHotkeyEditorHTML(ensureHotkeySteps(form.steps, form.target), status?.os, "am")
            : `<label class="field">
                <span>${esc(t("launcher.form.target"))}</span>
                <input type="text" id="am-target" value="${esc(form.target)}" placeholder="${esc(placeholderForKind(form.kind, status?.os))}" />
              </label>`
        }
        <div class="btn-group">
          <button type="button" class="btn small primary" id="am-create-bind">${esc(t("canvas.addAndBind"))}</button>
          <button type="button" class="btn small" id="am-test">${esc(t("common.test"))}</button>
        </div>`;
    }

    backdrop.innerHTML = `
      <div class="modal-card modal-wide stack" role="dialog" aria-modal="true">
        <div class="card-head" style="margin-bottom:0">
          <div class="btn-group">
            <h2>${esc(t("canvas.actionModalTitle"))}</h2>
            ${mode === "multi" ? `<span class="badge ${bound.length > capacity ? "warn" : "ok"} mono">${bound.length} / ${capacity}</span>` : ""}
          </div>
          <button type="button" class="btn small ghost" id="am-close">${esc(t("common.close"))}</button>
        </div>
        <div class="seg-control">
          <button type="button" class="seg-btn ${tab === "library" ? "active" : ""}" data-am-tab="library">${esc(t("canvas.tabLibrary"))}</button>
          <button type="button" class="seg-btn ${tab === "scan" ? "active" : ""}" data-am-tab="scan">${esc(t("launcher.tabScan"))}</button>
          <button type="button" class="seg-btn ${tab === "custom" ? "active" : ""}" data-am-tab="custom">${esc(t("launcher.tabCustom"))}</button>
        </div>
        ${bodyHTML}
      </div>`;

    backdrop.querySelector("#am-close")?.addEventListener("click", close);
    backdrop.querySelectorAll("[data-am-tab]").forEach((btn) => {
      btn.addEventListener("click", () => {
        tab = btn.dataset.amTab;
        render();
      });
    });

    backdrop.querySelector("#am-lib-search")?.addEventListener("input", (e) => {
      query = e.target.value;
      render();
      const el = backdrop.querySelector("#am-lib-search");
      if (el) {
        el.focus();
        el.setSelectionRange(el.value.length, el.value.length);
      }
    });

    backdrop.querySelectorAll("[data-toggle-act]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const id = btn.dataset.toggleAct;
        if (mode === "single") {
          bound = [id];
          onToggleId(id);
          close();
          return;
        }
        const idx = bound.indexOf(id);
        if (idx >= 0) bound.splice(idx, 1);
        else if (bound.length < 24) bound.push(id);
        onToggleId(id);
        render();
      });
    });

    backdrop.querySelector("#am-scan-btn")?.addEventListener("click", async (e) => {
      const btn = e.currentTarget;
      btn.disabled = true;
      try {
        uiState.scannedApps = await api.scanApps();
        scanQuery = "";
        render();
      } catch (err) {
        toast(err.message, true);
      } finally {
        btn.disabled = false;
      }
    });

    backdrop.querySelector("#am-scan-search")?.addEventListener("input", (e) => {
      scanQuery = e.target.value;
      render();
      const el = backdrop.querySelector("#am-scan-search");
      if (el) {
        el.focus();
        el.setSelectionRange(el.value.length, el.value.length);
      }
    });

    backdrop.querySelectorAll("[data-pick-app]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const target = btn.dataset.pickApp;
        const app = (uiState.scannedApps || []).find((x) => x.target === target);
        if (!app) return;
        const existing = (draftActions || []).find((x) => x.target === app.target);
        if (existing) {
          if (!bound.includes(existing.id)) bound.push(existing.id);
          onCreateAndBind({ actionId: existing.id, newAction: null });
        } else {
          const newAction = {
            id: slugId(app.label, draftActions),
            kind: "app",
            label: app.label,
            target: app.target,
            icon: app.icon || "",
          };
          if (!bound.includes(newAction.id)) bound.push(newAction.id);
          onCreateAndBind({ actionId: newAction.id, newAction });
        }
        if (mode === "single") close();
        else render();
      });
    });

    backdrop.querySelector("#am-kind")?.addEventListener("change", (e) => {
      form.kind = e.target.value;
      if (form.kind === "hotkey") form.steps = ensureHotkeySteps(form.steps);
      render();
    });
    backdrop.querySelector("#am-label")?.addEventListener("input", (e) => {
      form.label = e.target.value;
    });
    backdrop.querySelector("#am-target")?.addEventListener("input", (e) => {
      form.target = e.target.value;
    });
    if (tab === "custom" && form.kind === "hotkey") {
      bindHotkeyEditor(backdrop, {
        prefix: "am",
        steps: ensureHotkeySteps(form.steps),
        onChange: (nextSteps, shouldRerender) => {
          form.steps = nextSteps;
          form.target = summarizeHotkeySteps(nextSteps);
          if (shouldRerender) render();
        },
      });
    }
    backdrop.querySelector("#am-test")?.addEventListener("click", async () => {
      try {
        const steps = form.kind === "hotkey" ? form.steps : undefined;
        const res = await api.testAction(form.kind, form.target, steps);
        toast(t("launcher.testOk", { mode: res.mode || "ok" }));
      } catch (err) {
        toast(err.message, true);
      }
    });
    backdrop.querySelector("#am-create-bind")?.addEventListener("click", () => {
      const label = form.label.trim();
      if (form.kind === "hotkey") {
        const cleaned = ensureHotkeySteps(form.steps).filter((s) => String(s.keys || "").trim());
        if (!label || cleaned.length === 0) {
          toast(t("hotkey.requiredErr"), true);
          return;
        }
        const newAction = {
          id: slugId(label, draftActions),
          kind: "hotkey",
          label,
          target: summarizeHotkeySteps(cleaned),
          steps: cleaned,
          icon: "sys:kind_hotkey",
        };
        bound.push(newAction.id);
        onCreateAndBind({ actionId: newAction.id, newAction });
        close();
        return;
      }
      const target = form.target.trim();
      if (!label || !target) {
        toast("Label & target required", true);
        return;
      }
      const newAction = {
        id: slugId(label, draftActions),
        kind: form.kind,
        label,
        target,
        icon: "",
      };
      bound.push(newAction.id);
      onCreateAndBind({ actionId: newAction.id, newAction });
      close();
    });
  };

  render();
  document.body.appendChild(backdrop);
}
