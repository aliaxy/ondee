import { openActionModal } from "./action-modal.js";
import { api } from "./api.js";
import { getLang, t } from "./i18n.js";
import {
  actionGridCapacity,
  CARD_ACCENTS,
  cardMinSize,
  getMetricMeta,
  isMetricAvailable,
  METRICS,
  renderCanvasPreview,
  renderSystemIconSVG,
} from "./preview.js";

const COLS = 12;
const ROWS = 4;
const MAX_PAGES = 8;

const QUAD_METRICS = ["cpu", "gpu", "ram", "net", "disk", "battery", "uptime"];

const CARD_CATALOG = [
  {
    category: "hardware",
    items: [
      { key: "metric_cpu", type: "metric", metric: "cpu", style: "sparkline", w: 6, h: 2 },
      { key: "metric_gpu", type: "metric", metric: "gpu", style: "sparkline", w: 6, h: 2 },
      { key: "metric_ram", type: "metric", metric: "ram", style: "ring", w: 4, h: 2 },
      {
        key: "metric_storage_ram",
        type: "metric",
        metric: "storage_ram",
        style: "storage_ram",
        w: 6,
        h: 2,
      },
      { key: "metric_net", type: "metric", metric: "net", style: "sparkline", w: 6, h: 2 },
      { key: "metric_disk", type: "metric", metric: "disk", style: "metric", w: 4, h: 2 },
      { key: "stats_quad", type: "stats_quad", w: 6, h: 2 },
      { key: "host", type: "host", w: 6, h: 2 },
    ],
  },
  {
    category: "time_weather",
    items: [
      { key: "clock", type: "clock", w: 6, h: 2 },
      { key: "weather", type: "weather", w: 6, h: 2 },
    ],
  },
  {
    category: "controls",
    items: [
      { key: "volume", type: "volume", w: 6, h: 2 },
      { key: "action_grid", type: "action_grid", w: 6, h: 2 },
      { key: "action_tile", type: "action_tile", w: 3, h: 2 },
    ],
  },
  {
    category: "push",
    items: [{ key: "push", type: "push", w: 6, h: 2 }],
  },
];

const PAGE_PRESETS = ["blank", "home", "monitor_2x2", "monitor_3x2", "launcher", "minimal_clock"];

const DEVICE_MODES = ["lx04", "phone", "phone_portrait", "tablet"];

let activeResizing = false;

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function uniqueId(prefix, existingSet) {
  let n = 1;
  while (existingSet.has(`${prefix}-${n}`)) n++;
  return `${prefix}-${n}`;
}

function buildOcc(cards, ignoreId = null) {
  const occ = Array.from({ length: ROWS }, () => Array(COLS).fill(false));
  for (const c of cards || []) {
    if (c.id === ignoreId) continue;
    for (let r = c.y; r < c.y + c.h; r++) {
      for (let col = c.x; col < c.x + c.w; col++) {
        if (r >= 0 && r < ROWS && col >= 0 && col < COLS) occ[r][col] = true;
      }
    }
  }
  return occ;
}

function fitsOcc(occ, x, y, w, h) {
  if (x < 0 || y < 0 || w < 1 || h < 1 || x + w > COLS || y + h > ROWS) return false;
  for (let r = y; r < y + h; r++) {
    for (let col = x; col < x + w; col++) {
      if (occ[r][col]) return false;
    }
  }
  return true;
}

function findFreeSlot(cards, prefW, prefH, minW, minH) {
  const occ = buildOcc(cards);
  const attempts = [[prefW, prefH]];
  if (minW !== prefW || minH !== prefH) {
    attempts.push([minW, minH]);
  }
  for (const [w, h] of attempts) {
    for (let y = 0; y <= ROWS - h; y++) {
      for (let x = 0; x <= COLS - w; x++) {
        if (fitsOcc(occ, x, y, w, h)) return { x, y, w, h };
      }
    }
  }
  return null;
}

function tryMoveOrSwap(cards, cardId, targetX, targetY, targetCardId) {
  const card = cards.find((c) => c.id === cardId);
  if (!card) return false;

  if (targetCardId && targetCardId !== cardId) {
    const other = cards.find((c) => c.id === targetCardId);
    if (!other) return false;
    const occBoth = buildOcc(cards);
    for (const item of [card, other]) {
      for (let r = item.y; r < item.y + item.h; r++) {
        for (let col = item.x; col < item.x + item.w; col++) {
          occBoth[r][col] = false;
        }
      }
    }
    if (fitsOcc(occBoth, other.x, other.y, card.w, card.h)) {
      for (let r = other.y; r < other.y + card.h; r++) {
        for (let col = other.x; col < other.x + card.w; col++) {
          occBoth[r][col] = true;
        }
      }
      if (fitsOcc(occBoth, card.x, card.y, other.w, other.h)) {
        const ox = card.x;
        const oy = card.y;
        card.x = other.x;
        card.y = other.y;
        other.x = ox;
        other.y = oy;
        return true;
      }
    }
    return false;
  }

  const clampedX = Math.max(0, Math.min(COLS - card.w, targetX));
  const clampedY = Math.max(0, Math.min(ROWS - card.h, targetY));
  const occ = buildOcc(cards, card.id);
  if (fitsOcc(occ, clampedX, clampedY, card.w, card.h)) {
    card.x = clampedX;
    card.y = clampedY;
    return true;
  }
  return false;
}

function tryResizeCard(cards, cardId, newW, newH) {
  const card = cards.find((c) => c.id === cardId);
  if (!card) return false;
  const { minW, minH } = cardMinSize(card.type, card.style);
  if (newW < minW || newH < minH) return false;
  const occ = buildOcc(cards, card.id);
  const candidates = [
    [card.x, card.y],
    [Math.max(0, COLS - newW), card.y],
    [card.x, Math.max(0, ROWS - newH)],
    [Math.max(0, COLS - newW), Math.max(0, ROWS - newH)],
  ];
  for (const [cx, cy] of candidates) {
    if (fitsOcc(occ, cx, cy, newW, newH)) {
      card.x = cx;
      card.y = cy;
      card.w = newW;
      card.h = newH;
      return true;
    }
  }
  return false;
}

function buildPresetPage(preset, existingPages, actions) {
  const used = new Set((existingPages || []).map((p) => p.id));
  const id = uniqueId(preset.replaceAll("_", "-"), used);
  const title = t(`canvas.preset.${preset}`);

  if (preset === "blank") {
    return { id, title, cols: COLS, rows: ROWS, cards: [] };
  }
  if (preset === "monitor_2x2") {
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-cpu`,
          type: "metric",
          x: 0,
          y: 0,
          w: 6,
          h: 2,
          metric: "cpu",
          style: "sparkline",
          fields: ["temp", "clock", "power"],
        },
        {
          id: `${id}-gpu`,
          type: "metric",
          x: 6,
          y: 0,
          w: 6,
          h: 2,
          metric: "gpu",
          style: "sparkline",
          fields: ["temp", "vram", "power"],
        },
        {
          id: `${id}-storage`,
          type: "metric",
          x: 0,
          y: 2,
          w: 6,
          h: 2,
          metric: "storage_ram",
          style: "storage_ram",
          fields: ["uptime", "vram", "disks"],
        },
        {
          id: `${id}-net`,
          type: "metric",
          x: 6,
          y: 2,
          w: 6,
          h: 2,
          metric: "net",
          style: "sparkline",
          fields: ["ping"],
          unit: "bytes",
        },
      ],
    };
  }
  if (preset === "monitor_3x2") {
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-cpu`,
          type: "metric",
          x: 0,
          y: 0,
          w: 4,
          h: 2,
          metric: "cpu",
          style: "sparkline",
          fields: ["temp", "clock"],
        },
        {
          id: `${id}-gpu`,
          type: "metric",
          x: 4,
          y: 0,
          w: 4,
          h: 2,
          metric: "gpu",
          style: "sparkline",
          fields: ["temp", "vram"],
        },
        {
          id: `${id}-ram`,
          type: "metric",
          x: 8,
          y: 0,
          w: 4,
          h: 2,
          metric: "ram",
          style: "ring",
          fields: ["used_total"],
          unit: "gb",
        },
        {
          id: `${id}-storage`,
          type: "metric",
          x: 0,
          y: 2,
          w: 4,
          h: 2,
          metric: "storage_ram",
          style: "storage_ram",
          fields: ["uptime", "disks"],
        },
        {
          id: `${id}-net`,
          type: "metric",
          x: 4,
          y: 2,
          w: 4,
          h: 2,
          metric: "net",
          style: "sparkline",
          fields: ["ping"],
          unit: "bytes",
        },
        {
          id: `${id}-disk`,
          type: "metric",
          x: 8,
          y: 2,
          w: 4,
          h: 2,
          metric: "disk",
          style: "metric",
          fields: ["space", "io"],
        },
      ],
    };
  }
  if (preset === "launcher") {
    const cap = actionGridCapacity(COLS, ROWS, "auto").capacity;
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-grid`,
          type: "action_grid",
          x: 0,
          y: 0,
          w: COLS,
          h: ROWS,
          density: "auto",
          action_ids: (actions || []).slice(0, cap).map((a) => a.id),
        },
      ],
    };
  }
  if (preset === "minimal_clock") {
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-clock`,
          type: "clock",
          x: 0,
          y: 0,
          w: COLS,
          h: ROWS,
          borderless: true,
          show_weather: true,
        },
      ],
    };
  }
  // home preset
  return {
    id,
    title,
    cols: COLS,
    rows: ROWS,
    cards: [
      { id: `${id}-clock`, type: "clock", x: 0, y: 0, w: 6, h: 2, show_weather: true },
      {
        id: `${id}-stats`,
        type: "stats_quad",
        x: 0,
        y: 2,
        w: 6,
        h: 2,
        metrics: ["cpu", "gpu", "ram", "net"],
      },
      { id: `${id}-volume`, type: "volume", x: 6, y: 0, w: 6, h: 2 },
      {
        id: `${id}-actions`,
        type: "action_grid",
        x: 6,
        y: 2,
        w: 6,
        h: 2,
        density: "auto",
        action_ids: [
          "sys:lock_screen",
          "sys:display_off",
          "sys:screenshot",
          "sys:media_play_pause",
        ],
      },
    ],
  };
}

function buildCardFromCatalog(item, page, slot, pushItems, actions) {
  const used = new Set((page.cards || []).map((c) => c.id));
  const id = uniqueId(item.type.replaceAll("_", "-"), used);
  const base = { id, type: item.type, x: slot.x, y: slot.y, w: slot.w, h: slot.h };

  if (item.type === "metric") {
    const meta = getMetricMeta(item.metric || "cpu");
    return {
      ...base,
      metric: meta.id,
      style: item.style || meta.defaultStyle,
      fields: [...meta.defaultFields],
      unit: meta.defaultUnit,
    };
  }
  if (item.type === "clock") {
    return { ...base, show_seconds: false, borderless: false, show_weather: true };
  }
  if (item.type === "stats_quad") {
    return { ...base, metrics: ["cpu", "gpu", "ram", "net"] };
  }
  if (item.type === "action_grid") {
    return {
      ...base,
      density: "auto",
      action_ids: ["sys:lock_screen", "sys:display_off", "sys:screenshot", "sys:media_play_pause"],
    };
  }
  if (item.type === "action_tile") {
    const firstId = actions?.[0]?.id || "sys:lock_screen";
    return { ...base, action_id: firstId };
  }
  if (item.type === "push") {
    return { ...base, push_id: pushItems?.[0]?.id || "custom_card" };
  }
  return base;
}

function renderPreviewInto(root, ctx) {
  const mount = root.querySelector("#cv-preview-mount");
  if (!mount || activeResizing) return;
  const { draft, preview, pushItems, status, uiState, onMutate, toast, rerender } = ctx;
  const pages = draft.pages || [];
  const pageIdx = Math.min(uiState.canvasPageIdx || 0, Math.max(0, pages.length - 1));
  const page = pages[pageIdx];
  if (!page) return;

  renderCanvasPreview(mount, {
    hostName: draft.host_name || status?.host_name || "ondee",
    os: status?.os || "",
    page,
    pageIndex: pageIdx,
    totalPages: pages.length,
    deviceMode: uiState.deviceMode || "lx04",
    actions: draft.actions || [],
    systemActions: status?.system_actions || [],
    snap: preview?.snapshot || null,
    hist: preview?.history || null,
    audio: preview?.audio || null,
    weather: preview?.weather || null,
    pushItems: pushItems || [],
    thresholds: draft.thresholds,
    selectedCardId: uiState.selectedCardId || null,
    onSelectCard: (id) => {
      uiState.selectedCardId = id;
      rerender();
    },
    onDropCard: (cardId, tx, ty, targetCardId) => {
      onMutate((d) => {
        const p = d.pages[pageIdx];
        if (!p) return;
        const ok = tryMoveOrSwap(p.cards, cardId, tx, ty, targetCardId);
        if (!ok) toast(t("home.moveNoSpace"), true);
      });
    },
    onResizeCard: (cardId, nextW, nextH) => {
      onMutate((d) => {
        const p = d.pages[pageIdx];
        if (!p) return;
        if (!tryResizeCard(p.cards, cardId, nextW, nextH)) {
          toast(t("home.spanNoSpace"), true);
        }
      });
    },
    onResizeStateChange: (isResizing) => {
      activeResizing = isResizing;
    },
    onVolumeOp: async (op) => {
      try {
        await api.controlVolume({ op, step: 5 });
      } catch (err) {
        toast(err.message, true);
      }
    },
  });
}

export function patchCanvasPreview(root, ctx) {
  renderPreviewInto(root, ctx);
}

export function renderCanvas(root, ctx) {
  const {
    draft,
    dirty,
    preview,
    pushItems,
    status,
    uiState,
    onMutate,
    onSave,
    onRevert,
    toast,
    rerender,
  } = ctx;
  if (!Array.isArray(draft.pages) || draft.pages.length === 0) {
    draft.pages = [buildPresetPage("home", [], draft.actions)];
  }
  const pages = draft.pages;
  const pageIdx = Math.min(uiState.canvasPageIdx || 0, pages.length - 1);
  uiState.canvasPageIdx = pageIdx;
  const page = pages[pageIdx];

  const selectedCard =
    (page.cards || []).find((c) => c.id === uiState.selectedCardId) || page.cards?.[0] || null;
  if (selectedCard) {
    uiState.selectedCardId = selectedCard.id;
  } else {
    uiState.selectedCardId = null;
  }

  const deviceMode = uiState.deviceMode || "lx04";
  const catalogCat = uiState.catalogCat || "hardware";
  const showPresetMenu = Boolean(uiState.showPresetMenu);
  const snap = preview?.snapshot || null;
  const sysPresets = status?.system_actions || [];

  const pageTabsHTML = pages
    .map(
      (p, i) => `
        <button type="button" class="page-tab ${i === pageIdx ? "active" : ""}" data-cv-page="${i}">
          ${esc(p.title || p.id)}
        </button>`,
    )
    .join("");

  const presetMenuHTML = showPresetMenu
    ? `
      <div class="preset-popover">
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("canvas.choosePreset"))}</div>
        <div class="preset-grid">
          ${PAGE_PRESETS.map(
            (pk) => `
            <button type="button" class="home-pick-item" data-add-preset="${pk}">
              <span class="home-pick-title">${esc(t(`canvas.preset.${pk}`))}</span>
              <span class="home-pick-desc">${esc(t(`canvas.presetDesc.${pk}`))}</span>
            </button>`,
          ).join("")}
        </div>
      </div>`
    : "";

  const deviceBtnsHTML = DEVICE_MODES.map(
    (m) =>
      `<button type="button" class="seg-btn ${deviceMode === m ? "active" : ""}" data-dev-mode="${m}">${esc(t(`canvas.device.${m}`))}</button>`,
  ).join("");

  const activeCatGroup = CARD_CATALOG.find((g) => g.category === catalogCat) || CARD_CATALOG[0];
  const catalogHTML = `
    <div class="catalog-bar card">
      <div class="row-between">
        <div class="seg-control">
          ${CARD_CATALOG.map(
            (g) =>
              `<button type="button" class="seg-btn ${g.category === catalogCat ? "active" : ""}" data-cat="${g.category}">${esc(t(`canvas.cat.${g.category}`))}</button>`,
          ).join("")}
        </div>
        <span class="hint" style="margin:0">${esc(t("canvas.catalogHint"))}</span>
      </div>
      <div class="catalog-chips">
        ${activeCatGroup.items
          .map((item) => {
            const { minW, minH } = cardMinSize(item.type, item.style || "");
            return `
              <button type="button" class="catalog-chip" data-add-catalog="${esc(item.key)}">
                <span class="catalog-chip-plus">+</span>
                <span>${esc(t(`canvas.item.${item.key}`))}</span>
                <span class="mono catalog-chip-min">${minW}×${minH}</span>
              </button>`;
          })
          .join("")}
      </div>
    </div>`;

  const inspectorHTML = buildInspectorHTML({
    card: selectedCard,
    page,
    draft,
    snap,
    sysPresets,
    pushItems,
    preview,
  });

  const th = draft.thresholds || {
    cpu: { warn: 75, crit: 90 },
    gpu: { warn: 75, crit: 90 },
    ram: { warn: 80, crit: 92 },
  };

  root.innerHTML = `
    <div class="save-bar">
      <div class="btn-group">
        <span class="badge ${dirty ? "warn" : "ok"}">${esc(dirty ? t("common.unsaved") : `${pages.length} ${t("canvas.pagesCount")}`)}</span>
        ${status?.migrated_from_legacy ? `<span class="badge accent">${esc(t("canvas.migratedHint"))}</span>` : ""}
        <span class="hint" style="margin:0">${esc(t("canvas.editorHint"))}</span>
      </div>
      <div class="btn-group">
        <button type="button" class="btn small" id="cv-revert" ${dirty ? "" : "disabled"}>${esc(t("common.revert"))}</button>
        <button type="button" class="btn small primary" id="cv-save" ${dirty ? "" : "disabled"}>${esc(t("common.savePush"))}</button>
      </div>
    </div>

    ${catalogHTML}

    <div class="monitor-editor">
      <section class="card stack" style="gap:12px">
        <div class="row-between">
          <div class="page-tabs">
            ${pageTabsHTML}
            ${
              pages.length < MAX_PAGES
                ? `<button type="button" class="btn small primary" id="cv-toggle-preset">${esc(t("monitor.addPage"))}</button>`
                : ""
            }
          </div>
          <div class="seg-control">${deviceBtnsHTML}</div>
        </div>

        ${presetMenuHTML}

        <div class="row-between">
          <div class="btn-group" style="flex:1;min-width:180px">
            <input type="text" id="cv-page-title" value="${esc(page.title || "")}" maxlength="24" placeholder="${esc(t("monitor.pageTitle"))}" style="max-width:180px;background:var(--bg-subtle);border:1px solid var(--border);color:var(--text);border-radius:7px;padding:5px 9px;font-size:13px" />
            <button type="button" class="btn small" id="cv-page-left" ${pageIdx === 0 ? "disabled" : ""} title="Move left">◀</button>
            <button type="button" class="btn small" id="cv-page-right" ${pageIdx >= pages.length - 1 ? "disabled" : ""} title="Move right">▶</button>
            ${
              pages.length < MAX_PAGES
                ? `<button type="button" class="btn small" id="cv-page-dup">${esc(t("canvas.dupPage"))}</button>`
                : ""
            }
          </div>
          ${
            pages.length > 1
              ? `<button type="button" class="btn small danger" id="cv-page-del">${esc(t("monitor.deletePage"))}</button>`
              : ""
          }
        </div>

        <div id="cv-preview-mount" class="cv-stage"></div>

        <details class="cv-thresholds">
          <summary>${esc(t("monitor.thresholds"))} (CPU / GPU / RAM)</summary>
          <p class="hint" style="margin:6px 0 10px">${esc(t("monitor.thresholdsHint"))}</p>
          <div class="threshold-grid">
            ${["cpu", "gpu", "ram"]
              .map(
                (k) => `
                <div class="kpi-card">
                  <div class="kpi-label">${k.toUpperCase()}</div>
                  <div class="grid-2" style="margin-top:6px">
                    <label class="field">
                      <span>${esc(t("monitor.warn"))}</span>
                      <input type="number" min="1" max="99" data-th="${k}.warn" value="${esc(th[k]?.warn ?? 75)}" />
                    </label>
                    <label class="field">
                      <span>${esc(t("monitor.crit"))}</span>
                      <input type="number" min="2" max="100" data-th="${k}.crit" value="${esc(th[k]?.crit ?? 90)}" />
                    </label>
                  </div>
                </div>`,
              )
              .join("")}
          </div>
        </details>
      </section>

      <section class="card stack" style="gap:11px">
        ${inspectorHTML}
      </section>
    </div>
  `;

  renderPreviewInto(root, ctx);
  bindCanvasEvents(root, ctx, pageIdx, selectedCard);
}

function buildInspectorHTML({ card, draft, snap, sysPresets, pushItems, preview }) {
  if (!card) {
    return `
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("home.inspector"))}</h2>
      </div>
      <div class="hint">${esc(t("canvas.noCardSelected"))}</div>`;
  }

  const { minW, minH } = cardMinSize(card.type, card.style || "");
  const accentsHTML = `
    <div>
      <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.color"))}</div>
      <div class="color-swatches">
        ${CARD_ACCENTS.map((c) => {
          if (!c) {
            return `<button type="button" class="btn small ${(card.color || "") === "" ? "primary" : ""}" data-cv-color="" style="height:24px;padding:0 8px;font-size:11px">${esc(t("monitor.colorAuto"))}</button>`;
          }
          return `<button type="button" class="swatch ${card.color === c ? "active" : ""}" data-cv-color="${c}" style="background:${c}"></button>`;
        }).join("")}
      </div>
    </div>`;

  let body = "";
  if (card.type === "clock") {
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      <label class="switch-inline" style="justify-content:space-between">
        <span>${esc(t("home.showSeconds"))}</span>
        <input type="checkbox" id="cv-clock-sec" ${card.show_seconds ? "checked" : ""} />
      </label>
      <label class="switch-inline" style="justify-content:space-between">
        <span>${esc(t("home.borderless"))}</span>
        <input type="checkbox" id="cv-clock-borderless" ${card.borderless ? "checked" : ""} />
      </label>
      <label class="switch-inline" style="justify-content:space-between">
        <span>${esc(t("home.showWeather"))}</span>
        <input type="checkbox" id="cv-clock-weather" ${card.show_weather ? "checked" : ""} />
      </label>
      ${accentsHTML}`;
  } else if (card.type === "weather") {
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      <div class="hint">${esc(t("home.weatherHint"))}</div>
      ${accentsHTML}`;
  } else if (card.type === "push") {
    const activePills = (pushItems || [])
      .map(
        (p) =>
          `<button type="button" class="field-chip ${card.push_id === p.id ? "active" : ""}" data-cv-push-pick="${esc(p.id)}">${esc(p.id)}</button>`,
      )
      .join("");
    body = `
      <label class="field">
        <span>${esc(t("home.pushId"))}</span>
        <input type="text" id="cv-push-id" value="${esc(card.push_id || "")}" maxlength="64" placeholder="ai_quota" />
      </label>
      ${
        activePills
          ? `<div><div class="kpi-label" style="margin-bottom:6px">${esc(t("home.pushPickActive"))}</div><div class="field-chips">${activePills}</div></div>`
          : ""
      }
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      <div class="hint">${esc(t("home.pushIdHint"))}</div>
      ${accentsHTML}`;
  } else if (card.type === "stats_quad") {
    const active = new Set(card.metrics || ["cpu", "gpu", "ram", "net"]);
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("home.quadMetrics"))}</div>
        <div class="field-chips">
          ${QUAD_METRICS.map(
            (m) =>
              `<button type="button" class="field-chip ${active.has(m) ? "active" : ""}" data-cv-quad="${m}">${esc(t(`metric.${m}`))}</button>`,
          ).join("")}
        </div>
      </div>
      ${accentsHTML}`;
  } else if (card.type === "host") {
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      ${accentsHTML}`;
  } else if (card.type === "volume") {
    const audio = preview?.audio || null;
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("home.volumeTest"))}</div>
        <div class="btn-group">
          <button type="button" class="btn small" data-cv-vol="down">− 5%</button>
          <button type="button" class="btn small" data-cv-vol="mute_toggle">${esc(t("sys.mute_toggle"))}</button>
          <button type="button" class="btn small" data-cv-vol="up">+ 5%</button>
          ${audio?.available ? `<span class="badge mono">${audio.muted ? esc(t("home.muted")) : `${audio.volume}%`}</span>` : ""}
        </div>
      </div>
      ${accentsHTML}`;
  } else if (card.type === "action_grid") {
    const curIds = card.action_ids || [];
    const selectedSet = new Set(curIds);
    const density = card.density || "auto";
    const cap = actionGridCapacity(card.w, card.h, density);
    const overflowCount = Math.max(0, curIds.length - cap.capacity);

    const sysChips = sysPresets
      .map((p) => {
        const id = `sys:${p.target}`;
        const lbl = getLang() === "zh" ? p.label_zh : p.label;
        return `<button type="button" class="field-chip ${selectedSet.has(id) ? "active" : ""}" data-cv-act="${esc(id)}">${renderSystemIconSVG(p.icon, 13)} ${esc(lbl)}</button>`;
      })
      .join("");
    const savedChips = (draft.actions || [])
      .map(
        (a) =>
          `<button type="button" class="field-chip ${selectedSet.has(a.id) ? "active" : ""}" data-cv-act="${esc(a.id)}">${esc(a.label)}</button>`,
      )
      .join("");

    body = `
      <div class="row-between">
        <span class="kpi-label">${esc(t("canvas.density"))}</span>
        <div class="seg-control">
          ${["auto", "comfortable", "compact"]
            .map(
              (d) =>
                `<button type="button" class="seg-btn ${density === d ? "active" : ""}" data-cv-density="${d}">${esc(t(`canvas.density.${d}`))}</button>`,
            )
            .join("")}
        </div>
      </div>
      <div class="row-between">
        <span class="badge ${overflowCount > 0 ? "warn" : "ok"} mono">${curIds.length} / ${cap.capacity} (${cap.cols}×${cap.rows})</span>
        <button type="button" class="btn small primary" id="cv-open-action-modal">+ ${esc(t("canvas.scanOrNewApp"))}</button>
      </div>
      ${
        overflowCount > 0
          ? `<div class="alert-banner" style="padding:8px 10px">
               <span style="font-size:12px">${esc(t("canvas.overflowWarn", { n: overflowCount }))}</span>
               <button type="button" class="btn small primary" id="cv-split-overflow">${esc(t("canvas.splitOverflow"))}</button>
             </div>`
          : ""
      }
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("home.savedGroup"))}</div>
        <div class="field-chips">${savedChips || `<span class="hint" style="margin:0">${esc(t("canvas.noSavedActions"))}</span>`}</div>
      </div>
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("home.sysGroup"))}</div>
        <div class="field-chips">${sysChips}</div>
      </div>`;
  } else if (card.type === "action_tile") {
    const curId = card.action_id || "";
    const sysOpts = sysPresets
      .map((p) => {
        const id = `sys:${p.target}`;
        const lbl = getLang() === "zh" ? p.label_zh : p.label;
        return `<option value="${esc(id)}" ${curId === id ? "selected" : ""}>[${esc(t("launcher.tabSystem"))}] ${esc(lbl)}</option>`;
      })
      .join("");
    const savedOpts = (draft.actions || [])
      .map(
        (a) =>
          `<option value="${esc(a.id)}" ${curId === a.id ? "selected" : ""}>${esc(a.label)}</option>`,
      )
      .join("");
    body = `
      <div class="row-between">
        <span class="kpi-label">${esc(t("canvas.boundAction"))}</span>
        <button type="button" class="btn small primary" id="cv-open-action-modal">+ ${esc(t("canvas.scanOrNewApp"))}</button>
      </div>
      <label class="field">
        <select id="cv-tile-action">
          <option value="">—</option>
          ${savedOpts}
          ${sysOpts}
        </select>
      </label>
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      ${accentsHTML}`;
  } else if (card.type === "metric") {
    const meta = getMetricMeta(card.metric || "cpu");
    const curStyle = card.style || meta.defaultStyle;
    const curFields = Array.isArray(card.fields) ? card.fields : meta.defaultFields;
    const curUnit = card.unit || meta.defaultUnit;
    const vols = snap?.disk_volumes || [];

    body = `
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.metric"))}</div>
        <div class="metric-chips">
          ${METRICS.filter((m) => m.id)
            .map((m) => {
              const avail = isMetricAvailable(m.id, snap);
              return `<button type="button" class="metric-chip ${meta.id === m.id ? "active" : ""}" data-cv-metric="${m.id}">
                <span>${esc(t(`metric.${m.id}`))}</span>
                <span class="avail-dot ${avail ? "ok" : ""}"></span>
              </button>`;
            })
            .join("")}
        </div>
      </div>
      ${
        meta.styles.length > 1
          ? `<div>
              <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.style"))}</div>
              <div class="seg-control">
                ${meta.styles
                  .map(
                    (st) =>
                      `<button type="button" class="seg-btn ${curStyle === st ? "active" : ""}" data-cv-style="${st}">${esc(t(`monitor.style.${st}`))}</button>`,
                  )
                  .join("")}
              </div>
            </div>`
          : ""
      }
      ${
        meta.fields.length > 0
          ? `<div>
              <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.fields"))}</div>
              <div class="field-chips">
                ${meta.fields
                  .map(
                    (f) =>
                      `<button type="button" class="field-chip ${curFields.includes(f) ? "active" : ""}" data-cv-field="${f}">${esc(t(`field.${f}`))}</button>`,
                  )
                  .join("")}
              </div>
            </div>`
          : ""
      }
      ${
        meta.units.length > 0
          ? `<div>
              <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.unit"))}</div>
              <div class="seg-control">
                ${meta.units
                  .map(
                    (u) =>
                      `<button type="button" class="seg-btn ${curUnit === u ? "active" : ""}" data-cv-unit="${u}">${esc(t(`unit.${u}`))}</button>`,
                  )
                  .join("")}
              </div>
            </div>`
          : ""
      }
      ${
        meta.id === "disk" && vols.length > 0
          ? `<label class="field">
              <span>${esc(t("monitor.diskTarget"))}</span>
              <select id="cv-disk-target">
                <option value="" ${!card.target ? "selected" : ""}>${esc(t("monitor.diskAll"))}</option>
                ${vols
                  .map(
                    (v) =>
                      `<option value="${esc(v.id)}" ${card.target === v.id ? "selected" : ""}>${esc(v.label || v.id)} (${Math.round(v.used_gb)}/${Math.round(v.total_gb)} GB)</option>`,
                  )
                  .join("")}
              </select>
            </label>`
          : ""
      }
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      ${accentsHTML}`;
  }

  return `
    <div class="card-head" style="margin-bottom:0">
      <div>
        <h2>${esc(t(`canvas.type.${card.type}`))}</h2>
        <div class="hint mono" style="margin:2px 0 0">(${card.x},${card.y}) · ${card.w}×${card.h} · min ${minW}×${minH}</div>
      </div>
      <button type="button" class="btn small danger" id="cv-del-card">${esc(t("common.delete"))}</button>
    </div>
    <div class="row-between">
      <span class="kpi-label">${esc(t("canvas.quickSize"))}</span>
      <div class="btn-group">
        <button type="button" class="btn small" id="cv-w-dec" ${card.w <= minW ? "disabled" : ""}>W−</button>
        <span class="mono" style="font-size:12px">${card.w}</span>
        <button type="button" class="btn small" id="cv-w-inc" ${card.w >= COLS ? "disabled" : ""}>W+</button>
        <button type="button" class="btn small" id="cv-h-dec" ${card.h <= minH ? "disabled" : ""}>H−</button>
        <span class="mono" style="font-size:12px">${card.h}</span>
        <button type="button" class="btn small" id="cv-h-inc" ${card.h >= ROWS ? "disabled" : ""}>H+</button>
      </div>
    </div>
    ${body}`;
}

function bindCanvasEvents(root, ctx, pageIdx, selectedCard) {
  const { draft, pushItems, status, uiState, onMutate, onSave, onRevert, toast, rerender } = ctx;

  root.querySelector("#cv-save")?.addEventListener("click", onSave);
  root.querySelector("#cv-revert")?.addEventListener("click", onRevert);

  // Page tabs & management
  root.querySelectorAll("[data-cv-page]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.canvasPageIdx = Number(btn.dataset.cvPage);
      uiState.selectedCardId = null;
      uiState.showPresetMenu = false;
      rerender();
    });
  });

  root.querySelector("#cv-toggle-preset")?.addEventListener("click", () => {
    uiState.showPresetMenu = !uiState.showPresetMenu;
    rerender();
  });

  root.querySelectorAll("[data-add-preset]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const preset = btn.dataset.addPreset;
      uiState.showPresetMenu = false;
      onMutate((d) => {
        if (d.pages.length >= MAX_PAGES) return;
        const nextPage = buildPresetPage(preset, d.pages, d.actions);
        d.pages.push(nextPage);
        uiState.canvasPageIdx = d.pages.length - 1;
        uiState.selectedCardId = nextPage.cards[0]?.id || null;
      });
    });
  });

  root.querySelectorAll("[data-dev-mode]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.deviceMode = btn.dataset.devMode;
      rerender();
    });
  });

  root.querySelector("#cv-page-title")?.addEventListener("change", (e) => {
    const val = e.target.value.trim();
    onMutate((d) => {
      if (d.pages[pageIdx]) d.pages[pageIdx].title = val || d.pages[pageIdx].id;
    });
  });

  root.querySelector("#cv-page-left")?.addEventListener("click", () => {
    if (pageIdx <= 0) return;
    onMutate((d) => {
      const [moved] = d.pages.splice(pageIdx, 1);
      d.pages.splice(pageIdx - 1, 0, moved);
      uiState.canvasPageIdx = pageIdx - 1;
    });
  });

  root.querySelector("#cv-page-right")?.addEventListener("click", () => {
    if (pageIdx >= draft.pages.length - 1) return;
    onMutate((d) => {
      const [moved] = d.pages.splice(pageIdx, 1);
      d.pages.splice(pageIdx + 1, 0, moved);
      uiState.canvasPageIdx = pageIdx + 1;
    });
  });

  root.querySelector("#cv-page-dup")?.addEventListener("click", () => {
    onMutate((d) => {
      if (d.pages.length >= MAX_PAGES) return;
      const src = d.pages[pageIdx];
      const copy = JSON.parse(JSON.stringify(src));
      const used = new Set(d.pages.map((p) => p.id));
      copy.id = uniqueId(src.id, used);
      copy.title = `${src.title || src.id} 2`;
      d.pages.splice(pageIdx + 1, 0, copy);
      uiState.canvasPageIdx = pageIdx + 1;
    });
  });

  root.querySelector("#cv-page-del")?.addEventListener("click", () => {
    if (draft.pages.length <= 1) return;
    onMutate((d) => {
      d.pages.splice(pageIdx, 1);
      uiState.canvasPageIdx = Math.max(0, pageIdx - 1);
      uiState.selectedCardId = null;
    });
  });

  // Catalog tabs & add-card
  root.querySelectorAll("[data-cat]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.catalogCat = btn.dataset.cat;
      rerender();
    });
  });

  root.querySelectorAll("[data-add-catalog]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const key = btn.dataset.addCatalog;
      let item = null;
      for (const grp of CARD_CATALOG) {
        const hit = grp.items.find((x) => x.key === key);
        if (hit) {
          item = hit;
          break;
        }
      }
      if (!item) return;
      const curPage = draft.pages[pageIdx];
      const { minW, minH } = cardMinSize(item.type, item.style || "");
      const slot = findFreeSlot(curPage.cards, item.w, item.h, minW, minH);
      if (!slot) {
        toast(t("canvas.noFreeSpace"), true);
        return;
      }
      onMutate((d) => {
        const p = d.pages[pageIdx];
        const card = buildCardFromCatalog(item, p, slot, pushItems, d.actions);
        p.cards.push(card);
        uiState.selectedCardId = card.id;
      });
    });
  });

  // Thresholds
  root.querySelectorAll("[data-th]").forEach((inp) => {
    inp.addEventListener("change", (e) => {
      const [metric, bound] = inp.dataset.th.split(".");
      const val = Number(e.target.value);
      if (!Number.isFinite(val)) return;
      onMutate((d) => {
        if (!d.thresholds) d.thresholds = {};
        if (!d.thresholds[metric]) d.thresholds[metric] = { warn: 75, crit: 90 };
        d.thresholds[metric][bound] = val;
      });
    });
  });

  if (!selectedCard) return;

  const updateCard = (fn) => {
    onMutate((d) => {
      const p = d.pages[pageIdx];
      const target = p?.cards?.find((c) => c.id === selectedCard.id);
      if (target) fn(target, p, d);
    });
  };

  root.querySelector("#cv-del-card")?.addEventListener("click", () => {
    onMutate((d) => {
      const p = d.pages[pageIdx];
      p.cards = p.cards.filter((c) => c.id !== selectedCard.id);
      uiState.selectedCardId = p.cards[0]?.id || null;
    });
  });

  const stepSize = (dw, dh) => {
    onMutate((d) => {
      const p = d.pages[pageIdx];
      const c = p.cards.find((x) => x.id === selectedCard.id);
      if (!c) return;
      if (!tryResizeCard(p.cards, c.id, c.w + dw, c.h + dh)) {
        toast(t("home.spanNoSpace"), true);
      }
    });
  };
  root.querySelector("#cv-w-dec")?.addEventListener("click", () => stepSize(-1, 0));
  root.querySelector("#cv-w-inc")?.addEventListener("click", () => stepSize(1, 0));
  root.querySelector("#cv-h-dec")?.addEventListener("click", () => stepSize(0, -1));
  root.querySelector("#cv-h-inc")?.addEventListener("click", () => stepSize(0, 1));

  root.querySelector("#cv-title")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.title = e.target.value.trim();
    });
  });
  root.querySelectorAll("[data-cv-color]").forEach((btn) => {
    btn.addEventListener("click", () => {
      updateCard((c) => {
        c.color = btn.dataset.cvColor;
      });
    });
  });

  // Clock toggles
  root.querySelector("#cv-clock-sec")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.show_seconds = e.target.checked;
    });
  });
  root.querySelector("#cv-clock-borderless")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.borderless = e.target.checked;
    });
  });
  root.querySelector("#cv-clock-weather")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.show_weather = e.target.checked;
    });
  });

  // Push bindings
  root.querySelector("#cv-push-id")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.push_id = e.target.value.trim();
    });
  });
  root.querySelectorAll("[data-cv-push-pick]").forEach((btn) => {
    btn.addEventListener("click", () => {
      updateCard((c) => {
        c.push_id = btn.dataset.cvPushPick;
      });
    });
  });

  // Stats quad
  root.querySelectorAll("[data-cv-quad]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const m = btn.dataset.cvQuad;
      updateCard((c) => {
        const cur = Array.isArray(c.metrics) ? [...c.metrics] : ["cpu", "gpu", "ram", "net"];
        const idx = cur.indexOf(m);
        if (idx >= 0) {
          if (cur.length > 1) cur.splice(idx, 1);
        } else if (cur.length < 4) {
          cur.push(m);
        }
        c.metrics = cur;
      });
    });
  });

  // Volume test
  root.querySelectorAll("[data-cv-vol]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        await api.controlVolume({ op: btn.dataset.cvVol, step: 5 });
      } catch (err) {
        toast(err.message, true);
      }
    });
  });

  // Action Grid & Tile + inline "+ Scan / New App" modal
  root.querySelectorAll("[data-cv-density]").forEach((btn) => {
    btn.addEventListener("click", () => {
      updateCard((c) => {
        c.density = btn.dataset.cvDensity;
      });
    });
  });
  root.querySelectorAll("[data-cv-act]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.cvAct;
      updateCard((c) => {
        const cur = Array.isArray(c.action_ids) ? [...c.action_ids] : [];
        const idx = cur.indexOf(id);
        if (idx >= 0) {
          cur.splice(idx, 1);
        } else if (cur.length < 24) {
          cur.push(id);
        }
        c.action_ids = cur;
      });
    });
  });
  root.querySelector("#cv-split-overflow")?.addEventListener("click", () => {
    onMutate((d) => {
      if (d.pages.length >= MAX_PAGES) {
        toast(t("canvas.maxPagesReached"), true);
        return;
      }
      const p = d.pages[pageIdx];
      const c = p.cards.find((x) => x.id === selectedCard.id);
      if (!c) return;
      const cap = actionGridCapacity(c.w, c.h, c.density || "auto").capacity;
      const overflow = (c.action_ids || []).slice(cap);
      if (overflow.length === 0) return;
      c.action_ids = c.action_ids.slice(0, cap);

      const used = new Set(d.pages.map((pg) => pg.id));
      const newId = uniqueId(`${p.id}-more`, used);
      const nextPage = {
        id: newId,
        title: `${p.title || p.id} 2`,
        cols: COLS,
        rows: ROWS,
        cards: [
          {
            id: `${newId}-grid`,
            type: "action_grid",
            x: 0,
            y: 0,
            w: COLS,
            h: ROWS,
            density: c.density || "auto",
            action_ids: overflow,
          },
        ],
      };
      d.pages.splice(pageIdx + 1, 0, nextPage);
      uiState.canvasPageIdx = pageIdx + 1;
      uiState.selectedCardId = nextPage.cards[0].id;
    });
  });
  root.querySelector("#cv-tile-action")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.action_id = e.target.value;
    });
  });
  root.querySelector("#cv-open-action-modal")?.addEventListener("click", () => {
    openActionModal({
      status,
      draftActions: draft.actions || [],
      uiState,
      toast,
      onBindAction: ({ actionId, newAction }) => {
        onMutate((d) => {
          if (newAction) {
            if (!Array.isArray(d.actions)) d.actions = [];
            d.actions.push(newAction);
          }
          const p = d.pages[pageIdx];
          const c = p?.cards?.find((x) => x.id === selectedCard.id);
          if (!c) return;
          if (c.type === "action_tile") {
            c.action_id = actionId;
          } else if (c.type === "action_grid") {
            const cur = Array.isArray(c.action_ids) ? [...c.action_ids] : [];
            if (!cur.includes(actionId) && cur.length < 24) {
              cur.push(actionId);
              c.action_ids = cur;
            }
          }
        });
      },
    });
  });

  // Metric card controls
  root.querySelectorAll("[data-cv-metric]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const meta = getMetricMeta(btn.dataset.cvMetric);
      updateCard((c, p) => {
        const nextStyle = meta.defaultStyle;
        const { minW, minH } = cardMinSize("metric", nextStyle);
        if (c.w < minW || c.h < minH) {
          if (!tryResizeCard(p.cards, c.id, Math.max(c.w, minW), Math.max(c.h, minH))) {
            toast(t("home.spanNoSpace"), true);
            return;
          }
        }
        c.metric = meta.id;
        c.style = nextStyle;
        c.fields = [...meta.defaultFields];
        c.unit = meta.defaultUnit;
        c.target = "";
      });
    });
  });

  root.querySelectorAll("[data-cv-style]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const nextStyle = btn.dataset.cvStyle;
      updateCard((c, p) => {
        const { minW, minH } = cardMinSize("metric", nextStyle);
        if (c.w < minW || c.h < minH) {
          if (!tryResizeCard(p.cards, c.id, Math.max(c.w, minW), Math.max(c.h, minH))) {
            toast(t("home.spanNoSpace"), true);
            return;
          }
        }
        c.style = nextStyle;
      });
    });
  });

  root.querySelectorAll("[data-cv-field]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const f = btn.dataset.cvField;
      updateCard((c) => {
        const meta = getMetricMeta(c.metric);
        const cur = Array.isArray(c.fields) ? [...c.fields] : [...meta.defaultFields];
        const idx = cur.indexOf(f);
        if (idx >= 0) cur.splice(idx, 1);
        else cur.push(f);
        c.fields = cur;
      });
    });
  });

  root.querySelectorAll("[data-cv-unit]").forEach((btn) => {
    btn.addEventListener("click", () => {
      updateCard((c) => {
        c.unit = btn.dataset.cvUnit;
      });
    });
  });

  root.querySelector("#cv-disk-target")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.target = e.target.value;
    });
  });
}
