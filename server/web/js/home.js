import { api } from "./api.js";
import { getLang, t } from "./i18n.js";
import {
  CARD_ACCENTS,
  getMetricMeta,
  METRICS,
  renderHomePreview,
  renderSystemIconSVG,
} from "./preview.js";

const HOME_COLS = 4;
const HOME_ROWS = 2;

const CARD_TYPES = [
  "clock",
  "weather",
  "stats_quad",
  "volume",
  "actions",
  "host",
  "metric",
  "push",
];
const QUAD_METRICS = ["cpu", "gpu", "ram", "net", "disk", "battery", "uptime"];
const SPAN_PRESETS = [
  { w: 1, h: 1, label: "1×1" },
  { w: 2, h: 1, label: "2×1" },
  { w: 1, h: 2, label: "1×2" },
  { w: 2, h: 2, label: "2×2" },
  { w: 4, h: 1, label: "4×1" },
];

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function defaultHomePreset() {
  return {
    enabled: true,
    cols: HOME_COLS,
    rows: HOME_ROWS,
    cards: [
      { id: "home-clock", type: "clock", x: 0, y: 0, w: 2, h: 1, fields: null },
      {
        id: "home-stats",
        type: "stats_quad",
        x: 0,
        y: 1,
        w: 2,
        h: 1,
        metrics: ["cpu", "gpu", "ram", "net"],
        fields: null,
      },
      { id: "home-volume", type: "volume", x: 2, y: 0, w: 2, h: 1, fields: null },
      {
        id: "home-actions",
        type: "actions",
        x: 2,
        y: 1,
        w: 2,
        h: 1,
        action_ids: [
          "sys:lock_screen",
          "sys:display_off",
          "sys:screenshot",
          "sys:media_play_pause",
        ],
        fields: null,
      },
    ],
  };
}

function ensureHome(draft) {
  if (!draft.home) {
    draft.home = defaultHomePreset();
  }
  if (draft.home.enabled == null) draft.home.enabled = true;
  if (!draft.home.cols) draft.home.cols = HOME_COLS;
  if (!draft.home.rows) draft.home.rows = HOME_ROWS;
  if (!Array.isArray(draft.home.cards)) draft.home.cards = [];
  return draft.home;
}

function buildOccupancy(cards, excludeIds = []) {
  const skip = new Set(excludeIds);
  const occ = Array.from({ length: HOME_ROWS }, () => Array(HOME_COLS).fill(false));
  for (const c of cards) {
    if (skip.has(c.id)) continue;
    for (let r = c.y; r < c.y + c.h; r++) {
      for (let col = c.x; col < c.x + c.w; col++) {
        if (r >= 0 && r < HOME_ROWS && col >= 0 && col < HOME_COLS) occ[r][col] = true;
      }
    }
  }
  return occ;
}

function fitsInOcc(occ, x, y, w, h) {
  if (x < 0 || y < 0 || w < 1 || h < 1 || x + w > HOME_COLS || y + h > HOME_ROWS) return false;
  for (let r = y; r < y + h; r++) {
    for (let col = x; col < x + w; col++) {
      if (occ[r][col]) return false;
    }
  }
  return true;
}

function tryResizeCard(cards, cardId, newW, newH) {
  const card = cards.find((c) => c.id === cardId);
  if (!card) return false;
  const occ = buildOccupancy(cards, [cardId]);
  const candidates = [
    [card.x, card.y],
    [Math.min(card.x, HOME_COLS - newW), Math.min(card.y, HOME_ROWS - newH)],
  ];
  for (const [cx, cy] of candidates) {
    if (fitsInOcc(occ, cx, cy, newW, newH)) {
      card.x = cx;
      card.y = cy;
      card.w = newW;
      card.h = newH;
      return true;
    }
  }
  return false;
}

function tryMoveOrSwapCard(cards, fromId, destX, destY, targetCardId) {
  const from = cards.find((c) => c.id === fromId);
  if (!from) return false;

  if (targetCardId) {
    const target = cards.find((c) => c.id === targetCardId);
    if (!target) return false;
    if (from.w === target.w && from.h === target.h) {
      const [ox, oy] = [from.x, from.y];
      from.x = target.x;
      from.y = target.y;
      target.x = ox;
      target.y = oy;
      return true;
    }
    const occ = buildOccupancy(cards, [from.id, target.id]);
    const fx = Math.min(target.x, HOME_COLS - from.w);
    const fy = Math.min(target.y, HOME_ROWS - from.h);
    const tx = Math.min(from.x, HOME_COLS - target.w);
    const ty = Math.min(from.y, HOME_ROWS - target.h);
    if (fitsInOcc(occ, fx, fy, from.w, from.h)) {
      for (let r = fy; r < fy + from.h; r++) {
        for (let col = fx; col < fx + from.w; col++) occ[r][col] = true;
      }
      if (fitsInOcc(occ, tx, ty, target.w, target.h)) {
        from.x = fx;
        from.y = fy;
        target.x = tx;
        target.y = ty;
        return true;
      }
    }
    return false;
  }

  const occ = buildOccupancy(cards, [from.id]);
  const nx = Math.max(0, Math.min(destX, HOME_COLS - from.w));
  const ny = Math.max(0, Math.min(destY, HOME_ROWS - from.h));
  if (fitsInOcc(occ, nx, ny, from.w, from.h)) {
    from.x = nx;
    from.y = ny;
    return true;
  }
  return false;
}

function makeCardId(type, cards) {
  const used = new Set(cards.map((c) => c.id));
  let n = 1;
  while (used.has(`home-${type}-${n}`)) n++;
  return `home-${type}-${n}`;
}

function defaultCardForType(type, x, y, cards) {
  const occ = buildOccupancy(cards);
  const preferWide = type !== "metric";
  let w = 1;
  const h = 1;
  if (preferWide && fitsInOcc(occ, x, y, 2, 1)) {
    w = 2;
  } else if (preferWide && x > 0 && fitsInOcc(occ, x - 1, y, 2, 1)) {
    x -= 1;
    w = 2;
  }

  const base = { id: makeCardId(type, cards), type, x, y, w, h, fields: null };
  switch (type) {
    case "stats_quad":
      return { ...base, metrics: ["cpu", "gpu", "ram", "net"] };
    case "actions":
      return {
        ...base,
        action_ids:
          w >= 2
            ? ["sys:lock_screen", "sys:display_off", "sys:screenshot", "sys:media_play_pause"]
            : ["sys:lock_screen"],
      };
    case "metric": {
      const meta = getMetricMeta("cpu");
      return {
        ...base,
        metric: "cpu",
        style: meta.defaultStyle,
        fields: [...meta.defaultFields],
        unit: meta.defaultUnit,
      };
    }
    case "push":
      return { ...base, push_id: "ai_quota" };
    default:
      return base;
  }
}

function renderPreviewInto(root, ctx) {
  const mount = root.querySelector("#home-preview-mount");
  if (!mount) return;
  const { draft, status, uiState, onMutate, toast, rerender } = ctx;
  const preview = ctx.getPreview ? ctx.getPreview() : ctx.preview;
  const home = ensureHome(draft);

  renderHomePreview(mount, {
    hostName: draft.host_name || status?.host_name || "ondee",
    os: status?.os || "",
    home,
    actions: draft.actions || [],
    systemActions: status?.system_actions || [],
    snap: preview?.snapshot || null,
    hist: preview?.history || null,
    audio: preview?.audio || null,
    weather: preview?.weather || null,
    pushItems: ctx.pushItems || [],
    thresholds: draft.thresholds,
    selectedCardId: uiState.selectedHomeCardId || null,
    selectedEmptyCell: uiState.selectedHomeEmpty || null,
    onSelectCard: (id) => {
      uiState.selectedHomeCardId = id;
      uiState.selectedHomeEmpty = null;
      rerender();
    },
    onSelectEmpty: (x, y) => {
      uiState.selectedHomeCardId = null;
      uiState.selectedHomeEmpty = { x, y };
      rerender();
    },
    onDropCard: (fromId, destX, destY, targetId) => {
      let moved = false;
      onMutate((d) => {
        const h = ensureHome(d);
        moved = tryMoveOrSwapCard(h.cards, fromId, destX, destY, targetId);
      });
      if (!moved) {
        toast(t("home.moveNoSpace"), true);
      }
    },
    onVolumeOp: async (op) => {
      try {
        await api.controlVolume({ op });
      } catch (err) {
        toast(err.message, true);
      }
    },
  });
}

export function patchHomePreview(root, ctx) {
  renderPreviewInto(root, ctx);
}

export function renderHome(root, ctx) {
  const { draft, dirty, status, uiState, onMutate, onSave, onRevert, toast, rerender } = ctx;
  const preview = ctx.getPreview ? ctx.getPreview() : ctx.preview;
  const home = ensureHome(draft);
  const cards = home.cards;
  const sysPresets = status?.system_actions || [];

  let selCard = cards.find((c) => c.id === uiState.selectedHomeCardId) || null;
  if (!selCard && !uiState.selectedHomeEmpty && cards.length > 0) {
    selCard = cards[0];
    uiState.selectedHomeCardId = selCard.id;
  }

  let inspectorHTML = "";
  if (selCard) {
    const curColor = selCard.color || "";
    const spanBtns = SPAN_PRESETS.map(
      (s) =>
        `<button type="button" class="seg-btn ${selCard.w === s.w && selCard.h === s.h ? "active" : ""}" data-home-span="${s.w}x${s.h}">${s.label}</button>`,
    ).join("");

    let specificHTML = "";
    if (selCard.type === "clock") {
      specificHTML = `
        <div class="stack" style="gap:8px">
          <label class="switch-inline">
            <input type="checkbox" id="hm-show-sec" ${selCard.show_seconds ? "checked" : ""} />
            <span>${esc(t("home.showSeconds"))}</span>
          </label>
          <label class="switch-inline">
            <input type="checkbox" id="hm-borderless" ${selCard.borderless ? "checked" : ""} />
            <span>${esc(t("home.borderless"))}</span>
          </label>
          <label class="switch-inline">
            <input type="checkbox" id="hm-show-weather" ${selCard.show_weather ? "checked" : ""} />
            <span>${esc(t("home.showWeather"))}</span>
          </label>
        </div>`;
    } else if (selCard.type === "weather") {
      specificHTML = `<p class="hint" style="margin:0">${esc(t("home.weatherHint"))}</p>`;
    } else if (selCard.type === "push") {
      const activePush = ctx.pushItems || [];
      specificHTML = `
        <div class="stack" style="gap:8px">
          <label class="field">
            <span>${esc(t("home.pushId"))}</span>
            <input type="text" id="hm-push-id" value="${esc(selCard.push_id || "")}" placeholder="ai_quota" maxlength="64" />
          </label>
          <p class="hint" style="margin:0">${esc(t("home.pushIdHint"))}</p>
          ${
            activePush.length > 0
              ? `<div>
                  <div class="hint" style="margin:0 0 4px">${esc(t("home.pushPickActive"))}</div>
                  <div class="field-chips">
                    ${activePush
                      .map(
                        (p) =>
                          `<button type="button" class="field-chip ${selCard.push_id === p.id ? "active" : ""}" data-hm-push-pick="${esc(p.id)}">${esc(p.id)}</button>`,
                      )
                      .join("")}
                  </div>
                </div>`
              : ""
          }
        </div>`;
    } else if (selCard.type === "stats_quad") {
      const curMetrics = selCard.metrics?.length ? selCard.metrics : ["cpu", "gpu", "ram", "net"];
      specificHTML = `
        <div>
          <div class="kpi-label" style="margin-bottom:6px">${esc(t("home.quadMetrics"))}</div>
          <div class="grid-2" style="gap:8px">
            ${[0, 1, 2, 3]
              .map(
                (idx) => `
              <select class="hm-quad-sel" data-quad-idx="${idx}" style="background:var(--bg-subtle);border:1px solid var(--border);color:var(--text);border-radius:7px;padding:6px 8px;font-size:12.5px">
                ${QUAD_METRICS.map(
                  (m) =>
                    `<option value="${m}" ${(curMetrics[idx] || QUAD_METRICS[idx]) === m ? "selected" : ""}>${esc(t(`metric.${m}`))}</option>`,
                ).join("")}
              </select>`,
              )
              .join("")}
          </div>
        </div>`;
    } else if (selCard.type === "volume") {
      const aud = preview?.audio;
      const statusText = aud
        ? aud.available
          ? `${aud.muted ? `${t("home.muted")} · ` : ""}${aud.volume}%`
          : t("home.volumeUnavailable")
        : "—";
      specificHTML = `
        <div class="stack" style="gap:6px">
          <div class="kpi-label">${esc(t("home.volumeTest"))}: <strong class="mono">${esc(statusText)}</strong></div>
          <div class="btn-group">
            <button type="button" class="btn small" data-hm-vol-test="down">−5%</button>
            <button type="button" class="btn small" data-hm-vol-test="mute_toggle">${esc(t("sys.mute_toggle"))}</button>
            <button type="button" class="btn small" data-hm-vol-test="up">+5%</button>
          </div>
        </div>`;
    } else if (selCard.type === "actions") {
      const chosen = selCard.action_ids || [];
      const sysOpts = sysPresets.map((p) => ({
        id: `sys:${p.target}`,
        label: getLang() === "zh" ? p.label_zh : p.label,
        icon: p.icon,
        color: p.color,
      }));
      const savedOpts = (draft.actions || []).map((a) => ({
        id: a.id,
        label: a.label,
        icon: a.icon,
        color: a.color,
      }));
      const renderChips = (items) =>
        items
          .map((item) => {
            const active = chosen.includes(item.id);
            const icon = String(item.icon || "").startsWith("sys:")
              ? renderSystemIconSVG(item.icon, 13)
              : "";
            return `<button type="button" class="field-chip ${active ? "active" : ""}" data-hm-act="${esc(item.id)}">${icon}<span>${esc(item.label)}</span></button>`;
          })
          .join("");

      specificHTML = `
        <div class="stack" style="gap:8px">
          <div class="kpi-label">${esc(t("home.actionsPick"))} (${chosen.length}/4)</div>
          <div class="hint" style="margin:0">${esc(t("home.sysGroup"))}</div>
          <div class="field-chips">${renderChips(sysOpts)}</div>
          ${
            savedOpts.length > 0
              ? `<div class="hint" style="margin:4px 0 0">${esc(t("home.savedGroup"))}</div>
                 <div class="field-chips">${renderChips(savedOpts)}</div>`
              : ""
          }
        </div>`;
    } else if (selCard.type === "metric") {
      const meta = getMetricMeta(selCard.metric || "cpu");
      const curFields = selCard.fields == null ? meta.defaultFields : selCard.fields;
      const diskVols = preview?.snapshot?.disk_volumes || [];
      specificHTML = `
        <div class="grid-2" style="gap:8px">
          <label class="field">
            <span>${esc(t("monitor.metric"))}</span>
            <select id="hm-metric">
              ${METRICS.filter((m) => m.id)
                .map(
                  (m) =>
                    `<option value="${m.id}" ${meta.id === m.id ? "selected" : ""}>${esc(t(`metric.${m.id}`))}</option>`,
                )
                .join("")}
            </select>
          </label>
          <label class="field">
            <span>${esc(t("monitor.style"))}</span>
            <select id="hm-style">
              ${meta.styles
                .map(
                  (st) =>
                    `<option value="${st}" ${(selCard.style || meta.defaultStyle) === st ? "selected" : ""}>${esc(t(`monitor.style.${st}`))}</option>`,
                )
                .join("")}
            </select>
          </label>
        </div>
        ${
          meta.fields.length > 0
            ? `<div>
                <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.fields"))}</div>
                <div class="field-chips">
                  ${meta.fields
                    .map(
                      (f) =>
                        `<button type="button" class="field-chip ${curFields.includes(f) ? "active" : ""}" data-hm-field="${f}">${esc(t(`field.${f}`))}</button>`,
                    )
                    .join("")}
                </div>
              </div>`
            : ""
        }
        ${
          meta.units.length > 0
            ? `<div class="seg-control">
                ${meta.units
                  .map(
                    (u) =>
                      `<button type="button" class="seg-btn ${(selCard.unit || meta.defaultUnit) === u ? "active" : ""}" data-hm-unit="${u}">${esc(t(`unit.${u}`))}</button>`,
                  )
                  .join("")}
              </div>`
            : ""
        }
        ${
          meta.id === "disk" && diskVols.length > 0
            ? `<label class="field">
                <span>${esc(t("monitor.diskTarget"))}</span>
                <select id="hm-disk-target">
                  <option value="" ${!selCard.target ? "selected" : ""}>${esc(t("monitor.diskAll"))}</option>
                  ${diskVols
                    .map(
                      (v) =>
                        `<option value="${esc(v.id)}" ${selCard.target === v.id ? "selected" : ""}>${esc(v.label)} (${Math.round(v.used_gb)}/${Math.round(v.total_gb)} GB)</option>`,
                    )
                    .join("")}
                </select>
              </label>`
            : ""
        }`;
    }

    inspectorHTML = `
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("home.inspector"))} · ${esc(t(`home.type.${selCard.type}`))}</h2>
        <button type="button" class="btn small danger" id="hm-del-card">${esc(t("common.delete"))}</button>
      </div>
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("home.span"))}</div>
        <div class="seg-control">${spanBtns}</div>
      </div>
      <label class="field">
        <span>${esc(t("monitor.customLabel"))}</span>
        <input type="text" id="hm-title" value="${esc(selCard.title || "")}" maxlength="24" />
      </label>
      ${specificHTML}
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.color"))}</div>
        <div class="color-swatches">
          ${CARD_ACCENTS.map((c) => {
            if (!c) {
              return `<button type="button" class="btn small ${curColor === "" ? "primary" : ""}" data-hm-color="" style="height:24px;padding:0 8px;font-size:11px">${esc(t("monitor.colorAuto"))}</button>`;
            }
            return `<button type="button" class="swatch ${curColor === c ? "active" : ""}" data-hm-color="${c}" style="background:${c}"></button>`;
          }).join("")}
        </div>
      </div>`;
  } else {
    const cell = uiState.selectedHomeEmpty || { x: 0, y: 0 };
    inspectorHTML = `
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("home.addCard"))} (${cell.x + 1}, ${cell.y + 1})</h2>
      </div>
      <div class="home-card-picker">
        ${CARD_TYPES.map(
          (type) => `
          <button type="button" class="home-pick-item" data-add-home-type="${type}">
            <div class="home-pick-title">${esc(t(`home.type.${type}`))}</div>
            <div class="home-pick-desc">${esc(t(`home.desc.${type}`))}</div>
          </button>`,
        ).join("")}
      </div>`;
  }

  root.innerHTML = `
    <div class="save-bar">
      <div class="btn-group">
        <label class="switch-inline" style="color:var(--text);font-weight:550">
          <input type="checkbox" id="hm-enabled" ${home.enabled ? "checked" : ""} />
          <span>${esc(t("home.enabled"))}</span>
        </label>
        <span class="badge ${dirty ? "warn" : "ok"}">${esc(dirty ? t("common.unsaved") : `${cards.length} · 4×2`)}</span>
      </div>
      <div class="btn-group">
        <button type="button" class="btn small" id="hm-reset-preset">${esc(t("home.resetPreset"))}</button>
        <button type="button" class="btn small" id="hm-revert" ${dirty ? "" : "disabled"}>${esc(t("common.revert"))}</button>
        <button type="button" class="btn small primary" id="hm-save" ${dirty ? "" : "disabled"}>${esc(t("common.savePush"))}</button>
      </div>
    </div>

    ${
      !home.enabled
        ? `<div class="alert-banner" style="margin-bottom:14px"><div>${esc(t("home.disabledBanner"))}</div></div>`
        : ""
    }

    <div class="monitor-editor">
      <section class="card stack" style="gap:12px">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("home.preview"))}</h2>
        </div>
        <div id="home-preview-mount"></div>
        <div class="hint" style="margin:0">${esc(t("home.hint"))}</div>
      </section>

      <section class="card stack" style="gap:12px">
        ${inspectorHTML}
      </section>
    </div>
  `;

  renderPreviewInto(root, ctx);

  root.querySelector("#hm-enabled")?.addEventListener("change", (e) => {
    onMutate((d) => {
      ensureHome(d).enabled = e.target.checked;
    });
  });

  root.querySelector("#hm-reset-preset")?.addEventListener("click", () => {
    onMutate((d) => {
      d.home = defaultHomePreset();
    });
    uiState.selectedHomeCardId = "home-clock";
    uiState.selectedHomeEmpty = null;
    rerender();
  });

  root.querySelector("#hm-save")?.addEventListener("click", onSave);
  root.querySelector("#hm-revert")?.addEventListener("click", onRevert);

  // Add card picker handlers
  root.querySelectorAll("[data-add-home-type]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const type = btn.dataset.addHomeType;
      const cell = uiState.selectedHomeEmpty || { x: 0, y: 0 };
      let createdId = null;
      onMutate((d) => {
        const h = ensureHome(d);
        const card = defaultCardForType(type, cell.x, cell.y, h.cards);
        const occ = buildOccupancy(h.cards);
        if (fitsInOcc(occ, card.x, card.y, card.w, card.h)) {
          h.cards.push(card);
          createdId = card.id;
        }
      });
      if (createdId) {
        uiState.selectedHomeCardId = createdId;
        uiState.selectedHomeEmpty = null;
        rerender();
      } else {
        toast(t("home.moveNoSpace"), true);
      }
    });
  });

  if (!selCard) return;

  root.querySelector("#hm-del-card")?.addEventListener("click", () => {
    const delId = selCard.id;
    onMutate((d) => {
      const h = ensureHome(d);
      h.cards = h.cards.filter((c) => c.id !== delId);
    });
    uiState.selectedHomeCardId = null;
    uiState.selectedHomeEmpty = null;
    rerender();
  });

  root.querySelectorAll("[data-home-span]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const [nw, nh] = btn.dataset.homeSpan.split("x").map(Number);
      let ok = false;
      onMutate((d) => {
        ok = tryResizeCard(ensureHome(d).cards, selCard.id, nw, nh);
      });
      if (!ok) toast(t("home.spanNoSpace"), true);
    });
  });

  root.querySelector("#hm-title")?.addEventListener("change", (e) => {
    const val = e.target.value.trim();
    onMutate((d) => {
      const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
      if (c) c.title = val;
    });
  });

  root.querySelectorAll("[data-hm-color]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const col = btn.dataset.hmColor;
      onMutate((d) => {
        const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
        if (c) c.color = col;
      });
    });
  });

  root.querySelector("#hm-show-sec")?.addEventListener("change", (e) => {
    onMutate((d) => {
      const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
      if (c) c.show_seconds = e.target.checked;
    });
  });

  root.querySelector("#hm-borderless")?.addEventListener("change", (e) => {
    onMutate((d) => {
      const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
      if (c) c.borderless = e.target.checked;
    });
  });

  root.querySelector("#hm-show-weather")?.addEventListener("change", (e) => {
    onMutate((d) => {
      const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
      if (c) c.show_weather = e.target.checked;
    });
  });

  root.querySelector("#hm-push-id")?.addEventListener("change", (e) => {
    const val = e.target.value.trim();
    onMutate((d) => {
      const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
      if (c) c.push_id = val;
    });
  });

  root.querySelectorAll("[data-hm-push-pick]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const val = btn.dataset.hmPushPick;
      onMutate((d) => {
        const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
        if (c) c.push_id = val;
      });
    });
  });

  root.querySelectorAll(".hm-quad-sel").forEach((sel) => {
    sel.addEventListener("change", () => {
      const idx = Number(sel.dataset.quadIdx);
      const val = sel.value;
      onMutate((d) => {
        const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
        if (!c) return;
        const arr = c.metrics?.length ? [...c.metrics] : ["cpu", "gpu", "ram", "net"];
        while (arr.length <= idx) arr.push("cpu");
        arr[idx] = val;
        c.metrics = arr.slice(0, 4);
      });
    });
  });

  root.querySelectorAll("[data-hm-vol-test]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        await api.controlVolume({ op: btn.dataset.hmVolTest });
      } catch (err) {
        toast(err.message, true);
      }
    });
  });

  root.querySelectorAll("[data-hm-act]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const actId = btn.dataset.hmAct;
      onMutate((d) => {
        const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
        if (!c) return;
        const list = Array.isArray(c.action_ids) ? [...c.action_ids] : [];
        const i = list.indexOf(actId);
        if (i >= 0) {
          list.splice(i, 1);
        } else if (list.length < 4) {
          list.push(actId);
        }
        c.action_ids = list;
      });
    });
  });

  root.querySelector("#hm-metric")?.addEventListener("change", (e) => {
    const nextMetric = e.target.value;
    const meta = getMetricMeta(nextMetric);
    onMutate((d) => {
      const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
      if (!c) return;
      c.metric = nextMetric;
      c.style = meta.defaultStyle;
      c.fields = [...meta.defaultFields];
      c.unit = meta.defaultUnit;
      c.target = "";
    });
  });

  root.querySelector("#hm-style")?.addEventListener("change", (e) => {
    onMutate((d) => {
      const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
      if (c) c.style = e.target.value;
    });
  });

  root.querySelectorAll("[data-hm-field]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const field = btn.dataset.hmField;
      onMutate((d) => {
        const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
        if (!c) return;
        const meta = getMetricMeta(c.metric || "cpu");
        const cur = c.fields == null ? [...meta.defaultFields] : [...c.fields];
        const idx = cur.indexOf(field);
        if (idx >= 0) cur.splice(idx, 1);
        else cur.push(field);
        c.fields = cur;
      });
    });
  });

  root.querySelectorAll("[data-hm-unit]").forEach((btn) => {
    btn.addEventListener("click", () => {
      onMutate((d) => {
        const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
        if (c) c.unit = btn.dataset.hmUnit;
      });
    });
  });

  root.querySelector("#hm-disk-target")?.addEventListener("change", (e) => {
    onMutate((d) => {
      const c = ensureHome(d).cards.find((x) => x.id === selCard.id);
      if (c) c.target = e.target.value;
    });
  });
}
