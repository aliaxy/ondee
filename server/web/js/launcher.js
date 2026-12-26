import { api } from "./api.js";
import {
  bindHotkeyEditor,
  ensureHotkeySteps,
  renderHotkeyEditorHTML,
  summarizeHotkeySteps,
} from "./hotkey-editor.js";
import { getLang, t } from "./i18n.js";
import { renderSystemIconSVG } from "./preview.js";

const PLAY_SVG = `<svg width="11" height="11" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7.5 5.6c0-.9 1-1.4 1.7-.9l9.7 6.4a1.1 1.1 0 0 1 0 1.8l-9.7 6.4c-.7.5-1.7 0-1.7-.9V5.6Z"/></svg>`;
const PLUS_SVG = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>`;
const SEARCH_SVG = `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>`;
const SCAN_GRID_SVG = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/></svg>`;
const APP_KIND_SVG = `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="3.5" width="7" height="7" rx="1.8"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.8"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.8"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.8"/></svg>`;
const GHOST_PLUS_SVG = `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>`;
const CHECK_SVG = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"/></svg>`;

let activeEscHandler = null;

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

function tintForAction(action) {
  if (action?.color) return action.color;
  switch (action?.kind || "app") {
    case "url":
      return "#0ea5e9";
    case "folder":
      return "#f59e0b";
    case "hotkey":
      return "#a855f7";
    case "command":
      return "#10b981";
    default:
      return "#38bdf8";
  }
}

function actionCategory(action) {
  const k = action?.kind || "app";
  if (k === "app" || k === "url" || k === "folder") return "launch";
  return "automation";
}

function formatKeyToken(raw, isMac) {
  const k = String(raw || "")
    .trim()
    .toLowerCase();
  if (!k) return "";
  const macMap = {
    meta: "⌘",
    cmd: "⌘",
    command: "⌘",
    win: "⌘",
    super: "⌘",
    ctrl: "⌃",
    control: "⌃",
    alt: "⌥",
    option: "⌥",
    shift: "⇧",
    enter: "↵",
    return: "↵",
    backspace: "⌫",
    delete: "⌦",
    esc: "Esc",
    escape: "Esc",
    tab: "⇥",
    space: "Space",
    up: "↑",
    down: "↓",
    left: "←",
    right: "→",
  };
  const winMap = {
    meta: "Win",
    cmd: "Win",
    command: "Win",
    win: "Win",
    super: "Win",
    ctrl: "Ctrl",
    control: "Ctrl",
    alt: "Alt",
    option: "Alt",
    shift: "Shift",
    enter: "Enter",
    return: "Enter",
    backspace: "Bksp",
    delete: "Del",
    esc: "Esc",
    escape: "Esc",
    tab: "Tab",
    space: "Space",
    up: "↑",
    down: "↓",
    left: "←",
    right: "→",
  };
  const dict = isMac ? macMap : winMap;
  if (dict[k]) return dict[k];
  if (k.length === 1) return k.toUpperCase();
  if (/^f\d{1,2}$/.test(k)) return k.toUpperCase();
  return k.charAt(0).toUpperCase() + k.slice(1);
}

function renderKeycapsHTML(action, os) {
  const isMac = os === "darwin";
  const steps = ensureHotkeySteps(action.steps, action.target)
    .map((s) => String(s.keys || "").trim())
    .filter(Boolean);
  if (steps.length === 0) {
    return `<div class="sc-tile-sub mono">${esc(action.target || "—")}</div>`;
  }
  const html = steps
    .map((chord, idx) => {
      const caps = chord
        .split("+")
        .map((part) => formatKeyToken(part, isMac))
        .filter(Boolean)
        .map((tok) => `<span class="sc-keycap">${esc(tok)}</span>`)
        .join("");
      return `${idx > 0 ? `<span class="sc-keycap-arrow" aria-hidden="true">→</span>` : ""}${caps}`;
    })
    .join("");
  return `<div class="sc-keycaps">${html}</div>`;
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

function renderActionTileHTML(a, idx, { placedIds, missingIds, canReorder, os }) {
  const kind = a.kind || "app";
  const effIcon = a.icon || kindIconToken(kind);
  const isSys = String(effIcon).startsWith("sys:");
  const isImg = !isSys && Boolean(effIcon);
  const iconHTML = isSys
    ? renderSystemIconSVG(effIcon, 19)
    : isImg
      ? `<img src="/api/console/icons/${encodeURIComponent(effIcon)}.png" alt="" />`
      : kind === "app"
        ? APP_KIND_SVG
        : esc((a.label || "?").slice(0, 2).toUpperCase());
  const isPlaced = placedIds.has(a.id);
  const isMissing = missingIds.has(a.id);
  const tint = tintForAction(a);
  const statusBadge = isMissing
    ? `<span class="sc-pill-warn" title="${esc(t("bundle.warnMissing"))}">${esc(t("launcher.missingTarget"))}</span>`
    : isPlaced
      ? `<span class="sc-status-dot" title="${esc(t("launcher.onCanvas"))}"></span>`
      : `<span class="sc-pill-unplaced">${esc(t("launcher.notPlaced"))}</span>`;

  const bodyDetail =
    kind === "hotkey"
      ? renderKeycapsHTML(a, os)
      : `<div class="sc-tile-sub ${kind === "command" ? "mono" : ""}" title="${esc(a.target)}">${esc(a.target)}</div>`;

  return `
    <div class="sc-tile" style="--tile-tint:${esc(tint)}" ${canReorder ? 'draggable="true"' : ""} data-act-tile="${idx}">
      <div class="sc-tile-top">
        <div class="sc-tile-icon ${isImg ? "is-img" : ""}">${iconHTML}</div>
        <div class="sc-tile-ops">
          <button type="button" class="sc-ico-btn" data-tile-test="${idx}" title="${esc(t("common.test"))}" aria-label="${esc(t("common.test"))}">${PLAY_SVG}</button>
          <button type="button" class="sc-ico-btn accent" data-tile-place="${idx}" title="${esc(t("launcher.placeOnCanvas"))}" aria-label="${esc(t("launcher.placeOnCanvas"))}">${PLUS_SVG}</button>
        </div>
      </div>
      <div class="sc-tile-body">
        <div class="sc-tile-title-row">
          <span class="sc-tile-name">${esc(a.label)}</span>
          ${statusBadge}
        </div>
        ${bodyDetail}
      </div>
    </div>`;
}

function renderScanModalHTML(uiState, actions) {
  const scanned = uiState.scannedApps || null;
  const isScanning = Boolean(uiState.scanningApps);
  const query = (uiState.scanQuery || "").trim().toLowerCase();
  const filteredApps = scanned
    ? scanned.filter(
        (a) => a.label.toLowerCase().includes(query) || a.target.toLowerCase().includes(query),
      )
    : [];

  let bodyHTML = "";
  if (isScanning) {
    bodyHTML = `<div class="empty-state compact"><div class="empty-state-sub">${esc(t("launcher.scanningApps"))}</div></div>`;
  } else if (filteredApps.length === 0) {
    bodyHTML = `<div class="empty-state compact"><div class="empty-state-sub">${esc(t("launcher.scanEmpty"))}</div></div>`;
  } else {
    bodyHTML = `
      <div class="sc-app-picker-grid">
        ${filteredApps
          .map((a) => {
            const exists = actions.some((x) => x.target === a.target);
            const hasImg = Boolean(a.icon);
            const icon = hasImg
              ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
              : APP_KIND_SVG;
            return `
              <button type="button" class="sc-app-pick-row ${exists ? "added" : ""}" data-toggle-scanned="${esc(a.target)}">
                <span class="sc-app-pick-left">
                  <span class="sc-tile-icon sm ${hasImg ? "is-img" : ""}">${icon}</span>
                  <span class="sc-app-pick-name">${esc(a.label)}</span>
                </span>
                <span class="sc-app-pick-state">${exists ? `${CHECK_SVG} ${esc(t("launcher.added"))}` : `+ ${esc(t("common.add"))}`}</span>
              </button>`;
          })
          .join("")}
      </div>`;
  }

  return `
    <div class="sc-modal-backdrop" id="sc-modal-backdrop">
      <div class="sc-modal-sheet wide" role="dialog" aria-modal="true" aria-labelledby="sc-scan-modal-title">
        <div class="sc-modal-head">
          <h3 id="sc-scan-modal-title">${esc(t("launcher.scanModalTitle"))}</h3>
          <div class="btn-group">
            <button type="button" class="btn small" id="sc-scan-rescan" ${isScanning ? "disabled" : ""}>${esc(t("launcher.rescanApps"))}</button>
            <button type="button" class="btn small primary" data-close-modal>${esc(t("launcher.done"))}</button>
          </div>
        </div>
        <label class="sc-search-pill full">
          ${SEARCH_SVG}
          <input type="search" id="sc-scan-search" value="${esc(uiState.scanQuery || "")}" placeholder="${esc(t("launcher.scanModalSearch"))}" />
        </label>
        ${bodyHTML}
      </div>
    </div>`;
}

function renderEditModalHTML(uiState, status, sysPresets) {
  const isEdit = uiState.launcherEditIdx != null && uiState.launcherEditIdx >= 0;
  const form = uiState.launcherModalForm || {
    kind: "hotkey",
    label: "",
    target: "",
    steps: [{ keys: "", delay_ms: 80 }],
  };
  const kind = form.kind || "hotkey";

  const kindCards = [
    { key: "hotkey", icon: renderSystemIconSVG("sys:kind_hotkey", 18) },
    { key: "url", icon: renderSystemIconSVG("sys:kind_url", 18) },
    { key: "folder", icon: renderSystemIconSVG("sys:kind_folder", 18) },
    { key: "command", icon: renderSystemIconSVG("sys:kind_command", 18) },
    { key: "app", icon: APP_KIND_SVG },
  ];

  let targetBlockHTML = "";
  if (kind === "hotkey") {
    targetBlockHTML = renderHotkeyEditorHTML(
      ensureHotkeySteps(form.steps, form.target),
      status?.os,
      "sc-modal",
    );
  } else if (kind === "system") {
    targetBlockHTML = `
      <label class="field">
        <span>${esc(t("launcher.form.target"))}</span>
        <select id="sc-modal-target">
          ${sysPresets
            .map(
              (p) =>
                `<option value="${esc(p.target)}" ${form.target === p.target ? "selected" : ""}>${esc(getLang() === "zh" ? p.label_zh : p.label)} (${esc(p.target)})</option>`,
            )
            .join("")}
        </select>
      </label>`;
  } else {
    targetBlockHTML = `
      <label class="field">
        <span>${esc(t("launcher.form.target"))}</span>
        <input type="text" id="sc-modal-target" value="${esc(form.target || "")}" placeholder="${esc(placeholderForKind(kind, status?.os))}" />
      </label>`;
  }

  return `
    <div class="sc-modal-backdrop" id="sc-modal-backdrop">
      <div class="sc-modal-sheet" role="dialog" aria-modal="true" aria-labelledby="sc-edit-modal-title">
        <div class="sc-modal-head">
          <h3 id="sc-edit-modal-title">${esc(t(isEdit ? "launcher.inspectorEdit" : "launcher.ghostNew"))}</h3>
          <button type="button" class="btn small" data-close-modal>${esc(t("common.cancel"))}</button>
        </div>
        <div class="sc-kind-cards">
          ${kindCards
            .map(
              (item) => `
                <button type="button" class="sc-kind-card ${kind === item.key ? "active" : ""}" data-modal-kind="${item.key}">
                  <span class="sc-kind-card-ico">${item.icon}</span>
                  <span>${esc(t(`launcher.kind.${item.key}`))}</span>
                </button>`,
            )
            .join("")}
        </div>
        <label class="field">
          <span>${esc(t("launcher.form.label"))}</span>
          <input type="text" id="sc-modal-label" value="${esc(form.label || "")}" maxlength="32" />
        </label>
        ${targetBlockHTML}
        <div class="sc-modal-foot">
          <div class="btn-group">
            <button type="button" class="btn small" id="sc-modal-test">${PLAY_SVG} ${esc(t("common.test"))}</button>
            ${isEdit ? `<button type="button" class="btn small danger" id="sc-modal-del">${esc(t("common.delete"))}</button>` : ""}
          </div>
          <div class="btn-group">
            <button type="button" class="btn small" data-close-modal>${esc(t("common.cancel"))}</button>
            <button type="button" class="btn small primary" id="sc-modal-save">${esc(t(isEdit ? "launcher.saveShortcut" : "launcher.addShortcut"))}</button>
          </div>
        </div>
      </div>
    </div>`;
}

export function renderLauncher(root, ctx) {
  const { draft, dirty, status, uiState, onMutate, onSave, onRevert, toast, rerender } = ctx;
  const actions = draft.actions || [];
  const placedIds = collectPlacedActionIds(draft.pages);
  const missingIds = new Set(status?.missing_action_ids || []);
  const sysPresets = status?.system_actions || [];

  if (activeEscHandler) {
    document.removeEventListener("keydown", activeEscHandler);
    activeEscHandler = null;
  }

  if (uiState.launcherEditIdx != null && uiState.launcherEditIdx >= actions.length) {
    uiState.launcherEditIdx = -1;
    if (uiState.launcherModal === "edit") uiState.launcherModal = null;
  }

  const validFilters = new Set(["all", "launch", "automation", "system"]);
  const filter = validFilters.has(uiState.launcherFilter) ? uiState.launcherFilter : "all";
  const query = (uiState.launcherQuery || "").trim().toLowerCase();

  const launchAll = [];
  const autoAll = [];
  actions.forEach((a, idx) => {
    if (actionCategory(a) === "launch") launchAll.push({ a, idx });
    else autoAll.push({ a, idx });
  });

  const matchAction = ({ a }) => {
    if (!query) return true;
    return (
      String(a.label || "")
        .toLowerCase()
        .includes(query) ||
      String(a.target || "")
        .toLowerCase()
        .includes(query)
    );
  };
  const matchSys = (p) => {
    if (!query) return true;
    return (
      String(p.label || "")
        .toLowerCase()
        .includes(query) ||
      String(p.label_zh || "")
        .toLowerCase()
        .includes(query) ||
      String(p.target || "")
        .toLowerCase()
        .includes(query)
    );
  };

  const launchFiltered = launchAll.filter(matchAction);
  const autoFiltered = autoAll.filter(matchAction);
  const sysFiltered = sysPresets.filter(matchSys);
  const canReorder = filter === "all" && !query;

  const totalCount = launchAll.length + autoAll.length + sysPresets.length;
  const filterTabs = [
    ["all", t("launcher.filterAll"), totalCount],
    ["launch", t("launcher.filterLaunch"), launchAll.length],
    ["automation", t("launcher.filterAutomation"), autoAll.length],
    ["system", t("launcher.filterSystem"), sysPresets.length],
  ];

  const showLaunch = filter === "all" || filter === "launch";
  const showAuto = filter === "all" || filter === "automation";
  const showSys = filter === "all" || filter === "system";

  const tileOpts = { placedIds, missingIds, canReorder, os: status?.os };

  const launchSectionHTML = showLaunch
    ? `
      <section class="sc-section">
        <div class="sc-sec-head">
          <div class="sc-sec-head-left">
            <h2 class="sc-sec-title">${esc(t("launcher.groupLaunch"))}</h2>
            <span class="sc-sec-badge">${launchFiltered.length}</span>
          </div>
          <span class="sc-sec-hint">${esc(t("launcher.launchSectionHint"))}</span>
        </div>
        <div class="sc-bento-grid">
          ${launchFiltered.map(({ a, idx }) => renderActionTileHTML(a, idx, tileOpts)).join("")}
          ${
            !query
              ? `<button type="button" class="sc-tile sc-ghost-tile" id="sc-ghost-launch">
                   ${GHOST_PLUS_SVG}
                   <span>${esc(t("launcher.ghostLaunch"))}</span>
                 </button>`
              : launchFiltered.length === 0
                ? `<div class="sc-empty-inline">${esc(t("launcher.filterEmpty"))}</div>`
                : ""
          }
        </div>
      </section>`
    : "";

  const autoSectionHTML = showAuto
    ? `
      <section class="sc-section">
        <div class="sc-sec-head">
          <div class="sc-sec-head-left">
            <h2 class="sc-sec-title">${esc(t("launcher.groupAutomation"))}</h2>
            <span class="sc-sec-badge">${autoFiltered.length}</span>
          </div>
          <span class="sc-sec-hint">${esc(t("launcher.autoSectionHint"))}</span>
        </div>
        <div class="sc-bento-grid">
          ${autoFiltered.map(({ a, idx }) => renderActionTileHTML(a, idx, tileOpts)).join("")}
          ${
            !query
              ? `<button type="button" class="sc-tile sc-ghost-tile" id="sc-ghost-new">
                   ${GHOST_PLUS_SVG}
                   <span>${esc(t("launcher.ghostNew"))}</span>
                 </button>`
              : autoFiltered.length === 0
                ? `<div class="sc-empty-inline">${esc(t("launcher.filterEmpty"))}</div>`
                : ""
          }
        </div>
      </section>`
    : "";

  const sysSectionHTML = showSys
    ? `
      <section class="sc-section">
        <div class="sc-sec-head">
          <div class="sc-sec-head-left">
            <h2 class="sc-sec-title">${esc(t("launcher.sysSectionTitle"))}</h2>
            <span class="sc-sec-badge">${esc(t("launcher.sysPlugPlay"))} · ${sysFiltered.length}</span>
          </div>
          <span class="sc-sec-hint">${esc(t("launcher.sysSectionHint"))}</span>
        </div>
        ${
          sysFiltered.length === 0
            ? `<div class="sc-empty-inline">${esc(t("launcher.filterEmpty"))}</div>`
            : `<div class="sc-sys-grid">
                ${sysFiltered
                  .map((p) => {
                    const lbl = getLang() === "zh" ? p.label_zh : p.label;
                    const isOnCanvas = placedIds.has(`sys:${p.target}`);
                    return `
                      <div class="sc-sys-tile ${isOnCanvas ? "on-canvas" : ""}" style="--tile-tint:${esc(p.color || "#38bdf8")}">
                        <div class="sc-sys-tile-top">
                          <span class="sc-tile-icon sm">${renderSystemIconSVG(p.icon, 16)}</span>
                          ${isOnCanvas ? `<span class="sc-status-dot" title="${esc(t("launcher.onCanvas"))}"></span>` : ""}
                        </div>
                        <div class="sc-sys-tile-foot">
                          <span class="sc-sys-tile-name" title="${esc(lbl)}">${esc(lbl)}</span>
                          <div class="sc-sys-tile-ops">
                            <button type="button" class="sc-ico-btn xs" data-test-sys="${esc(p.target)}" title="${esc(t("common.test"))}" aria-label="${esc(t("common.test"))}">${PLAY_SVG}</button>
                            <button type="button" class="sc-ico-btn xs accent" data-place-sys="${esc(p.target)}" title="${esc(t("launcher.placeOnCanvas"))}" aria-label="${esc(t("launcher.placeOnCanvas"))}">${PLUS_SVG}</button>
                          </div>
                        </div>
                      </div>`;
                  })
                  .join("")}
              </div>`
        }
      </section>`
    : "";

  const modalHTML =
    uiState.launcherModal === "scan"
      ? renderScanModalHTML(uiState, actions)
      : uiState.launcherModal === "edit"
        ? renderEditModalHTML(uiState, status, sysPresets)
        : "";

  root.innerHTML = `
    <div class="sc-page">
      <div class="sc-toolbar">
        <div class="seg-control">
          ${filterTabs
            .map(
              ([key, lbl, cnt]) =>
                `<button type="button" class="seg-btn ${filter === key ? "active" : ""}" data-sc-filter="${key}">${esc(lbl)} <span class="sc-seg-cnt">${cnt}</span></button>`,
            )
            .join("")}
        </div>
        <div class="sc-toolbar-right">
          <label class="sc-search-pill">
            ${SEARCH_SVG}
            <input type="search" id="sc-lib-search" value="${esc(uiState.launcherQuery || "")}" placeholder="${esc(t("launcher.searchLibrary"))}" />
          </label>
          <button type="button" class="btn small" id="sc-open-scan">${SCAN_GRID_SVG} ${esc(t("launcher.tabScan"))}</button>
          <button type="button" class="btn small primary" id="sc-open-new">${PLUS_SVG} ${esc(t("launcher.tabCustom"))}</button>
          ${
            dirty
              ? `<span class="sc-toolbar-sep" aria-hidden="true"></span>
                 <button type="button" class="btn small" id="lc-revert">${esc(t("common.revert"))}</button>
                 <button type="button" class="btn small primary" id="lc-save">${esc(t("common.savePush"))}</button>`
              : ""
          }
        </div>
      </div>

      ${launchSectionHTML}
      ${autoSectionHTML}
      ${sysSectionHTML}
    </div>
    ${modalHTML}
  `;

  // Auto-scan desktop apps when opening scan modal for the first time
  const triggerAppScan = (clearQuery = false) => {
    if (uiState.scanningApps) return;
    uiState.scanningApps = true;
    rerender();
    api
      .scanApps()
      .then((list) => {
        uiState.scannedApps = Array.isArray(list) ? list : [];
        if (clearQuery) uiState.scanQuery = "";
      })
      .catch((err) => {
        uiState.scannedApps = [];
        toast(err.message, true);
      })
      .finally(() => {
        uiState.scanningApps = false;
        rerender();
      });
  };

  if (uiState.launcherModal === "scan" && uiState.scannedApps == null && !uiState.scanningApps) {
    triggerAppScan(false);
  }

  const openNewModal = (defaultKind = "hotkey") => {
    uiState.launcherEditIdx = -1;
    uiState.launcherModalForm = {
      kind: defaultKind,
      label: "",
      target: "",
      steps: [{ keys: "", delay_ms: 80 }],
    };
    uiState.launcherModal = "edit";
    rerender();
  };

  const openEditModal = (idx) => {
    const a = actions[idx];
    if (!a) return;
    uiState.launcherEditIdx = idx;
    uiState.launcherModalForm = {
      kind: a.kind || "app",
      label: a.label || "",
      target: a.target || "",
      steps: ensureHotkeySteps(a.steps, a.target).map((s) => ({ ...s })),
    };
    uiState.launcherModal = "edit";
    rerender();
  };

  const closeModal = () => {
    if (!uiState.launcherModal) return;
    uiState.launcherModal = null;
    rerender();
  };

  // Top toolbar bindings
  root.querySelectorAll("[data-sc-filter]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.launcherFilter = btn.dataset.scFilter;
      rerender();
    });
  });
  root.querySelector("#sc-lib-search")?.addEventListener("input", (e) => {
    uiState.launcherQuery = e.target.value;
    rerender();
    const el = root.querySelector("#sc-lib-search");
    if (el) {
      el.focus();
      el.setSelectionRange(el.value.length, el.value.length);
    }
  });
  root.querySelector("#sc-open-scan")?.addEventListener("click", () => {
    uiState.launcherModal = "scan";
    rerender();
  });
  root.querySelector("#sc-open-new")?.addEventListener("click", () => openNewModal("hotkey"));
  root.querySelector("#sc-ghost-launch")?.addEventListener("click", () => {
    uiState.launcherModal = "scan";
    rerender();
  });
  root.querySelector("#sc-ghost-new")?.addEventListener("click", () => openNewModal("hotkey"));
  root.querySelector("#lc-save")?.addEventListener("click", onSave);
  root.querySelector("#lc-revert")?.addEventListener("click", onRevert);

  // Tile click -> edit modal, drag-and-drop reorder
  let dragFrom = -1;
  root.querySelectorAll("[data-act-tile]").forEach((tile) => {
    const idx = Number(tile.dataset.actTile);
    tile.addEventListener("click", () => openEditModal(idx));
    if (canReorder) {
      tile.addEventListener("dragstart", () => {
        dragFrom = idx;
        tile.classList.add("dragging");
      });
      tile.addEventListener("dragend", () => tile.classList.remove("dragging"));
      tile.addEventListener("dragover", (e) => e.preventDefault());
      tile.addEventListener("drop", (e) => {
        e.preventDefault();
        if (dragFrom >= 0 && dragFrom !== idx) {
          onMutate((d) => {
            const [moved] = d.actions.splice(dragFrom, 1);
            d.actions.splice(idx, 0, moved);
          });
        }
        dragFrom = -1;
      });
    }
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

  root.querySelectorAll("[data-tile-place]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      const a = actions[Number(btn.dataset.tilePlace)];
      if (!a) return;
      let result = null;
      onMutate((d) => {
        result = placeActionOnCanvas(d, a.id);
      });
      handlePlaceResult(result);
    });
  });
  root.querySelectorAll("[data-tile-test]").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      e.stopPropagation();
      const a = actions[Number(btn.dataset.tileTest)];
      if (!a) return;
      try {
        const res = await api.testAction(a.kind || "app", a.target, a.steps);
        toast(t("launcher.testOk", { mode: res.mode || "ok" }));
      } catch (err) {
        toast(err.message, true);
      }
    });
  });

  // System control tiles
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

  // Modal shared close behavior (backdrop, close buttons, Escape)
  if (uiState.launcherModal) {
    root.querySelectorAll("[data-close-modal]").forEach((btn) => {
      btn.addEventListener("click", closeModal);
    });
    root.querySelector("#sc-modal-backdrop")?.addEventListener("click", (e) => {
      if (e.target === e.currentTarget) closeModal();
    });
    activeEscHandler = (e) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      if (document.querySelector(".hotkey-rec-btn.recording")) return;
      closeModal();
    };
    document.addEventListener("keydown", activeEscHandler);
  }

  // Scan App Picker Modal bindings
  if (uiState.launcherModal === "scan") {
    root.querySelector("#sc-scan-rescan")?.addEventListener("click", () => triggerAppScan(true));
    root.querySelector("#sc-scan-search")?.addEventListener("input", (e) => {
      uiState.scanQuery = e.target.value;
      rerender();
      const el = root.querySelector("#sc-scan-search");
      if (el) {
        el.focus();
        el.setSelectionRange(el.value.length, el.value.length);
      }
    });
    root.querySelectorAll("[data-toggle-scanned]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const target = btn.dataset.toggleScanned;
        const existingIdx = actions.findIndex((x) => x.target === target);
        if (existingIdx >= 0) {
          onMutate((d) => {
            d.actions.splice(existingIdx, 1);
          });
          return;
        }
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
  }

  // Shortcut Creator / Editor Modal bindings
  if (uiState.launcherModal === "edit" && uiState.launcherModalForm) {
    const form = uiState.launcherModalForm;
    const isEdit = uiState.launcherEditIdx != null && uiState.launcherEditIdx >= 0;

    root.querySelectorAll("[data-modal-kind]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const nextKind = btn.dataset.modalKind;
        if (form.kind === nextKind) return;
        form.kind = nextKind;
        if (nextKind === "hotkey") {
          form.steps = ensureHotkeySteps(form.steps);
          form.target = summarizeHotkeySteps(form.steps);
        }
        rerender();
      });
    });

    root.querySelector("#sc-modal-label")?.addEventListener("input", (e) => {
      form.label = e.target.value;
    });
    root.querySelector("#sc-modal-target")?.addEventListener("input", (e) => {
      form.target = e.target.value;
    });
    root.querySelector("#sc-modal-target")?.addEventListener("change", (e) => {
      form.target = e.target.value;
    });

    if (form.kind === "hotkey") {
      bindHotkeyEditor(root, {
        prefix: "sc-modal",
        steps: ensureHotkeySteps(form.steps, form.target),
        onChange: (nextSteps, shouldRerender) => {
          form.steps = nextSteps;
          form.target = summarizeHotkeySteps(nextSteps);
          if (shouldRerender) rerender();
        },
      });
    }

    root.querySelector("#sc-modal-test")?.addEventListener("click", async () => {
      try {
        const steps = form.kind === "hotkey" ? ensureHotkeySteps(form.steps) : undefined;
        const target =
          form.kind === "hotkey" ? summarizeHotkeySteps(steps) : (form.target || "").trim();
        const res = await api.testAction(form.kind, target, steps);
        toast(t("launcher.testOk", { mode: res.mode || "ok" }));
      } catch (err) {
        toast(err.message, true);
      }
    });

    const delBtn = root.querySelector("#sc-modal-del");
    if (delBtn && isEdit) {
      let armTimer = null;
      delBtn.addEventListener("click", () => {
        if (delBtn.dataset.armed !== "1") {
          delBtn.dataset.armed = "1";
          delBtn.textContent = t("common.confirmShort");
          clearTimeout(armTimer);
          armTimer = setTimeout(() => {
            delBtn.dataset.armed = "";
            delBtn.textContent = t("common.delete");
          }, 3000);
          return;
        }
        clearTimeout(armTimer);
        const delIdx = uiState.launcherEditIdx;
        uiState.launcherModal = null;
        uiState.launcherEditIdx = -1;
        onMutate((d) => {
          d.actions.splice(delIdx, 1);
        });
      });
    }

    root.querySelector("#sc-modal-save")?.addEventListener("click", () => {
      const kind = form.kind || "hotkey";
      const label = (form.label || "").trim();
      if (kind === "hotkey") {
        const cleaned = ensureHotkeySteps(form.steps).filter((s) => String(s.keys || "").trim());
        if (!label || cleaned.length === 0) {
          toast(t("hotkey.requiredErr"), true);
          return;
        }
        const summary = summarizeHotkeySteps(cleaned);
        const editIdx = uiState.launcherEditIdx;
        uiState.launcherModal = null;
        uiState.launcherEditIdx = -1;
        onMutate((d) => {
          if (isEdit && d.actions[editIdx]) {
            d.actions[editIdx] = {
              ...d.actions[editIdx],
              kind: "hotkey",
              label,
              target: summary,
              steps: cleaned,
              icon: "sys:kind_hotkey",
            };
          } else {
            d.actions.push({
              id: slugId(label, d.actions),
              kind: "hotkey",
              label,
              target: summary,
              steps: cleaned,
              icon: "sys:kind_hotkey",
            });
          }
        });
        return;
      }

      const target = (form.target || "").trim();
      if (!label || !target) {
        toast("Label & target required", true);
        return;
      }
      const editIdx = uiState.launcherEditIdx;
      const prev = isEdit ? actions[editIdx] : null;
      const targetChanged =
        !prev || (prev.target || "").trim() !== target || (prev.kind || "app") !== kind;
      const nextIcon = kind === "system" ? `sys:${target}` : targetChanged ? "" : prev.icon;
      uiState.launcherModal = null;
      uiState.launcherEditIdx = -1;
      onMutate((d) => {
        if (isEdit && d.actions[editIdx]) {
          d.actions[editIdx] = {
            ...d.actions[editIdx],
            kind,
            label,
            target,
            steps: undefined,
            icon: nextIcon,
          };
        } else {
          d.actions.push({
            id: slugId(label, d.actions),
            kind,
            label,
            target,
            icon: nextIcon,
          });
        }
      });
    });
  }
}
