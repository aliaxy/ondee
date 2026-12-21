import { t } from "./i18n.js";

export const TEMPLATES = [
  { id: "grid_2x2", slots: 4 },
  { id: "grid_3x2", slots: 6 },
  { id: "hero_left_2", slots: 3 },
  { id: "hero_left_3", slots: 4 },
  { id: "wide_2x1", slots: 2 },
];

export const METRICS = [
  { id: "cpu", styles: ["sparkline", "metric"], defaultStyle: "sparkline" },
  { id: "gpu", styles: ["sparkline", "metric"], defaultStyle: "sparkline" },
  { id: "ram", styles: ["sparkline", "metric"], defaultStyle: "sparkline" },
  { id: "net", styles: ["sparkline", "stat_pair"], defaultStyle: "sparkline" },
  { id: "disk_io", styles: ["sparkline", "stat_pair"], defaultStyle: "sparkline" },
  { id: "disk_space", styles: ["sparkline", "metric"], defaultStyle: "sparkline" },
  { id: "battery", styles: ["sparkline", "metric"], defaultStyle: "metric" },
  { id: "power_fan", styles: ["stat_pair"], defaultStyle: "stat_pair" },
  { id: "temps", styles: ["stat_pair"], defaultStyle: "stat_pair" },
  { id: "", styles: [], defaultStyle: "" },
];

export function templateSlotCount(tmpl) {
  return TEMPLATES.find((x) => x.id === tmpl)?.slots || 4;
}

export function formatRate(bytesPerSec) {
  const v = Number(bytesPerSec) || 0;
  if (v >= 1024 ** 3) return `${(v / 1024 ** 3).toFixed(1)} GB/s`;
  if (v >= 1024 ** 2) return `${(v / 1024 ** 2).toFixed(1)} MB/s`;
  if (v >= 1024) return `${Math.round(v / 1024)} KB/s`;
  return "0 KB/s";
}

function formatClock(mhz) {
  if (!mhz || mhz <= 0) return "";
  return mhz >= 1000 ? `${(mhz / 1000).toFixed(1)}GHz` : `${Math.round(mhz)}MHz`;
}

export function isMetricAvailable(metric, snap) {
  if (!metric) return true;
  if (!snap) return metric === "cpu" || metric === "ram" || metric === "net";
  switch (metric) {
    case "cpu":
    case "ram":
    case "net":
      return true;
    case "gpu":
      return snap.gpu_percent != null;
    case "disk_io":
      return snap.disk_read_bytes_ps != null || snap.disk_write_bytes_ps != null;
    case "disk_space":
      return snap.disk_percent != null;
    case "battery":
      return snap.battery_pct != null;
    case "power_fan":
      return (
        snap.cpu_power_w != null ||
        snap.gpu_power_w != null ||
        snap.fan_rpm != null ||
        snap.gpu_fan_pct != null
      );
    case "temps":
      return snap.cpu_temp_c != null || snap.gpu_temp_c != null;
    default:
      return false;
  }
}

function levelFor(pct, th) {
  if (!th) return "ok";
  if (pct >= th.crit) return "crit";
  if (pct >= th.warn) return "warn";
  return "ok";
}

export function synthesizeSlotWidget(slot, snap, hist, thresholds) {
  const m = slot?.metric || "";
  if (!m) return { kind: "empty" };
  const style = slot.style || METRICS.find((x) => x.id === m)?.defaultStyle || "sparkline";
  const label = (slot.label || "").trim();
  const h = hist || {};

  if (!snap) {
    return { kind: "metric", label: label || m.toUpperCase(), value: "—", unit: "", sub: "…" };
  }

  switch (m) {
    case "cpu": {
      const pct = Math.round(snap.cpu_percent || 0);
      const subs = [];
      if (snap.cpu_temp_c != null) subs.push(`${Math.round(snap.cpu_temp_c)}°C`);
      if (snap.cpu_clock_mhz != null) subs.push(formatClock(snap.cpu_clock_mhz));
      if (snap.cpu_power_w != null) subs.push(`${Math.round(snap.cpu_power_w)}W`);
      return {
        kind: style === "metric" ? "metric" : "sparkline",
        label: label || "CPU",
        value: String(pct),
        unit: "%",
        sub: subs.join(" · "),
        progress: pct / 100,
        level: levelFor(pct, thresholds?.cpu),
        series: h.cpu || [pct],
      };
    }
    case "gpu": {
      if (snap.gpu_percent == null) {
        return { kind: "metric", label: label || "GPU", value: "—", unit: "", sub: "N/A" };
      }
      const pct = Math.round(snap.gpu_percent);
      const subs = [];
      if (snap.gpu_temp_c != null) subs.push(`${Math.round(snap.gpu_temp_c)}°C`);
      if (snap.vram_used_gb != null && snap.vram_total_gb) {
        subs.push(`${snap.vram_used_gb.toFixed(1)}/${Math.round(snap.vram_total_gb)} GB`);
      } else if (snap.vram_used_gb != null && snap.vram_used_gb > 0) {
        subs.push(`${snap.vram_used_gb.toFixed(1)} GB`);
      }
      if (snap.gpu_power_w != null) subs.push(`${Math.round(snap.gpu_power_w)}W`);
      return {
        kind: style === "metric" ? "metric" : "sparkline",
        label: label || "GPU",
        value: String(pct),
        unit: "%",
        sub: subs.join(" · "),
        progress: pct / 100,
        level: levelFor(pct, thresholds?.gpu),
        series: h.gpu || [pct],
      };
    }
    case "ram": {
      const pct = Math.round(snap.ram_percent || 0);
      const used = (snap.ram_used_gb || 0).toFixed(1);
      const total = Math.round(snap.ram_total_gb || 0);
      return {
        kind: style === "metric" ? "metric" : "sparkline",
        label: label || "RAM",
        value: used,
        unit: "GB",
        sub: `${used} / ${total} GB`,
        progress: pct / 100,
        level: levelFor(pct, thresholds?.ram),
        series: h.ram || [pct],
      };
    }
    case "net":
      return {
        kind: style === "stat_pair" ? "stat_pair" : "sparkline",
        label: label || "NET",
        a_label: "↑",
        a_value: formatRate(snap.net_tx_bytes_ps),
        b_label: "↓",
        b_value: formatRate(snap.net_rx_bytes_ps),
        series: h.net_tx || [0],
        series_b: h.net_rx || [0],
      };
    case "disk_io":
      if (snap.disk_read_bytes_ps == null && snap.disk_write_bytes_ps == null) {
        return { kind: "metric", label: label || "DISK I/O", value: "—", unit: "", sub: "N/A" };
      }
      return {
        kind: style === "stat_pair" ? "stat_pair" : "sparkline",
        label: label || "DISK I/O",
        a_label: "R",
        a_value: formatRate(snap.disk_read_bytes_ps),
        b_label: "W",
        b_value: formatRate(snap.disk_write_bytes_ps),
        series: h.disk_read || [0],
        series_b: h.disk_write || [0],
      };
    case "disk_space": {
      if (snap.disk_percent == null) {
        return { kind: "metric", label: label || "DISK", value: "—", unit: "", sub: "N/A" };
      }
      const pct = Math.round(snap.disk_percent);
      return {
        kind: style === "metric" ? "metric" : "sparkline",
        label: label || "DISK",
        value: String(pct),
        unit: "%",
        sub: `${Math.round(snap.disk_used_gb || 0)} / ${Math.round(snap.disk_total_gb || 0)} GB`,
        progress: pct / 100,
        level: levelFor(pct, thresholds?.ram),
        series: h.disk_space || [pct],
      };
    }
    case "battery": {
      if (snap.battery_pct == null) {
        return { kind: "metric", label: label || "BATTERY", value: "—", unit: "", sub: "N/A" };
      }
      const pct = Math.round(snap.battery_pct);
      const level = snap.battery_charging ? "ok" : pct <= 15 ? "crit" : pct <= 30 ? "warn" : "ok";
      return {
        kind: style === "metric" ? "metric" : "sparkline",
        label: label || "BATTERY",
        value: String(pct),
        unit: "%",
        sub: snap.battery_charging ? (pct >= 100 ? "Charged" : "Charging") : "Battery",
        progress: pct / 100,
        level,
        series: h.battery || [pct],
      };
    }
    case "power_fan": {
      const hasAny =
        snap.cpu_power_w != null ||
        snap.gpu_power_w != null ||
        snap.fan_rpm != null ||
        snap.gpu_fan_pct != null;
      if (!hasAny) {
        return { kind: "metric", label: label || "PWR / FAN", value: "—", unit: "", sub: "N/A" };
      }
      let pwr = "—";
      if (snap.cpu_power_w != null && snap.gpu_power_w != null) {
        pwr = `${Math.round(snap.cpu_power_w)}W · ${Math.round(snap.gpu_power_w)}W`;
      } else if (snap.gpu_power_w != null) {
        pwr = `GPU ${Math.round(snap.gpu_power_w)}W`;
      } else if (snap.cpu_power_w != null) {
        pwr = `CPU ${Math.round(snap.cpu_power_w)}W`;
      }
      let fan = "—";
      if (snap.fan_rpm != null) fan = `${Math.round(snap.fan_rpm)} RPM`;
      else if (snap.gpu_fan_pct != null) fan = `GPU ${Math.round(snap.gpu_fan_pct)}%`;
      return {
        kind: "stat_pair",
        label: label || "PWR / FAN",
        a_label: "⚡",
        a_value: pwr,
        b_label: "◎",
        b_value: fan,
      };
    }
    case "temps": {
      if (snap.cpu_temp_c == null && snap.gpu_temp_c == null) {
        return { kind: "metric", label: label || "TEMPS", value: "—", unit: "", sub: "N/A" };
      }
      return {
        kind: "stat_pair",
        label: label || "TEMPS",
        a_label: "C",
        a_value: snap.cpu_temp_c != null ? `${Math.round(snap.cpu_temp_c)}°C` : "—",
        b_label: "G",
        b_value: snap.gpu_temp_c != null ? `${Math.round(snap.gpu_temp_c)}°C` : "—",
      };
    }
    default:
      return { kind: "empty" };
  }
}

function levelColor(level) {
  if (level === "crit") return "#f06565";
  if (level === "warn") return "#f5b041";
  return "#7dd3fc";
}

function buildSparkSVG(seriesA, seriesB, colorA, showGrid) {
  const W = 200;
  const H = 60;
  const toPoints = (arr) => {
    const src = arr && arr.length > 1 ? arr : [arr?.[0] ?? 0, arr?.[0] ?? 0];
    const step = W / Math.max(src.length - 1, 1);
    return src.map((v, i) => {
      const clamped = Math.max(0, Math.min(100, Number(v) || 0));
      const x = (i * step).toFixed(1);
      const y = (H - 3 - (clamped / 100) * (H - 6)).toFixed(1);
      return `${x},${y}`;
    });
  };

  let inner = "";
  if (showGrid) {
    inner += `<line x1="0" y1="15" x2="${W}" y2="15" stroke="#222c3f" stroke-width="0.7" />`;
    inner += `<line x1="0" y1="30" x2="${W}" y2="30" stroke="#222c3f" stroke-width="0.7" />`;
    inner += `<line x1="0" y1="45" x2="${W}" y2="45" stroke="#222c3f" stroke-width="0.7" />`;
  }

  const ptsA = toPoints(seriesA);
  const polyA = ptsA.join(" ");
  inner += `<polygon points="0,${H} ${polyA} ${W},${H}" fill="${colorA}" fill-opacity="0.16" />`;
  inner += `<polyline points="${polyA}" fill="none" stroke="${colorA}" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />`;

  if (seriesB && seriesB.length > 0) {
    const ptsB = toPoints(seriesB);
    const polyB = ptsB.join(" ");
    inner += `<polygon points="0,${H} ${polyB} ${W},${H}" fill="#67e8f9" fill-opacity="0.13" />`;
    inner += `<polyline points="${polyB}" fill="none" stroke="#67e8f9" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />`;
  }

  return `<svg class="lx04-spark" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">${inner}</svg>`;
}

function escapeHTML(str) {
  return String(str ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function clockNow() {
  const d = new Date();
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

export function renderMonitorPreview(container, opts) {
  const {
    hostName,
    page,
    pageIndex,
    totalPages,
    selectedSlot,
    snap,
    hist,
    thresholds,
    onSelectSlot,
    onSwapSlots,
  } = opts;

  const tmpl = page.template || "grid_2x2";
  const slots = page.slots || [];
  let dragFrom = -1;

  const dots = Array.from(
    { length: Math.max(totalPages, 1) },
    (_, i) => `<span class="${i === pageIndex ? "active" : ""}"></span>`,
  ).join("");

  const cardsHTML = slots
    .map((slot, idx) => {
      const w = synthesizeSlotWidget(slot, snap, hist, thresholds);
      const isHero = (tmpl === "hero_left_2" || tmpl === "hero_left_3") && idx === 0;
      const isWide = tmpl === "wide_2x1";
      const cls = [
        "lx04-slot",
        idx === selectedSlot ? "selected" : "",
        w.kind === "empty" ? "empty" : "",
      ]
        .filter(Boolean)
        .join(" ");

      if (w.kind === "empty") {
        return `<div class="${cls}" draggable="true" data-slot="${idx}">+ ${escapeHTML(t("monitor.emptySlot"))}</div>`;
      }

      if (w.kind === "stat_pair") {
        return `
          <div class="${cls}" draggable="true" data-slot="${idx}">
            <div class="lx04-head"><span>${escapeHTML(w.label)}</span></div>
            <div class="lx04-pair">
              <div><span class="lx04-pair-a">${escapeHTML(w.a_label)}</span>${escapeHTML(w.a_value)}</div>
              <div><span class="lx04-pair-b">${escapeHTML(w.b_label)}</span>${escapeHTML(w.b_value)}</div>
            </div>
          </div>`;
      }

      if (w.kind === "sparkline" && w.a_value != null) {
        const spark = buildSparkSVG(w.series, w.series_b, "#38bdf8", isHero || isWide);
        return `
          <div class="${cls}" draggable="true" data-slot="${idx}">
            <div class="lx04-head"><span>${escapeHTML(w.label)}</span></div>
            <div class="lx04-pair-inline">
              <span><span class="lx04-pair-a">${escapeHTML(w.a_label)}</span>${escapeHTML(w.a_value)}</span>
              <span><span class="lx04-pair-b">${escapeHTML(w.b_label)}</span>${escapeHTML(w.b_value)}</span>
            </div>
            ${spark}
          </div>`;
      }

      if (w.kind === "sparkline") {
        const color = levelColor(w.level);
        const spark = buildSparkSVG(w.series, null, color, isHero || isWide);
        return `
          <div class="${cls}" draggable="true" data-slot="${idx}">
            <div class="lx04-head">
              <span>${escapeHTML(w.label)}</span>
              <span class="lx04-sub">${escapeHTML(w.sub || "")}</span>
            </div>
            <div class="lx04-val-row">
              <span class="lx04-val ${escapeHTML(w.level || "")}">${escapeHTML(w.value)}</span>
              <span class="lx04-unit">${escapeHTML(w.unit || "")}</span>
            </div>
            ${spark}
          </div>`;
      }

      // metric card with horizontal progress bar
      const pct = Math.max(0, Math.min(100, Math.round((w.progress ?? 0) * 100)));
      const bar =
        w.progress != null
          ? `<div class="lx04-bar"><div class="lx04-bar-fill" style="width:${pct}%;background:${levelColor(w.level)}"></div></div>`
          : "";
      return `
        <div class="${cls}" draggable="true" data-slot="${idx}">
          <div class="lx04-head">
            <span>${escapeHTML(w.label)}</span>
            <span class="lx04-sub">${escapeHTML(w.sub || "")}</span>
          </div>
          <div class="lx04-val-row">
            <span class="lx04-val ${escapeHTML(w.level || "")}">${escapeHTML(w.value)}</span>
            <span class="lx04-unit">${escapeHTML(w.unit || "")}</span>
          </div>
          ${bar}
        </div>`;
    })
    .join("");

  container.innerHTML = `
    <div class="lx04-bezel">
      <div class="lx04-screen">
        <div class="lx04-topbar">
          <span class="mono">${clockNow()}</span>
          <span class="lx04-pill"><span>${escapeHTML(hostName || "ondee")}</span><span class="lx04-pill-dot"></span></span>
        </div>
        <div class="lx04-grid ${escapeHTML(tmpl)}">${cardsHTML}</div>
        <div class="lx04-dots">${dots}</div>
      </div>
    </div>`;

  container.querySelectorAll(".lx04-slot").forEach((el) => {
    const idx = Number(el.dataset.slot);
    el.addEventListener("click", () => onSelectSlot?.(idx));
    el.addEventListener("dragstart", (e) => {
      dragFrom = idx;
      e.dataTransfer.effectAllowed = "move";
    });
    el.addEventListener("dragover", (e) => {
      e.preventDefault();
      el.classList.add("drag-over");
    });
    el.addEventListener("dragleave", () => el.classList.remove("drag-over"));
    el.addEventListener("drop", (e) => {
      e.preventDefault();
      el.classList.remove("drag-over");
      if (dragFrom >= 0 && dragFrom !== idx) {
        onSwapSlots?.(dragFrom, idx);
      }
      dragFrom = -1;
    });
  });
}

export function renderLauncherPreview(container, { hostName, actions, pageIndex }) {
  const perPage = 8;
  const totalPages = Math.max(1, Math.ceil((actions?.length || 0) / perPage));
  const cur = Math.min(pageIndex, totalPages - 1);
  const slice = (actions || []).slice(cur * perPage, (cur + 1) * perPage);

  const tiles = slice
    .map((a) => {
      const bg = a.color || "#1e3a5f";
      const iconHTML = a.icon
        ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
        : escapeHTML((a.label || "?").trim().slice(0, 2).toUpperCase());
      return `
        <div class="lx04-tile">
          <div class="lx04-tile-icon" style="background:${escapeHTML(bg)}">${iconHTML}</div>
          <div class="lx04-tile-label">${escapeHTML(a.label)}</div>
        </div>`;
    })
    .join("");

  const dots = Array.from(
    { length: totalPages },
    (_, i) => `<span class="${i === cur ? "active" : ""}"></span>`,
  ).join("");

  container.innerHTML = `
    <div class="lx04-bezel">
      <div class="lx04-screen">
        <div class="lx04-topbar">
          <span class="mono">${clockNow()}</span>
          <span class="lx04-pill"><span>${escapeHTML(hostName || "ondee")}</span><span class="lx04-pill-dot"></span></span>
        </div>
        <div class="lx04-launcher-grid">${tiles}</div>
        <div class="lx04-dots">${dots}</div>
      </div>
    </div>`;
}
