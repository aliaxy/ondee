import { api } from "./api.js";
import { t } from "./i18n.js";
import { renderLauncherPreview } from "./preview.js";

const SWATCHES = ["#0284c7", "#2563eb", "#7c3aed", "#059669", "#d97706", "#e11d48", "#334155"];

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function slugId(label, existing) {
  const base =
    label
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "") || "action";
  let id = base;
  let n = 2;
  const used = new Set(existing.map((a) => a.id));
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

export function renderLauncher(root, ctx) {
  const { draft, dirty, status, uiState, onMutate, onSave, onRevert, toast, rerender } = ctx;
  const actions = draft.actions || [];
  const totalPages = Math.max(1, Math.ceil(actions.length / 8));
  uiState.launcherPage = Math.min(uiState.launcherPage || 0, totalPages - 1);

  const formOpen = Boolean(uiState.customFormOpen);
  const editIdx = uiState.editActionIdx ?? -1;
  const form = uiState.customForm || { kind: "url", label: "", target: "", color: SWATCHES[0] };

  const customFormHTML = formOpen
    ? `
    <section class="card stack" style="border-color:var(--accent-2)">
      <div class="card-head" style="margin-bottom:0">
        <h3>${esc(editIdx >= 0 ? t("launcher.form.update") : t("launcher.newCustom"))}</h3>
        <button type="button" class="btn small ghost" id="lc-form-cancel">${esc(t("launcher.form.cancel"))}</button>
      </div>
      <div class="grid-2">
        <label class="field">
          <span>${esc(t("launcher.form.kind"))}</span>
          <select id="lc-kind">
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
          <input type="text" id="lc-label" value="${esc(form.label)}" maxlength="32" />
        </label>
      </div>
      <label class="field">
        <span>${esc(t("launcher.form.target"))}</span>
        <input type="text" id="lc-target" value="${esc(form.target)}" placeholder="${esc(placeholderForKind(form.kind, status?.os))}" />
      </label>
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("launcher.form.color"))}</div>
        <div class="color-swatches">
          ${SWATCHES.map(
            (c) =>
              `<button type="button" class="swatch ${form.color === c ? "active" : ""}" data-swatch="${c}" style="background:${c}"></button>`,
          ).join("")}
        </div>
      </div>
      <div class="btn-group">
        <button type="button" class="btn small primary" id="lc-form-submit">${esc(editIdx >= 0 ? t("launcher.form.update") : t("launcher.form.add"))}</button>
        <button type="button" class="btn small" id="lc-form-test">${esc(t("common.test"))}</button>
      </div>
    </section>`
    : "";

  const scanned = uiState.scannedApps || null;
  const query = (uiState.scanQuery || "").toLowerCase();
  const filteredApps = scanned
    ? scanned.filter(
        (a) => a.label.toLowerCase().includes(query) || a.target.toLowerCase().includes(query),
      )
    : [];

  const scannerHTML = scanned
    ? `
    <section class="card">
      <div class="row-between">
        <input type="search" id="lc-scan-search" value="${esc(uiState.scanQuery || "")}" placeholder="${esc(t("launcher.searchApps"))}" style="flex:1;min-width:200px;background:var(--bg-subtle);border:1px solid var(--border);color:var(--text);border-radius:8px;padding:7px 10px" />
        <button type="button" class="btn small" id="lc-scan-close">${esc(t("common.close"))}</button>
      </div>
      <div class="scanner-grid">
        ${filteredApps
          .map((a) => {
            const exists = actions.some((x) => x.target === a.target);
            const icon = a.icon
              ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
              : esc(a.label.slice(0, 2).toUpperCase());
            return `
            <div class="list-row" style="padding:7px 9px">
              <div class="row-main">
                <div class="app-thumb" style="background:#1e3a5f">${icon}</div>
                <div style="min-width:0">
                  <div class="row-title" style="font-size:12.5px">${esc(a.label)}</div>
                </div>
              </div>
              <button type="button" class="btn small ${exists ? "" : "primary"}" data-add-scanned="${esc(a.target)}" ${exists ? "disabled" : ""}>${esc(t("common.add"))}</button>
            </div>`;
          })
          .join("")}
      </div>
    </section>`
    : "";

  const rowsHTML =
    actions.length === 0
      ? `<div class="hint">${esc(t("launcher.noActions"))}</div>`
      : actions
          .map((a, idx) => {
            const kind = a.kind || "app";
            const bg = a.color || "#1e3a5f";
            const icon = a.icon
              ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
              : esc((a.label || "?").slice(0, 2).toUpperCase());
            return `
            <div class="list-row" draggable="true" data-act-idx="${idx}">
              <div class="row-main">
                <div class="app-thumb" style="background:${esc(bg)}">${icon}</div>
                <div style="min-width:0">
                  <div class="row-title">
                    <span>${esc(a.label)}</span>
                    <span class="badge small accent">${esc(t(`launcher.kind.${kind}`))}</span>
                  </div>
                  <div class="row-sub mono">${esc(a.target)}</div>
                </div>
              </div>
              <div class="btn-group">
                <button type="button" class="btn small" data-move-up="${idx}" ${idx === 0 ? "disabled" : ""}>↑</button>
                <button type="button" class="btn small" data-move-down="${idx}" ${idx === actions.length - 1 ? "disabled" : ""}>↓</button>
                <button type="button" class="btn small" data-test-idx="${idx}">${esc(t("common.test"))}</button>
                <button type="button" class="btn small" data-edit-idx="${idx}">${esc(t("common.edit"))}</button>
                <button type="button" class="btn small danger" data-del-idx="${idx}">${esc(t("common.delete"))}</button>
              </div>
            </div>`;
          })
          .join("");

  root.innerHTML = `
    <div class="save-bar">
      <div class="btn-group">
        <span class="badge ${dirty ? "warn" : "ok"}">${esc(dirty ? t("common.unsaved") : `${actions.length} items`)}</span>
        <span class="hint" style="margin:0">${esc(t("launcher.hint"))}</span>
      </div>
      <div class="btn-group">
        <button type="button" class="btn small" id="lc-revert" ${dirty ? "" : "disabled"}>${esc(t("common.revert"))}</button>
        <button type="button" class="btn small primary" id="lc-save" ${dirty ? "" : "disabled"}>${esc(t("common.savePush"))}</button>
      </div>
    </div>

    <div class="monitor-editor">
      <section class="card stack">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("launcher.manage"))}</h2>
          <div class="btn-group">
            <button type="button" class="btn small" id="lc-scan-btn">${esc(t("launcher.scanApps"))}</button>
            <button type="button" class="btn small primary" id="lc-new-btn">${esc(t("launcher.newCustom"))}</button>
          </div>
        </div>
        ${customFormHTML}
        ${scannerHTML}
        <div class="stack">${rowsHTML}</div>
      </section>

      <section class="card stack">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("launcher.preview"))}</h2>
          <div class="btn-group">
            <button type="button" class="btn small" id="lc-prev-page" ${uiState.launcherPage === 0 ? "disabled" : ""}>‹</button>
            <span class="badge mono">${esc(t("launcher.pageInfo", { cur: uiState.launcherPage + 1, total: totalPages }))}</span>
            <button type="button" class="btn small" id="lc-next-page" ${uiState.launcherPage >= totalPages - 1 ? "disabled" : ""}>›</button>
          </div>
        </div>
        <div id="lc-preview-mount"></div>
      </section>
    </div>
  `;

  renderLauncherPreview(root.querySelector("#lc-preview-mount"), {
    hostName: draft.host_name || status?.host_name || "ondee",
    actions,
    pageIndex: uiState.launcherPage,
  });

  root.querySelector("#lc-prev-page")?.addEventListener("click", () => {
    uiState.launcherPage = Math.max(0, uiState.launcherPage - 1);
    rerender();
  });
  root.querySelector("#lc-next-page")?.addEventListener("click", () => {
    uiState.launcherPage = Math.min(totalPages - 1, uiState.launcherPage + 1);
    rerender();
  });

  root.querySelector("#lc-scan-btn")?.addEventListener("click", async (e) => {
    const btn = e.currentTarget;
    btn.disabled = true;
    try {
      uiState.scannedApps = await api.scanApps();
      uiState.scanQuery = "";
      rerender();
    } catch (err) {
      toast(err.message, true);
    } finally {
      btn.disabled = false;
    }
  });

  root.querySelector("#lc-scan-close")?.addEventListener("click", () => {
    uiState.scannedApps = null;
    rerender();
  });
  root.querySelector("#lc-scan-search")?.addEventListener("input", (e) => {
    uiState.scanQuery = e.target.value;
    rerender();
    const el = root.querySelector("#lc-scan-search");
    if (el) {
      el.focus();
      el.setSelectionRange(el.value.length, el.value.length);
    }
  });

  root.querySelectorAll("[data-add-scanned]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const target = btn.dataset.addScanned;
      const app = (uiState.scannedApps || []).find((x) => x.target === target);
      if (!app) return;
      onMutate((d) => {
        d.actions.push({
          id: slugId(app.label, d.actions),
          kind: "app",
          label: app.label,
          target: app.target,
          icon: app.icon || "",
          color: SWATCHES[d.actions.length % SWATCHES.length],
        });
      });
    });
  });

  root.querySelector("#lc-new-btn")?.addEventListener("click", () => {
    uiState.customFormOpen = true;
    uiState.editActionIdx = -1;
    uiState.customForm = { kind: "url", label: "", target: "", color: SWATCHES[0] };
    rerender();
  });

  root.querySelector("#lc-form-cancel")?.addEventListener("click", () => {
    uiState.customFormOpen = false;
    uiState.editActionIdx = -1;
    rerender();
  });

  root.querySelector("#lc-kind")?.addEventListener("change", (e) => {
    uiState.customForm.kind = e.target.value;
    rerender();
  });
  root.querySelector("#lc-label")?.addEventListener("input", (e) => {
    uiState.customForm.label = e.target.value;
  });
  root.querySelector("#lc-target")?.addEventListener("input", (e) => {
    uiState.customForm.target = e.target.value;
  });
  root.querySelectorAll("[data-swatch]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.customForm.color = btn.dataset.swatch;
      rerender();
    });
  });

  root.querySelector("#lc-form-submit")?.addEventListener("click", () => {
    const label = (uiState.customForm.label || "").trim();
    const target = (uiState.customForm.target || "").trim();
    const kind = uiState.customForm.kind || "app";
    const color = uiState.customForm.color || SWATCHES[0];
    if (!label || !target) {
      toast("Label & target required", true);
      return;
    }
    onMutate((d) => {
      if (editIdx >= 0 && d.actions[editIdx]) {
        d.actions[editIdx] = { ...d.actions[editIdx], kind, label, target, color };
      } else {
        d.actions.push({ id: slugId(label, d.actions), kind, label, target, icon: "", color });
      }
    });
    uiState.customFormOpen = false;
    uiState.editActionIdx = -1;
    rerender();
  });

  root.querySelector("#lc-form-test")?.addEventListener("click", async () => {
    try {
      const res = await api.testAction(uiState.customForm.kind, uiState.customForm.target);
      toast(t("launcher.testOk", { mode: res.mode || "ok" }));
    } catch (err) {
      toast(err.message, true);
    }
  });

  let dragIdx = -1;
  root.querySelectorAll("[data-act-idx]").forEach((row) => {
    const idx = Number(row.dataset.actIdx);
    row.addEventListener("dragstart", () => {
      dragIdx = idx;
      row.classList.add("dragging");
    });
    row.addEventListener("dragend", () => row.classList.remove("dragging"));
    row.addEventListener("dragover", (e) => e.preventDefault());
    row.addEventListener("drop", (e) => {
      e.preventDefault();
      if (dragIdx >= 0 && dragIdx !== idx) {
        onMutate((d) => {
          const [moved] = d.actions.splice(dragIdx, 1);
          d.actions.splice(idx, 0, moved);
        });
      }
      dragIdx = -1;
    });
  });

  root.querySelectorAll("[data-move-up]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const i = Number(btn.dataset.moveUp);
      if (i <= 0) return;
      onMutate((d) => {
        [d.actions[i - 1], d.actions[i]] = [d.actions[i], d.actions[i - 1]];
      });
    });
  });
  root.querySelectorAll("[data-move-down]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const i = Number(btn.dataset.moveDown);
      if (i >= actions.length - 1) return;
      onMutate((d) => {
        [d.actions[i + 1], d.actions[i]] = [d.actions[i], d.actions[i + 1]];
      });
    });
  });
  root.querySelectorAll("[data-edit-idx]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const i = Number(btn.dataset.editIdx);
      const a = actions[i];
      if (!a) return;
      uiState.customFormOpen = true;
      uiState.editActionIdx = i;
      uiState.customForm = {
        kind: a.kind || "app",
        label: a.label,
        target: a.target,
        color: a.color || SWATCHES[0],
      };
      rerender();
    });
  });
  root.querySelectorAll("[data-del-idx]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const i = Number(btn.dataset.delIdx);
      onMutate((d) => {
        d.actions.splice(i, 1);
      });
    });
  });
  root.querySelectorAll("[data-test-idx]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const a = actions[Number(btn.dataset.testIdx)];
      if (!a) return;
      try {
        const res = await api.testAction(a.kind || "app", a.target);
        toast(t("launcher.testOk", { mode: res.mode || "ok" }));
      } catch (err) {
        toast(err.message, true);
      }
    });
  });

  root.querySelector("#lc-save")?.addEventListener("click", onSave);
  root.querySelector("#lc-revert")?.addEventListener("click", onRevert);
}
