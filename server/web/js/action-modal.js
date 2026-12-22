import { api } from "./api.js";
import { getLang, t } from "./i18n.js";
import { renderSystemIconSVG } from "./preview.js";

const SWATCHES = ["", "#60a5fa", "#38bdf8", "#34d399", "#a78bfa", "#fbbf24", "#fb7185", "#94a3b8"];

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
 * Opens an inline "+ Scan / New App" modal directly over the Canvas workspace so users can add
 * apps or custom actions into the global action library and immediately bind them to the active card.
 */
export function openActionModal({ status, draftActions, uiState, toast, onBindAction }) {
  document.querySelector("#ondee-action-modal")?.remove();

  let tab = "scan";
  let query = "";
  const form = { kind: "url", label: "", target: "", color: "" };

  const backdrop = document.createElement("div");
  backdrop.id = "ondee-action-modal";
  backdrop.className = "modal-backdrop";

  const close = () => backdrop.remove();
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });

  const render = () => {
    const sysPresets = status?.system_actions || [];
    const scanned = uiState.scannedApps || null;
    const q = query.toLowerCase();
    const filtered = scanned
      ? scanned.filter(
          (a) => a.label.toLowerCase().includes(q) || a.target.toLowerCase().includes(q),
        )
      : [];

    let bodyHTML = "";
    if (tab === "scan") {
      bodyHTML = `
        <div class="btn-group" style="width:100%">
          <button type="button" class="btn small primary" id="am-scan-btn">${esc(t(scanned ? "launcher.rescanApps" : "launcher.scanApps"))}</button>
          ${
            scanned
              ? `<input type="search" id="am-scan-search" value="${esc(query)}" placeholder="${esc(t("launcher.searchApps"))}" style="flex:1;min-width:140px;background:var(--bg-subtle);border:1px solid var(--border);color:var(--text);border-radius:7px;padding:6px 10px;font-size:13px" />`
              : ""
          }
        </div>
        ${
          scanned
            ? `<div class="scanner-grid" style="grid-template-columns:1fr;max-height:340px">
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
    } else if (tab === "system") {
      bodyHTML = `
        <div class="scanner-grid" style="grid-template-columns:1fr;max-height:340px">
          ${sysPresets
            .map((p) => {
              const lbl = getLang() === "zh" ? p.label_zh : p.label;
              return `
                <div class="list-row" style="padding:7px 10px">
                  <div class="row-main">
                    <div class="app-thumb" style="width:28px;height:28px;background:rgba(30,58,95,0.45);color:${esc(p.color)}">${renderSystemIconSVG(p.icon, 16)}</div>
                    <div style="min-width:0">
                      <div class="row-title" style="font-size:13px">${esc(lbl)}</div>
                      <div class="row-sub mono" style="font-size:11px">sys:${esc(p.target)}</div>
                    </div>
                  </div>
                  <button type="button" class="btn small primary" data-pick-sys="${esc(p.target)}">${esc(t("canvas.bind"))}</button>
                </div>`;
            })
            .join("")}
        </div>`;
    } else {
      bodyHTML = `
        <div class="grid-2">
          <label class="field">
            <span>${esc(t("launcher.form.kind"))}</span>
            <select id="am-kind">
              ${["app", "url", "folder", "command"]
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
        <label class="field">
          <span>${esc(t("launcher.form.target"))}</span>
          <input type="text" id="am-target" value="${esc(form.target)}" placeholder="${esc(placeholderForKind(form.kind, status?.os))}" />
        </label>
        <div>
          <div class="kpi-label" style="margin-bottom:6px">${esc(t("launcher.form.color"))}</div>
          <div class="color-swatches">
            ${SWATCHES.map((c) => {
              if (!c) {
                return `<button type="button" class="btn small ${form.color === "" ? "primary" : ""}" data-am-swatch="" style="height:24px;padding:0 8px;font-size:11px">${esc(t("launcher.colorNone"))}</button>`;
              }
              return `<button type="button" class="swatch ${form.color === c ? "active" : ""}" data-am-swatch="${c}" style="background:${c}"></button>`;
            }).join("")}
          </div>
        </div>
        <div class="btn-group">
          <button type="button" class="btn small primary" id="am-create-bind">${esc(t("canvas.addAndBind"))}</button>
          <button type="button" class="btn small" id="am-test">${esc(t("common.test"))}</button>
        </div>`;
    }

    backdrop.innerHTML = `
      <div class="modal-card stack" role="dialog" aria-modal="true">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("canvas.actionModalTitle"))}</h2>
          <button type="button" class="btn small ghost" id="am-close">${esc(t("common.close"))}</button>
        </div>
        <div class="seg-control">
          <button type="button" class="seg-btn ${tab === "scan" ? "active" : ""}" data-am-tab="scan">${esc(t("launcher.tabScan"))}</button>
          <button type="button" class="seg-btn ${tab === "system" ? "active" : ""}" data-am-tab="system">${esc(t("launcher.tabSystem"))}</button>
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

    backdrop.querySelector("#am-scan-btn")?.addEventListener("click", async (e) => {
      const btn = e.currentTarget;
      btn.disabled = true;
      try {
        uiState.scannedApps = await api.scanApps();
        query = "";
        render();
      } catch (err) {
        toast(err.message, true);
      } finally {
        btn.disabled = false;
      }
    });

    backdrop.querySelector("#am-scan-search")?.addEventListener("input", (e) => {
      query = e.target.value;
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
          onBindAction({ actionId: existing.id, newAction: null });
        } else {
          const newAction = {
            id: slugId(app.label, draftActions),
            kind: "app",
            label: app.label,
            target: app.target,
            icon: app.icon || "",
            color: "",
          };
          onBindAction({ actionId: newAction.id, newAction });
        }
        close();
      });
    });

    backdrop.querySelectorAll("[data-pick-sys]").forEach((btn) => {
      btn.addEventListener("click", () => {
        onBindAction({ actionId: `sys:${btn.dataset.pickSys}`, newAction: null });
        close();
      });
    });

    backdrop.querySelector("#am-kind")?.addEventListener("change", (e) => {
      form.kind = e.target.value;
      render();
    });
    backdrop.querySelector("#am-label")?.addEventListener("input", (e) => {
      form.label = e.target.value;
    });
    backdrop.querySelector("#am-target")?.addEventListener("input", (e) => {
      form.target = e.target.value;
    });
    backdrop.querySelectorAll("[data-am-swatch]").forEach((btn) => {
      btn.addEventListener("click", () => {
        form.color = btn.dataset.amSwatch;
        render();
      });
    });
    backdrop.querySelector("#am-test")?.addEventListener("click", async () => {
      try {
        const res = await api.testAction(form.kind, form.target);
        toast(t("launcher.testOk", { mode: res.mode || "ok" }));
      } catch (err) {
        toast(err.message, true);
      }
    });
    backdrop.querySelector("#am-create-bind")?.addEventListener("click", () => {
      const label = form.label.trim();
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
        color: form.color,
      };
      onBindAction({ actionId: newAction.id, newAction });
      close();
    });
  };

  render();
  document.body.appendChild(backdrop);
}
