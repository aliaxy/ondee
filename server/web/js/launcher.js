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

function kindIconToken(kind) {
  if (kind === "url") return "sys:kind_url";
  if (kind === "folder") return "sys:kind_folder";
  if (kind === "command") return "sys:kind_command";
  if (kind === "hotkey") return "sys:kind_hotkey";
  return "";
}

function actionCategory(action) {
  const k = action?.kind || "app";
  if (k === "app" || k === "url" || k === "folder") return "launch";
  return "automation";
}

function renderGroupedKindOptions(selectedKind, includeSystem = false) {
  const opt = (k) =>
    `<option value="${k}" ${selectedKind === k ? "selected" : ""}>${esc(t(`launcher.kind.${k}`))}</option>`;
  const launchGroup = `<optgroup label="${esc(t("launcher.groupLaunch"))}">${["app", "url", "folder"].map(opt).join("")}</optgroup>`;
  const autoGroup = `<optgroup label="${esc(t("launcher.groupAutomation"))}">${["hotkey", "command"].map(opt).join("")}</optgroup>`;
  const sysGroup = includeSystem
    ? `<optgroup label="${esc(t("launcher.groupSystem"))}">${opt("system")}</optgroup>`
    : "";
  return `${autoGroup}${launchGroup}${sysGroup}`;
}

function collectPlacedActionIds(pages) {
  const placed = new Set();
  for (const p of pages || []) {
    for (const c of p.cards || []) {
      if (c.type === "action_tile" && c.action_id) placed.add(c.action_id);
      if (c.type === "action_grid" && Array.isArray(c.action_ids)) {
        for (const id of c.action_ids) placed.add(id);
      }
    }
  }
  return placed;
}

function placeActionOnCanvas(draft, actionId) {
  if (!Array.isArray(draft.pages) || draft.pages.length === 0) {
    draft.pages = [{ id: "launcher", title: "Launcher", cols: 12, rows: 4, cards: [] }];
  }
  const COLS = 12;
  const ROWS = 4;
  const findSlot = (page, w, h) => {
    const pCols = page.cols || COLS;
    const pRows = page.rows || ROWS;
    const occ = Array.from({ length: pRows }, () => Array(pCols).fill(false));
    for (const c of page.cards || []) {
      for (let r = c.y; r < c.y + c.h; r++) {
        for (let col = c.x; col < c.x + c.w; col++) {
          if (r >= 0 && r < pRows && col >= 0 && col < pCols) occ[r][col] = true;
        }
      }
    }
    for (let y = 0; y <= pRows - h; y++) {
      for (let x = 0; x <= pCols - w; x++) {
        let ok = true;
        for (let r = y; r < y + h && ok; r++) {
          for (let col = x; col < x + w; col++) {
            if (occ[r][col]) {
              ok = false;
              break;
            }
          }
        }
        if (ok) return { x, y, w, h };
      }
    }
    return null;
  };
  const nextCardId = (page) => {
    const used = new Set((page.cards || []).map((c) => c.id));
    let n = 1;
    while (used.has(`tile-${n}`)) n++;
    return `tile-${n}`;
  };

  // Prefer pages already containing launcher tiles, then any page with space.
  const order = [...draft.pages.keys()].sort((a, b) => {
    const aHas = (draft.pages[a].cards || []).some((c) => c.type === "action_tile");
    const bHas = (draft.pages[b].cards || []).some((c) => c.type === "action_tile");
    return Number(bHas) - Number(aHas);
  });
  for (const idx of order) {
    const page = draft.pages[idx];
    const slot = findSlot(page, 3, 2) || findSlot(page, 2, 1);
    if (slot) {
      page.cards = page.cards || [];
      page.cards.push({
        id: nextCardId(page),
        type: "action_tile",
        x: slot.x,
        y: slot.y,
        w: slot.w,
        h: slot.h,
        action_id: actionId,
      });
      return { pageTitle: page.title || page.id, createdNewPage: false };
    }
  }
  if (draft.pages.length < 8) {
    const usedIds = new Set(draft.pages.map((p) => p.id));
    let n = draft.pages.length + 1;
    while (usedIds.has(`launcher-${n}`)) n++;
    const newPage = {
      id: `launcher-${n}`,
      title: `Launcher ${n}`,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: "tile-1",
          type: "action_tile",
          x: 0,
          y: 0,
          w: 3,
          h: 2,
          action_id: actionId,
        },
      ],
    };
    draft.pages.push(newPage);
    return { pageTitle: newPage.title, createdNewPage: true };
  }
  return null;
}

export function renderLauncher(root, ctx) {
  const { draft, dirty, status, uiState, onMutate, onSave, onRevert, toast, rerender } = ctx;
  const actions = draft.actions || [];
  const placedIds = collectPlacedActionIds(draft.pages);
  const missingIds = new Set(status?.missing_action_ids || []);
  const sysPresets = status?.system_actions || [];

  if (uiState.selectedActionIdx != null && uiState.selectedActionIdx >= actions.length) {
    uiState.selectedActionIdx = -1;
  }
  const selIdx = uiState.selectedActionIdx ?? -1;
  const selectedAction = selIdx >= 0 ? actions[selIdx] : null;
  const addTab = uiState.launcherAddTab === "custom" ? "custom" : "scan";
  const libFilter =
    uiState.launcherFilter === "launch" || uiState.launcherFilter === "automation"
      ? uiState.launcherFilter
      : "all";
  const libQuery = (uiState.launcherQuery || "").trim().toLowerCase();

  // Auto-scan local desktop apps once when viewing Scan Apps tab so the right column is never a blank stub.
  if (
    !selectedAction &&
    addTab === "scan" &&
    uiState.scannedApps == null &&
    !uiState.scanningApps
  ) {
    uiState.scanningApps = true;
    api
      .scanApps()
      .then((list) => {
        uiState.scannedApps = Array.isArray(list) ? list : [];
      })
      .catch((err) => {
        uiState.scannedApps = [];
        toast(err.message, true);
      })
      .finally(() => {
        uiState.scanningApps = false;
        rerender();
      });
  }

  const counts = { all: actions.length, launch: 0, automation: 0 };
  for (const a of actions) {
    counts[actionCategory(a)] += 1;
  }

  const filteredEntries = actions
    .map((a, idx) => ({ a, idx }))
    .filter(({ a }) => {
      if (libFilter !== "all" && actionCategory(a) !== libFilter) return false;
      if (!libQuery) return true;
      return (
        String(a.label || "")
          .toLowerCase()
          .includes(libQuery) ||
        String(a.target || "")
          .toLowerCase()
          .includes(libQuery)
      );
    });

  const canReorder = libFilter === "all" && !libQuery;

  const listHTML =
    actions.length === 0
      ? `<div class="empty-state">
          <div class="empty-state-icon" aria-hidden="true">
            <svg aria-hidden="true" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
              <path d="M11 2.5 4.5 11h5l-1 6.5L15.5 9h-5l.5-6.5Z" />
            </svg>
          </div>
          <div class="empty-state-title">${esc(t("canvas.noSavedActions"))}</div>
          <div class="empty-state-sub">${esc(t("integrations.libraryHint"))}</div>
        </div>`
      : filteredEntries.length === 0
        ? `<div class="empty-state compact">
            <div class="empty-state-sub">${esc(t("launcher.filterEmpty"))}</div>
          </div>`
        : filteredEntries
            .map(({ a, idx }) => {
              const effIcon = a.icon || kindIconToken(a.kind || "app");
              const isSys = String(effIcon).startsWith("sys:");
              const isImg = !isSys && Boolean(effIcon);
              const iconHTML = isSys
                ? renderSystemIconSVG(effIcon, 18)
                : effIcon
                  ? `<img src="/api/console/icons/${encodeURIComponent(effIcon)}.png" alt="" />`
                  : esc((a.label || "?").slice(0, 2).toUpperCase());
              const isPlaced = placedIds.has(a.id);
              const isMissing = missingIds.has(a.id);
              const isSelected = idx === selIdx;
              return `
                <div class="list-row ${isSelected ? "selected" : ""}" ${canReorder ? 'draggable="true"' : ""} data-act-row="${idx}">
                  <div class="row-main" style="cursor:pointer" data-sel-act="${idx}">
                    <div class="app-thumb ${isImg ? "app-thumb-img" : ""}">${iconHTML}</div>
                    <div style="min-width:0">
                      <div class="row-title">
                        <span>${esc(a.label)}</span>
                        <span class="badge small">${esc(t(`launcher.kind.${a.kind || "app"}`))}</span>
                        ${isPlaced ? "" : `<span class="badge small warn">${esc(t("launcher.notPlaced"))}</span>`}
                        ${isMissing ? `<span class="badge small warn" title="${esc(t("bundle.warnMissing"))}">${esc(t("launcher.missingTarget"))}</span>` : ""}
                      </div>
                      <div class="row-sub mono">${esc(a.target)}</div>
                    </div>
                  </div>
                  <div class="btn-group">
                    ${isPlaced ? "" : `<button type="button" class="btn small primary" data-row-place="${idx}">${esc(t("launcher.placeOnCanvas"))}</button>`}
                    <button type="button" class="btn small" data-row-test="${idx}">${esc(t("common.test"))}</button>
                    <button type="button" class="btn small danger" data-row-del="${idx}">${esc(t("common.delete"))}</button>
                  </div>
                </div>`;
            })
            .join("");

  const playTinySVG = `<svg width="11" height="11" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7.5 5.6c0-.9 1-1.4 1.7-.9l9.7 6.4a1.1 1.1 0 0 1 0 1.8l-9.7 6.4c-.7.5-1.7 0-1.7-.9V5.6Z"/></svg>`;
  const plusTinySVG = `<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>`;

  const sysRibbonHTML = `
    <section class="card launcher-sys-ribbon">
      <div class="launcher-sys-ribbon-head">
        <div class="btn-group">
          <h2 class="launcher-sys-ribbon-title">${esc(t("launcher.sysSectionTitle"))}</h2>
          <span class="badge small">${esc(t("launcher.sysPlugPlay"))}</span>
        </div>
        <span class="hint" style="margin:0;font-size:11.5px">${esc(t("launcher.sysSectionHint"))}</span>
      </div>
      <div class="launcher-sys-strip">
        ${sysPresets
          .map((p) => {
            const lbl = getLang() === "zh" ? p.label_zh : p.label;
            const isOnCanvas = placedIds.has(`sys:${p.target}`);
            return `
              <div class="launcher-sys-chip ${isOnCanvas ? "on-canvas" : ""}">
                <span class="launcher-sys-well" style="--well-accent:${esc(p.color || "#38bdf8")}">${renderSystemIconSVG(p.icon, 15)}</span>
                <div class="launcher-sys-chip-meta">
                  <span class="launcher-sys-chip-name">${esc(lbl)}</span>
                  ${isOnCanvas ? `<span class="launcher-sys-chip-tag">${esc(t("launcher.onCanvas"))}</span>` : ""}
                </div>
                <div class="launcher-sys-chip-ops">
                  <button type="button" class="launcher-sys-ico-btn" data-test-sys="${esc(p.target)}" title="${esc(t("common.test"))}">${playTinySVG}</button>
                  <button type="button" class="launcher-sys-ico-btn primary" data-place-sys="${esc(p.target)}" title="${esc(t("launcher.placeOnCanvas"))}">${plusTinySVG}</button>
                </div>
              </div>`;
          })
          .join("")}
      </div>
    </section>`;

  let inspectorHTML = "";
  if (selectedAction) {
    const curKind = selectedAction.kind || "app";
    const targetInputHTML =
      curKind === "hotkey"
        ? renderHotkeyEditorHTML(
            ensureHotkeySteps(selectedAction.steps, selectedAction.target),
            status?.os,
            "lc-edit",
          )
        : curKind === "system"
          ? `<label class="field"><span>${esc(t("launcher.form.target"))}</span><select id="lc-edit-target">
              ${sysPresets
                .map(
                  (p) =>
                    `<option value="${esc(p.target)}" ${selectedAction.target === p.target ? "selected" : ""}>${esc(getLang() === "zh" ? p.label_zh : p.label)} (${esc(p.target)})</option>`,
                )
                .join("")}
            </select></label>`
          : `<label class="field"><span>${esc(t("launcher.form.target"))}</span><input type="text" id="lc-edit-target" value="${esc(selectedAction.target)}" placeholder="${esc(placeholderForKind(curKind, status?.os))}" /></label>`;
    inspectorHTML = `
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("launcher.inspectorEdit"))}</h2>
        <button type="button" class="btn small" id="lc-switch-add">+ ${esc(t("launcher.backToAdd"))}</button>
      </div>
      <div class="launcher-work-scroll">
        <div class="grid-2">
          <label class="field">
            <span>${esc(t("launcher.form.kind"))}</span>
            <select id="lc-edit-kind">
              ${renderGroupedKindOptions(curKind, true)}
            </select>
          </label>
          <label class="field">
            <span>${esc(t("launcher.form.label"))}</span>
            <input type="text" id="lc-edit-label" value="${esc(selectedAction.label)}" maxlength="32" />
          </label>
        </div>
        ${targetInputHTML}
        <div class="row-between" style="margin-top:8px">
          <div class="btn-group">
            <button type="button" class="btn small primary" id="lc-edit-apply">${esc(t("launcher.form.apply"))}</button>
            <button type="button" class="btn small" id="lc-edit-test">${esc(t("common.test"))}</button>
          </div>
          <button type="button" class="btn small danger" id="lc-edit-del">${esc(t("common.delete"))}</button>
        </div>
      </div>`;
  } else {
    const form = uiState.customForm || {
      kind: "hotkey",
      label: "",
      target: "",
      steps: [{ keys: "", delay_ms: 80 }],
    };
    const scanned = uiState.scannedApps || null;
    const isScanning = Boolean(uiState.scanningApps);
    const query = (uiState.scanQuery || "").toLowerCase();
    const filteredApps = scanned
      ? scanned.filter(
          (a) => a.label.toLowerCase().includes(query) || a.target.toLowerCase().includes(query),
        )
      : [];

    const addBodyHTML =
      addTab === "scan"
        ? `
          <div class="launcher-scan-bar">
            <input type="search" class="search-input" id="lc-scan-search" value="${esc(uiState.scanQuery || "")}" placeholder="${esc(t("launcher.searchApps"))}" />
            <button type="button" class="btn small" id="lc-scan-btn" ${isScanning ? "disabled" : ""}>${esc(t("launcher.rescanApps"))}</button>
          </div>
          <div class="launcher-work-scroll">
            ${
              isScanning
                ? `<div class="empty-state compact"><div class="empty-state-sub">${esc(t("launcher.scanningApps"))}</div></div>`
                : filteredApps.length > 0
                  ? `<div class="stack" style="gap:6px">
                      ${filteredApps
                        .map((a) => {
                          const exists = actions.some((x) => x.target === a.target);
                          const hasImg = Boolean(a.icon);
                          const icon = hasImg
                            ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
                            : esc(a.label.slice(0, 2).toUpperCase());
                          return `
                            <div class="list-row" style="padding:6px 9px">
                              <div class="row-main">
                                <div class="app-thumb ${hasImg ? "app-thumb-img" : ""}" style="width:28px;height:28px">${icon}</div>
                                <div style="min-width:0"><div class="row-title" style="font-size:12.5px">${esc(a.label)}</div></div>
                              </div>
                              <button type="button" class="btn small ${exists ? "" : "primary"}" data-add-scanned="${esc(a.target)}" ${exists ? "disabled" : ""}>${esc(t(exists ? "launcher.added" : "common.add"))}</button>
                            </div>`;
                        })
                        .join("")}
                    </div>`
                  : `<div class="empty-state compact"><div class="empty-state-sub">${esc(t("launcher.scanEmpty"))}</div></div>`
            }
          </div>`
        : `
          <div class="launcher-work-scroll">
            <div class="grid-2">
              <label class="field">
                <span>${esc(t("launcher.form.kind"))}</span>
                <select id="lc-new-kind">
                  ${renderGroupedKindOptions(form.kind, false)}
                </select>
              </label>
              <label class="field">
                <span>${esc(t("launcher.form.label"))}</span>
                <input type="text" id="lc-new-label" value="${esc(form.label)}" maxlength="32" />
              </label>
            </div>
            ${
              form.kind === "hotkey"
                ? renderHotkeyEditorHTML(
                    ensureHotkeySteps(form.steps, form.target),
                    status?.os,
                    "lc-new",
                  )
                : `<label class="field">
                    <span>${esc(t("launcher.form.target"))}</span>
                    <input type="text" id="lc-new-target" value="${esc(form.target)}" placeholder="${esc(placeholderForKind(form.kind, status?.os))}" />
                  </label>`
            }
            <div class="btn-group" style="margin-top:4px">
              <button type="button" class="btn small primary" id="lc-new-submit">${esc(t("common.add"))}</button>
              <button type="button" class="btn small" id="lc-new-test">${esc(t("common.test"))}</button>
            </div>
          </div>`;

    inspectorHTML = `
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("launcher.inspectorAdd"))}</h2>
        <div class="seg-control">
          <button type="button" class="seg-btn ${addTab === "scan" ? "active" : ""}" data-add-tab="scan">${esc(t("launcher.tabScan"))}</button>
          <button type="button" class="seg-btn ${addTab === "custom" ? "active" : ""}" data-add-tab="custom">${esc(t("launcher.tabCustom"))}</button>
        </div>
      </div>
      ${addBodyHTML}`;
  }

  const filterTabs = [
    ["all", t("launcher.filterAll"), counts.all],
    ["launch", t("launcher.filterLaunch"), counts.launch],
    ["automation", t("launcher.filterAutomation"), counts.automation],
  ];

  root.innerHTML = `
    <div class="launcher-shell">
      ${sysRibbonHTML}
      <div class="launcher-main-grid">
        <section class="card launcher-col launcher-lib-col">
          <div class="stack" style="gap:8px;flex-shrink:0">
            <div class="row-between">
              <div class="btn-group">
                <h2 style="margin:0;font-size:15px;font-weight:650">${esc(t("integrations.tabActions"))}</h2>
                <span class="badge">${actions.length}</span>
                ${dirty ? `<span class="badge warn">${esc(t("common.unsaved"))}</span>` : ""}
              </div>
              <div class="btn-group">
                <button type="button" class="btn small" id="lc-revert" ${dirty ? "" : "disabled"}>${esc(t("common.revert"))}</button>
                <button type="button" class="btn small primary" id="lc-save" ${dirty ? "" : "disabled"}>${esc(t("common.savePush"))}</button>
              </div>
            </div>
            <div class="launcher-filter-bar">
              <div class="seg-control">
                ${filterTabs
                  .map(
                    ([key, lbl, cnt]) =>
                      `<button type="button" class="seg-btn ${libFilter === key ? "active" : ""}" data-lib-filter="${key}">${esc(lbl)} <span class="launcher-cnt">${cnt}</span></button>`,
                  )
                  .join("")}
              </div>
              <input type="search" class="search-input launcher-lib-search" id="lc-lib-search" value="${esc(uiState.launcherQuery || "")}" placeholder="${esc(t("launcher.searchLibrary"))}" />
            </div>
          </div>
          <div class="launcher-list-scroll">
            <div class="stack" style="gap:6px">${listHTML}</div>
          </div>
        </section>

        <section class="card launcher-col launcher-work-col">
          ${inspectorHTML}
        </section>
      </div>
    </div>
  `;

  // Filter & search bindings
  root.querySelectorAll("[data-lib-filter]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.launcherFilter = btn.dataset.libFilter;
      rerender();
    });
  });
  root.querySelector("#lc-lib-search")?.addEventListener("input", (e) => {
    uiState.launcherQuery = e.target.value;
    rerender();
    const el = root.querySelector("#lc-lib-search");
    if (el) {
      el.focus();
      el.setSelectionRange(el.value.length, el.value.length);
    }
  });

  // Drag-and-drop reorder when showing all items
  let dragFrom = -1;
  if (canReorder) {
    root.querySelectorAll("[data-act-row]").forEach((row) => {
      const idx = Number(row.dataset.actRow);
      row.addEventListener("dragstart", () => {
        dragFrom = idx;
        row.classList.add("dragging");
      });
      row.addEventListener("dragend", () => row.classList.remove("dragging"));
      row.addEventListener("dragover", (e) => e.preventDefault());
      row.addEventListener("drop", (e) => {
        e.preventDefault();
        if (dragFrom >= 0 && dragFrom !== idx) {
          onMutate((d) => {
            const [moved] = d.actions.splice(dragFrom, 1);
            d.actions.splice(idx, 0, moved);
          });
          uiState.selectedActionIdx = idx;
        }
        dragFrom = -1;
      });
    });
  }

  root.querySelectorAll("[data-sel-act]").forEach((el) => {
    el.addEventListener("click", () => {
      uiState.selectedActionIdx = Number(el.dataset.selAct);
      rerender();
    });
  });
  root.querySelectorAll("[data-row-del]").forEach((btn) => {
    let armTimer = null;
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      if (btn.dataset.armed !== "1") {
        btn.dataset.armed = "1";
        btn.textContent = t("common.confirmShort");
        clearTimeout(armTimer);
        armTimer = setTimeout(() => {
          btn.dataset.armed = "";
          btn.textContent = t("common.delete");
        }, 3000);
        return;
      }
      clearTimeout(armTimer);
      const idx = Number(btn.dataset.rowDel);
      onMutate((d) => {
        d.actions.splice(idx, 1);
      });
      if (uiState.selectedActionIdx === idx) uiState.selectedActionIdx = -1;
    });
  });

  const handlePlaceResult = (result) => {
    if (!result) {
      toast(t("canvas.maxPagesReached"), true);
    } else if (result.createdNewPage) {
      toast(t("launcher.placedNewPageToast", { page: result.pageTitle }));
    } else {
      toast(t("launcher.placedToast", { page: result.pageTitle }));
    }
  };

  root.querySelectorAll("[data-row-place]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const a = actions[Number(btn.dataset.rowPlace)];
      if (!a) return;
      let result = null;
      onMutate((d) => {
        result = placeActionOnCanvas(d, a.id);
      });
      handlePlaceResult(result);
    });
  });
  root.querySelectorAll("[data-place-sys]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const target = btn.dataset.placeSys;
      if (!target) return;
      let result = null;
      onMutate((d) => {
        result = placeActionOnCanvas(d, `sys:${target}`);
      });
      handlePlaceResult(result);
    });
  });
  root.querySelectorAll("[data-row-test]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const a = actions[Number(btn.dataset.rowTest)];
      if (!a) return;
      try {
        const res = await api.testAction(a.kind || "app", a.target, a.steps);
        toast(t("launcher.testOk", { mode: res.mode || "ok" }));
      } catch (err) {
        toast(err.message, true);
      }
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

  // Edit inspector bindings
  root.querySelector("#lc-switch-add")?.addEventListener("click", () => {
    uiState.selectedActionIdx = -1;
    rerender();
  });
  root.querySelector("#lc-edit-kind")?.addEventListener("change", (e) => {
    const nextKind = e.target.value;
    onMutate((d) => {
      if (!d.actions[selIdx]) return;
      d.actions[selIdx].kind = nextKind;
      if (nextKind === "hotkey") {
        d.actions[selIdx].steps = ensureHotkeySteps(d.actions[selIdx].steps);
        d.actions[selIdx].target = summarizeHotkeySteps(d.actions[selIdx].steps);
        d.actions[selIdx].icon = "sys:kind_hotkey";
      } else if (
        nextKind === "system" &&
        !sysPresets.some((p) => p.target === d.actions[selIdx].target)
      ) {
        const first = sysPresets[0];
        if (first) {
          d.actions[selIdx].target = first.target;
          d.actions[selIdx].icon = first.icon;
        }
      }
    });
  });
  let editHotkeySteps = selectedAction
    ? ensureHotkeySteps(selectedAction.steps, selectedAction.target)
    : [];
  if (selectedAction && (selectedAction.kind || "app") === "hotkey") {
    bindHotkeyEditor(root, {
      prefix: "lc-edit",
      steps: editHotkeySteps,
      onChange: (nextSteps, shouldRerender) => {
        editHotkeySteps = nextSteps;
        selectedAction.steps = nextSteps;
        selectedAction.target = summarizeHotkeySteps(nextSteps);
        if (shouldRerender) rerender();
      },
    });
  }
  root.querySelector("#lc-edit-apply")?.addEventListener("click", () => {
    const kind = root.querySelector("#lc-edit-kind")?.value || "app";
    const label = root.querySelector("#lc-edit-label")?.value.trim();
    if (kind === "hotkey") {
      const cleaned = editHotkeySteps.filter((s) => String(s.keys || "").trim());
      if (!label || cleaned.length === 0) {
        toast(t("hotkey.requiredErr"), true);
        return;
      }
      onMutate((d) => {
        if (d.actions[selIdx]) {
          d.actions[selIdx] = {
            ...d.actions[selIdx],
            kind: "hotkey",
            label,
            target: summarizeHotkeySteps(cleaned),
            steps: cleaned,
            icon: "sys:kind_hotkey",
          };
        }
      });
      return;
    }
    const target = root.querySelector("#lc-edit-target")?.value.trim();
    if (!label || !target) {
      toast("Label & target required", true);
      return;
    }
    const targetChanged =
      (selectedAction.target || "").trim() !== target || (selectedAction.kind || "app") !== kind;
    const nextIcon = kind === "system" ? `sys:${target}` : targetChanged ? "" : selectedAction.icon;
    onMutate((d) => {
      if (d.actions[selIdx]) {
        d.actions[selIdx] = {
          ...d.actions[selIdx],
          kind,
          label,
          target,
          steps: undefined,
          icon: nextIcon,
        };
      }
    });
  });
  root.querySelector("#lc-edit-test")?.addEventListener("click", async () => {
    const kind = root.querySelector("#lc-edit-kind")?.value || selectedAction?.kind || "app";
    const target = root.querySelector("#lc-edit-target")?.value.trim() || selectedAction?.target;
    const steps = kind === "hotkey" ? editHotkeySteps : undefined;
    try {
      const res = await api.testAction(kind, target, steps);
      toast(t("launcher.testOk", { mode: res.mode || "ok" }));
    } catch (err) {
      toast(err.message, true);
    }
  });
  const editDelBtn = root.querySelector("#lc-edit-del");
  if (editDelBtn) {
    let editDelTimer = null;
    editDelBtn.addEventListener("click", () => {
      if (editDelBtn.dataset.armed !== "1") {
        editDelBtn.dataset.armed = "1";
        editDelBtn.textContent = t("common.confirmShort");
        clearTimeout(editDelTimer);
        editDelTimer = setTimeout(() => {
          editDelBtn.dataset.armed = "";
          editDelBtn.textContent = t("common.delete");
        }, 3000);
        return;
      }
      clearTimeout(editDelTimer);
      onMutate((d) => {
        d.actions.splice(selIdx, 1);
      });
      uiState.selectedActionIdx = -1;
      rerender();
    });
  }

  // Add workspace bindings
  root.querySelectorAll("[data-add-tab]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.launcherAddTab = btn.dataset.addTab;
      rerender();
    });
  });
  root.querySelector("#lc-scan-btn")?.addEventListener("click", async () => {
    uiState.scanningApps = true;
    rerender();
    try {
      uiState.scannedApps = await api.scanApps();
      uiState.scanQuery = "";
    } catch (err) {
      toast(err.message, true);
    } finally {
      uiState.scanningApps = false;
      rerender();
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
        });
      });
    });
  });

  if (!uiState.customForm) {
    uiState.customForm = {
      kind: "hotkey",
      label: "",
      target: "",
      steps: [{ keys: "", delay_ms: 80 }],
    };
  }
  root.querySelector("#lc-new-kind")?.addEventListener("change", (e) => {
    uiState.customForm.kind = e.target.value;
    if (uiState.customForm.kind === "hotkey") {
      uiState.customForm.steps = ensureHotkeySteps(uiState.customForm.steps);
    }
    rerender();
  });
  root.querySelector("#lc-new-label")?.addEventListener("input", (e) => {
    uiState.customForm.label = e.target.value;
  });
  root.querySelector("#lc-new-target")?.addEventListener("input", (e) => {
    uiState.customForm.target = e.target.value;
  });
  if (uiState.customForm.kind === "hotkey" && !selectedAction && addTab === "custom") {
    bindHotkeyEditor(root, {
      prefix: "lc-new",
      steps: ensureHotkeySteps(uiState.customForm.steps),
      onChange: (nextSteps, shouldRerender) => {
        uiState.customForm.steps = nextSteps;
        uiState.customForm.target = summarizeHotkeySteps(nextSteps);
        if (shouldRerender) rerender();
      },
    });
  }
  root.querySelector("#lc-new-submit")?.addEventListener("click", () => {
    const { kind } = uiState.customForm;
    const label = (uiState.customForm.label || "").trim();
    if (kind === "hotkey") {
      const cleaned = ensureHotkeySteps(uiState.customForm.steps).filter((s) =>
        String(s.keys || "").trim(),
      );
      if (!label || cleaned.length === 0) {
        toast(t("hotkey.requiredErr"), true);
        return;
      }
      onMutate((d) => {
        d.actions.push({
          id: slugId(label, d.actions),
          kind: "hotkey",
          label,
          target: summarizeHotkeySteps(cleaned),
          steps: cleaned,
          icon: "sys:kind_hotkey",
        });
      });
      uiState.customForm = {
        kind: "hotkey",
        label: "",
        target: "",
        steps: [{ keys: "", delay_ms: 80 }],
      };
      rerender();
      return;
    }
    const target = (uiState.customForm.target || "").trim();
    if (!label || !target) {
      toast("Label & target required", true);
      return;
    }
    onMutate((d) => {
      d.actions.push({ id: slugId(label, d.actions), kind, label, target, icon: "" });
    });
    uiState.customForm = { kind, label: "", target: "", steps: [{ keys: "", delay_ms: 80 }] };
    rerender();
  });
  root.querySelector("#lc-new-test")?.addEventListener("click", async () => {
    try {
      const steps = uiState.customForm.kind === "hotkey" ? uiState.customForm.steps : undefined;
      const res = await api.testAction(uiState.customForm.kind, uiState.customForm.target, steps);
      toast(t("launcher.testOk", { mode: res.mode || "ok" }));
    } catch (err) {
      toast(err.message, true);
    }
  });

  root.querySelector("#lc-save")?.addEventListener("click", onSave);
  root.querySelector("#lc-revert")?.addEventListener("click", onRevert);
}
