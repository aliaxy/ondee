import { t } from "./i18n.js";
import {
  CARD_ACCENTS,
  METRICS,
  TEMPLATES,
  getMetricMeta,
  isMetricAvailable,
  renderMonitorPreview,
  templateSlotCount,
} from "./preview.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function resizeSlots(slots, targetCount) {
  const next = slots.slice(0, targetCount).map((s) => ({
    ...s,
    fields: Array.isArray(s.fields) ? [...s.fields] : undefined,
  }));
  while (next.length < targetCount) {
    next.push({ metric: "", style: "", label: "" });
  }
  return next;
}

function normalizeMetricId(id) {
  if (id === "disk_io" || id === "disk_space") return "disk";
  return id || "";
}

export function renderMonitor(root, ctx) {
  const {
    draft,
    dirty,
    selectedPage,
    selectedSlot,
    preview,
    status,
    uiState,
    onSelectPage,
    onSelectSlot,
    onMutate,
    onSave,
    onRevert,
    rerender,
  } = ctx;

  const pages = draft.monitor?.pages || [];
  const pageIdx = Math.min(selectedPage, Math.max(pages.length - 1, 0));
  const page = pages[pageIdx] || {
    id: "overview",
    title: "Overview",
    template: "grid_2x2",
    slots: [],
  };
  const slotIdx = Math.min(selectedSlot, Math.max((page.slots?.length || 1) - 1, 0));
  const slot = page.slots[slotIdx] || { metric: "", style: "", label: "" };
  const normMetric = normalizeMetricId(slot.metric);
  const meta = getMetricMeta(normMetric);
  const snap = preview?.snapshot || null;

  const curFields =
    Array.isArray(slot.fields) && slot.fields.length > 0 ? slot.fields : meta.defaultFields;
  const curStyle = slot.style || meta.defaultStyle;
  const curUnit = slot.unit || meta.defaultUnit;
  const curColor = slot.color || "";

  const pageTabsHTML = pages
    .map(
      (p, i) =>
        `<button type="button" class="page-tab ${i === pageIdx ? "active" : ""}" data-page-idx="${i}">${esc(p.title || p.id || `Page ${i + 1}`)}</button>`,
    )
    .join("");

  const tmplHTML = TEMPLATES.map((tm) => {
    const boxes = Array.from({ length: tm.slots }, () => "<span></span>").join("");
    return `
      <button type="button" class="template-opt ${page.template === tm.id ? "active" : ""}" data-tmpl="${tm.id}">
        <span class="tmpl-thumb ${tm.id}">${boxes}</span>
        <span>${esc(t(`tmpl.${tm.id}`))}</span>
      </button>`;
  }).join("");

  const metricChipsHTML = METRICS.map((m) => {
    const active = normMetric === m.id;
    const avail = isMetricAvailable(m.id, snap);
    const key = m.id ? `metric.${m.id}` : "metric.empty";
    return `
      <button type="button" class="metric-chip ${active ? "active" : ""}" data-metric="${m.id}">
        <span>${esc(t(key))}</span>
        ${m.id ? `<span class="avail-dot ${avail ? "ok" : ""}" title="${esc(t(avail ? "common.available" : "common.unavailable"))}"></span>` : ""}
      </button>`;
  }).join("");

  const allowedStyles =
    normMetric === "disk" && curFields.length === 1 && curFields[0] === "io"
      ? ["sparkline", "stat_pair"]
      : meta.styles;
  const styleButtonsHTML =
    allowedStyles.length > 0
      ? allowedStyles
          .map(
            (st) =>
              `<button type="button" class="seg-btn ${curStyle === st ? "active" : ""}" data-style="${st}">${esc(t(`monitor.style.${st}`))}</button>`,
          )
          .join("")
      : `<span class="muted" style="font-size:12px">—</span>`;

  const fieldsHTML =
    meta.fields.length > 0
      ? `
        <div>
          <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.fields"))}</div>
          <div class="field-checks">
            ${meta.fields
              .map((f) => {
                const checked = curFields.includes(f);
                return `
                  <label class="field-check ${checked ? "checked" : ""}">
                    <input type="checkbox" data-field-chk="${f}" ${checked ? "checked" : ""} />
                    <span>${esc(t(`field.${f}`))}</span>
                  </label>`;
              })
              .join("")}
          </div>
        </div>`
      : "";

  const unitsHTML =
    meta.units.length > 0
      ? `
        <div>
          <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.unit"))}</div>
          <div class="seg-control">
            ${meta.units
              .map(
                (u) =>
                  `<button type="button" class="seg-btn ${curUnit === u ? "active" : ""}" data-unit="${u}">${esc(t(`unit.${u}`))}</button>`,
              )
              .join("")}
          </div>
        </div>`
      : "";

  const volumes = Array.isArray(snap?.disk_volumes) ? snap.disk_volumes : [];
  const diskTargetHTML =
    normMetric === "disk"
      ? `
        <label class="field">
          <span>${esc(t("monitor.diskTarget"))}</span>
          <select id="mon-disk-target">
            <option value="" ${!slot.target ? "selected" : ""}>${esc(t("monitor.diskAll"))}</option>
            ${volumes
              .map(
                (v) =>
                  `<option value="${esc(v.id)}" ${(slot.target || "").toLowerCase() === v.id.toLowerCase() ? "selected" : ""}>${esc(v.label)} (${Math.round(v.used_gb)}/${Math.round(v.total_gb)} GB)</option>`,
              )
              .join("")}
          </select>
        </label>`
      : "";

  const colorsHTML = normMetric
    ? `
      <div>
        <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.color"))}</div>
        <div class="color-swatches">
          ${CARD_ACCENTS.map((c) => {
            const active = curColor === c;
            if (!c) {
              return `<button type="button" class="btn small ${active ? "primary" : ""}" data-card-color="" style="height:24px;padding:0 8px;font-size:11px">${esc(t("monitor.colorAuto"))}</button>`;
            }
            return `<button type="button" class="swatch ${active ? "active" : ""}" data-card-color="${c}" style="background:${c}"></button>`;
          }).join("")}
        </div>
      </div>`
    : "";

  const th = draft.thresholds || {
    cpu: { warn: 75, crit: 90 },
    gpu: { warn: 75, crit: 90 },
    ram: { warn: 80, crit: 92 },
  };
  const modalHTML = uiState?.thresholdModalOpen
    ? `
    <div class="modal-backdrop" id="mon-th-backdrop">
      <div class="modal-card">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("monitor.thresholds"))}</h2>
            <p class="hint">${esc(t("monitor.thresholdsHint"))}</p>
          </div>
          <button type="button" class="btn small" id="mon-th-close">${esc(t("common.close"))}</button>
        </div>
        <div class="threshold-grid">
          ${["cpu", "gpu", "ram"]
            .map(
              (k) => `
            <div class="card" style="padding:10px 12px;background:var(--surface-2)">
              <div style="font-weight:650;margin-bottom:8px">${k.toUpperCase()} %</div>
              <div class="stack" style="gap:8px">
                <label class="field"><span>${esc(t("monitor.warn"))}</span><input type="number" data-th="${k}.warn" min="1" max="99" value="${th[k].warn}" /></label>
                <label class="field"><span>${esc(t("monitor.crit"))}</span><input type="number" data-th="${k}.crit" min="2" max="100" value="${th[k].crit}" /></label>
              </div>
            </div>`,
            )
            .join("")}
        </div>
      </div>
    </div>`
    : "";

  root.innerHTML = `
    <div class="save-bar">
      <div class="btn-group">
        <span class="badge ${dirty ? "warn" : "ok"}">${esc(dirty ? t("common.unsaved") : t("common.livePreview"))}</span>
        <span class="hint" style="margin:0">${esc(t("monitor.previewHint"))}</span>
      </div>
      <div class="btn-group">
        <button type="button" class="btn small" id="mon-th-open">⚙ ${esc(t("monitor.thresholds"))}</button>
        <button type="button" class="btn small" id="mon-revert" ${dirty ? "" : "disabled"}>${esc(t("common.revert"))}</button>
        <button type="button" class="btn small primary" id="mon-save" ${dirty ? "" : "disabled"}>${esc(t("common.savePush"))}</button>
      </div>
    </div>

    <div class="monitor-editor">
      <section class="card stack" style="gap:12px">
        <div class="card-head" style="margin-bottom:0">
          <div class="page-tabs">
            ${pageTabsHTML}
            ${pages.length < 6 ? `<button type="button" class="btn small" id="mon-add-page">${esc(t("monitor.addPage"))}</button>` : ""}
          </div>
          <div class="btn-group">
            <input type="text" id="mon-page-title" value="${esc(page.title || "")}" placeholder="${esc(t("monitor.pageTitle"))}" maxlength="32" style="width:130px;background:var(--bg-subtle);border:1px solid var(--border);color:var(--text);border-radius:7px;padding:5px 8px;font-size:12.5px" />
            ${pages.length > 1 ? `<button type="button" class="btn small danger" id="mon-del-page">${esc(t("monitor.deletePage"))}</button>` : ""}
          </div>
        </div>

        <div id="mon-preview-mount"></div>

        <div>
          <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.templates"))}</div>
          <div class="template-picker">${tmplHTML}</div>
        </div>
      </section>

      <section class="card stack" style="gap:11px">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("monitor.inspector"))}</h2>
          <span class="badge accent">${esc(t("monitor.slotLabel", { n: slotIdx + 1 }))}</span>
        </div>

        <div>
          <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.metric"))}</div>
          <div class="metric-chips">${metricChipsHTML}</div>
        </div>

        ${
          normMetric
            ? `
        <div>
          <div class="kpi-label" style="margin-bottom:6px">${esc(t("monitor.style"))}</div>
          <div class="seg-control">${styleButtonsHTML}</div>
        </div>`
            : ""
        }

        ${fieldsHTML}
        ${diskTargetHTML}
        ${unitsHTML}
        ${colorsHTML}

        ${
          normMetric
            ? `
        <div class="row-between" style="align-items:flex-end">
          <label class="field" style="flex:1">
            <span>${esc(t("monitor.customLabel"))}</span>
            <input type="text" id="mon-slot-label" value="${esc(slot.label || "")}" maxlength="24" />
          </label>
          <button type="button" class="btn small danger" id="mon-clear-slot" style="height:35px">${esc(t("monitor.clearSlot"))}</button>
        </div>`
            : ""
        }
      </section>
    </div>

    ${modalHTML}
  `;

  renderMonitorPreview(root.querySelector("#mon-preview-mount"), {
    hostName: draft.host_name || status?.host_name || "ondee",
    page: draft.monitor.pages[pageIdx],
    pageIndex: pageIdx,
    totalPages: draft.monitor.pages.length,
    selectedSlot: slotIdx,
    snap: ctx.getPreview()?.snapshot || null,
    hist: ctx.getPreview()?.history || null,
    thresholds: draft.thresholds,
    onSelectSlot,
    onSwapSlots: (from, to) => {
      onMutate((d) => {
        const arr = d.monitor.pages[pageIdx].slots;
        const tmp = arr[from];
        arr[from] = arr[to];
        arr[to] = tmp;
      });
      onSelectSlot(to);
    },
  });

  root.querySelectorAll(".page-tab").forEach((btn) => {
    btn.addEventListener("click", () => onSelectPage(Number(btn.dataset.pageIdx)));
  });

  root.querySelector("#mon-add-page")?.addEventListener("click", () => {
    const nextNum = draft.monitor.pages.length + 1;
    onMutate((d) => {
      d.monitor.pages.push({
        id: `page-${Date.now().toString(36)}`,
        title: `Page ${nextNum}`,
        template: "hero_left_2",
        slots: [
          { metric: "cpu", style: "sparkline", fields: ["temp", "clock", "power"], label: "" },
          { metric: "disk", style: "ring", fields: ["space", "io"], label: "" },
          { metric: "battery", style: "ring", fields: ["status"], label: "" },
        ],
      });
    });
    onSelectPage(draft.monitor.pages.length - 1);
  });

  root.querySelector("#mon-del-page")?.addEventListener("click", () => {
    if (draft.monitor.pages.length <= 1) return;
    onMutate((d) => {
      d.monitor.pages.splice(pageIdx, 1);
    });
    onSelectPage(Math.max(0, pageIdx - 1));
  });

  root.querySelector("#mon-page-title")?.addEventListener("change", (e) => {
    const val = e.target.value.trim();
    onMutate((d) => {
      d.monitor.pages[pageIdx].title = val;
    });
  });

  root.querySelectorAll(".template-opt").forEach((btn) => {
    btn.addEventListener("click", () => {
      const tmpl = btn.dataset.tmpl;
      const cap = templateSlotCount(tmpl);
      onMutate((d) => {
        d.monitor.pages[pageIdx].template = tmpl;
        d.monitor.pages[pageIdx].slots = resizeSlots(d.monitor.pages[pageIdx].slots, cap);
      });
      if (slotIdx >= cap) onSelectSlot(0);
    });
  });

  root.querySelectorAll(".metric-chip").forEach((btn) => {
    btn.addEventListener("click", () => {
      const m = btn.dataset.metric;
      const mMeta = getMetricMeta(m);
      onMutate((d) => {
        d.monitor.pages[pageIdx].slots[slotIdx] = {
          metric: m,
          style: mMeta.defaultStyle,
          fields: [...mMeta.defaultFields],
          unit: mMeta.defaultUnit,
          color: "",
          label: "",
        };
      });
    });
  });

  root.querySelectorAll("[data-style]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const st = btn.dataset.style;
      onMutate((d) => {
        d.monitor.pages[pageIdx].slots[slotIdx].style = st;
      });
    });
  });

  root.querySelectorAll("[data-field-chk]").forEach((inp) => {
    inp.addEventListener("change", () => {
      const f = inp.dataset.fieldChk;
      onMutate((d) => {
        const sl = d.monitor.pages[pageIdx].slots[slotIdx];
        const set = new Set(
          Array.isArray(sl.fields) && sl.fields.length ? sl.fields : meta.defaultFields,
        );
        if (inp.checked) set.add(f);
        else set.delete(f);
        // For disk, keep at least one of space / io checked.
        if (normMetric === "disk" && set.size === 0) {
          set.add(f);
        }
        sl.fields = meta.fields.filter((x) => set.has(x));
        if (
          normMetric === "disk" &&
          sl.fields.length === 1 &&
          sl.fields[0] === "io" &&
          sl.style === "ring"
        ) {
          sl.style = "sparkline";
        }
      });
    });
  });

  root.querySelector("#mon-disk-target")?.addEventListener("change", (e) => {
    const val = e.target.value;
    onMutate((d) => {
      d.monitor.pages[pageIdx].slots[slotIdx].target = val;
    });
  });

  root.querySelectorAll("[data-unit]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const u = btn.dataset.unit;
      onMutate((d) => {
        d.monitor.pages[pageIdx].slots[slotIdx].unit = u;
      });
    });
  });

  root.querySelectorAll("[data-card-color]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const c = btn.dataset.cardColor;
      onMutate((d) => {
        d.monitor.pages[pageIdx].slots[slotIdx].color = c;
      });
    });
  });

  root.querySelector("#mon-slot-label")?.addEventListener("change", (e) => {
    const val = e.target.value.trim();
    onMutate((d) => {
      d.monitor.pages[pageIdx].slots[slotIdx].label = val;
    });
  });

  root.querySelector("#mon-clear-slot")?.addEventListener("click", () => {
    onMutate((d) => {
      d.monitor.pages[pageIdx].slots[slotIdx] = { metric: "", style: "", label: "" };
    });
  });

  root.querySelector("#mon-th-open")?.addEventListener("click", () => {
    uiState.thresholdModalOpen = true;
    rerender();
  });
  root.querySelector("#mon-th-close")?.addEventListener("click", () => {
    uiState.thresholdModalOpen = false;
    rerender();
  });
  root.querySelector("#mon-th-backdrop")?.addEventListener("click", (e) => {
    if (e.target.id === "mon-th-backdrop") {
      uiState.thresholdModalOpen = false;
      rerender();
    }
  });

  root.querySelectorAll("[data-th]").forEach((inp) => {
    inp.addEventListener("change", (e) => {
      const [key, field] = inp.dataset.th.split(".");
      const num = Number(e.target.value);
      if (!Number.isFinite(num)) return;
      onMutate((d) => {
        d.thresholds[key][field] = num;
      });
    });
  });

  root.querySelector("#mon-save")?.addEventListener("click", onSave);
  root.querySelector("#mon-revert")?.addEventListener("click", onRevert);
}

export function patchMonitorPreview(root, ctx) {
  const mount = root.querySelector("#mon-preview-mount");
  if (!mount) return;
  const pages = ctx.draft.monitor?.pages || [];
  const pageIdx = Math.min(ctx.selectedPage, Math.max(pages.length - 1, 0));
  const page = pages[pageIdx];
  if (!page) return;
  renderMonitorPreview(mount, {
    hostName: ctx.draft.host_name || ctx.status?.host_name || "ondee",
    page,
    pageIndex: pageIdx,
    totalPages: pages.length,
    selectedSlot: Math.min(ctx.selectedSlot, Math.max(page.slots.length - 1, 0)),
    snap: ctx.preview?.snapshot || null,
    hist: ctx.preview?.history || null,
    thresholds: ctx.draft.thresholds,
    onSelectSlot: ctx.onSelectSlot,
    onSwapSlots: (from, to) => {
      ctx.onMutate((d) => {
        const arr = d.monitor.pages[pageIdx].slots;
        const tmp = arr[from];
        arr[from] = arr[to];
        arr[to] = tmp;
      });
      ctx.onSelectSlot(to);
    },
  });
}
