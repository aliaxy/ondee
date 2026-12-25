import { openActionPickerModal } from "./action-modal.js";
import { api } from "./api.js";
import {
  openCatalogModal,
  openPageGridModal,
  openPresetModal,
  openRenamePageModal,
  openThresholdsModal,
  renderMiniWireframe,
} from "./canvas-modals.js";
import { getLang, t } from "./i18n.js";
import { downloadExportBundle, openImportModal } from "./import-modal.js";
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
const WEATHER_MODES = ["overview", "forecast", "aqi", "sun_moon"];
const HOST_FIELDS = [
  "os",
  "kernel",
  "cpu",
  "gpu",
  "mem",
  "disk",
  "swap",
  "ip",
  "uptime",
  "battery",
  "load",
  "resolution",
];
const DEFAULT_HOST_FIELDS = ["cpu", "mem", "gpu", "disk", "ip", "uptime"];

const CARD_CATALOG = [
  {
    category: "monitor",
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
    category: "desk",
    items: [
      { key: "clock", type: "clock", w: 6, h: 2 },
      { key: "weather", type: "weather", weather_mode: "overview", w: 6, h: 2 },
      { key: "weather_forecast", type: "weather", weather_mode: "forecast", w: 6, h: 2 },
      { key: "weather_aqi", type: "weather", weather_mode: "aqi", w: 4, h: 2 },
      { key: "weather_sun_moon", type: "weather", weather_mode: "sun_moon", w: 4, h: 2 },
      { key: "pomodoro", type: "pomodoro", w: 4, h: 2 },
      { key: "note", type: "note", w: 6, h: 2 },
      { key: "photo", type: "photo", w: 6, h: 4 },
    ],
  },
  {
    category: "media_controls",
    items: [
      { key: "media", type: "media", w: 6, h: 2 },
      { key: "volume", type: "volume", w: 6, h: 2 },
      { key: "action_tile", type: "action_tile", w: 3, h: 2 },
      { key: "action_grid", type: "action_grid", w: 6, h: 2 },
    ],
  },
  {
    category: "feeds",
    items: [
      { key: "notification_center", type: "notification_center", w: 6, h: 2 },
      { key: "push", type: "push", w: 6, h: 2 },
    ],
  },
];

const PAGE_PRESETS = [
  "home",
  "focus_desk",
  "morning_brief",
  "command_hub",
  "monitor_2x2",
  "monitor_3x2",
  "system_overview",
  "gaming_hud",
  "dev_ops",
  "media_deck",
  "weather_station",
  "photo_frame",
  "launcher",
  "minimal_clock",
  "blank",
];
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

function pageCols(page) {
  return Math.max(4, Math.min(16, Number(page?.cols) || COLS));
}

function pageRows(page) {
  return Math.max(2, Math.min(8, Number(page?.rows) || ROWS));
}

function buildOcc(cards, cols = COLS, rows = ROWS, ignoreId = null) {
  const occ = Array.from({ length: rows }, () => Array(cols).fill(false));
  for (const c of cards || []) {
    if (c.id === ignoreId) continue;
    for (let r = c.y; r < c.y + c.h; r++) {
      for (let col = c.x; col < c.x + c.w; col++) {
        if (r >= 0 && r < rows && col >= 0 && col < cols) occ[r][col] = true;
      }
    }
  }
  return occ;
}

function fitsOcc(occ, x, y, w, h, cols = COLS, rows = ROWS) {
  if (x < 0 || y < 0 || w < 1 || h < 1 || x + w > cols || y + h > rows) return false;
  for (let r = y; r < y + h; r++) {
    for (let col = x; col < x + w; col++) {
      if (occ[r][col]) return false;
    }
  }
  return true;
}

function findFreeSlot(
  cards,
  prefW,
  prefH,
  minW,
  minH,
  preferCell = null,
  cols = COLS,
  rows = ROWS,
) {
  const occ = buildOcc(cards, cols, rows);
  const pw = Math.min(cols, Math.max(minW, prefW));
  const ph = Math.min(rows, Math.max(minH, prefH));
  const attempts = [[pw, ph]];
  if (minW !== pw || minH !== ph) attempts.push([minW, minH]);

  if (preferCell) {
    for (const [w, h] of attempts) {
      const cx = Math.max(0, Math.min(cols - w, preferCell.x));
      const cy = Math.max(0, Math.min(rows - h, preferCell.y));
      if (fitsOcc(occ, cx, cy, w, h, cols, rows)) return { x: cx, y: cy, w, h };
    }
  }
  for (const [w, h] of attempts) {
    for (let y = 0; y <= rows - h; y++) {
      for (let x = 0; x <= cols - w; x++) {
        if (fitsOcc(occ, x, y, w, h, cols, rows)) return { x, y, w, h };
      }
    }
  }
  return null;
}

function rescalePageCards(page, nextCols, nextRows) {
  const oldCols = pageCols(page);
  const oldRows = pageRows(page);
  if (oldCols === nextCols && oldRows === nextRows) return true;
  const srcCards = [...(page.cards || [])].sort((a, b) => a.y - b.y || a.x - b.x);
  const placed = [];

  for (const orig of srcCards) {
    const { minW, minH } = cardMinSize(orig.type, orig.style || "", nextCols, nextRows);
    const scaledX = Math.round((orig.x * nextCols) / oldCols);
    const scaledY = Math.round((orig.y * nextRows) / oldRows);
    const scaledW = Math.max(minW, Math.min(nextCols, Math.round((orig.w * nextCols) / oldCols)));
    const scaledH = Math.max(minH, Math.min(nextRows, Math.round((orig.h * nextRows) / oldRows)));
    const slot = findFreeSlot(
      placed,
      scaledW,
      scaledH,
      minW,
      minH,
      { x: scaledX, y: scaledY },
      nextCols,
      nextRows,
    );
    if (!slot) return false;
    placed.push({ ...orig, x: slot.x, y: slot.y, w: slot.w, h: slot.h });
  }

  page.cols = nextCols;
  page.rows = nextRows;
  page.cards = placed;
  return true;
}

function applyDragSnap(page, cardId, snap) {
  const cards = page?.cards || [];
  const cols = pageCols(page);
  const rows = pageRows(page);
  const card = cards.find((c) => c.id === cardId);
  if (!card || !snap) return false;
  if (snap.kind === "swap") {
    const other = cards.find((c) => c.id === snap.otherId);
    if (!other) return false;
    card.x = snap.cardX;
    card.y = snap.cardY;
    other.x = snap.otherX;
    other.y = snap.otherY;
    return true;
  }
  if (snap.kind === "move") {
    const clampedX = Math.max(0, Math.min(cols - card.w, snap.x));
    const clampedY = Math.max(0, Math.min(rows - card.h, snap.y));
    const occ = buildOcc(cards, cols, rows, card.id);
    if (fitsOcc(occ, clampedX, clampedY, card.w, card.h, cols, rows)) {
      card.x = clampedX;
      card.y = clampedY;
      return true;
    }
  }
  return false;
}

function tryResizeCard(page, cardId, newW, newH) {
  const cards = page?.cards || [];
  const cols = pageCols(page);
  const rows = pageRows(page);
  const card = cards.find((c) => c.id === cardId);
  if (!card) return false;
  const { minW, minH } = cardMinSize(card.type, card.style, cols, rows);
  if (newW < minW || newH < minH || newW > cols || newH > rows) return false;
  const occ = buildOcc(cards, cols, rows, card.id);
  const candidates = [
    [card.x, card.y],
    [Math.max(0, cols - newW), card.y],
    [card.x, Math.max(0, rows - newH)],
    [Math.max(0, cols - newW), Math.max(0, rows - newH)],
  ];
  for (const [cx, cy] of candidates) {
    if (fitsOcc(occ, cx, cy, newW, newH, cols, rows)) {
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
          fields: ["temp", "clock", "power", "load"],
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
          fields: ["temp", "clock", "load"],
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
    const picked = (actions || []).slice(0, 8);
    const cards =
      picked.length > 0
        ? picked.map((a, idx) => ({
            id: `${id}-tile-${idx + 1}`,
            type: "action_tile",
            x: (idx % 4) * 3,
            y: Math.floor(idx / 4) * 2,
            w: 3,
            h: 2,
            action_id: a.id,
          }))
        : Array.from({ length: 4 }, (_, idx) => ({
            id: `${id}-tile-${idx + 1}`,
            type: "action_tile",
            x: idx * 3,
            y: 0,
            w: 3,
            h: 2,
          }));
    return { id, title, cols: COLS, rows: ROWS, cards };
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
  const pickQuickIds = (limit, fallback) => {
    const out = [];
    for (const a of actions || []) {
      if (out.length >= limit) break;
      if (a?.id && !out.includes(a.id)) out.push(a.id);
    }
    for (const fb of fallback) {
      if (out.length >= limit) break;
      if (!out.includes(fb)) out.push(fb);
    }
    return out;
  };
  if (preset === "focus_desk") {
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-pomo`,
          type: "pomodoro",
          x: 0,
          y: 0,
          w: 6,
          h: 4,
          focus_min: 25,
          break_min: 5,
          borderless: true,
        },
        {
          id: `${id}-note`,
          type: "note",
          x: 6,
          y: 0,
          w: 6,
          h: 4,
          title: "TODAY",
          body: t("canvas.presetNote.focus"),
          align: "left",
          font_size: "md",
          borderless: true,
        },
      ],
    };
  }
  if (preset === "morning_brief") {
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
          w: 6,
          h: 2,
          show_weather: true,
          borderless: true,
        },
        {
          id: `${id}-forecast`,
          type: "weather",
          x: 0,
          y: 2,
          w: 6,
          h: 1,
          weather_mode: "forecast",
          borderless: true,
        },
        {
          id: `${id}-sunmoon`,
          type: "weather",
          x: 0,
          y: 3,
          w: 6,
          h: 1,
          weather_mode: "sun_moon",
          borderless: true,
        },
        {
          id: `${id}-note`,
          type: "note",
          x: 6,
          y: 0,
          w: 6,
          h: 2,
          title: "TODAY",
          body: t("canvas.presetNote.morning"),
          align: "left",
          font_size: "md",
          borderless: true,
        },
        {
          id: `${id}-inbox`,
          type: "notification_center",
          x: 6,
          y: 2,
          w: 6,
          h: 2,
          title: "INBOX",
          max_items: 15,
          borderless: true,
        },
      ],
    };
  }
  if (preset === "command_hub") {
    return {
      id,
      title,
      cols: 12,
      rows: 6,
      cards: [
        {
          id: `${id}-clock`,
          type: "clock",
          x: 0,
          y: 0,
          w: 6,
          h: 3,
          show_weather: true,
          show_host_bar: true,
          borderless: true,
        },
        {
          id: `${id}-inbox`,
          type: "notification_center",
          x: 6,
          y: 0,
          w: 6,
          h: 3,
          title: "INBOX",
          max_items: 15,
          borderless: true,
        },
        {
          id: `${id}-stats`,
          type: "stats_quad",
          x: 0,
          y: 3,
          w: 12,
          h: 1,
          metrics: ["cpu", "gpu", "ram", "net"],
          borderless: true,
        },
        {
          id: `${id}-media`,
          type: "media",
          x: 0,
          y: 4,
          w: 6,
          h: 2,
          show_art: true,
          borderless: true,
        },
        {
          id: `${id}-actions`,
          type: "action_grid",
          x: 6,
          y: 4,
          w: 6,
          h: 2,
          density: "auto",
          grid_cols: 3,
          grid_rows: 1,
          borderless: true,
          action_ids: pickQuickIds(3, ["sys:display_off", "sys:lock_screen", "sys:screenshot"]),
        },
      ],
    };
  }
  if (preset === "system_overview") {
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-host`,
          type: "host",
          x: 0,
          y: 0,
          w: 7,
          h: 4,
          host_fields: [
            "os",
            "kernel",
            "cpu",
            "gpu",
            "mem",
            "disk",
            "ip",
            "uptime",
            "battery",
            "resolution",
          ],
        },
        {
          id: `${id}-cpu`,
          type: "metric",
          x: 7,
          y: 0,
          w: 5,
          h: 2,
          metric: "cpu",
          style: "sparkline",
          fields: ["temp", "clock", "power", "load"],
        },
        {
          id: `${id}-storage`,
          type: "metric",
          x: 7,
          y: 2,
          w: 5,
          h: 2,
          metric: "storage_ram",
          style: "storage_ram",
          fields: ["vram", "disks"],
        },
      ],
    };
  }
  if (preset === "gaming_hud") {
    return {
      id,
      title,
      cols: 12,
      rows: 6,
      cards: [
        {
          id: `${id}-gpu`,
          type: "metric",
          x: 0,
          y: 0,
          w: 6,
          h: 3,
          metric: "gpu",
          style: "sparkline",
          fields: ["temp", "vram", "power"],
        },
        {
          id: `${id}-cpu`,
          type: "metric",
          x: 6,
          y: 0,
          w: 6,
          h: 3,
          metric: "cpu",
          style: "sparkline",
          fields: ["temp", "clock", "power", "load"],
        },
        {
          id: `${id}-storage`,
          type: "metric",
          x: 0,
          y: 3,
          w: 6,
          h: 3,
          metric: "storage_ram",
          style: "storage_ram",
          fields: ["vram", "disks"],
        },
        {
          id: `${id}-net`,
          type: "metric",
          x: 6,
          y: 3,
          w: 6,
          h: 2,
          metric: "net",
          style: "sparkline",
          fields: ["ping"],
          unit: "bytes",
        },
        { id: `${id}-vol`, type: "volume", x: 6, y: 5, w: 6, h: 1 },
      ],
    };
  }
  if (preset === "dev_ops") {
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-stats`,
          type: "stats_quad",
          x: 0,
          y: 0,
          w: 12,
          h: 1,
          metrics: ["cpu", "ram", "disk", "net"],
        },
        {
          id: `${id}-alerts`,
          type: "notification_center",
          x: 0,
          y: 1,
          w: 6,
          h: 3,
          title: "CI / ALERTS",
          max_items: 20,
        },
        {
          id: `${id}-note`,
          type: "note",
          x: 6,
          y: 1,
          w: 6,
          h: 2,
          title: "CHECKLIST",
          body: t("canvas.presetNote.devops"),
          align: "left",
          font_size: "sm",
        },
        {
          id: `${id}-push-ci`,
          type: "push",
          x: 6,
          y: 3,
          w: 3,
          h: 1,
          push_id: "ci_status",
          title: "CI",
        },
        {
          id: `${id}-push-deploy`,
          type: "push",
          x: 9,
          y: 3,
          w: 3,
          h: 1,
          push_id: "deploy_env",
          title: "DEPLOY",
        },
      ],
    };
  }
  if (preset === "media_deck") {
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-media`,
          type: "media",
          x: 0,
          y: 0,
          w: 6,
          h: 4,
          show_art: true,
          borderless: true,
        },
        { id: `${id}-vol`, type: "volume", x: 6, y: 0, w: 6, h: 2, borderless: true },
        {
          id: `${id}-actions`,
          type: "action_grid",
          x: 6,
          y: 2,
          w: 6,
          h: 2,
          density: "auto",
          grid_cols: 3,
          grid_rows: 1,
          borderless: true,
          action_ids: pickQuickIds(3, ["sys:display_off", "sys:lock_screen", "sys:mute_toggle"]),
        },
      ],
    };
  }
  if (preset === "weather_station") {
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-wx-now`,
          type: "weather",
          x: 0,
          y: 0,
          w: 6,
          h: 2,
          weather_mode: "overview",
          borderless: true,
        },
        {
          id: `${id}-wx-aqi`,
          type: "weather",
          x: 6,
          y: 0,
          w: 6,
          h: 2,
          weather_mode: "aqi",
          borderless: true,
        },
        {
          id: `${id}-wx-fc`,
          type: "weather",
          x: 0,
          y: 2,
          w: 7,
          h: 2,
          weather_mode: "forecast",
          borderless: true,
        },
        {
          id: `${id}-wx-sun`,
          type: "weather",
          x: 7,
          y: 2,
          w: 5,
          h: 2,
          weather_mode: "sun_moon",
          borderless: true,
        },
      ],
    };
  }
  if (preset === "photo_frame") {
    return {
      id,
      title,
      cols: COLS,
      rows: ROWS,
      cards: [
        {
          id: `${id}-photo`,
          type: "photo",
          x: 0,
          y: 0,
          w: 7,
          h: 4,
          interval_sec: 15,
          fit: "cover",
          shuffle: true,
          borderless: true,
        },
        {
          id: `${id}-clock`,
          type: "clock",
          x: 7,
          y: 0,
          w: 5,
          h: 2,
          show_weather: false,
          borderless: true,
        },
        {
          id: `${id}-weather`,
          type: "weather",
          x: 7,
          y: 2,
          w: 5,
          h: 2,
          weather_mode: "overview",
          borderless: true,
        },
      ],
    };
  }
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
    return {
      ...base,
      show_seconds: false,
      borderless: false,
      show_weather: true,
      show_host_bar: false,
    };
  }
  if (item.type === "weather") {
    return { ...base, weather_mode: item.weather_mode || "overview" };
  }
  if (item.type === "host") {
    return { ...base, host_fields: [...DEFAULT_HOST_FIELDS] };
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
    return { ...base, action_id: actions?.[0]?.id || "sys:lock_screen" };
  }
  if (item.type === "push") {
    return { ...base, push_id: pushItems?.[0]?.id || "custom_card" };
  }
  if (item.type === "media") {
    return { ...base, show_art: true };
  }
  if (item.type === "pomodoro") {
    return { ...base, focus_min: 25, break_min: 5 };
  }
  if (item.type === "note") {
    return {
      ...base,
      title: getLang() === "zh" ? "桌面便签" : "Quick Note",
      body:
        getLang() === "zh"
          ? "- [ ] 今日待办事项\n- [x] 已完成任务"
          : "- [ ] Today's focus\n- [x] Shipped",
      align: "left",
      font_size: "md",
    };
  }
  if (item.type === "photo") {
    return { ...base, photo_dir: "", interval_sec: 15, fit: "cover", shuffle: false };
  }
  if (item.type === "notification_center") {
    return { ...base, max_items: 15 };
  }
  return base;
}

function resolveActionDisplay(id, actions, systemActions) {
  const saved = (actions || []).find((a) => a.id === id);
  if (saved) return { id: saved.id, label: saved.label, icon: saved.icon || "" };
  if (String(id).startsWith("sys:")) {
    const target = id.slice(4);
    const p = (systemActions || []).find((x) => x.target === target);
    if (p) {
      return {
        id,
        label: getLang() === "zh" ? p.label_zh : p.label,
        icon: p.icon || id,
      };
    }
  }
  return { id, label: id, icon: "" };
}

function addCardToPage(ctx, pageIdx, item, preferCell = null) {
  const { draft, pushItems, uiState, onMutate, toast } = ctx;
  const curPage = draft.pages[pageIdx];
  const cols = pageCols(curPage);
  const rows = pageRows(curPage);
  const { minW, minH } = cardMinSize(item.type, item.style || "", cols, rows);
  const prefW = Math.max(minW, Math.min(cols, Math.round((item.w * cols) / COLS)));
  const prefH = Math.max(minH, Math.min(rows, Math.round((item.h * rows) / ROWS)));
  const slot = findFreeSlot(curPage.cards, prefW, prefH, minW, minH, preferCell, cols, rows);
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
}

function renderPreviewInto(root, ctx) {
  const mount = root.querySelector("#cv-preview-mount");
  if (!mount || activeResizing) return;
  const {
    draft,
    preview,
    pushItems,
    notifications = [],
    unreadNotifications = 0,
    status,
    uiState,
    onMutate,
    toast,
    rerender,
  } = ctx;
  const pages = draft.pages || [];
  const pageIdx = Math.min(uiState.canvasPageIdx || 0, Math.max(0, pages.length - 1));
  const page = pages[pageIdx];
  if (!page) return;

  renderCanvasPreview(mount, {
    hostName: draft.host_name || status?.host_name || "ondee",
    os: status?.os || "",
    panelTheme: draft.ui?.panel_theme || draft.ui?.theme || "lueur",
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
    media: preview?.media || null,
    frame: preview?.frame || null,
    notifications,
    unreadNotifications,
    pushItems: pushItems || [],
    thresholds: draft.thresholds,
    selectedCardId: uiState.selectedCardId || null,
    onSelectCard: (id) => {
      uiState.selectedCardId = id;
      rerender();
    },
    onClickEmptyCell: (x, y) => {
      openCatalogModal({
        categories: CARD_CATALOG,
        initialCategory: uiState.catalogCat || "all",
        pageCols: pageCols(page),
        pageRows: pageRows(page),
        cardMinSize,
        onPick: (item, cat) => {
          uiState.catalogCat = cat;
          addCardToPage(ctx, pageIdx, item, { x, y });
        },
      });
    },
    onDropCard: (cardId, snap) => {
      uiState.selectedCardId = cardId;
      onMutate((d) => {
        const p = d.pages[pageIdx];
        if (!p) return;
        const ok = applyDragSnap(p, cardId, snap);
        if (!ok) toast(t("home.moveNoSpace"), true);
      });
    },
    onResizeCard: (cardId, nextW, nextH) => {
      uiState.selectedCardId = cardId;
      onMutate((d) => {
        const p = d.pages[pageIdx];
        if (!p) return;
        if (!tryResizeCard(p, cardId, nextW, nextH)) {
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
  const { draft, dirty, preview, pushItems, status, uiState } = ctx;
  if (!Array.isArray(draft.pages) || draft.pages.length === 0) {
    draft.pages = [buildPresetPage("home", [], draft.actions)];
  }
  const pages = draft.pages;
  const pageIdx = Math.min(uiState.canvasPageIdx || 0, pages.length - 1);
  uiState.canvasPageIdx = pageIdx;
  const page = pages[pageIdx];

  const selectedCard =
    (page.cards || []).find((c) => c.id === uiState.selectedCardId) || page.cards?.[0] || null;
  uiState.selectedCardId = selectedCard ? selectedCard.id : null;

  const deviceMode = uiState.deviceMode || "lx04";
  const snap = preview?.snapshot || null;
  const sysPresets = status?.system_actions || [];

  const railItemsHTML = pages
    .map(
      (p, i) => `
      <div class="rail-page-item ${i === pageIdx ? "active" : ""}" draggable="true" data-rail-page="${i}">
        <div class="rail-thumb-wrap" data-select-page="${i}">
          ${renderMiniWireframe(p.cards, pageCols(p), pageRows(p))}
          <div class="rail-page-meta">
            <span class="rail-page-num mono">${i + 1}</span>
            <span class="rail-page-name">${esc(p.title || p.id)}</span>
          </div>
        </div>
        <button type="button" class="rail-more-btn" data-page-menu="${i}" title="More">⋯</button>
      </div>`,
    )
    .join("");

  const curCols = pageCols(page);
  const curRows = pageRows(page);

  const deviceOptsHTML = DEVICE_MODES.map(
    (m) =>
      `<option value="${m}" ${deviceMode === m ? "selected" : ""}>${esc(t(`canvas.device.${m}`))}</option>`,
  ).join("");

  const inspectorHTML = buildInspectorHTML({
    card: selectedCard,
    page,
    draft,
    snap,
    sysPresets,
    pushItems,
    preview,
  });

  root.innerHTML = `
    ${
      status?.migrated_from_legacy
        ? `<div class="alert-banner" style="padding:9px 14px">
             <span style="font-size:12.5px">${esc(t("canvas.migratedHint"))}</span>
             <button type="button" class="btn small primary" id="cv-save-migrated">${esc(t("common.savePush"))}</button>
           </div>`
        : ""
    }

    <div class="studio-shell">
      <aside class="studio-rail card">
        <div class="rail-head">
          <span class="kpi-label">${esc(t("canvas.pagesRail"))}</span>
          <span class="badge small mono">${pages.length}/${MAX_PAGES}</span>
        </div>
        <div class="rail-list" data-panel-theme="${esc(draft.ui?.panel_theme || draft.ui?.theme || "lueur")}">${railItemsHTML}</div>
        <button type="button" class="btn small primary rail-add-btn" id="cv-open-preset" ${pages.length >= MAX_PAGES ? "disabled" : ""}>
          ${esc(t("monitor.addPage"))}
        </button>
        <div class="btn-group" style="margin-top:6px;display:grid;grid-template-columns:1fr 1fr;gap:5px">
          <button type="button" class="btn small" id="cv-export-page" title="${esc(t("bundle.exportPage"))}">${esc(t("bundle.exportShort"))}</button>
          <button type="button" class="btn small" id="cv-import-page" title="${esc(t("bundle.importTitle"))}">${esc(t("bundle.importShort"))}</button>
        </div>
      </aside>

      <section class="studio-center card">
        <div class="studio-toolbar">
          <div class="studio-toolbar-left">
            <select id="cv-device-mode" class="compact-select" aria-label="Preview Device">${deviceOptsHTML}</select>
            <button type="button" class="btn small primary" id="cv-open-catalog">+ ${esc(t("home.addCard"))}</button>
            <button type="button" class="btn small mono" id="cv-open-grid" title="${esc(t("canvas.pageGrid"))}">⊞ ${curCols}×${curRows}</button>
            <button type="button" class="btn small" id="cv-toolbar-more" aria-haspopup="menu" title="${esc(t("canvas.moreOptions"))}">···</button>
          </div>
          <div class="studio-toolbar-right">
            ${dirty ? `<span class="badge warn">${esc(t("common.unsaved"))}</span>` : ""}
            <button type="button" class="btn small" id="cv-revert" ${dirty ? "" : "disabled"}>${esc(t("common.revert"))}</button>
            <button type="button" class="btn small primary" id="cv-save" ${dirty ? "" : "disabled"}>${esc(t("common.savePush"))}</button>
          </div>
        </div>

        <div id="cv-preview-mount" class="cv-stage"></div>

        <div class="studio-stage-foot">
          <span class="hint" style="margin:0">${esc(t("canvas.editorHint"))}</span>
        </div>
      </section>

      <aside class="studio-inspector card stack" style="gap:11px">
        ${inspectorHTML}
      </aside>
    </div>
  `;

  renderPreviewInto(root, ctx);
  bindCanvasEvents(root, ctx, pageIdx, selectedCard);
}

function buildInspectorHTML({ card, page, draft, snap, sysPresets, pushItems, preview }) {
  if (!card) {
    return `
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("home.inspector"))}</h2>
      </div>
      <div class="hint">${esc(t("canvas.noCardSelected"))}</div>`;
  }

  const pCols = pageCols(page);
  const pRows = pageRows(page);
  const { minW, minH } = cardMinSize(card.type, card.style || "", pCols, pRows);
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
      <label class="switch-inline" style="justify-content:space-between" title="${esc(t("home.showSecondsHint"))}">
        <span>${esc(t("home.showSeconds"))}</span>
        <input type="checkbox" id="cv-clock-sec" ${card.show_seconds ? "checked" : ""} />
      </label>
      <label class="switch-inline" style="justify-content:space-between" title="${esc(t("home.showWeatherHint"))}">
        <span>${esc(t("home.showWeather"))}</span>
        <input type="checkbox" id="cv-clock-weather" ${card.show_weather ? "checked" : ""} />
      </label>
      <label class="switch-inline" style="justify-content:space-between" title="${esc(t("home.showHostBarHint"))}">
        <span>${esc(t("home.showHostBar"))}</span>
        <input type="checkbox" id="cv-clock-hostbar" ${card.show_host_bar ? "checked" : ""} />
      </label>
      ${accentsHTML}`;
  } else if (card.type === "weather") {
    const curMode = card.weather_mode || "overview";
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("canvas.weatherMode"))}</div>
        <div class="field-chips">
          ${WEATHER_MODES.map(
            (m) =>
              `<button type="button" class="field-chip ${curMode === m ? "active" : ""}" data-cv-wx-mode="${m}">${esc(t(`canvas.weatherMode.${m}`))}</button>`,
          ).join("")}
        </div>
      </div>
      <div class="hint">${esc(t("home.weatherHint"))}</div>
      <button type="button" class="btn small ghost" data-cv-jump-source="weather">${esc(t("canvas.jumpSource.weather"))}</button>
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
      <button type="button" class="btn small ghost" data-cv-jump-source="push">${esc(t("canvas.jumpSource.push"))}</button>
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
    const activeFields = new Set(
      Array.isArray(card.host_fields) && card.host_fields.length > 0
        ? card.host_fields
        : DEFAULT_HOST_FIELDS,
    );
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("canvas.hostFields"))}</div>
        <div class="field-chips">
          ${HOST_FIELDS.map(
            (f) =>
              `<button type="button" class="field-chip ${activeFields.has(f) ? "active" : ""}" data-cv-host-field="${f}">${esc(t(`canvas.hostField.${f}`))}</button>`,
          ).join("")}
        </div>
      </div>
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
    const density = card.density || "auto";
    const w12 = Math.max(1, Math.min(12, Math.round((card.w * 12) / pCols)));
    const h4 = Math.max(1, Math.min(4, Math.round((card.h * 4) / pRows)));
    const gridCols = Number(card.grid_cols) || 0;
    const gridRows = Number(card.grid_rows) || 0;
    const cap = actionGridCapacity(w12, h4, density, gridCols, gridRows);
    const overflowCount = Math.max(0, curIds.length - cap.capacity);

    const boundListHTML =
      curIds.length === 0
        ? `<div class="hint" style="margin:0">${esc(t("canvas.bindActionsHint"))}</div>`
        : curIds
            .map((id, idx) => {
              const info = resolveActionDisplay(id, draft.actions, sysPresets);
              const isSys = String(info.icon).startsWith("sys:");
              const ico = isSys
                ? renderSystemIconSVG(info.icon, 14)
                : info.icon
                  ? `<img src="/api/console/icons/${encodeURIComponent(info.icon)}.png" alt="" />`
                  : esc(info.label.slice(0, 2).toUpperCase());
              return `
                <div class="bound-act-row ${idx >= cap.capacity ? "overflow" : ""}" draggable="true" data-bound-idx="${idx}">
                  <div class="row-main" style="gap:7px">
                    <span class="bound-grip" aria-hidden="true">⋮⋮</span>
                    <div class="app-thumb ${isSys || !info.icon ? "sys" : ""}" style="width:22px;height:22px;border-radius:5px">${ico}</div>
                    <span class="bound-act-lbl">${esc(info.label)}</span>
                  </div>
                  <button type="button" class="bound-del-btn" data-remove-act="${idx}" title="Remove">×</button>
                </div>`;
            })
            .join("");

    const colOpts = [0, 1, 2, 3, 4, 5, 6, 7, 8]
      .map(
        (n) =>
          `<option value="${n}" ${gridCols === n ? "selected" : ""}>${n === 0 ? esc(t("canvas.actionGridAuto")) : n}</option>`,
      )
      .join("");
    const rowOpts = [0, 1, 2, 3, 4, 5, 6]
      .map(
        (n) =>
          `<option value="${n}" ${gridRows === n ? "selected" : ""}>${n === 0 ? esc(t("canvas.actionGridAuto")) : n}</option>`,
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
      <div class="grid-2">
        <label class="field">
          <span>${esc(t("canvas.actionGridCols"))}</span>
          <select id="cv-ag-cols">${colOpts}</select>
        </label>
        <label class="field">
          <span>${esc(t("canvas.actionGridRows"))}</span>
          <select id="cv-ag-rows">${rowOpts}</select>
        </label>
      </div>
      <div class="row-between">
        <span class="badge ${overflowCount > 0 ? "warn" : "ok"} mono">${curIds.length} / ${cap.capacity} (${cap.cols}×${cap.rows})</span>
        <div class="btn-group">
          ${curIds.length > 0 ? `<button type="button" class="btn small" id="cv-unpack-grid">${esc(t("canvas.unpackToTiles"))}</button>` : ""}
          <button type="button" class="btn small primary" id="cv-open-action-modal">${esc(t("canvas.manageActions"))}</button>
        </div>
      </div>
      ${
        overflowCount > 0
          ? `<div class="alert-banner" style="padding:8px 10px">
               <span style="font-size:12px">${esc(t("canvas.overflowWarn", { n: overflowCount }))}</span>
               <button type="button" class="btn small primary" id="cv-split-overflow">${esc(t("canvas.splitOverflow"))}</button>
             </div>`
          : ""
      }
      <div class="bound-act-list stack" style="gap:5px">${boundListHTML}</div>
      ${accentsHTML}`;
  } else if (card.type === "action_tile") {
    const info = card.action_id
      ? resolveActionDisplay(card.action_id, draft.actions, sysPresets)
      : null;
    body = `
      <div class="row-between">
        <span class="kpi-label">${esc(t("canvas.boundAction"))}</span>
        <button type="button" class="btn small primary" id="cv-open-action-modal">${esc(t("canvas.pickAction"))}</button>
      </div>
      <div class="list-row" style="padding:8px 10px">
        <span style="font-size:13px;font-weight:600">${esc(info ? info.label : t("canvas.bindSingleAction"))}</span>
        ${info ? `<span class="hint mono" style="margin:0;font-size:11px">${esc(info.id)}</span>` : ""}
      </div>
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
    const nics = snap?.net_interfaces || [];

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
      ${
        meta.id === "net" && nics.length > 0
          ? `<label class="field">
              <span>${esc(t("monitor.netTarget"))}</span>
              <select id="cv-net-target">
                <option value="" ${!card.target ? "selected" : ""}>${esc(t("monitor.netAll"))}</option>
                ${nics
                  .map(
                    (n) =>
                      `<option value="${esc(n.id)}" ${card.target === n.id ? "selected" : ""}>${esc(n.label || n.id)}</option>`,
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
  } else if (card.type === "media") {
    const showArt = card.show_art !== false;
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" placeholder="NOW PLAYING" />
      </label>
      <label class="switch-row">
        <input type="checkbox" id="cv-media-art" ${showArt ? "checked" : ""} />
        <span>${esc(t("canvas.mediaShowArt"))}</span>
      </label>
      <label class="switch-row">
        <input type="checkbox" id="cv-media-lyrics" ${card.show_lyrics ? "checked" : ""} />
        <span>${esc(t("canvas.mediaShowLyrics"))}</span>
      </label>
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("canvas.mediaTest"))}</div>
        <div class="btn-group">
          <button type="button" class="btn small" data-cv-media="prev">⏮</button>
          <button type="button" class="btn small" data-cv-media="play_pause">⏯</button>
          <button type="button" class="btn small" data-cv-media="next">⏭</button>
        </div>
      </div>
      <button type="button" class="btn small ghost" data-cv-jump-source="media">${esc(t("canvas.jumpSource.media"))}</button>
      ${accentsHTML}`;
  } else if (card.type === "pomodoro") {
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" placeholder="POMODORO" />
      </label>
      <div class="grid-2">
        <label class="field">
          <span>${esc(t("canvas.pomoFocus"))}</span>
          <input type="number" id="cv-pomo-focus" min="1" max="180" value="${card.focus_min || 25}" />
        </label>
        <label class="field">
          <span>${esc(t("canvas.pomoBreak"))}</span>
          <input type="number" id="cv-pomo-break" min="1" max="60" value="${card.break_min || 5}" />
        </label>
      </div>
      <div class="hint" style="margin:0">${esc(t("canvas.pomoHint"))}</div>
      ${accentsHTML}`;
  } else if (card.type === "note") {
    const align = card.align || "left";
    const fontSize = card.font_size || "md";
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" />
      </label>
      <label class="field">
        <span>${esc(t("canvas.noteBody"))}</span>
        <textarea id="cv-note-body" rows="4" maxlength="600" placeholder="${esc(t("canvas.notePlaceholder"))}">${esc(card.body || "")}</textarea>
      </label>
      <div class="row-between">
        <span class="kpi-label">${esc(t("canvas.noteAlign"))}</span>
        <div class="seg-control">
          <button type="button" class="seg-btn ${align === "left" ? "active" : ""}" data-cv-align="left">${esc(t("canvas.align.left"))}</button>
          <button type="button" class="seg-btn ${align === "center" ? "active" : ""}" data-cv-align="center">${esc(t("canvas.align.center"))}</button>
        </div>
      </div>
      <div class="row-between">
        <span class="kpi-label">${esc(t("canvas.noteFont"))}</span>
        <div class="seg-control">
          ${["sm", "md", "lg"]
            .map(
              (sz) =>
                `<button type="button" class="seg-btn ${fontSize === sz ? "active" : ""}" data-cv-font="${sz}">${esc(t(`canvas.font.${sz}`))}</button>`,
            )
            .join("")}
        </div>
      </div>
      ${accentsHTML}`;
  } else if (card.type === "photo") {
    const fit = card.fit || "cover";
    body = `
      <label class="field">
        <span>${esc(t("canvas.photoDir"))}</span>
        <input type="text" id="cv-photo-dir" value="${esc(card.photo_dir || "")}" placeholder="${esc(t("canvas.photoDirPlaceholder"))}" />
      </label>
      <div class="btn-group">
        <button type="button" class="btn small" id="cv-photo-check">${esc(t("canvas.photoVerify"))}</button>
        <span class="hint mono" id="cv-photo-status" style="margin:0;font-size:11.5px"></span>
      </div>
      <div class="grid-2">
        <label class="field">
          <span>${esc(t("canvas.photoInterval"))}</span>
          <input type="number" id="cv-photo-interval" min="5" max="3600" value="${card.interval_sec || 15}" />
        </label>
        <div class="field">
          <span>${esc(t("canvas.photoFit"))}</span>
          <div class="seg-control">
            <button type="button" class="seg-btn ${fit === "cover" ? "active" : ""}" data-cv-fit="cover">${esc(t("canvas.fit.cover"))}</button>
            <button type="button" class="seg-btn ${fit === "contain" ? "active" : ""}" data-cv-fit="contain">${esc(t("canvas.fit.contain"))}</button>
          </div>
        </div>
      </div>
      <label class="switch-row">
        <input type="checkbox" id="cv-photo-shuffle" ${card.shuffle ? "checked" : ""} />
        <span>${esc(t("canvas.photoShuffle"))}</span>
      </label>
      ${accentsHTML}`;
  } else if (card.type === "notification_center") {
    body = `
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="cv-title" value="${esc(card.title || "")}" maxlength="24" placeholder="NOTIFICATIONS" />
      </label>
      <label class="field">
        <span>${esc(t("canvas.notifyMaxItems"))}</span>
        <input type="number" id="cv-notify-max" min="1" max="30" value="${card.max_items || 15}" />
      </label>
      <div class="btn-group">
        <button type="button" class="btn small" id="cv-notify-test">${esc(t("notify.sendTest"))}</button>
        <button type="button" class="btn small danger" id="cv-notify-clear">${esc(t("notify.clearAll"))}</button>
      </div>
      <div class="hint" style="margin:0">${esc(t("canvas.notifyHint"))}</div>
      <button type="button" class="btn small ghost" data-cv-jump-source="notifications">${esc(t("canvas.jumpSource.notifications"))}</button>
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
        <button type="button" class="btn small" id="cv-w-inc" ${card.w >= pCols ? "disabled" : ""}>W+</button>
        <button type="button" class="btn small" id="cv-h-dec" ${card.h <= minH ? "disabled" : ""}>H−</button>
        <span class="mono" style="font-size:12px">${card.h}</span>
        <button type="button" class="btn small" id="cv-h-inc" ${card.h >= pRows ? "disabled" : ""}>H+</button>
      </div>
    </div>
    <label class="switch-inline" style="justify-content:space-between" title="${esc(t("canvas.borderlessHint"))}">
      <span>${esc(t("canvas.borderless"))}</span>
      <input type="checkbox" id="cv-borderless" ${card.borderless ? "checked" : ""} />
    </label>
    ${body}`;
}

function openPageContextMenu(anchorBtn, idx, ctx) {
  document.querySelector("#ondee-page-menu")?.remove();
  const { draft, uiState, onMutate } = ctx;
  const page = draft.pages[idx];
  if (!page) return;

  const rect = anchorBtn.getBoundingClientRect();
  const menu = document.createElement("div");
  menu.id = "ondee-page-menu";
  menu.className = "floating-menu";
  menu.style.top = `${Math.min(window.innerHeight - 130, rect.bottom + 4)}px`;
  menu.style.left = `${Math.min(window.innerWidth - 160, rect.left)}px`;
  menu.innerHTML = `
    <button type="button" class="floating-menu-item" data-pm-act="rename">${esc(t("canvas.renamePage"))}</button>
    ${draft.pages.length < MAX_PAGES ? `<button type="button" class="floating-menu-item" data-pm-act="dup">${esc(t("canvas.dupPage"))}</button>` : ""}
    ${draft.pages.length > 1 ? `<button type="button" class="floating-menu-item danger" data-pm-act="del">${esc(t("monitor.deletePage"))}</button>` : ""}`;

  const dismiss = (e) => {
    if (!e || !menu.contains(e.target)) {
      menu.remove();
      window.removeEventListener("pointerdown", dismiss, true);
    }
  };
  window.addEventListener("pointerdown", dismiss, true);

  menu.querySelectorAll("[data-pm-act]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const act = btn.dataset.pmAct;
      dismiss();
      if (act === "rename") {
        openRenamePageModal({
          currentTitle: page.title || page.id,
          onSave: (title) => {
            onMutate((d) => {
              if (d.pages[idx]) d.pages[idx].title = title;
            });
          },
        });
      } else if (act === "dup") {
        onMutate((d) => {
          if (d.pages.length >= MAX_PAGES) return;
          const copy = JSON.parse(JSON.stringify(d.pages[idx]));
          const used = new Set(d.pages.map((p) => p.id));
          copy.id = uniqueId(d.pages[idx].id, used);
          copy.title = `${d.pages[idx].title || d.pages[idx].id} 2`;
          d.pages.splice(idx + 1, 0, copy);
          uiState.canvasPageIdx = idx + 1;
        });
      } else if (act === "del") {
        if (draft.pages.length <= 1) return;
        onMutate((d) => {
          d.pages.splice(idx, 1);
          uiState.canvasPageIdx = Math.max(
            0,
            Math.min(uiState.canvasPageIdx || 0, d.pages.length - 1),
          );
          uiState.selectedCardId = null;
        });
      }
    });
  });

  document.body.appendChild(menu);
}

function bindCanvasEvents(root, ctx, pageIdx, selectedCard) {
  const { draft, status, uiState, onMutate, onSave, onRevert, toast, rerender } = ctx;

  root.querySelector("#cv-save")?.addEventListener("click", onSave);
  root.querySelector("#cv-save-migrated")?.addEventListener("click", onSave);
  root.querySelector("#cv-revert")?.addEventListener("click", onRevert);

  // Left vertical rail: select, drag-reorder, hover menu, add page preset modal
  let railDragFrom = -1;
  root.querySelectorAll("[data-rail-page]").forEach((row) => {
    const idx = Number(row.dataset.railPage);
    row.addEventListener("dragstart", () => {
      railDragFrom = idx;
      row.classList.add("dragging");
    });
    row.addEventListener("dragend", () => row.classList.remove("dragging"));
    row.addEventListener("dragover", (e) => {
      e.preventDefault();
      row.classList.add("drag-over");
    });
    row.addEventListener("dragleave", () => row.classList.remove("drag-over"));
    row.addEventListener("drop", (e) => {
      e.preventDefault();
      row.classList.remove("drag-over");
      if (railDragFrom >= 0 && railDragFrom !== idx) {
        onMutate((d) => {
          const [moved] = d.pages.splice(railDragFrom, 1);
          d.pages.splice(idx, 0, moved);
          uiState.canvasPageIdx = idx;
        });
      }
      railDragFrom = -1;
    });
  });

  root.querySelectorAll("[data-select-page]").forEach((el) => {
    el.addEventListener("click", () => {
      uiState.canvasPageIdx = Number(el.dataset.selectPage);
      uiState.selectedCardId = null;
      rerender();
    });
  });

  root.querySelectorAll("[data-page-menu]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      openPageContextMenu(btn, Number(btn.dataset.pageMenu), ctx);
    });
  });

  root.querySelector("#cv-open-preset")?.addEventListener("click", () => {
    openPresetModal({
      presets: PAGE_PRESETS,
      onSelect: (preset) => {
        onMutate((d) => {
          if (d.pages.length >= MAX_PAGES) return;
          const nextPage = buildPresetPage(preset, d.pages, d.actions);
          d.pages.push(nextPage);
          uiState.canvasPageIdx = d.pages.length - 1;
          uiState.selectedCardId = nextPage.cards[0]?.id || null;
        });
      },
    });
  });

  root.querySelector("#cv-export-page")?.addEventListener("click", () => {
    const curPage = draft.pages?.[pageIdx];
    if (!curPage) return;
    downloadExportBundle({ mode: "page", pageId: curPage.id, toast });
  });

  root.querySelector("#cv-import-page")?.addEventListener("click", () => {
    openImportModal({
      toast,
      onImported: () => ctx.onRefresh?.(),
    });
  });

  // Center toolbar modals & device switcher
  root.querySelector("#cv-device-mode")?.addEventListener("change", (e) => {
    uiState.deviceMode = e.target.value;
    rerender();
  });

  root.querySelector("#cv-open-catalog")?.addEventListener("click", () => {
    const p = draft.pages[pageIdx];
    openCatalogModal({
      categories: CARD_CATALOG,
      initialCategory: uiState.catalogCat || "all",
      pageCols: pageCols(p),
      pageRows: pageRows(p),
      cardMinSize,
      onPick: (item, cat) => {
        uiState.catalogCat = cat;
        addCardToPage(ctx, pageIdx, item, null);
      },
    });
  });

  root.querySelector("#cv-open-grid")?.addEventListener("click", () => {
    const p = draft.pages[pageIdx];
    if (!p) return;
    openPageGridModal({
      cols: pageCols(p),
      rows: pageRows(p),
      onApply: (nextCols, nextRows) => {
        let ok = true;
        onMutate((d) => {
          const target = d.pages[pageIdx];
          if (!target) return;
          ok = rescalePageCards(target, nextCols, nextRows);
        });
        if (!ok) toast(t("canvas.pageGridOverflow"), true);
      },
    });
  });

  root.querySelector("#cv-toolbar-more")?.addEventListener("click", (e) => {
    e.stopPropagation();
    document.querySelector("#ondee-toolbar-menu")?.remove();
    const curPage = draft.pages[pageIdx];
    const hasCards = Boolean(curPage?.cards?.length);
    const allBorderless = hasCards && curPage.cards.every((c) => Boolean(c.borderless));
    const rect = e.currentTarget.getBoundingClientRect();

    const menu = document.createElement("div");
    menu.id = "ondee-toolbar-menu";
    menu.className = "floating-menu";
    menu.setAttribute("role", "menu");
    menu.style.top = `${Math.min(window.innerHeight - 110, rect.bottom + 6)}px`;
    menu.style.left = `${Math.min(window.innerWidth - 200, rect.left)}px`;
    menu.innerHTML = `
      <button type="button" class="floating-menu-item" data-tb-act="borderless" ${hasCards ? "" : "disabled"}>
        ${esc(allBorderless ? t("canvas.pageBorderlessOff") : t("canvas.pageBorderlessOn"))}
      </button>
      <button type="button" class="floating-menu-item" data-tb-act="thresholds">
        ${esc(t("monitor.thresholds"))}
      </button>
    `;

    const dismiss = (ev) => {
      if (!ev || !menu.contains(ev.target)) {
        menu.remove();
        window.removeEventListener("pointerdown", dismiss, true);
        window.removeEventListener("keydown", onKey, true);
      }
    };
    const onKey = (ev) => {
      if (ev.key === "Escape") dismiss();
    };
    window.addEventListener("pointerdown", dismiss, true);
    window.addEventListener("keydown", onKey, true);

    menu.querySelectorAll("[data-tb-act]").forEach((item) => {
      item.addEventListener("click", () => {
        const act = item.dataset.tbAct;
        dismiss();
        if (act === "borderless") {
          onMutate((d) => {
            const target = d.pages[pageIdx];
            if (!target || !Array.isArray(target.cards) || target.cards.length === 0) return;
            const nextVal = !target.cards.every((c) => Boolean(c.borderless));
            for (const c of target.cards) {
              c.borderless = nextVal;
            }
          });
        } else if (act === "thresholds") {
          openThresholdsModal({
            thresholds: draft.thresholds,
            onSave: (nextTh) => {
              onMutate((d) => {
                d.thresholds = nextTh;
              });
            },
          });
        }
      });
    });

    document.body.appendChild(menu);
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
      if (!tryResizeCard(p, c.id, c.w + dw, c.h + dh)) {
        toast(t("home.spanNoSpace"), true);
      }
    });
  };
  root.querySelector("#cv-w-dec")?.addEventListener("click", () => stepSize(-1, 0));
  root.querySelector("#cv-w-inc")?.addEventListener("click", () => stepSize(1, 0));
  root.querySelector("#cv-h-dec")?.addEventListener("click", () => stepSize(0, -1));
  root.querySelector("#cv-h-inc")?.addEventListener("click", () => stepSize(0, 1));

  root.querySelector("#cv-borderless")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.borderless = e.target.checked;
    });
  });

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

  root.querySelector("#cv-clock-sec")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.show_seconds = e.target.checked;
    });
  });
  root.querySelector("#cv-clock-weather")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.show_weather = e.target.checked;
    });
  });
  root.querySelector("#cv-clock-hostbar")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.show_host_bar = e.target.checked;
    });
  });
  root.querySelectorAll("[data-cv-wx-mode]").forEach((btn) => {
    btn.addEventListener("click", () => {
      updateCard((c) => {
        c.weather_mode = btn.dataset.cvWxMode;
      });
    });
  });
  root.querySelectorAll("[data-cv-host-field]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const f = btn.dataset.cvHostField;
      updateCard((c) => {
        const cur =
          Array.isArray(c.host_fields) && c.host_fields.length > 0
            ? [...c.host_fields]
            : [...DEFAULT_HOST_FIELDS];
        const idx = cur.indexOf(f);
        if (idx >= 0) {
          if (cur.length > 1) cur.splice(idx, 1);
        } else {
          cur.push(f);
        }
        c.host_fields = cur;
      });
    });
  });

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

  root.querySelectorAll("[data-cv-vol]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        await api.controlVolume({ op: btn.dataset.cvVol, step: 5 });
      } catch (err) {
        toast(err.message, true);
      }
    });
  });

  // Action Grid & Tile inspector bindings
  root.querySelectorAll("[data-cv-density]").forEach((btn) => {
    btn.addEventListener("click", () => {
      updateCard((c) => {
        c.density = btn.dataset.cvDensity;
      });
    });
  });
  root.querySelector("#cv-ag-cols")?.addEventListener("change", (e) => {
    updateCard((c) => {
      const v = Number(e.target.value) || 0;
      if (v > 0) c.grid_cols = Math.min(8, v);
      else delete c.grid_cols;
    });
  });
  root.querySelector("#cv-ag-rows")?.addEventListener("change", (e) => {
    updateCard((c) => {
      const v = Number(e.target.value) || 0;
      if (v > 0) c.grid_rows = Math.min(6, v);
      else delete c.grid_rows;
    });
  });

  let boundDragFrom = -1;
  root.querySelectorAll("[data-bound-idx]").forEach((row) => {
    const idx = Number(row.dataset.boundIdx);
    row.addEventListener("dragstart", () => {
      boundDragFrom = idx;
      row.classList.add("dragging");
    });
    row.addEventListener("dragend", () => row.classList.remove("dragging"));
    row.addEventListener("dragover", (e) => e.preventDefault());
    row.addEventListener("drop", (e) => {
      e.preventDefault();
      if (boundDragFrom >= 0 && boundDragFrom !== idx) {
        updateCard((c) => {
          const arr = [...(c.action_ids || [])];
          const [moved] = arr.splice(boundDragFrom, 1);
          arr.splice(idx, 0, moved);
          c.action_ids = arr;
        });
      }
      boundDragFrom = -1;
    });
  });

  root.querySelectorAll("[data-remove-act]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const idx = Number(btn.dataset.removeAct);
      updateCard((c) => {
        c.action_ids = (c.action_ids || []).filter((_, i) => i !== idx);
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
      const w12 = Math.max(1, Math.min(12, Math.round((c.w * 12) / pageCols(p))));
      const h4 = Math.max(1, Math.min(4, Math.round((c.h * 4) / pageRows(p))));
      const cap = actionGridCapacity(
        w12,
        h4,
        c.density || "auto",
        c.grid_cols,
        c.grid_rows,
      ).capacity;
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

  root.querySelector("#cv-unpack-grid")?.addEventListener("click", () => {
    onMutate((d) => {
      const p = d.pages[pageIdx];
      if (!p) return;
      const idx = p.cards.findIndex((x) => x.id === selectedCard.id);
      if (idx < 0) return;
      const c = p.cards[idx];
      const ids = Array.isArray(c.action_ids) ? c.action_ids.filter(Boolean) : [];
      if (ids.length === 0) return;

      const candidates = [
        [3, 2],
        [4, 2],
        [2, 2],
        [3, 1],
        [2, 1],
      ];
      let chosen = null;
      for (const [tw, th] of candidates) {
        const fitCols = Math.floor(c.w / tw);
        const fitRows = Math.floor(c.h / th);
        if (fitCols * fitRows >= ids.length) {
          chosen = { tw, th, fitCols, fitRows };
          break;
        }
      }
      if (!chosen) {
        const tw = Math.min(c.w, 2);
        const th = 1;
        chosen = { tw, th, fitCols: Math.max(1, Math.floor(c.w / tw)), fitRows: c.h };
      }

      const maxSlots = chosen.fitCols * chosen.fitRows;
      const usedIds = new Set(p.cards.map((x) => x.id));
      usedIds.delete(c.id);
      const tiles = [];
      for (let i = 0; i < Math.min(ids.length, maxSlots); i++) {
        const tileId = uniqueId("tile", usedIds);
        usedIds.add(tileId);
        const tile = {
          id: tileId,
          type: "action_tile",
          x: c.x + (i % chosen.fitCols) * chosen.tw,
          y: c.y + Math.floor(i / chosen.fitCols) * chosen.th,
          w: chosen.tw,
          h: chosen.th,
          action_id: ids[i],
        };
        if (c.color) tile.color = c.color;
        tiles.push(tile);
      }
      if (tiles.length === 0) return;
      p.cards.splice(idx, 1, ...tiles);
      uiState.selectedCardId = tiles[0].id;
    });
  });

  root.querySelector("#cv-open-action-modal")?.addEventListener("click", () => {
    const isSingle = selectedCard.type === "action_tile";
    const curP = draft.pages[pageIdx];
    const w12 = Math.max(1, Math.min(12, Math.round((selectedCard.w * 12) / pageCols(curP))));
    const h4 = Math.max(1, Math.min(4, Math.round((selectedCard.h * 4) / pageRows(curP))));
    const cap = isSingle
      ? 1
      : actionGridCapacity(
          w12,
          h4,
          selectedCard.density || "auto",
          selectedCard.grid_cols,
          selectedCard.grid_rows,
        ).capacity;
    openActionPickerModal({
      mode: isSingle ? "single" : "multi",
      selectedIds: isSingle
        ? selectedCard.action_id
          ? [selectedCard.action_id]
          : []
        : selectedCard.action_ids || [],
      capacity: cap,
      status,
      draftActions: draft.actions || [],
      uiState,
      toast,
      onToggleId: (actionId) => {
        updateCard((c) => {
          if (c.type === "action_tile") {
            c.action_id = actionId;
            return;
          }
          const cur = Array.isArray(c.action_ids) ? [...c.action_ids] : [];
          const idx = cur.indexOf(actionId);
          if (idx >= 0) cur.splice(idx, 1);
          else if (cur.length < 24) cur.push(actionId);
          c.action_ids = cur;
        });
      },
      onCreateAndBind: ({ actionId, newAction }) => {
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

  root.querySelectorAll("[data-cv-metric]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const meta = getMetricMeta(btn.dataset.cvMetric);
      updateCard((c, p) => {
        const nextStyle = meta.defaultStyle;
        const { minW, minH } = cardMinSize("metric", nextStyle, pageCols(p), pageRows(p));
        if (c.w < minW || c.h < minH) {
          if (!tryResizeCard(p, c.id, Math.max(c.w, minW), Math.max(c.h, minH))) {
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
        const { minW, minH } = cardMinSize("metric", nextStyle, pageCols(p), pageRows(p));
        if (c.w < minW || c.h < minH) {
          if (!tryResizeCard(p, c.id, Math.max(c.w, minW), Math.max(c.h, minH))) {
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

  root.querySelector("#cv-net-target")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.target = e.target.value;
    });
  });

  // v0.6.0 card inspector bindings
  root.querySelector("#cv-media-art")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.show_art = e.target.checked;
    });
  });
  root.querySelector("#cv-media-lyrics")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.show_lyrics = e.target.checked;
    });
  });
  root.querySelectorAll("[data-cv-media]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        await api.controlMedia(btn.dataset.cvMedia);
      } catch (err) {
        toast(err.message, true);
      }
    });
  });
  root.querySelector("#cv-pomo-focus")?.addEventListener("change", (e) => {
    const v = Math.max(1, Math.min(180, Number(e.target.value) || 25));
    updateCard((c) => {
      c.focus_min = v;
    });
  });
  root.querySelector("#cv-pomo-break")?.addEventListener("change", (e) => {
    const v = Math.max(1, Math.min(60, Number(e.target.value) || 5));
    updateCard((c) => {
      c.break_min = v;
    });
  });
  root.querySelector("#cv-note-body")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.body = e.target.value;
    });
  });
  root.querySelectorAll("[data-cv-align]").forEach((btn) => {
    btn.addEventListener("click", () => {
      updateCard((c) => {
        c.align = btn.dataset.cvAlign;
      });
    });
  });
  root.querySelectorAll("[data-cv-font]").forEach((btn) => {
    btn.addEventListener("click", () => {
      updateCard((c) => {
        c.font_size = btn.dataset.cvFont;
      });
    });
  });
  root.querySelector("#cv-photo-dir")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.photo_dir = e.target.value.trim();
    });
  });
  root.querySelector("#cv-photo-check")?.addEventListener("click", async () => {
    const dir = root.querySelector("#cv-photo-dir")?.value.trim() || "";
    const statusEl = root.querySelector("#cv-photo-status");
    try {
      const res = await api.checkPhotoDir(dir);
      if (res.ok) {
        const msg = t("canvas.photoFoundCount", { n: res.count });
        if (statusEl) statusEl.textContent = msg;
        toast(msg);
      } else {
        const msg = res.error || t("canvas.photoInvalidDir");
        if (statusEl) statusEl.textContent = msg;
        toast(msg, true);
      }
    } catch (err) {
      toast(err.message, true);
    }
  });
  root.querySelector("#cv-photo-interval")?.addEventListener("change", (e) => {
    const v = Math.max(5, Math.min(3600, Number(e.target.value) || 15));
    updateCard((c) => {
      c.interval_sec = v;
    });
  });
  root.querySelectorAll("[data-cv-fit]").forEach((btn) => {
    btn.addEventListener("click", () => {
      updateCard((c) => {
        c.fit = btn.dataset.cvFit;
      });
    });
  });
  root.querySelector("#cv-photo-shuffle")?.addEventListener("change", (e) => {
    updateCard((c) => {
      c.shuffle = e.target.checked;
    });
  });
  root.querySelector("#cv-notify-max")?.addEventListener("change", (e) => {
    const v = Math.max(1, Math.min(30, Number(e.target.value) || 15));
    updateCard((c) => {
      c.max_items = v;
    });
  });
  root.querySelector("#cv-notify-test")?.addEventListener("click", async () => {
    try {
      await api.sendNotification({
        title: t("notify.sampleTitle"),
        body: t("notify.sampleBody"),
        source: "Console",
        level: "info",
      });
      toast(t("notify.sentToast"));
      await ctx.onRefresh?.();
    } catch (err) {
      toast(err.message, true);
    }
  });
  root.querySelector("#cv-notify-clear")?.addEventListener("click", async () => {
    try {
      await api.clearNotifications({});
      await ctx.onRefresh?.();
    } catch (err) {
      toast(err.message, true);
    }
  });
  root.querySelectorAll("[data-cv-jump-source]").forEach((btn) => {
    btn.addEventListener("click", () => {
      ctx.navigate?.("sources", { tab: btn.dataset.cvJumpSource });
    });
  });
}
