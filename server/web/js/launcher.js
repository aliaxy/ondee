import { api } from "./api.js";
import { getLang, t } from "./i18n.js";
import { renderLauncherPreview, renderSystemIconSVG } from "./preview.js";

const SWATCHES = ["", "#60a5fa", "#38bdf8", "#34d399", "#a78bfa", "#fbbf24", "#fb7185", "#94a3b8"];

const GRID_PRESETS = [
  { cols: 3, rows: 2, label: "3×2" },
  { cols: 4, rows: 2, label: "4×2" },
  { cols: 3, rows: 3, label: "3×3" },
  { cols: 4, rows: 3, label: "4×3" },
  { cols: 5, rows: 2, label: "5×2" },
];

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
  const cols = draft.launcher?.cols || 4;
  const rows = draft.launcher?.rows || 2;
  const perPage = Math.max(1, cols * rows);
  const totalPages = Math.max(1, Math.ceil((actions.length + 1) / perPage));
  uiState.launcherPage = Math.min(uiState.launcherPage || 0, totalPages - 1);

  if (uiState.selectedActionIdx != null && uiState.selectedActionIdx >= actions.length) {
    uiState.selectedActionIdx = -1;
  }
  const selIdx = uiState.selectedActionIdx ?? -1;
  const selectedAction = selIdx >= 0 ? actions[selIdx] : null;
  const addTab = uiState.launcherAddTab || "scan";

  const gridBtnsHTML = GRID_PRESETS.map(
    (g) =>
      `<button type="button" class="seg-btn ${cols === g.cols && rows === g.rows ? "active" : ""}" data-grid="${g.cols}x${g.rows}">${g.label}</button>`,
  ).join("");

  const sysPresets = status?.system_actions || [];
  let inspectorHTML = "";
  if (selectedAction) {
    const curKind = selectedAction.kind || "app";
    const curColor = selectedAction.color || "";
    const targetInputHTML =
      curKind === "system"
        ? `<select id="lc-edit-target">
            ${sysPresets
              .map(
                (p) =>
                  `<option value="${esc(p.target)}" ${selectedAction.target === p.target ? "selected" : ""}>${esc(getLang() === "zh" ? p.label_zh : p.label)} (${esc(p.target)})</option>`,
              )
              .join("")}
          </select>`
        : `<input type="text" id="lc-edit-target" value="${esc(selectedAction.target)}" placeholder="${esc(placeholderForKind(curKind, status?.os))}" />`;
    inspectorHTML = `
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("launcher.inspectorEdit"))}</h2>
        <button type="button" class="btn small primary" id="lc-switch-add">+ ${esc(t("launcher.inspectorAdd"))}</button>
      </div>
      <div class="grid-2">
        <label class="field">
          <span>${esc(t("launcher.form.kind"))}</span>
          <select id="lc-edit-kind">
            ${["app", "url", "folder", "command", "system"]
              .map(
                (k) =>
                  `<option value="${k}" ${curKind === k ? "selected" : ""}>${esc(t(`launcher.kind.${k}`))}</option>`,
              )
              .join("")}
          </select>
        </label>
        <label class="field">
          <span>${esc(t("launcher.form.label"))}</span>
          <input type="text" id="lc-edit-label" value="${esc(selectedAction.label)}" maxlength="32" />
        </label>
      </div>
      <label class="field">
        <span>${esc(t("launcher.form.target"))}</span>
        ${targetInputHTML}
      </label>
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("launcher.form.color"))}</div>
        <div class="color-swatches">
          ${SWATCHES.map((c) => {
            if (!c) {
              return `<button type="button" class="btn small ${curColor === "" ? "primary" : ""}" data-edit-swatch="" style="height:24px;padding:0 8px;font-size:11px">${esc(t("launcher.colorNone"))}</button>`;
            }
            return `<button type="button" class="swatch ${curColor === c ? "active" : ""}" data-edit-swatch="${c}" style="background:${c}"></button>`;
          }).join("")}
        </div>
      </div>
      <div class="row-between" style="margin-top:4px">
        <div class="btn-group">
          <button type="button" class="btn small primary" id="lc-edit-apply">${esc(t("launcher.form.apply"))}</button>
          <button type="button" class="btn small" id="lc-edit-test">${esc(t("common.test"))}</button>
        </div>
        <button type="button" class="btn small danger" id="lc-edit-del">${esc(t("common.delete"))}</button>
      </div>`;
  } else {
    const form = uiState.customForm || { kind: "url", label: "", target: "", color: SWATCHES[0] };
    const scanned = uiState.scannedApps || null;
    const query = (uiState.scanQuery || "").toLowerCase();
    const filteredApps = scanned
      ? scanned.filter(
          (a) => a.label.toLowerCase().includes(query) || a.target.toLowerCase().includes(query),
        )
      : [];

    const addBodyHTML =
      addTab === "system"
        ? `
          <div class="scanner-grid" style="grid-template-columns:1fr;max-height:calc(100vh - 340px)">
            ${sysPresets
              .map((p) => {
                const exists = actions.some((x) => x.kind === "system" && x.target === p.target);
                const lbl = getLang() === "zh" ? p.label_zh : p.label;
                return `
                  <div class="list-row" style="padding:6px 9px">
                    <div class="row-main">
                      <div class="app-thumb" style="width:28px;height:28px;background:rgba(30,58,95,0.45);color:${esc(p.color)}">${renderSystemIconSVG(p.icon, 16)}</div>
                      <div style="min-width:0">
                        <div class="row-title" style="font-size:12.5px">${esc(lbl)}</div>
                        <div class="hint mono" style="margin:0;font-size:11px">${esc(p.target)}</div>
                      </div>
                    </div>
                    <div class="btn-group">
                      <button type="button" class="btn small" data-test-sys="${esc(p.target)}">${esc(t("common.test"))}</button>
                      <button type="button" class="btn small ${exists ? "" : "primary"}" data-add-sys="${esc(p.target)}" ${exists ? "disabled" : ""}>${esc(t("common.add"))}</button>
                    </div>
                  </div>`;
              })
              .join("")}
          </div>`
        : addTab === "scan"
          ? `
          <div class="btn-group" style="width:100%">
            <button type="button" class="btn small primary" id="lc-scan-btn">${esc(t(scanned ? "launcher.rescanApps" : "launcher.scanApps"))}</button>
            ${
              scanned
                ? `<input type="search" id="lc-scan-search" value="${esc(uiState.scanQuery || "")}" placeholder="${esc(t("launcher.searchApps"))}" style="flex:1;min-width:140px;background:var(--bg-subtle);border:1px solid var(--border);color:var(--text);border-radius:7px;padding:5px 9px;font-size:12.5px" />`
                : ""
            }
          </div>
          ${
            scanned
              ? `<div class="scanner-grid" style="grid-template-columns:1fr;max-height:calc(100vh - 370px)">
                  ${filteredApps
                    .map((a) => {
                      const exists = actions.some((x) => x.target === a.target);
                      const icon = a.icon
                        ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
                        : esc(a.label.slice(0, 2).toUpperCase());
                      return `
                      <div class="list-row" style="padding:6px 9px">
                        <div class="row-main">
                          <div class="app-thumb" style="width:28px;height:28px;background:#1e3a5f">${icon}</div>
                          <div style="min-width:0"><div class="row-title" style="font-size:12.5px">${esc(a.label)}</div></div>
                        </div>
                        <button type="button" class="btn small ${exists ? "" : "primary"}" data-add-scanned="${esc(a.target)}" ${exists ? "disabled" : ""}>${esc(t("common.add"))}</button>
                      </div>`;
                    })
                    .join("")}
                </div>`
              : `<div class="hint">${esc(t("launcher.scanPrompt"))}</div>`
          }`
          : `
          <div class="grid-2">
            <label class="field">
              <span>${esc(t("launcher.form.kind"))}</span>
              <select id="lc-new-kind">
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
              <input type="text" id="lc-new-label" value="${esc(form.label)}" maxlength="32" />
            </label>
          </div>
          <label class="field">
            <span>${esc(t("launcher.form.target"))}</span>
            <input type="text" id="lc-new-target" value="${esc(form.target)}" placeholder="${esc(placeholderForKind(form.kind, status?.os))}" />
          </label>
          <div>
            <div class="kpi-label" style="margin-bottom:6px">${esc(t("launcher.form.color"))}</div>
            <div class="color-swatches">
              ${SWATCHES.map((c) => {
                if (!c) {
                  return `<button type="button" class="btn small ${(form.color || "") === "" ? "primary" : ""}" data-new-swatch="" style="height:24px;padding:0 8px;font-size:11px">${esc(t("launcher.colorNone"))}</button>`;
                }
                return `<button type="button" class="swatch ${form.color === c ? "active" : ""}" data-new-swatch="${c}" style="background:${c}"></button>`;
              }).join("")}
            </div>
          </div>
          <div class="btn-group">
            <button type="button" class="btn small primary" id="lc-new-submit">${esc(t("launcher.form.add"))}</button>
            <button type="button" class="btn small" id="lc-new-test">${esc(t("common.test"))}</button>
          </div>`;

    inspectorHTML = `
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("launcher.inspectorAdd"))}</h2>
        <div class="seg-control">
          <button type="button" class="seg-btn ${addTab === "scan" ? "active" : ""}" data-add-tab="scan">${esc(t("launcher.tabScan"))}</button>
          <button type="button" class="seg-btn ${addTab === "system" ? "active" : ""}" data-add-tab="system">${esc(t("launcher.tabSystem"))}</button>
          <button type="button" class="seg-btn ${addTab === "custom" ? "active" : ""}" data-add-tab="custom">${esc(t("launcher.tabCustom"))}</button>
        </div>
      </div>
      ${addBodyHTML}`;
  }

  root.innerHTML = `
    <div class="save-bar">
      <div class="btn-group">
        <span class="badge ${dirty ? "warn" : "ok"}">${esc(dirty ? t("common.unsaved") : `${actions.length} · ${cols}×${rows}`)}</span>
        <span class="hint" style="margin:0">${esc(t("launcher.hint"))}</span>
      </div>
      <div class="btn-group">
        <button type="button" class="btn small" id="lc-revert" ${dirty ? "" : "disabled"}>${esc(t("common.revert"))}</button>
        <button type="button" class="btn small primary" id="lc-save" ${dirty ? "" : "disabled"}>${esc(t("common.savePush"))}</button>
      </div>
    </div>

    <div class="monitor-editor">
      <section class="card stack" style="gap:12px">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("launcher.preview"))}</h2>
          <div class="btn-group">
            <span class="kpi-label">${esc(t("launcher.gridSize"))}</span>
            <div class="seg-control">${gridBtnsHTML}</div>
          </div>
        </div>

        <div id="lc-preview-mount"></div>

        <div class="row-between">
          <span class="hint" style="margin:0">${esc(t("launcher.pageInfo", { cur: uiState.launcherPage + 1, total: totalPages }))}</span>
          <div class="btn-group">
            <button type="button" class="btn small" id="lc-prev-page" ${uiState.launcherPage === 0 ? "disabled" : ""}>‹</button>
            <button type="button" class="btn small" id="lc-next-page" ${uiState.launcherPage >= totalPages - 1 ? "disabled" : ""}>›</button>
          </div>
        </div>
      </section>

      <section class="card stack" style="gap:11px">
        ${inspectorHTML}
      </section>
    </div>
  `;

  renderLauncherPreview(root.querySelector("#lc-preview-mount"), {
    hostName: draft.host_name || status?.host_name || "ondee",
    actions,
    cols,
    rows,
    pageIndex: uiState.launcherPage,
    selectedIndex: selIdx,
    onSelectAction: (idx) => {
      uiState.selectedActionIdx = idx;
      rerender();
    },
    onClickEmpty: () => {
      uiState.selectedActionIdx = -1;
      rerender();
    },
    onReorder: (from, to) => {
      onMutate((d) => {
        const [moved] = d.actions.splice(from, 1);
        d.actions.splice(to, 0, moved);
      });
      uiState.selectedActionIdx = to;
      rerender();
    },
  });

  root.querySelectorAll("[data-grid]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const [c, r] = btn.dataset.grid.split("x").map(Number);
      onMutate((d) => {
        d.launcher = { cols: c, rows: r };
      });
    });
  });

  root.querySelector("#lc-prev-page")?.addEventListener("click", () => {
    uiState.launcherPage = Math.max(0, uiState.launcherPage - 1);
    rerender();
  });
  root.querySelector("#lc-next-page")?.addEventListener("click", () => {
    uiState.launcherPage = Math.min(totalPages - 1, uiState.launcherPage + 1);
    rerender();
  });

  // Edit inspector bindings
  root.querySelector("#lc-switch-add")?.addEventListener("click", () => {
    uiState.selectedActionIdx = -1;
    rerender();
  });
  root.querySelectorAll("[data-edit-swatch]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const color = btn.dataset.editSwatch;
      onMutate((d) => {
        if (d.actions[selIdx]) d.actions[selIdx].color = color;
      });
    });
  });
  root.querySelector("#lc-edit-kind")?.addEventListener("change", (e) => {
    const nextKind = e.target.value;
    onMutate((d) => {
      if (!d.actions[selIdx]) return;
      d.actions[selIdx].kind = nextKind;
      if (nextKind === "system" && !sysPresets.some((p) => p.target === d.actions[selIdx].target)) {
        const first = sysPresets[0];
        if (first) {
          d.actions[selIdx].target = first.target;
          d.actions[selIdx].icon = first.icon;
          if (!d.actions[selIdx].color) d.actions[selIdx].color = first.color;
        }
      }
    });
  });
  root.querySelector("#lc-edit-apply")?.addEventListener("click", () => {
    const kind = root.querySelector("#lc-edit-kind")?.value || "app";
    const label = root.querySelector("#lc-edit-label")?.value.trim();
    const target = root.querySelector("#lc-edit-target")?.value.trim();
    if (!label || !target) {
      toast("Label & target required", true);
      return;
    }
    const nextIcon = kind === "system" ? `sys:${target}` : selectedAction.icon;
    onMutate((d) => {
      if (d.actions[selIdx]) {
        d.actions[selIdx] = { ...d.actions[selIdx], kind, label, target, icon: nextIcon };
      }
    });
  });
  root.querySelector("#lc-edit-test")?.addEventListener("click", async () => {
    const kind = root.querySelector("#lc-edit-kind")?.value || selectedAction?.kind || "app";
    const target = root.querySelector("#lc-edit-target")?.value.trim() || selectedAction?.target;
    try {
      const res = await api.testAction(kind, target);
      toast(t("launcher.testOk", { mode: res.mode || "ok" }));
    } catch (err) {
      toast(err.message, true);
    }
  });
  root.querySelector("#lc-edit-del")?.addEventListener("click", () => {
    onMutate((d) => {
      d.actions.splice(selIdx, 1);
    });
    uiState.selectedActionIdx = -1;
    rerender();
  });

  // Add inspector bindings
  root.querySelectorAll("[data-add-tab]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.launcherAddTab = btn.dataset.addTab;
      rerender();
    });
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
  root.querySelector("#lc-scan-search")?.addEventListener("input", (e) => {
    uiState.scanQuery = e.target.value;
    rerender();
    const el = root.querySelector("#lc-scan-search");
    if (el) {
      el.focus();
      el.setSelectionRange(el.value.length, el.value.length);
    }
  });
  root.querySelectorAll("[data-add-sys]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const target = btn.dataset.addSys;
      const preset = sysPresets.find((p) => p.target === target);
      if (!preset) return;
      const label = getLang() === "zh" ? preset.label_zh : preset.label;
      onMutate((d) => {
        d.actions.push({
          id: slugId(`sys-${preset.target}`, d.actions),
          kind: "system",
          label,
          target: preset.target,
          icon: preset.icon,
          color: preset.color,
        });
      });
    });
  });
  root.querySelectorAll("[data-test-sys]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        const res = await api.testAction("system", btn.dataset.testSys);
        toast(t("launcher.testOk", { mode: res.mode || "executed" }));
      } catch (err) {
        toast(err.message, true);
      }
    });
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
          color: "",
        });
      });
    });
  });

  if (!uiState.customForm) {
    uiState.customForm = { kind: "url", label: "", target: "", color: SWATCHES[0] };
  }
  root.querySelector("#lc-new-kind")?.addEventListener("change", (e) => {
    uiState.customForm.kind = e.target.value;
    rerender();
  });
  root.querySelector("#lc-new-label")?.addEventListener("input", (e) => {
    uiState.customForm.label = e.target.value;
  });
  root.querySelector("#lc-new-target")?.addEventListener("input", (e) => {
    uiState.customForm.target = e.target.value;
  });
  root.querySelectorAll("[data-new-swatch]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.customForm.color = btn.dataset.newSwatch;
      rerender();
    });
  });
  root.querySelector("#lc-new-submit")?.addEventListener("click", () => {
    const { kind, color } = uiState.customForm;
    const label = (uiState.customForm.label || "").trim();
    const target = (uiState.customForm.target || "").trim();
    if (!label || !target) {
      toast("Label & target required", true);
      return;
    }
    onMutate((d) => {
      d.actions.push({ id: slugId(label, d.actions), kind, label, target, icon: "", color });
    });
    uiState.customForm = { kind, label: "", target: "", color };
    rerender();
  });
  root.querySelector("#lc-new-test")?.addEventListener("click", async () => {
    try {
      const res = await api.testAction(uiState.customForm.kind, uiState.customForm.target);
      toast(t("launcher.testOk", { mode: res.mode || "ok" }));
    } catch (err) {
      toast(err.message, true);
    }
  });

  root.querySelector("#lc-save")?.addEventListener("click", onSave);
  root.querySelector("#lc-revert")?.addEventListener("click", onRevert);
}
