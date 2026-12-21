import { t } from "./i18n.js";
import {
  METRICS,
  TEMPLATES,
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
  const next = slots.slice(0, targetCount).map((s) => ({ ...s }));
  while (next.length < targetCount) {
    next.push({ metric: "", style: "", label: "" });
  }
  return next;
}

export function renderMonitor(root, ctx) {
  const {
    draft,
    dirty,
    selectedPage,
    selectedSlot,
    preview,
    status,
    onSelectPage,
    onSelectSlot,
    onMutate,
    onSave,
    onRevert,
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
  const snap = preview?.snapshot || null;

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
    const active = (slot.metric || "") === m.id;
    const avail = isMetricAvailable(m.id, snap);
    const key = m.id ? `metric.${m.id}` : "metric.empty";
    return `
      <button type="button" class="metric-chip ${active ? "active" : ""}" data-metric="${m.id}">
        <span>${esc(t(key))}</span>
        ${m.id ? `<span class="avail-dot ${avail ? "ok" : ""}" title="${esc(t(avail ? "common.available" : "common.unavailable"))}"></span>` : ""}
      </button>`;
  }).join("");

  const metricMeta = METRICS.find((x) => x.id === (slot.metric || ""));
  const styles = metricMeta?.styles || [];
  const styleButtonsHTML =
    styles.length > 0
      ? styles
          .map(
            (st) =>
              `<button type="button" class="seg-btn ${(slot.style || metricMeta.defaultStyle) === st ? "active" : ""}" data-style="${st}">${esc(t(`monitor.style.${st}`))}</button>`,
          )
          .join("")
      : `<span class="muted" style="font-size:12px">—</span>`;

  const th = draft.thresholds || {
    cpu: { warn: 75, crit: 90 },
    gpu: { warn: 75, crit: 90 },
    ram: { warn: 80, crit: 92 },
  };

  root.innerHTML = `
    <div class="save-bar">
      <div class="btn-group">
        <span class="badge ${dirty ? "warn" : "ok"}">${esc(dirty ? t("common.unsaved") : t("common.livePreview"))}</span>
        <span class="hint" style="margin:0">${esc(t("monitor.previewHint"))}</span>
      </div>
      <div class="btn-group">
        <button type="button" class="btn small" id="mon-revert" ${dirty ? "" : "disabled"}>${esc(t("common.revert"))}</button>
        <button type="button" class="btn small primary" id="mon-save" ${dirty ? "" : "disabled"}>${esc(t("common.savePush"))}</button>
      </div>
    </div>

    <div class="monitor-editor">
      <div class="stack">
        <section class="card">
          <div class="card-head">
            <div class="page-tabs">
              ${pageTabsHTML}
              ${pages.length < 6 ? `<button type="button" class="btn small" id="mon-add-page">${esc(t("monitor.addPage"))}</button>` : ""}
            </div>
            <div class="btn-group">
              <input type="text" id="mon-page-title" value="${esc(page.title || "")}" placeholder="${esc(t("monitor.pageTitle"))}" maxlength="32" style="width:140px;background:var(--bg-subtle);border:1px solid var(--border);color:var(--text);border-radius:7px;padding:5px 8px;font-size:12.5px" />
              ${pages.length > 1 ? `<button type="button" class="btn small danger" id="mon-del-page">${esc(t("monitor.deletePage"))}</button>` : ""}
            </div>
          </div>

          <div id="mon-preview-mount"></div>

          <div style="margin-top:14px">
            <div class="kpi-label" style="margin-bottom:8px">${esc(t("monitor.templates"))}</div>
            <div class="template-picker">${tmplHTML}</div>
          </div>
        </section>

        <details class="card">
          <summary style="cursor:pointer;font-weight:650;font-size:14px">${esc(t("monitor.thresholds"))}</summary>
          <div class="threshold-grid" style="margin-top:12px">
            ${["cpu", "gpu", "ram"]
              .map(
                (k) => `
              <div class="card" style="padding:10px 12px;background:var(--surface-2)">
                <div style="font-weight:650;margin-bottom:8px">${k.toUpperCase()} %</div>
                <div class="grid-2" style="gap:8px">
                  <label class="field"><span>${esc(t("monitor.warn"))}</span><input type="number" data-th="${k}.warn" min="1" max="99" value="${th[k].warn}" /></label>
                  <label class="field"><span>${esc(t("monitor.crit"))}</span><input type="number" data-th="${k}.crit" min="2" max="100" value="${th[k].crit}" /></label>
                </div>
              </div>`,
              )
              .join("")}
          </div>
        </details>
      </div>

      <section class="card stack">
        <div class="card-head" style="margin-bottom:4px">
          <h2>${esc(t("monitor.inspector"))}</h2>
          <span class="badge accent">${esc(t("monitor.slotLabel", { n: slotIdx + 1 }))}</span>
        </div>

        <div>
          <div class="kpi-label" style="margin-bottom:7px">${esc(t("monitor.metric"))}</div>
          <div class="metric-chips">${metricChipsHTML}</div>
        </div>

        <div>
          <div class="kpi-label" style="margin-bottom:7px">${esc(t("monitor.style"))}</div>
          <div class="seg-control">${styleButtonsHTML}</div>
        </div>

        <label class="field">
          <span>${esc(t("monitor.customLabel"))}</span>
          <input type="text" id="mon-slot-label" value="${esc(slot.label || "")}" maxlength="24" ${slot.metric ? "" : "disabled"} />
        </label>

        ${slot.metric ? `<button type="button" class="btn small danger" id="mon-clear-slot">${esc(t("monitor.clearSlot"))}</button>` : ""}
      </section>
    </div>
  `;

  const mountPreview = () => {
    const mount = root.querySelector("#mon-preview-mount");
    if (!mount) return;
    renderMonitorPreview(mount, {
      hostName: draft.host_name || status?.host_name || "ondee",
      page: draft.monitor.pages[pageIdx],
      pageIndex: pageIdx,
      totalPages: draft.monitor.pages.length,
      selectedSlot: slotIdx,
      snap: ctx.getPreview()?.snapshot || null,
      hist: ctx.getPreview()?.history || null,
      thresholds: draft.thresholds,
      onSelectSlot: (idx) => onSelectSlot(idx),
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
  };
  mountPreview();

  root.querySelectorAll(".page-tab").forEach((btn) => {
    btn.addEventListener("click", () => onSelectPage(Number(btn.dataset.pageIdx)));
  });

  root.querySelector("#mon-add-page")?.addEventListener("click", () => {
    const nextNum = draft.monitor.pages.length + 1;
    onMutate((d) => {
      d.monitor.pages.push({
        id: `page-${Date.now().toString(36)}`,
        title: `Page ${nextNum}`,
        template: "grid_3x2",
        slots: [
          { metric: "disk_io", style: "sparkline", label: "" },
          { metric: "disk_space", style: "sparkline", label: "" },
          { metric: "temps", style: "stat_pair", label: "" },
          { metric: "power_fan", style: "stat_pair", label: "" },
          { metric: "battery", style: "metric", label: "" },
          { metric: "", style: "", label: "" },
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
      const defStyle = METRICS.find((x) => x.id === m)?.defaultStyle || "";
      onMutate((d) => {
        d.monitor.pages[pageIdx].slots[slotIdx] = {
          metric: m,
          style: defStyle,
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
