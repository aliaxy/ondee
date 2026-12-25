import { getLang, t } from "./i18n.js";
import { adaptAccentForTheme, getThemeDef, normalizeThemeId } from "./themes.js";

let currentPreviewTheme = "lueur";

export const TEMPLATES = [
  { id: "grid_2x2", slots: 4 },
  { id: "grid_3x2", slots: 6 },
  { id: "hero_left_2", slots: 3 },
  { id: "hero_left_3", slots: 4 },
  { id: "wide_2x1", slots: 2 },
];

export const CARD_ACCENTS = [
  "",
  "#34d399",
  "#a3e635",
  "#a78bfa",
  "#38bdf8",
  "#f59e0b",
  "#94a3b8",
  "#fb7185",
];

const SEMANTIC_COLORS = {
  cpu: "#34d399",
  gpu: "#a3e635",
  ram: "#a78bfa",
  storage_ram: "#a78bfa",
  disk: "#94a3b8",
  netUp: "#38bdf8",
  netDown: "#f59e0b",
};

export const METRICS = [
  {
    id: "cpu",
    styles: ["sparkline", "ring", "metric"],
    defaultStyle: "sparkline",
    fields: ["temp", "clock", "power", "load", "fan"],
    defaultFields: ["temp", "clock", "power", "load"],
    units: [],
    defaultUnit: "",
  },
  {
    id: "gpu",
    styles: ["sparkline", "ring", "metric"],
    defaultStyle: "sparkline",
    fields: ["temp", "vram", "power", "clock", "fan"],
    defaultFields: ["temp", "vram", "power"],
    units: [],
    defaultUnit: "",
  },
  {
    id: "ram",
    styles: ["sparkline", "ring", "metric"],
    defaultStyle: "sparkline",
    fields: ["used_total", "free", "pct", "swap"],
    defaultFields: ["used_total"],
    units: ["gb", "pct"],
    defaultUnit: "gb",
  },
  {
    id: "storage_ram",
    styles: ["storage_ram"],
    defaultStyle: "storage_ram",
    fields: ["uptime", "vram", "disks"],
    defaultFields: ["uptime", "vram", "disks"],
    units: [],
    defaultUnit: "",
  },
  {
    id: "net",
    styles: ["sparkline", "stat_pair"],
    defaultStyle: "sparkline",
    fields: ["ping"],
    defaultFields: ["ping"],
    units: ["bytes", "bits"],
    defaultUnit: "bytes",
  },
  {
    id: "disk",
    styles: ["sparkline", "ring", "metric", "stat_pair"],
    defaultStyle: "sparkline",
    fields: ["space", "io"],
    defaultFields: ["space", "io"],
    units: [],
    defaultUnit: "",
  },
  {
    id: "battery",
    styles: ["ring", "metric", "sparkline"],
    defaultStyle: "ring",
    fields: ["status"],
    defaultFields: ["status"],
    units: [],
    defaultUnit: "",
  },
  {
    id: "uptime",
    styles: ["metric"],
    defaultStyle: "metric",
    fields: [],
    defaultFields: [],
    units: [],
    defaultUnit: "",
  },
  {
    id: "",
    styles: [],
    defaultStyle: "",
    fields: [],
    defaultFields: [],
    units: [],
    defaultUnit: "",
  },
];

export function getMetricMeta(id) {
  const norm = id === "disk_io" || id === "disk_space" ? "disk" : id === "ping" ? "net" : id || "";
  return METRICS.find((x) => x.id === norm) || METRICS[METRICS.length - 1];
}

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

export function formatRateBits(bytesPerSec) {
  const bits = (Number(bytesPerSec) || 0) * 8;
  if (bits >= 1e9) return `${(bits / 1e9).toFixed(1)} Gbps`;
  if (bits >= 1e6) return `${(bits / 1e6).toFixed(1)} Mbps`;
  if (bits >= 1e3) return `${Math.round(bits / 1e3)} Kbps`;
  return "0 Kbps";
}

function formatClock(mhz) {
  if (!mhz || mhz <= 0) return "";
  return mhz >= 1000 ? `${(mhz / 1000).toFixed(1)}GHz` : `${Math.round(mhz)}MHz`;
}

export function isMetricAvailable(metric, snap) {
  if (!metric) return true;
  if (!snap)
    return metric === "cpu" || metric === "ram" || metric === "storage_ram" || metric === "net";
  switch (metric) {
    case "cpu":
    case "ram":
    case "storage_ram":
    case "net":
      return true;
    case "gpu":
      return snap.gpu_percent != null;
    case "disk":
    case "disk_io":
    case "disk_space":
      return (
        snap.disk_percent != null ||
        snap.disk_read_bytes_ps != null ||
        snap.disk_write_bytes_ps != null
      );
    case "battery":
      return snap.battery_pct != null;
    case "uptime":
      return snap.uptime_sec != null;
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

function activeFields(slot, meta) {
  if (Array.isArray(slot?.fields)) return slot.fields;
  return meta.defaultFields;
}

export function synthesizeSlotWidget(slot, snap, hist, thresholds) {
  const rawMetric = slot?.metric || "";
  if (!rawMetric) return { kind: "empty" };
  const m =
    rawMetric === "disk_io" || rawMetric === "disk_space"
      ? "disk"
      : rawMetric === "ping"
        ? "net"
        : rawMetric;
  const meta = getMetricMeta(m);
  const style = slot.style || meta.defaultStyle || "sparkline";
  const fields =
    rawMetric === "disk_io"
      ? ["io"]
      : rawMetric === "disk_space"
        ? ["space"]
        : activeFields(slot, meta);
  const unitPref = slot.unit || meta.defaultUnit || "";
  const color = (slot.color || "").trim();
  const label = (slot.label || "").trim();
  const h = hist || {};

  if (!snap) {
    return { kind: "metric", label: label || m.toUpperCase(), value: "—", unit: "", sub: "…" };
  }

  const singleKind = (st) => (st === "ring" ? "ring" : st === "metric" ? "metric" : "sparkline");

  switch (m) {
    case "cpu": {
      const pct = Math.round(snap.cpu_percent || 0);
      const badges = [];
      if (fields.includes("temp") && snap.cpu_temp_c != null)
        badges.push(`${Math.round(snap.cpu_temp_c)}°C`);
      if (fields.includes("power") && snap.cpu_power_w != null && snap.cpu_power_w > 0)
        badges.push(`${Math.round(snap.cpu_power_w)}W`);
      if (badges.length === 0 && snap.cpu_cores > 0) badges.push(`${snap.cpu_cores} Cores`);
      const subs = [];
      if (fields.includes("clock") && snap.cpu_clock_mhz != null)
        subs.push(formatClock(snap.cpu_clock_mhz));
      if (fields.includes("fan") && snap.fan_rpm != null)
        subs.push(`${Math.round(snap.fan_rpm)} RPM`);
      if (subs.length === 0 && fields.includes("load") && snap.load_1 != null)
        subs.push(`Load ${Number(snap.load_1).toFixed(2)}`);
      return {
        kind: singleKind(style),
        label: label || "CPU",
        meta: snap.cpu_model || "",
        badge: badges.join(" · "),
        value: String(pct),
        unit: "%",
        sub: subs.join(" · "),
        progress: pct / 100,
        level: levelFor(pct, thresholds?.cpu),
        color: color || SEMANTIC_COLORS.cpu,
        series: h.cpu || [pct],
      };
    }
    case "gpu": {
      if (snap.gpu_percent == null) {
        return { kind: "metric", label: label || "GPU", value: "—", unit: "", sub: "N/A" };
      }
      const pct = Math.round(snap.gpu_percent);
      let badge = "";
      const subs = [];
      const hasVram = fields.includes("vram") && snap.vram_used_gb != null && snap.vram_used_gb > 0;
      if (hasVram) {
        badge =
          snap.vram_total_gb > 0
            ? `${snap.vram_used_gb.toFixed(1)}/${Math.round(snap.vram_total_gb)} GB`
            : `${snap.vram_used_gb.toFixed(1)} GB VRAM`;
      }
      const tp = [];
      if (fields.includes("temp") && snap.gpu_temp_c != null)
        tp.push(`${Math.round(snap.gpu_temp_c)}°C`);
      if (fields.includes("power") && snap.gpu_power_w != null && snap.gpu_power_w > 0)
        tp.push(`${Math.round(snap.gpu_power_w)}W`);
      if (hasVram) {
        subs.push(...tp);
      } else {
        badge = tp.join(" · ");
      }
      if (fields.includes("clock") && snap.gpu_clock_mhz != null)
        subs.push(formatClock(snap.gpu_clock_mhz));
      if (fields.includes("fan") && snap.gpu_fan_pct != null)
        subs.push(`Fan ${Math.round(snap.gpu_fan_pct)}%`);
      return {
        kind: singleKind(style),
        label: label || "GPU",
        meta: snap.gpu_model || "",
        badge,
        value: String(pct),
        unit: "%",
        sub: subs.join(" · "),
        progress: pct / 100,
        level: levelFor(pct, thresholds?.gpu),
        color: color || SEMANTIC_COLORS.gpu,
        series: h.gpu || [pct],
      };
    }
    case "ram": {
      const pct = Math.round(snap.ram_percent || 0);
      const used = (snap.ram_used_gb || 0).toFixed(1);
      const total = Math.round(snap.ram_total_gb || 0);
      const free = Math.max(0, (snap.ram_total_gb || 0) - (snap.ram_used_gb || 0)).toFixed(1);
      const meta = unitPref === "pct" ? `${used}/${total} GB` : `${pct}% · ${total} GB`;
      const badge = fields.includes("free") || !slot.fields ? `${free}G Free` : "";
      const sub =
        (fields.includes("swap") || !slot.fields) &&
        snap.swap_used_gb != null &&
        snap.swap_total_gb > 0
          ? `Swap ${snap.swap_used_gb.toFixed(1)}/${Math.round(snap.swap_total_gb)}G`
          : "";
      return {
        kind: singleKind(style),
        label: label || "RAM",
        meta,
        badge,
        value: unitPref === "pct" ? String(pct) : used,
        unit: unitPref === "pct" ? "%" : "GB",
        sub,
        progress: pct / 100,
        level: levelFor(pct, thresholds?.ram),
        color: color || SEMANTIC_COLORS.ram,
        series: h.ram || [pct],
      };
    }
    case "storage_ram": {
      const ramPct = Math.round(snap.ram_percent || 0);
      const ramColor = color || SEMANTIC_COLORS.storage_ram;
      const totalG = Math.round(snap.ram_total_gb || 0);
      const freeG = Math.max(0, (snap.ram_total_gb || 0) - (snap.ram_used_gb || 0)).toFixed(1);
      const bars = [
        {
          label: "RAM",
          tag: `${freeG}G Free`,
          value: `${(snap.ram_used_gb || 0).toFixed(1)}/${totalG}G · ${ramPct}%`,
          progress: ramPct / 100,
          level: levelFor(ramPct, thresholds?.ram),
          color: ramColor,
          group: "mem",
        },
      ];
      if (fields.includes("vram")) {
        if (snap.vram_total_gb > 0) {
          const vu = Math.max(0, snap.vram_used_gb || 0);
          const vp = Math.min(100, Math.round((vu / snap.vram_total_gb) * 100));
          bars.push({
            label: "VRAM",
            tag: snap.gpu_model || "",
            value: `${vu.toFixed(1)}/${Math.round(snap.vram_total_gb)}G · ${vp}%`,
            progress: vp / 100,
            level: levelFor(vp, thresholds?.gpu),
            color: SEMANTIC_COLORS.gpu,
            group: "mem",
          });
        } else if (snap.vram_used_gb > 0) {
          const vu = Math.max(0, snap.vram_used_gb);
          const vp = Math.min(100, Math.round((vu / Math.max(snap.ram_total_gb || 8, 8)) * 100));
          bars.push({
            label: "VRAM",
            tag: snap.gpu_model || "",
            value: `${vu.toFixed(1)} GB`,
            progress: vp / 100,
            level: "ok",
            color: SEMANTIC_COLORS.gpu,
            group: "mem",
          });
        }
      }
      const rawVols = fields.includes("disks")
        ? Array.isArray(snap.disk_volumes) && snap.disk_volumes.length > 0
          ? [...snap.disk_volumes]
          : snap.disk_percent != null
            ? [
                {
                  id: "/",
                  label: "/",
                  used_gb: snap.disk_used_gb || 0,
                  total_gb: snap.disk_total_gb || 0,
                  percent: snap.disk_percent,
                },
              ]
            : []
        : [];
      const isSys = (v) =>
        v.id === "/" ||
        String(v.id || "")
          .toUpperCase()
          .startsWith("C:") ||
        String(v.label || "")
          .toLowerCase()
          .includes("system");
      rawVols.sort((a, b) => {
        const sa = isSys(a);
        const sb = isSys(b);
        if (sa !== sb) return sa ? -1 : 1;
        if ((b.total_gb || 0) !== (a.total_gb || 0)) return (b.total_gb || 0) - (a.total_gb || 0);
        return String(a.id || "").localeCompare(String(b.id || ""));
      });
      const shownDisks = rawVols.slice(0, 3);
      for (const v of shownDisks) {
        const p = Math.round(v.percent || 0);
        const id = String(v.id || "").trim();
        const dLbl =
          id === "/"
            ? "/"
            : id.length >= 2 && id[1] === ":"
              ? id.slice(0, 2).toUpperCase()
              : v.label || id || "DISK";
        const dVal =
          shownDisks.length === 1 && v.total_gb > 0
            ? `${Math.round(v.used_gb || 0)}/${Math.round(v.total_gb)}G · ${p}%`
            : `${p}%`;
        bars.push({
          label: dLbl,
          value: dVal,
          progress: p / 100,
          level: levelFor(p, thresholds?.ram),
          color: SEMANTIC_COLORS.netUp,
          group: "disk",
        });
      }
      const meta =
        snap.swap_used_gb != null && snap.swap_total_gb > 0
          ? `Swap ${snap.swap_used_gb.toFixed(1)}/${Math.round(snap.swap_total_gb)}G`
          : shownDisks.length > 0
            ? `${totalG}G · ${shownDisks.length} ${shownDisks.length > 1 ? "Disks" : "Disk"}`
            : "";
      return {
        kind: "storage_ram",
        label: label || "RAM & DISK",
        meta,
        level: levelFor(ramPct, thresholds?.ram),
        color: ramColor,
        bars,
      };
    }
    case "net": {
      const fmt = unitPref === "bits" ? formatRateBits : formatRate;
      let sub = "";
      if (fields.includes("ping") && snap.ping_ms != null) {
        sub =
          snap.ping_loss_pct != null
            ? `Ping ${Math.round(snap.ping_ms)}ms · Loss ${Math.round(snap.ping_loss_pct)}%`
            : `Ping ${Math.round(snap.ping_ms)}ms`;
      }
      return {
        kind: style === "stat_pair" ? "stat_pair" : "sparkline",
        label: label || "NET",
        sub,
        color: color || SEMANTIC_COLORS.netUp,
        color_b: SEMANTIC_COLORS.netDown,
        a_label: "↑",
        a_value: fmt(snap.net_tx_bytes_ps),
        b_label: "↓",
        b_value: fmt(snap.net_rx_bytes_ps),
        series: h.net_tx || [0],
        series_b: h.net_rx || [0],
      };
    }
    case "uptime": {
      if (snap.uptime_sec == null) {
        return { kind: "metric", label: label || "UPTIME", value: "—", unit: "", sub: "N/A" };
      }
      const sec = Number(snap.uptime_sec) || 0;
      const d = Math.floor(sec / 86400);
      const hrs = Math.floor((sec % 86400) / 3600);
      const mins = Math.floor((sec % 3600) / 60);
      let val = `${Math.max(mins, 1)}`;
      let unit = "min";
      let sub = "";
      if (d > 0) {
        val = `${d}d ${hrs}h`;
        unit = "";
        sub = `${mins}m`;
      } else if (hrs > 0) {
        val = `${hrs}h ${mins}m`;
        unit = "";
      }
      return {
        kind: "metric",
        label: label || "UPTIME",
        value: val,
        unit,
        sub,
        level: "ok",
        color,
      };
    }
    case "disk": {
      const wantSpace = fields.includes("space");
      const wantIO = fields.includes("io");
      if (!wantSpace && wantIO) {
        if (snap.disk_read_bytes_ps == null && snap.disk_write_bytes_ps == null) {
          return { kind: "metric", label: label || "DISK", value: "—", unit: "", sub: "N/A" };
        }
        return {
          kind: style === "stat_pair" ? "stat_pair" : "sparkline",
          label: label || "DISK",
          color,
          a_label: "R",
          a_value: formatRate(snap.disk_read_bytes_ps),
          b_label: "W",
          b_value: formatRate(snap.disk_write_bytes_ps),
          series: h.disk_read || [0],
          series_b: h.disk_write || [0],
        };
      }
      let usedGB = snap.disk_used_gb;
      let totalGB = snap.disk_total_gb;
      let pctRaw = snap.disk_percent;
      let defLabel = "DISK";
      if (slot.target && Array.isArray(snap.disk_volumes)) {
        const vol = snap.disk_volumes.find(
          (v) => v.id.toLowerCase() === String(slot.target).toLowerCase(),
        );
        if (vol) {
          usedGB = vol.used_gb;
          totalGB = vol.total_gb;
          pctRaw = vol.percent;
          defLabel = `DISK ${vol.label}`;
        }
      }
      if (pctRaw == null) {
        return { kind: "metric", label: label || defLabel, value: "—", unit: "", sub: "N/A" };
      }
      const pct = Math.round(pctRaw);
      const subs = [`${Math.round(usedGB || 0)}/${Math.round(totalGB || 0)} GB`];
      if (wantIO && (snap.disk_read_bytes_ps != null || snap.disk_write_bytes_ps != null)) {
        subs.push(
          `R ${formatRate(snap.disk_read_bytes_ps)} · W ${formatRate(snap.disk_write_bytes_ps)}`,
        );
      }
      const k = singleKind(style);
      return {
        kind: k,
        label: label || defLabel,
        value: String(pct),
        unit: "%",
        sub: subs.join(" · "),
        progress: pct / 100,
        level: levelFor(pct, thresholds?.ram),
        color,
        series: wantIO && h.disk_read ? h.disk_read : h.disk_space || [pct],
        series_b: wantIO && h.disk_write ? h.disk_write : undefined,
      };
    }
    case "battery": {
      if (snap.battery_pct == null) {
        return { kind: "metric", label: label || "BATTERY", value: "—", unit: "", sub: "N/A" };
      }
      const pct = Math.round(snap.battery_pct);
      const level = snap.battery_charging ? "ok" : pct <= 15 ? "crit" : pct <= 30 ? "warn" : "ok";
      const sub = fields.includes("status")
        ? snap.battery_charging
          ? pct >= 100
            ? "Charged"
            : "Charging"
          : "Battery"
        : "";
      return {
        kind: singleKind(style),
        label: label || "BATTERY",
        value: String(pct),
        unit: "%",
        sub,
        progress: pct / 100,
        level,
        color,
        series: h.battery || [pct],
      };
    }
    default:
      return { kind: "empty" };
  }
}

function barColorFor(w) {
  const sem = getThemeDef(currentPreviewTheme).semantic;
  if (w.level === "crit") return sem.crit;
  if (w.level === "warn") return sem.warn;
  if (w.color) return adaptAccentForTheme(w.color, currentPreviewTheme);
  return sem.ok;
}

function primaryColorFor(w) {
  const sem = getThemeDef(currentPreviewTheme).semantic;
  return w.color ? adaptAccentForTheme(w.color, currentPreviewTheme) : sem.ok;
}

let sparkGradSeq = 0;

function buildSparkSVG(seriesA, seriesB, colorA, _showGrid, colorB = "#f59e0b") {
  const sem = getThemeDef(currentPreviewTheme).semantic;
  const resolvedA = adaptAccentForTheme(colorA, currentPreviewTheme);
  const resolvedB = adaptAccentForTheme(colorB, currentPreviewTheme);
  const W = 200;
  const H = 60;
  const padY = 5;
  const toCoords = (arr) => {
    const src = arr && arr.length > 1 ? arr : [arr?.[0] ?? 0, arr?.[0] ?? 0];
    const step = W / Math.max(src.length - 1, 1);
    return src.map((v, i) => {
      const clamped = Math.max(0, Math.min(100, Number(v) || 0));
      return {
        x: i * step,
        y: H - padY - (clamped / 100) * (H - padY * 2),
      };
    });
  };
  const buildSmoothPath = (pts) => {
    if (!pts.length) return { line: "", area: "" };
    let line = `M${pts[0].x.toFixed(1)},${pts[0].y.toFixed(1)}`;
    for (let i = 1; i < pts.length; i += 1) {
      const p0 = pts[i - 1];
      const p1 = pts[i];
      const mx = ((p0.x + p1.x) / 2).toFixed(1);
      line += ` C${mx},${p0.y.toFixed(1)} ${mx},${p1.y.toFixed(1)} ${p1.x.toFixed(1)},${p1.y.toFixed(1)}`;
    }
    const last = pts[pts.length - 1];
    const area = `${line} L${last.x.toFixed(1)},${H} L${pts[0].x.toFixed(1)},${H} Z`;
    return { line, area, last };
  };

  sparkGradSeq += 1;
  const seq = sparkGradSeq;
  const idA = `spkA${seq}`;
  const idB = `spkB${seq}`;

  let defs = `<linearGradient id="${idA}" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="${resolvedA}" stop-opacity="0.28"/><stop offset="100%" stop-color="${resolvedA}" stop-opacity="0"/></linearGradient>`;
  if (seriesB && seriesB.length > 0) {
    defs += `<linearGradient id="${idB}" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="${resolvedB}" stop-opacity="0.2"/><stop offset="100%" stop-color="${resolvedB}" stop-opacity="0"/></linearGradient>`;
  }

  let inner = `<defs>${defs}</defs>`;
  inner += `<line x1="0" y1="15" x2="${W}" y2="15" stroke="${sem.grid}" stroke-width="0.8" stroke-dasharray="3 3" stroke-opacity="0.7" />`;
  inner += `<line x1="0" y1="30" x2="${W}" y2="30" stroke="${sem.grid}" stroke-width="0.8" stroke-dasharray="3 3" stroke-opacity="0.7" />`;
  inner += `<line x1="0" y1="45" x2="${W}" y2="45" stroke="${sem.grid}" stroke-width="0.8" stroke-dasharray="3 3" stroke-opacity="0.7" />`;

  if (seriesB && seriesB.length > 0) {
    const pB = buildSmoothPath(toCoords(seriesB));
    inner += `<path d="${pB.area}" fill="url(#${idB})" />`;
    inner += `<path d="${pB.line}" fill="none" stroke="${resolvedB}" stroke-width="1.9" stroke-linejoin="round" stroke-linecap="round" />`;
    if (pB.last) {
      const lx = Math.min(W - 3, pB.last.x).toFixed(1);
      const ly = pB.last.y.toFixed(1);
      inner += `<ellipse cx="${lx}" cy="${ly}" rx="4.2" ry="4.8" fill="${resolvedB}" fill-opacity="0.24" />`;
      inner += `<ellipse cx="${lx}" cy="${ly}" rx="2.1" ry="2.4" fill="${resolvedB}" />`;
    }
  }

  const pA = buildSmoothPath(toCoords(seriesA));
  inner += `<path d="${pA.area}" fill="url(#${idA})" />`;
  inner += `<path d="${pA.line}" fill="none" stroke="${resolvedA}" stroke-width="2.1" stroke-linejoin="round" stroke-linecap="round" />`;
  if (pA.last) {
    const lx = Math.min(W - 3, pA.last.x).toFixed(1);
    const ly = pA.last.y.toFixed(1);
    inner += `<ellipse cx="${lx}" cy="${ly}" rx="4.8" ry="5.4" fill="${resolvedA}" fill-opacity="0.28" />`;
    inner += `<ellipse cx="${lx}" cy="${ly}" rx="2.3" ry="2.7" fill="${resolvedA}" />`;
  }

  return `<svg class="lx04-spark" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">${inner}</svg>`;
}

function buildRingSVG(progress, color) {
  const sem = getThemeDef(currentPreviewTheme).semantic;
  const resolved = adaptAccentForTheme(color, currentPreviewTheme);
  const r = 36;
  const rInner = 28.5;
  const cx = 46;
  const cy = 46;
  const circ = 2 * Math.PI * r;
  const arcLen = circ * 0.75; // 270 deg open-bottom gauge
  const innerCirc = 2 * Math.PI * rInner;
  const innerArc = innerCirc * 0.75;
  const filled = arcLen * Math.max(0, Math.min(1, Number(progress) || 0));
  return `
    <svg class="lx04-ring-svg" viewBox="0 0 92 92">
      <circle cx="${cx}" cy="${cy}" r="${rInner}" fill="none" stroke="${sem.track}" stroke-width="1" stroke-opacity="0.65"
        stroke-dasharray="${innerArc.toFixed(2)} ${innerCirc.toFixed(2)}" stroke-linecap="round"
        transform="rotate(135 ${cx} ${cy})" />
      <circle cx="${cx}" cy="${cy}" r="${r}" fill="none" stroke="${sem.track}" stroke-width="7.5"
        stroke-dasharray="${arcLen.toFixed(2)} ${circ.toFixed(2)}" stroke-linecap="round"
        transform="rotate(135 ${cx} ${cy})" />
      <circle cx="${cx}" cy="${cy}" r="${r}" fill="none" stroke="${resolved}" stroke-width="7.5"
        stroke-dasharray="${filled.toFixed(2)} ${circ.toFixed(2)}" stroke-linecap="round"
        transform="rotate(135 ${cx} ${cy})" />
    </svg>`;
}

function escapeHTML(str) {
  return String(str ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function compactHardwareLabel(raw, tight) {
  const s = String(raw || "").trim();
  if (!s || !tight) return s;
  return s
    .replaceAll("(R)", "")
    .replaceAll("(TM)", "")
    .replace(/^Intel\s+Core\s+/i, "")
    .replace(/^AMD\s+Ryzen\s+/i, "Ryzen ")
    .replace(/^NVIDIA\s+GeForce\s+/i, "")
    .replace(/^AMD\s+Radeon\s+/i, "Radeon ")
    .replace(/^Microsoft\s+Windows\s+/i, "Win ")
    .replace(/^Windows\s+/i, "Win ")
    .replace(/\s+Processor$/i, "")
    .replace(/\s*·\s*(arm64|amd64|x64)$/i, "")
    .replace(/\s{2,}/g, " ")
    .trim();
}

function previewHostKV(key, snap, os, tight = false) {
  if (!snap) return { k: key.toUpperCase(), v: "—", color: "#38bdf8" };
  switch (key) {
    case "os":
      return {
        k: "OS",
        v: compactHardwareLabel(snap.os_version || String(os || "").toUpperCase(), tight),
        color: "#38bdf8",
      };
    case "kernel":
      return snap.kernel_version
        ? { k: "KERN", v: compactHardwareLabel(snap.kernel_version, tight), color: "#38bdf8" }
        : null;
    case "cpu":
      return {
        k: "CPU",
        v: snap.cpu_model
          ? `${compactHardwareLabel(snap.cpu_model, tight)}${snap.cpu_cores ? ` (${snap.cpu_cores}C)` : ""}`
          : `${Math.round(snap.cpu_percent || 0)}%`,
        color: "#34d399",
      };
    case "gpu":
      return snap.gpu_model
        ? { k: "GPU", v: compactHardwareLabel(snap.gpu_model, tight), color: "#a3e635" }
        : null;
    case "mem":
      return {
        k: "MEM",
        v: `${(snap.ram_used_gb || 0).toFixed(1)} / ${Math.round(snap.ram_total_gb || 0)} GB`,
        color: "#a78bfa",
      };
    case "disk":
      return snap.disk_total_gb > 0
        ? {
            k: "DISK",
            v: `${Math.round(snap.disk_used_gb || 0)} / ${Math.round(snap.disk_total_gb)} GB`,
            color: "#94a3b8",
          }
        : null;
    case "swap":
      return snap.swap_total_gb > 0
        ? {
            k: "SWAP",
            v: `${(snap.swap_used_gb || 0).toFixed(1)} / ${Math.round(snap.swap_total_gb)} GB`,
            color: "#f59e0b",
          }
        : null;
    case "ip":
      return snap.local_ip ? { k: "IP", v: snap.local_ip, color: "#38bdf8" } : null;
    case "uptime":
      return snap.uptime_sec != null
        ? { k: "UP", v: formatCompactUptime(snap.uptime_sec), color: "#38bdf8" }
        : null;
    case "battery":
      return snap.battery_pct != null
        ? {
            k: "BAT",
            v: `${Math.round(snap.battery_pct)}%${snap.battery_charging ? " · AC" : ""}`,
            color: "#34d399",
          }
        : null;
    case "load":
      return snap.load_1 != null
        ? { k: "LOAD", v: Number(snap.load_1).toFixed(2), color: "#34d399" }
        : { k: "CPU", v: `${Math.round(snap.cpu_percent || 0)}%`, color: "#34d399" };
    case "resolution":
      return snap.resolution ? { k: "RES", v: snap.resolution, color: "#38bdf8" } : null;
    default:
      return null;
  }
}

function computeMoonPhase(date = new Date()) {
  const synodic = 29.53058867;
  const knownNewMoon = Date.UTC(2000, 0, 6, 18, 14, 0);
  const days = (date.getTime() - knownNewMoon) / 86400000;
  const age = ((days % synodic) + synodic) % synodic;
  const phase = age / synodic;
  const illum = Math.round(((1 - Math.cos(2 * Math.PI * phase)) / 2) * 100);
  const idx = Math.floor((phase * 8 + 0.5) % 8);
  const phases = [
    { zh: "新月", en: "New Moon" },
    { zh: "蛾眉月", en: "Waxing Crescent" },
    { zh: "上弦月", en: "First Quarter" },
    { zh: "盈凸月", en: "Waxing Gibbous" },
    { zh: "满月", en: "Full Moon" },
    { zh: "亏凸月", en: "Waning Gibbous" },
    { zh: "下弦月", en: "Last Quarter" },
    { zh: "残月", en: "Waning Crescent" },
  ];
  return { ...phases[idx], phase, illum };
}

function parseWeatherHHMM(raw) {
  const parts = String(raw || "").split(":");
  if (parts.length < 2) return null;
  const h = Number.parseInt(parts[0].trim(), 10);
  const m = Number.parseInt(parts[1].trim(), 10);
  if (Number.isNaN(h) || Number.isNaN(m)) return null;
  return h * 60 + m;
}

function computeSolarCycle(sunrise, sunset) {
  const sr = parseWeatherHHMM(sunrise) ?? 390;
  const ss = parseWeatherHHMM(sunset) ?? 1080;
  if (ss <= sr) return { u24: 0.58, nextIsSunrise: false };
  const now = new Date();
  const nowMin = now.getHours() * 60 + now.getMinutes();
  if (nowMin >= sr && nowMin <= ss) {
    return { u24: 0.25 + ((nowMin - sr) / (ss - sr)) * 0.5, nextIsSunrise: false };
  }
  if (nowMin < sr) {
    return { u24: (nowMin / Math.max(sr, 1)) * 0.25, nextIsSunrise: true };
  }
  return { u24: 0.75 + ((nowMin - ss) / Math.max(1440 - ss, 1)) * 0.25, nextIsSunrise: true };
}

function renderWeatherMicroSVG(kind, size = 10) {
  if (kind === "loc_pin") {
    return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M21 3 3 10.5l7.2 2.7L13 20.5 21 3Z"/></svg>`;
  }
  if (kind === "wind") {
    return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M9.6 4.6A2 2 0 1 1 11 8H3m9.6 11.4A2 2 0 1 0 14 16H3m14.7-8.4A2.5 2.5 0 1 1 19.5 12H3"/></svg>`;
  }
  const up = kind === "sunrise";
  return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 ${up ? "3v6m-3-3 3-3 3 3" : "9V3m-3 3 3 3 3-3"}"/><path d="M5 18a7 7 0 0 1 14 0"/><path d="M2 18h20"/></svg>`;
}

function renderMoonDiscSVG(phase = 0.37, size = 24) {
  const light = getThemeDef(currentPreviewTheme).mode === "light";
  const lit = light ? "#6366f1" : "#f8e7b5";
  const dark = light ? "rgba(15, 23, 42, 0.14)" : "rgba(148, 163, 184, 0.2)";
  const rim = light ? "rgba(79, 70, 229, 0.38)" : "rgba(248, 231, 181, 0.44)";
  const r = 10;
  const cx = 12;
  const cy = 12;
  const norm = ((phase % 1) + 1) % 1;
  const waxing = norm <= 0.5;
  const k = Math.cos(norm * Math.PI * 2);
  const rx = Math.abs(k) * r;
  let litPath = "";
  if (norm < 0.02 || norm > 0.98) {
    litPath = "";
  } else if (Math.abs(norm - 0.5) < 0.02) {
    litPath = `<circle cx="${cx}" cy="${cy}" r="${r}" fill="${lit}"/>`;
  } else if (waxing) {
    const termSweep = k > 0 ? 0 : 1;
    litPath = `<path d="M ${cx} ${cy - r} A ${r} ${r} 0 0 1 ${cx} ${cy + r} A ${rx.toFixed(2)} ${r} 0 0 ${termSweep} ${cx} ${cy - r} Z" fill="${lit}"/>`;
  } else {
    const termSweep = k > 0 ? 1 : 0;
    litPath = `<path d="M ${cx} ${cy - r} A ${r} ${r} 0 0 0 ${cx} ${cy + r} A ${rx.toFixed(2)} ${r} 0 0 ${termSweep} ${cx} ${cy - r} Z" fill="${lit}"/>`;
  }
  return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" aria-hidden="true"><circle cx="${cx}" cy="${cy}" r="${r}" fill="${dark}" stroke="${rim}" stroke-width="1"/>${litPath}</svg>`;
}

function buildForecastCurveSVG(temps) {
  if (!temps || temps.length < 2) return "";
  const W = 240;
  const H = 20;
  const padX = W / (temps.length * 2);
  const padY = 4;
  const minT = Math.min(...temps);
  const maxT = Math.max(...temps);
  const span = Math.max(maxT - minT, 1);
  const step = (W - padX * 2) / Math.max(temps.length - 1, 1);
  const pts = temps.map((val, i) => ({
    x: padX + i * step,
    y: H - padY - ((val - minT) / span) * (H - padY * 2),
  }));
  let d = `M${pts[0].x.toFixed(1)},${pts[0].y.toFixed(1)}`;
  for (let i = 1; i < pts.length; i += 1) {
    const p0 = pts[i - 1];
    const p1 = pts[i];
    const mx = ((p0.x + p1.x) / 2).toFixed(1);
    d += ` C${mx},${p0.y.toFixed(1)} ${mx},${p1.y.toFixed(1)} ${p1.x.toFixed(1)},${p1.y.toFixed(1)}`;
  }
  sparkGradSeq += 1;
  const gradId = `fcg${sparkGradSeq}`;
  const light = getThemeDef(currentPreviewTheme).mode === "light";
  const c1 = light ? "#0284c7" : "#7dd3fc";
  const c2 = light ? "#d97706" : "#fbbf24";
  const dots = pts
    .map((p, i) =>
      i === 0
        ? `<circle cx="${p.x.toFixed(1)}" cy="${p.y.toFixed(1)}" r="4.2" fill="${c1}" fill-opacity="0.26"/><circle cx="${p.x.toFixed(1)}" cy="${p.y.toFixed(1)}" r="2.3" fill="${c1}"/>`
        : `<circle cx="${p.x.toFixed(1)}" cy="${p.y.toFixed(1)}" r="1.8" fill="${c1}" fill-opacity="0.85"/>`,
    )
    .join("");
  return `<svg class="lx04-wx-fc-curve" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none"><defs><linearGradient id="${gradId}" x1="0" y1="0" x2="1" y2="0"><stop offset="0%" stop-color="${c1}"/><stop offset="55%" stop-color="${c2}"/><stop offset="100%" stop-color="${c1}"/></linearGradient></defs><path d="${d}" fill="none" stroke="url(#${gradId})" stroke-width="1.8" stroke-linecap="round" vector-effect="non-scaling-stroke"/>${dots}</svg>`;
}

function buildSinusoidSunSVG(u24 = 0.62) {
  const W = 220;
  const H = 44;
  const horY = 27;
  const amp = 16;
  const pts = [];
  for (let i = 0; i <= 48; i += 1) {
    const u = i / 48;
    const x = 6 + u * (W - 12);
    const y = horY - -Math.cos(u * Math.PI * 2) * amp;
    pts.push(`${i === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`);
  }
  const fullPath = pts.join(" ");
  const clamped = Math.max(0, Math.min(1, u24));
  const sx = 6 + clamped * (W - 12);
  const sy = horY - -Math.cos(clamped * Math.PI * 2) * amp;
  const isAbove = sy <= horY;

  sparkGradSeq += 1;
  const idFill = `sunW${sparkGradSeq}`;
  const idClip = `sunC${sparkGradSeq}`;
  const light = getThemeDef(currentPreviewTheme).mode === "light";
  const warm = light ? "#d97706" : "#fbbf24";
  const nightCol = light ? "rgba(71, 85, 105, 0.42)" : "rgba(148, 163, 184, 0.42)";
  const horCol = light ? "rgba(15, 23, 42, 0.2)" : "rgba(226, 232, 240, 0.24)";
  return `<svg class="lx04-sun-svg" viewBox="0 0 ${W} ${H}"><defs><linearGradient id="${idFill}" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="${warm}" stop-opacity="0.32"/><stop offset="100%" stop-color="${warm}" stop-opacity="0"/></linearGradient><clipPath id="${idClip}"><rect x="0" y="0" width="${W}" height="${horY}"/></clipPath></defs><path d="${fullPath}" fill="none" stroke="${nightCol}" stroke-width="1.8" stroke-linecap="round"/><g clip-path="url(#${idClip})"><path d="${fullPath} L${W - 6},${horY} L6,${horY} Z" fill="url(#${idFill})"/><path d="${fullPath}" fill="none" stroke="${warm}" stroke-width="2.2" stroke-linecap="round"/></g><line x1="2" y1="${horY}" x2="${W - 2}" y2="${horY}" stroke="${horCol}" stroke-width="1" stroke-dasharray="3 3"/><circle cx="${sx.toFixed(1)}" cy="${sy.toFixed(1)}" r="7.5" fill="${isAbove ? warm : nightCol}" fill-opacity="0.26"/><circle cx="${sx.toFixed(1)}" cy="${sy.toFixed(1)}" r="3.8" fill="${isAbove ? warm : "#cbd5e1"}" stroke="#ffffff" stroke-width="1.2"/></svg>`;
}

function localizeWeatherCondition(raw, icon) {
  const s = String(raw || "").trim();
  if (!s || getLang() !== "zh") return s;
  switch (s.toLowerCase()) {
    case "clear":
      return icon === "moon" ? "晴夜" : "晴朗";
    case "partly cloudy":
      return "多云";
    case "cloudy":
    case "overcast":
      return "阴天";
    case "fog":
      return "有雾";
    case "drizzle":
      return "细雨";
    case "rain":
    case "light rain":
    case "heavy rain":
      return "降雨";
    case "snow":
    case "light snow":
    case "heavy snow":
      return "降雪";
    case "storm":
    case "thunderstorm":
      return "雷暴";
    default:
      return s;
  }
}

function localizeAqiLabel(raw, compact = false) {
  const s = String(raw || "").trim();
  if (!s || getLang() !== "zh") return s;
  switch (s.toLowerCase()) {
    case "good":
      return "优";
    case "moderate":
    case "fair":
      return "良";
    case "sensitive":
    case "poor":
      return compact ? "轻度" : "轻度污染";
    case "unhealthy":
      return compact ? "中度" : "中度污染";
    case "very unhealthy":
    case "very poor":
      return compact ? "重度" : "重度污染";
    case "hazardous":
      return compact ? "严重" : "严重污染";
    default:
      return s;
  }
}

function weatherAtmoClass(mode, icon) {
  if (mode === "sun_moon") return "lx04-wx-atmo-dusk";
  const k = String(icon || "").toLowerCase();
  if (k === "sun" || k === "partly_cloudy") return "lx04-wx-atmo-sun";
  if (k === "rain" || k === "storm") return "lx04-wx-atmo-rain";
  if (k === "moon") return "lx04-wx-atmo-moon";
  if (k === "snow") return "lx04-wx-atmo-snow";
  return "lx04-wx-atmo-cloud";
}

export function renderSystemIconSVG(iconOrTarget, size = 18) {
  const key = String(iconOrTarget || "").replace(/^sys:/, "");
  const common = `width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`;
  switch (key) {
    case "lock_screen":
      return `<svg ${common}><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/></svg>`;
    case "display_off":
      return `<svg ${common}><path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/></svg>`;
    case "mute_toggle":
      return `<svg ${common}><path d="M11 5L6 9H3v6h3l5 4V5z"/><line x1="22" y1="9" x2="16" y2="15"/><line x1="16" y1="9" x2="22" y2="15"/></svg>`;
    case "volume_up":
      return `<svg ${common}><path d="M11 5L6 9H3v6h3l5 4V5z"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/><path d="M19 5a9 9 0 0 1 0 14"/></svg>`;
    case "volume_down":
      return `<svg ${common}><path d="M11 5L6 9H3v6h3l5 4V5z"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/></svg>`;
    case "media_play_pause":
      return `<svg ${common}><polygon points="4 6 12 12 4 18 4 6"/><line x1="16" y1="6" x2="16" y2="18"/><line x1="20" y1="6" x2="20" y2="18"/></svg>`;
    case "screenshot":
      return `<svg ${common}><path d="M4 8V5a1 1 0 0 1 1-1h3"/><path d="M20 8V5a1 1 0 0 0-1-1h-3"/><path d="M4 16v3a1 1 0 0 0 1 1h3"/><path d="M20 16v3a1 1 0 0 1-1 1h-3"/><circle cx="12" cy="12" r="3"/></svg>`;
    case "kind_url":
      return `<svg ${common}><circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8"/><path d="M12 3a13 13 0 0 1 0 18M12 3a13 13 0 0 0 0 18"/></svg>`;
    case "kind_folder":
      return `<svg ${common}><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`;
    case "kind_command":
      return `<svg ${common}><polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/></svg>`;
    case "kind_hotkey":
      return `<svg ${common}><rect x="2.5" y="5.5" width="19" height="13" rx="2.5"/><path d="M6.5 9.5h1M10.5 9.5h1M14.5 9.5h1M17.5 9.5h0.5M6.5 13h1M10.5 13h1M14.5 13h1M8 16h8"/></svg>`;
    default:
      return `<svg ${common}><circle cx="12" cy="12" r="8"/></svg>`;
  }
}

function renderBatterySVG(charging, size = 13) {
  return charging
    ? `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2.5" y="7" width="16.5" height="10" rx="2.2"/><path d="M21 10.5v3"/><path d="M11.6 8.6 8.8 12.2h2.4l-.8 3.2 2.8-3.6h-2.4l.8-3.2Z" fill="currentColor" stroke="none"/></svg>`
    : `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2.5" y="7" width="16.5" height="10" rx="2.2"/><path d="M21 10.5v3"/><rect x="5" y="9.4" width="9.5" height="5.2" rx="1" fill="currentColor" stroke="none"/></svg>`;
}

function renderMediaIconSVG(kind, size = 12) {
  const base = `width="${size}" height="${size}" viewBox="0 0 24 24" fill="currentColor" stroke="none" aria-hidden="true"`;
  switch (kind) {
    case "prev":
      return `<svg ${base}><rect x="4.5" y="5.5" width="2.4" height="13" rx="1"/><path d="M18.5 6.4c0-.8-.9-1.3-1.6-.8l-8.4 5.6a1 1 0 0 0 0 1.6l8.4 5.6c.7.5 1.6 0 1.6-.8V6.4Z"/></svg>`;
    case "next":
      return `<svg ${base}><rect x="17.1" y="5.5" width="2.4" height="13" rx="1"/><path d="M5.5 6.4c0-.8.9-1.3 1.6-.8l8.4 5.6a1 1 0 0 1 0 1.6l-8.4 5.6c-.7.5-1.6 0-1.6-.8V6.4Z"/></svg>`;
    case "pause":
      return `<svg ${base}><rect x="6" y="5" width="4.2" height="14" rx="1.4"/><rect x="13.8" y="5" width="4.2" height="14" rx="1.4"/></svg>`;
    case "play":
      return `<svg ${base}><path d="M7.5 5.6c0-.9 1-1.4 1.7-.9l9.7 6.4a1.1 1.1 0 0 1 0 1.8l-9.7 6.4c-.7.5-1.7 0-1.7-.9V5.6Z"/></svg>`;
    case "reset":
      return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/></svg>`;
    case "photo":
      return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4.5" width="18" height="15" rx="2.5"/><circle cx="8.5" cy="9.5" r="1.5" fill="currentColor" stroke="none"/><path d="m21 15.5-4.8-4.5-6.2 6.2-2.6-2.4L3 18.5"/></svg>`;
    default:
      return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 18V6l11-2v12"/><circle cx="6.5" cy="18" r="2.5" fill="currentColor" fill-opacity="0.2"/><circle cx="17.5" cy="16" r="2.5" fill="currentColor" fill-opacity="0.2"/></svg>`;
  }
}

export function renderWeatherIconSVG(icon, size = 18) {
  const isLight = getThemeDef(currentPreviewTheme).mode === "light";
  const sunCol = isLight ? "#d97706" : "#fbbf24";
  const moonCol = isLight ? "#4f46e5" : "#93c5fd";
  const cloudCol = isLight ? "#475569" : "#cbd5e1";
  const rainCol = isLight ? "#0284c7" : "#38bdf8";
  const snowCol = isLight ? "#0284c7" : "#bae6fd";
  const fogCol = isLight ? "#64748b" : "#94a3b8";
  const stormCol = isLight ? "#d97706" : "#fbbf24";
  const common = `width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"`;
  switch (icon) {
    case "sun":
      return `<svg ${common} style="color:${sunCol}"><circle cx="12" cy="12" r="4.2" fill="currentColor" fill-opacity="0.22"/><path d="M12 2.4v2.1m0 15v2.1M4.93 4.93l1.48 1.48m11.18 11.18 1.48 1.48M2.4 12h2.1m15 0h2.1M4.93 19.07l1.48-1.48m11.18-11.18 1.48-1.48"/></svg>`;
    case "moon":
      return `<svg ${common} style="color:${moonCol}"><path d="M20.5 13.2A8.5 8.5 0 1 1 10.8 3.5a6.8 6.8 0 0 0 9.7 9.7Z" fill="currentColor" fill-opacity="0.2"/><circle cx="18.2" cy="6.2" r="1" fill="currentColor" stroke="none"/></svg>`;
    case "partly_cloudy":
      return `<svg ${common} style="color:${cloudCol}"><path d="M15.5 3.4v1.4m4.2 1.2-1 1M20.8 10h-1.4" stroke="${sunCol}"/><circle cx="15.5" cy="9.2" r="3" stroke="${sunCol}" fill="${sunCol}" fill-opacity="0.22"/><path d="M6.8 18.5h10.2a3.3 3.3 0 0 0 .5-6.56 4.8 4.8 0 0 0-9.15-.6A3.2 3.2 0 0 0 6.8 18.5Z" fill="currentColor" fill-opacity="0.16"/></svg>`;
    case "fog":
      return `<svg ${common} style="color:${fogCol}"><path d="M6.5 13h11a3 3 0 0 0 .4-5.96 4.4 4.4 0 0 0-8.4-.55A2.9 2.9 0 0 0 6.5 13Z" fill="currentColor" fill-opacity="0.14"/><path d="M4.5 16.5h15M6.5 20h11"/></svg>`;
    case "rain":
      return `<svg ${common} style="color:${cloudCol}"><path d="M6.5 14h11a3.2 3.2 0 0 0 .45-6.36 4.6 4.6 0 0 0-8.8-.6A3.1 3.1 0 0 0 6.5 14Z" fill="currentColor" fill-opacity="0.16"/><path d="M8.5 17.2 7.2 20.4m5.3-3.2-1.3 3.2m5.3-3.2-1.3 3.2" stroke="${rainCol}"/></svg>`;
    case "snow":
      return `<svg ${common} style="color:${cloudCol}"><path d="M6.5 13.6h11a3.2 3.2 0 0 0 .45-6.36 4.6 4.6 0 0 0-8.8-.6 3.1 3.1 0 0 0-2.65 6.96Z" fill="currentColor" fill-opacity="0.16"/><circle cx="8.5" cy="17.8" r="1.15" fill="${snowCol}" stroke="none"/><circle cx="12.2" cy="19.6" r="1.15" fill="${snowCol}" stroke="none"/><circle cx="15.8" cy="17.8" r="1.15" fill="${snowCol}" stroke="none"/></svg>`;
    case "storm":
      return `<svg ${common} style="color:${cloudCol}"><path d="M6.5 13.5h11a3.2 3.2 0 0 0 .45-6.36 4.6 4.6 0 0 0-8.8-.6A3.1 3.1 0 0 0 6.5 13.5Z" fill="currentColor" fill-opacity="0.16"/><polygon points="13.2 13.2 9.4 18.2 12.1 18.2 11 22.2 15.2 16.6 12.4 16.6 13.2 13.2" fill="${stormCol}" stroke="none"/></svg>`;
    default:
      return `<svg ${common} style="color:${cloudCol}"><path d="M6.5 17.5h11a3.5 3.5 0 0 0 .5-6.96 5 5 0 0 0-9.5-.54 3.4 3.4 0 0 0-2 7.5Z" fill="currentColor" fill-opacity="0.16"/></svg>`;
  }
}

function renderClockTimeHTML(showSeconds = false, hero = false) {
  const d = new Date();
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  const ss = String(d.getSeconds()).padStart(2, "0");
  if (!hero) {
    return showSeconds ? `${hh}:${mm}:${ss}` : `${hh}:${mm}`;
  }
  return `${hh}<span class="lx04-clock-colon">:</span>${mm}${showSeconds ? `<sup class="lx04-clock-sec">${ss}</sup>` : ""}`;
}

function dateNowFormatted() {
  const d = new Date();
  const locale = getLang() === "zh" ? "zh-CN" : "en-US";
  try {
    return new Intl.DateTimeFormat(locale, {
      month: "short",
      day: "numeric",
      weekday: "short",
    }).format(d);
  } catch {
    return `${d.getMonth() + 1}/${d.getDate()}`;
  }
}

function formatRateCompact(bytesPerSec) {
  const v = Number(bytesPerSec) || 0;
  if (v >= 1024 ** 3) return `${(v / 1024 ** 3).toFixed(1)}G`;
  if (v >= 1024 ** 2) return `${(v / 1024 ** 2).toFixed(1)}M`;
  if (v >= 1024) return `${Math.round(v / 1024)}K`;
  return "0K";
}

function formatCompactUptime(sec) {
  if (sec == null) return "—";
  const s = Math.max(0, Math.floor(sec));
  const days = Math.floor(s / 86400);
  const hours = Math.floor((s % 86400) / 3600);
  const mins = Math.floor((s % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${mins}m`;
  return `${Math.max(mins, 1)}m`;
}

function synthesizeQuadTile(metric, snap, thresholds) {
  switch (metric) {
    case "cpu": {
      if (!snap) return { label: "CPU", value: "—", level: "ok" };
      const pct = Math.round(snap.cpu_percent || 0);
      return { label: "CPU", value: `${pct}%`, level: levelFor(pct, thresholds?.cpu) };
    }
    case "gpu": {
      if (snap?.gpu_percent == null) return { label: "GPU", value: "—", level: "ok" };
      const pct = Math.round(snap.gpu_percent);
      return { label: "GPU", value: `${pct}%`, level: levelFor(pct, thresholds?.gpu) };
    }
    case "ram": {
      if (!snap) return { label: "RAM", value: "—", level: "ok" };
      const pct = Math.round(snap.ram_percent || 0);
      return { label: "RAM", value: `${pct}%`, level: levelFor(pct, thresholds?.ram) };
    }
    case "net":
      return {
        label: "NET",
        value: snap ? `↓${formatRateCompact(snap.net_rx_bytes_ps)}` : "—",
        level: "ok",
      };
    case "disk": {
      if (snap?.disk_percent == null) return { label: "DISK", value: "—", level: "ok" };
      const pct = Math.round(snap.disk_percent);
      return { label: "DISK", value: `${pct}%`, level: levelFor(pct, thresholds?.ram) };
    }
    case "battery": {
      if (snap?.battery_pct == null) return { label: "BAT", value: "—", level: "ok" };
      const pct = Math.round(snap.battery_pct);
      const lvl = snap.battery_charging ? "ok" : pct <= 15 ? "crit" : pct <= 30 ? "warn" : "ok";
      return { label: "BAT", value: `${pct}%`, level: lvl };
    }
    case "uptime":
      return { label: "UP", value: formatCompactUptime(snap?.uptime_sec), level: "ok" };
    default:
      return { label: String(metric || "").toUpperCase(), value: "—", level: "ok" };
  }
}

function resolveActionMeta(actionId, savedActions, sysPresets) {
  const saved = (savedActions || []).find((a) => a.id === actionId);
  if (saved) return saved;
  if (String(actionId || "").startsWith("sys:")) {
    const target = actionId.slice(4);
    const preset = (sysPresets || []).find((p) => p.target === target);
    const label =
      getLang() === "zh"
        ? preset?.label_zh || t(`sys.${target}`)
        : preset?.label || t(`sys.${target}`);
    return {
      id: actionId,
      label,
      icon: actionId,
      color: preset?.color || "#38bdf8",
    };
  }
  return null;
}

function renderPairValueHTML(raw) {
  const s = String(raw ?? "").trim();
  const sp = s.indexOf(" ");
  if (sp <= 0 || sp >= s.length - 1) {
    return `<span class="lx04-pair-num">${escapeHTML(s)}</span>`;
  }
  return `<span class="lx04-pair-num">${escapeHTML(s.slice(0, sp))}</span><span class="lx04-pair-unit">${escapeHTML(s.slice(sp + 1))}</span>`;
}

function renderMetricWidgetInner(w, wide) {
  if (w.kind === "text") {
    return `
      <div class="lx04-head">
        <span>${escapeHTML(w.label || "")}</span>
        <span class="lx04-sub">${escapeHTML(w.sub || "")}</span>
      </div>
      <div class="lx04-text-body">${escapeHTML(w.body || "—")}</div>`;
  }
  if (w.kind === "storage_ram") {
    const bars = Array.isArray(w.bars) ? w.bars : [];
    const memBars = bars.filter((b) => b.group !== "disk");
    const diskBars = bars.filter((b) => b.group === "disk");
    const renderBar = (b) => {
      const pct = Math.max(0, Math.min(100, Math.round((b.progress ?? 0) * 100)));
      const fill = barColorFor(b);
      return `
        <div class="lx04-sr-item">
          <div class="lx04-sr-row">
            <span class="lx04-sr-lbl">${escapeHTML(b.label)}${b.tag ? `<span class="lx04-sr-tag">${escapeHTML(b.tag)}</span>` : ""}</span>
            <span class="lx04-sr-val mono ${escapeHTML(b.level || "")}">${escapeHTML(b.value)}</span>
          </div>
          <div class="lx04-bar" style="margin-top:3px"><div class="lx04-bar-fill" style="width:${pct}%;--bar-color:${escapeHTML(fill)}"></div></div>
        </div>`;
    };
    return `
      <div class="lx04-head">
        <span>${escapeHTML(w.label || "RAM & DISK")}</span>
        ${w.meta ? `<span class="lx04-meta-pill mono" style="--pill-accent:${escapeHTML(adaptAccentForTheme(w.color || "#a78bfa", currentPreviewTheme))}">${escapeHTML(w.meta)}</span>` : ""}
      </div>
      <div class="lx04-sr-body">
        <div class="lx04-sr-mem">${memBars.map(renderBar).join("")}</div>
        ${diskBars.length > 0 ? `<div class="lx04-sr-disks" style="--sr-cols:${diskBars.length}">${diskBars.map(renderBar).join("")}</div>` : ""}
      </div>`;
  }
  if (w.kind === "stat_pair") {
    const cA = primaryColorFor(w);
    const cB = adaptAccentForTheme(w.color_b || "#f59e0b", currentPreviewTheme);
    return `
      <div class="lx04-head">
        <span>${escapeHTML(w.label)}</span>
        <span class="lx04-sub">${escapeHTML(w.sub || "")}</span>
      </div>
      <div class="lx04-pair">
        <div class="lx04-pair-tile"><span class="lx04-pair-lbl"><span class="lx04-metric-dot" style="background:${escapeHTML(cA)}"></span><span class="lx04-pair-a" style="color:${escapeHTML(cA)}">${escapeHTML(w.a_label)}</span></span><span class="lx04-pair-val mono">${escapeHTML(w.a_value)}</span></div>
        <div class="lx04-pair-tile"><span class="lx04-pair-lbl"><span class="lx04-metric-dot" style="background:${escapeHTML(cB)}"></span><span class="lx04-pair-b" style="color:${escapeHTML(cB)}">${escapeHTML(w.b_label)}</span></span><span class="lx04-pair-val mono">${escapeHTML(w.b_value)}</span></div>
      </div>`;
  }
  if (w.kind === "ring") {
    const color = barColorFor(w);
    return `
      <div class="lx04-head">
        <span class="lx04-head-title"><span class="lx04-metric-dot" style="background:${escapeHTML(color)}"></span>${escapeHTML(w.label)}</span>
        ${w.meta ? `<span class="lx04-meta-pill" style="--pill-accent:${escapeHTML(adaptAccentForTheme(w.color || "#7dd3fc", currentPreviewTheme))}">${escapeHTML(w.meta)}</span>` : ""}
      </div>
      <div class="lx04-ring-wrap">
        ${buildRingSVG(w.progress, color)}
        <div class="lx04-ring-center">
          <span class="lx04-ring-val ${escapeHTML(w.level || "")}">${escapeHTML(w.value)}</span>
          <span class="lx04-ring-unit">${escapeHTML(w.unit || "")}</span>
        </div>
      </div>
      ${w.badge || w.sub ? `<div class="lx04-ring-sub">${escapeHTML(w.badge || w.sub)}</div>` : ""}`;
  }
  if (w.kind === "sparkline" && w.a_value != null) {
    const cA = primaryColorFor(w);
    const cB = adaptAccentForTheme(w.color_b || "#f59e0b", currentPreviewTheme);
    const spark = buildSparkSVG(w.series, w.series_b, cA, wide, cB);
    return `
      <div class="lx04-head">
        <span class="lx04-head-title"><span class="lx04-metric-dot" style="background:${escapeHTML(cA)}"></span>${escapeHTML(w.label)}</span>
        <span class="lx04-sub">${escapeHTML(w.sub || "")}</span>
      </div>
      <div class="lx04-pair-inline">
        <span class="lx04-pair-cell"><span class="lx04-pair-a" style="color:${escapeHTML(cA)}">${escapeHTML(w.a_label)}</span>${renderPairValueHTML(w.a_value)}</span>
        <span class="lx04-pair-cell"><span class="lx04-pair-b" style="color:${escapeHTML(cB)}">${escapeHTML(w.b_label)}</span>${renderPairValueHTML(w.b_value)}</span>
      </div>
      ${spark}`;
  }
  if (w.kind === "sparkline") {
    const sparkColor = primaryColorFor(w);
    const spark = buildSparkSVG(w.series, w.series_b, sparkColor, true, w.color_b || "#f59e0b");
    const rightHeader = w.meta
      ? `<span class="lx04-meta-pill" style="--pill-accent:${escapeHTML(sparkColor)}">${escapeHTML(w.meta)}</span>`
      : w.sub && !w.badge
        ? `<span class="lx04-sub">${escapeHTML(w.sub)}</span>`
        : "";
    const rightValStack =
      w.badge || (w.meta && w.sub)
        ? `<div class="lx04-val-side">
            ${w.badge ? `<span class="lx04-side-hi mono">${escapeHTML(w.badge)}</span>` : ""}
            ${w.sub ? `<span class="lx04-side-lo mono">${escapeHTML(w.sub)}</span>` : ""}
          </div>`
        : "";
    return `
      <div class="lx04-head">
        <span class="lx04-head-title"><span class="lx04-metric-dot" style="background:${escapeHTML(sparkColor)}"></span>${escapeHTML(w.label)}</span>
        ${rightHeader}
      </div>
      <div class="lx04-val-row">
        <span class="lx04-val ${escapeHTML(w.level || "")}">${escapeHTML(w.value)}</span>
        <span class="lx04-unit">${escapeHTML(w.unit || "")}</span>
        ${rightValStack}
      </div>
      ${spark}`;
  }
  const color = barColorFor(w);
  const pct = Math.max(0, Math.min(100, Math.round((w.progress ?? 0) * 100)));
  const bar =
    w.progress != null
      ? `<div class="lx04-bar"><div class="lx04-bar-fill" style="width:${pct}%;--bar-color:${escapeHTML(color)}"></div></div>`
      : "";
  const rightHeader = w.meta
    ? `<span class="lx04-meta-pill mono" style="--pill-accent:${escapeHTML(color)}">${escapeHTML(w.meta)}</span>`
    : `<span class="lx04-sub">${escapeHTML(w.sub || "")}</span>`;
  return `
    <div class="lx04-head">
      <span class="lx04-head-title"><span class="lx04-metric-dot" style="background:${escapeHTML(color)}"></span>${escapeHTML(w.label)}</span>
      ${rightHeader}
    </div>
    <div class="lx04-val-row">
      <span class="lx04-val ${escapeHTML(w.level || "")}">${escapeHTML(w.value)}</span>
      <span class="lx04-unit">${escapeHTML(w.unit || "")}</span>
      ${w.badge ? `<div class="lx04-val-side"><span class="lx04-badge mono">${escapeHTML(w.badge)}</span></div>` : ""}
    </div>
    ${bar}`;
}

/**
 * Deterministic action_grid (cols, rows, capacity) matching Go config.ActionGridCapacity
 * and Android CanvasActionViews.
 */
export function actionGridCapacity(w, h, density = "auto", gridCols = 0, gridRows = 0) {
  const cw = Math.max(1, Number(w) || 1);
  const ch = Math.max(1, Number(h) || 1);
  let cols = 1;
  let rows = 1;
  if (density === "comfortable") {
    cols = Math.max(1, Math.floor(cw / 3));
    rows = Math.max(1, Math.floor(ch / 2));
  } else if (density === "compact") {
    if (cw >= 10) cols = 5;
    else if (cw >= 8) cols = 4;
    else if (cw >= 6) cols = 3;
    else if (cw >= 4) cols = 2;
    else cols = 1;
    rows = Math.min(ch, 3);
  } else {
    cols = Math.max(1, Math.floor(cw / 3));
    if (ch >= 4) rows = 3;
    else if (ch >= 2) rows = 2;
    else rows = 1;
  }
  const gc = Number(gridCols) || 0;
  const gr = Number(gridRows) || 0;
  if (gc > 0) cols = Math.min(8, Math.max(1, gc));
  if (gr > 0) rows = Math.min(6, Math.max(1, gr));
  return { cols, rows, capacity: cols * rows };
}

/**
 * Minimum (minW, minH) scaled to the active page grid, matching Go config.CardMinSizeForGrid.
 */
export function cardMinSize(cardType, style = "", pageCols = 12, pageRows = 4) {
  let baseW = 3;
  let baseH = 1;
  switch (cardType) {
    case "metric":
      if (style === "storage_ram") {
        baseW = 4;
        baseH = 2;
      } else if (style === "ring") {
        baseW = 3;
        baseH = 2;
      } else if (style === "sparkline") {
        baseW = 4;
        baseH = 1;
      } else {
        baseW = 3;
        baseH = 1;
      }
      break;
    case "stats_quad":
    case "host":
    case "clock":
    case "weather":
    case "pomodoro":
      baseW = 3;
      baseH = 1;
      break;
    case "photo":
      baseW = 3;
      baseH = 2;
      break;
    case "volume":
    case "media":
      baseW = 4;
      baseH = 1;
      break;
    case "notification_center":
      baseW = 4;
      baseH = 2;
      break;
    case "action_tile":
      baseW = 2;
      baseH = 1;
      break;
    default:
      baseW = 3;
      baseH = 1;
      break;
  }
  const pc = Math.max(4, Number(pageCols) || 12);
  const pr = Math.max(2, Number(pageRows) || 4);
  const scaledW = pc < 12 ? Math.round((baseW * pc) / 12) : baseW;
  const minW = Math.min(pc, Math.max(1, scaledW));
  const minH = baseH >= 2 && pr > 2 ? Math.min(baseH, pr) : 1;
  return { minW, minH };
}

function buildOccWithout(cards, cols, rows, ignoreId) {
  const occ = Array.from({ length: rows }, () => Array(cols).fill(false));
  for (const c of cards) {
    if (c.id === ignoreId) continue;
    for (let r = c.y; r < c.y + c.h; r++) {
      for (let col = c.x; col < c.x + c.w; col++) {
        if (r >= 0 && r < rows && col >= 0 && col < cols) occ[r][col] = true;
      }
    }
  }
  return occ;
}

function rectFree(occ, x, y, w, h, cols, rows) {
  if (x < 0 || y < 0 || w < 1 || h < 1 || x + w > cols || y + h > rows) return false;
  for (let r = y; r < y + h; r++) {
    for (let col = x; col < x + w; col++) {
      if (occ[r][col]) return false;
    }
  }
  return true;
}

function trySwapPair(cards, card, other, cols, rows) {
  const occBoth = buildOccWithout(cards, cols, rows, card.id);
  for (let r = other.y; r < other.y + other.h; r++) {
    for (let col = other.x; col < other.x + other.w; col++) {
      if (r >= 0 && r < rows && col >= 0 && col < cols) occBoth[r][col] = false;
    }
  }
  const candidates = [];
  // Adjacent horizontal slide-swap (supports different widths on same row band).
  if (card.y === other.y && card.h === other.h) {
    if (card.x + card.w === other.x) {
      candidates.push({ cardX: card.x + other.w, cardY: card.y, otherX: card.x, otherY: other.y });
    } else if (other.x + other.w === card.x) {
      candidates.push({ cardX: other.x, cardY: card.y, otherX: other.x + card.w, otherY: other.y });
    }
  }
  // Adjacent vertical slide-swap (supports different heights on same column band).
  if (card.x === other.x && card.w === other.w) {
    if (card.y + card.h === other.y) {
      candidates.push({ cardX: card.x, cardY: card.y + other.h, otherX: other.x, otherY: card.y });
    } else if (other.y + other.h === card.y) {
      candidates.push({ cardX: card.x, cardY: other.y, otherX: other.x, otherY: other.y + card.h });
    }
  }
  // Direct origin swap.
  candidates.push({ cardX: other.x, cardY: other.y, otherX: card.x, otherY: card.y });

  for (const cand of candidates) {
    if (!rectFree(occBoth, cand.cardX, cand.cardY, card.w, card.h, cols, rows)) continue;
    const occAfterCard = occBoth.map((row) => row.slice());
    for (let r = cand.cardY; r < cand.cardY + card.h; r++) {
      for (let col = cand.cardX; col < cand.cardX + card.w; col++) {
        occAfterCard[r][col] = true;
      }
    }
    if (rectFree(occAfterCard, cand.otherX, cand.otherY, other.w, other.h, cols, rows)) {
      return { kind: "swap", otherId: other.id, ...cand };
    }
  }
  return null;
}

function resolveDragSnap(cards, occ, card, rawX, rawY, ptrCol, ptrRow, cols, rows) {
  const tx = Math.max(0, Math.min(cols - card.w, rawX));
  const ty = Math.max(0, Math.min(rows - card.h, rawY));

  // 1. Direct collision-free grid snap.
  if (rectFree(occ, tx, ty, card.w, card.h, cols, rows)) {
    return { kind: "move", x: tx, y: ty };
  }

  // 2. Hovering another card -> try direct or adjacent slide-swap.
  const hovered = cards.find(
    (other) =>
      other.id !== card.id &&
      ptrCol >= other.x &&
      ptrCol < other.x + other.w &&
      ptrRow >= other.y &&
      ptrRow < other.y + other.h,
  );
  if (hovered) {
    const swap = trySwapPair(cards, card, hovered, cols, rows);
    if (swap) return swap;
  }

  // 3. Magnetic nearest free slot around obstacles (within 2.5 cells).
  let best = null;
  let bestDist = Infinity;
  for (let y = 0; y <= rows - card.h; y++) {
    for (let x = 0; x <= cols - card.w; x++) {
      if (!rectFree(occ, x, y, card.w, card.h, cols, rows)) continue;
      const d = Math.hypot(x - rawX, y - rawY);
      if (d <= 2.5 && d < bestDist) {
        bestDist = d;
        best = { kind: "move", x, y };
      }
    }
  }
  if (best) return best;

  // 4. Fallback: check any card overlapping target rect for swap.
  for (const other of cards) {
    if (other.id === card.id) continue;
    const overlaps =
      tx < other.x + other.w &&
      tx + card.w > other.x &&
      ty < other.y + other.h &&
      ty + card.h > other.y;
    if (!overlaps) continue;
    const swap = trySwapPair(cards, card, other, cols, rows);
    if (swap) return swap;
  }
  return null;
}

export function computeResizeEnvelope(cards, card, dir, cols = 12, rows = 4) {
  const occ = buildOccWithout(cards, cols, rows, card.id);
  const { minW, minH } = cardMinSize(card.type, card.style, cols, rows);
  let maxW = card.w;
  if (dir === "e" || dir === "se") {
    while (rectFree(occ, card.x, card.y, maxW + 1, card.h, cols, rows)) {
      maxW++;
    }
  }
  let maxH = card.h;
  if (dir === "s" || dir === "se") {
    while (rectFree(occ, card.x, card.y, card.w, maxH + 1, cols, rows)) {
      maxH++;
    }
  }
  return { occ, minW, minH, maxW, maxH };
}

const DEVICE_DIMS = {
  lx04: { w: 533, h: 320 },
  phone: { w: 680, h: 340 },
  phone_portrait: { w: 360, h: 640 },
  tablet: { w: 840, h: 525 },
};

function applyStageScale(container, dims, isPortrait) {
  const wrap = container.querySelector(".cv-scale-wrap");
  const bezel = container.querySelector(".lx04-bezel.exact-dp");
  if (!wrap || !bezel) return;

  const update = () => {
    const outerW = dims.w + 22;
    const outerH = dims.h + 22;
    const availW = Math.max(260, container.clientWidth - 8);
    const maxH = isPortrait
      ? Math.max(420, Math.min(620, window.innerHeight - 250))
      : Math.max(320, Math.min(520, window.innerHeight - 260));
    const maxScale = isPortrait ? 1.0 : 1.2;
    const scale = Math.max(0.35, Math.min(maxScale, availW / outerW, maxH / outerH));
    bezel.style.transform = `scale(${scale.toFixed(4)})`;
    wrap.style.width = `${Math.round(outerW * scale)}px`;
    wrap.style.height = `${Math.round(outerH * scale)}px`;
  };

  update();
  if (container._stageRO) {
    container._stageRO.disconnect();
    container._stageRO = null;
  }
  if (typeof ResizeObserver !== "undefined") {
    const ro = new ResizeObserver(update);
    ro.observe(container);
    container._stageRO = ro;
  }
}

function renderActionIconHTML(action, px, overrideColor = "") {
  if (!action) return "";
  if (String(action.icon || "").startsWith("sys:")) {
    const wellCol = adaptAccentForTheme(
      overrideColor || action.color || "#38bdf8",
      currentPreviewTheme,
    );
    const svgPx = Math.max(12, Math.round(px * 0.56));
    return `<span class="lx04-ico-well" style="--well-accent:${escapeHTML(wellCol)};width:${px}px;height:${px}px">${renderSystemIconSVG(action.icon, svgPx)}</span>`;
  }
  if (action.icon) {
    return `<img src="/api/console/icons/${encodeURIComponent(action.icon)}.png" alt="" />`;
  }
  return escapeHTML((action.label || "?").trim().slice(0, 2).toUpperCase());
}

function renderCanvasCardInner(c, ctx) {
  const {
    hostName,
    os,
    actions,
    systemActions,
    snap,
    hist,
    audio,
    weather,
    pushItems,
    thresholds,
  } = ctx;
  const pageCols = Math.max(1, ctx.cols || 12);
  const pageRows = Math.max(1, ctx.rows || 4);
  const widthFrac = c.w / pageCols;
  const heightFrac = c.h / pageRows;
  const accent = (c.color || "").trim();
  const isNarrow = widthFrac <= 0.34;
  const isWide = widthFrac >= 0.5;
  const isTall = heightFrac >= 0.7;
  const isHero = widthFrac >= 0.72 && heightFrac >= 0.7;
  const isShort = heightFrac <= 0.3;
  const w12 = Math.max(1, Math.min(12, Math.round((c.w * 12) / pageCols)));
  const h4 = Math.max(1, Math.min(4, Math.round((c.h * 4) / pageRows)));

  if (c.type === "clock") {
    const wInfo = c.show_weather ? weather : null;
    if (isShort) {
      const wxChip = wInfo
        ? `<span class="lx04-clock-wx compact">${renderWeatherIconSVG(wInfo.icon, 15)}<span class="lx04-clock-wx-temp mono">${Math.round(wInfo.temp)}°</span></span>`
        : "";
      return {
        extraCls: "compact-row",
        html: `
          <div class="lx04-clock-strip">
            <div class="lx04-bento-clock-time mono" style="font-size:${isNarrow ? 22 : 28}px;${accent ? `color:${escapeHTML(accent)}` : ""}">${renderClockTimeHTML(Boolean(c.show_seconds), true)}</div>
            <div class="lx04-clock-strip-meta">
              <div class="lx04-bento-clock-date" style="font-size:10.5px">${escapeHTML(dateNowFormatted())}</div>
              ${wxChip}
            </div>
          </div>`,
      };
    }
    const isHeroFull = widthFrac >= 0.75 && isTall;
    const isBalancedSplit = Boolean(wInfo) && !isNarrow && !isHeroFull;
    const timePx = isHeroFull
      ? 60
      : isWide && isTall
        ? 46
        : isBalancedSplit
          ? 38
          : isWide
            ? 36
            : 24;
    const datePx = isHeroFull ? 14 : isNarrow ? 10 : 11.5;

    let hostBarHTML = "";
    if (c.show_host_bar && snap) {
      const up = formatCompactUptime(snap.uptime_sec);
      const okCol = adaptAccentForTheme("#34d399", currentPreviewTheme);
      const ramCol = adaptAccentForTheme("#a78bfa", currentPreviewTheme);
      const bat =
        snap.battery_pct != null
          ? `<span class="lx04-clock-bat">${renderBatterySVG(Boolean(snap.battery_charging), 11)}<b>${Math.round(snap.battery_pct)}%</b></span>`
          : "";
      hostBarHTML = `
        <div class="lx04-clock-hostbar mono ${isHeroFull ? "hero-pill" : ""}">
          <span>UP <b>${escapeHTML(up)}</b></span>
          ${bat}
          <span style="color:${okCol}">CPU <b>${Math.round(snap.cpu_percent || 0)}%</b></span>
          <span style="color:${ramCol}">RAM <b>${Math.round(snap.ram_percent || 0)}%</b></span>
        </div>`;
    }

    if (isBalancedSplit) {
      const condCity = [localizeWeatherCondition(wInfo.condition, wInfo.icon), wInfo.city]
        .filter(Boolean)
        .join(" · ");
      const rangeFeels = `${getLang() === "zh" ? "体感" : "Feels"} ${Math.round(wInfo.feels_like)}° · ↑${Math.round(wInfo.hi)}° ↓${Math.round(wInfo.lo)}°`;
      const aqiCol = adaptAccentForTheme(
        wInfo.aqi <= 50 ? "#34d399" : wInfo.aqi <= 100 ? "#f5b041" : "#f06565",
        currentPreviewTheme,
      );
      const aqiShort = localizeAqiLabel(wInfo.aqi_label, true);
      return {
        extraCls: "",
        html: `
          <div class="lx04-bento-clock balanced ${c.borderless ? "hero" : ""}">
            <div class="lx04-clock-bal-top">
              <div class="lx04-clock-bal-left">
                <div class="lx04-bento-clock-time mono" style="font-size:${timePx}px;${accent ? `color:${escapeHTML(accent)}` : ""}">${renderClockTimeHTML(Boolean(c.show_seconds), true)}</div>
                <div class="lx04-bento-clock-date" style="font-size:${datePx}px">${escapeHTML(dateNowFormatted())}</div>
              </div>
              <div class="lx04-clock-bal-right">
                <div class="lx04-clock-bal-wxrow">
                  ${renderWeatherIconSVG(wInfo.icon, 24)}
                  <span class="lx04-clock-bal-deg mono">${Math.round(wInfo.temp)}°</span>
                </div>
                <div class="lx04-clock-bal-cond">${escapeHTML(condCity || "Weather")}</div>
              </div>
            </div>
            <div class="lx04-clock-bal-bot">
              <span class="lx04-clock-wx-bot mono">${escapeHTML(rangeFeels)}</span>
              ${wInfo.aqi > 0 ? `<span class="lx04-meta-pill mono" style="--pill-accent:${aqiCol}">AQI ${wInfo.aqi}${aqiShort ? ` ${escapeHTML(aqiShort)}` : ""}</span>` : ""}
            </div>
            ${hostBarHTML}
          </div>`,
      };
    }

    let weatherHTML = "";
    if (wInfo) {
      const condCity = [localizeWeatherCondition(wInfo.condition, wInfo.icon), wInfo.city]
        .filter(Boolean)
        .join(" · ");
      const rangeFeels = `↑${Math.round(wInfo.hi)}° ↓${Math.round(wInfo.lo)}° · ${getLang() === "zh" ? "体感" : "Feels"} ${Math.round(wInfo.feels_like)}°`;
      const aqiCol = adaptAccentForTheme(
        wInfo.aqi <= 50 ? "#34d399" : wInfo.aqi <= 100 ? "#f5b041" : "#f06565",
        currentPreviewTheme,
      );
      if (isNarrow) {
        weatherHTML = `<div class="lx04-clock-wx compact">${renderWeatherIconSVG(wInfo.icon, 16)}<span class="lx04-clock-wx-temp mono">${Math.round(wInfo.temp)}°</span></div>`;
      } else {
        weatherHTML = `
          <div class="lx04-clock-wx-fused">
            ${renderWeatherIconSVG(wInfo.icon, isHeroFull ? 28 : 22)}
            <span class="lx04-clock-wx-deg mono">${Math.round(wInfo.temp)}°</span>
            <div class="lx04-clock-wx-stack">
              <div class="lx04-clock-wx-top">${escapeHTML(condCity || "Weather")}${wInfo.aqi > 0 ? `<span class="lx04-meta-pill mono" style="--pill-accent:${aqiCol}">AQI ${wInfo.aqi}</span>` : ""}</div>
              <div class="lx04-clock-wx-bot mono">${escapeHTML(rangeFeels)}</div>
            </div>
          </div>`;
      }
    }
    return {
      extraCls: "",
      html: `
        <div class="lx04-bento-clock ${isNarrow ? "compact" : ""} ${isHeroFull ? "hero centered" : c.borderless ? "hero" : ""}">
          <div class="lx04-bento-clock-time mono" style="font-size:${timePx}px;${accent ? `color:${escapeHTML(accent)}` : ""}">${renderClockTimeHTML(Boolean(c.show_seconds), true)}</div>
          <div class="lx04-bento-clock-date" style="font-size:${datePx}px">${escapeHTML(dateNowFormatted())}</div>
          ${weatherHTML}
          ${hostBarHTML}
        </div>`,
    };
  }

  if (c.type === "weather") {
    const mode = c.weather_mode || "overview";
    const wInfo = weather;
    const isZh = getLang() === "zh";
    const atmoCls = weatherAtmoClass(mode, wInfo?.icon);
    const fmtHour = (rawTime, isNow) => {
      if (isNow) return isZh ? "现在" : "Now";
      const hh = String(rawTime || "").slice(0, 2);
      return hh ? (isZh ? `${hh}时` : `${hh}h`) : String(rawTime || "");
    };
    const aqiColorFor = (aqiVal) =>
      adaptAccentForTheme(
        aqiVal <= 50
          ? "#34d399"
          : aqiVal <= 100
            ? "#facc15"
            : aqiVal <= 150
              ? "#fb923c"
              : "#f43f5e",
        currentPreviewTheme,
      );
    const pmColorFor = (val, goodMax, modMax) => {
      if (val == null) return "";
      const n = Number(val);
      if (Number.isNaN(n)) return "";
      return adaptAccentForTheme(
        n <= goodMax ? "#34d399" : n <= modMax ? "#f5b041" : "#f43f5e",
        currentPreviewTheme,
      );
    };
    const isLight = getThemeDef(currentPreviewTheme).mode === "light";
    const hiCol = isLight ? "#c2410c" : "#f5b971";
    const loCol = isLight ? "#0284c7" : "#7dd3fc";
    const rhCol = isLight ? "#0284c7" : "#7dd3fc";
    const uvCol = isLight ? "#d97706" : "#fbbf24";
    const riseCol = isLight ? "#d97706" : "#fbbf24";
    const setCol = isLight ? "#c2410c" : "#fb923c";
    const moonNameCol = isLight ? "#4f46e5" : "#f8e7b5";

    if (isShort) {
      if (mode === "sun_moon") {
        const moon = computeMoonPhase();
        const sr = wInfo?.sunrise || "06:30";
        const ss = wInfo?.sunset || "18:00";
        return {
          extraCls: `compact-row ${atmoCls}`,
          html: `
            <div class="lx04-wx-strip mono">
              <span class="lx04-inline-ico">${renderWeatherMicroSVG("sunrise", 11)}<span>${escapeHTML(sr)}</span></span>
              <span class="lx04-inline-ico">${renderWeatherMicroSVG("sunset", 11)}<span>${escapeHTML(ss)}</span></span>
              <span class="lx04-inline-ico">${renderMoonDiscSVG(moon.phase, 15)}<b>${escapeHTML(moon.illum)}%</b></span>
            </div>`,
        };
      }
      if (!wInfo) {
        return {
          extraCls: `compact-row ${atmoCls}`,
          html: `<div class="lx04-wx-strip"><span>${escapeHTML(c.title || "WEATHER")}</span><span class="lx04-sub">—</span></div>`,
        };
      }
      if (mode === "aqi") {
        const aqi = wInfo.aqi || 0;
        const aqiCol = aqiColorFor(aqi);
        const pct = Math.max(4, Math.min(96, (aqi / 300) * 100));
        return {
          extraCls: `compact-row ${atmoCls}`,
          html: `
            <div class="lx04-wx-strip mono">
              <span class="lx04-wx-aqi-short-num" style="color:${aqiCol}">AQI ${aqi > 0 ? aqi : "—"}</span>
              <div class="lx04-aqi-spectrum-wrap compact"><div class="lx04-aqi-spectrum"></div>${aqi > 0 ? `<div class="lx04-aqi-marker" style="left:${pct}%"></div>` : ""}</div>
              <span class="lx04-sub">PM2.5 <b>${wInfo.pm25 != null ? Number(wInfo.pm25).toFixed(1) : "—"}</b></span>
            </div>`,
        };
      }
      if (mode === "forecast") {
        const hours = (wInfo.hourly || []).slice(0, isWide ? 6 : 4);
        const hHtml =
          hours.length > 0
            ? hours
                .map(
                  (h, idx) => `
                    <div class="lx04-wx-strip-h ${idx === 0 ? "is-now" : ""}">
                      <span class="mono">${escapeHTML(fmtHour(h.time, idx === 0))}</span>
                      ${renderWeatherIconSVG(h.icon, 13)}
                      <b class="mono">${Math.round(h.temp)}°</b>
                    </div>`,
                )
                .join("")
            : `<span class="lx04-sub">—</span>`;
        return {
          extraCls: `compact-row ${atmoCls}`,
          html: `<div class="lx04-wx-strip"><div class="lx04-wx-strip-hours">${hHtml}</div></div>`,
        };
      }
      return {
        extraCls: `compact-row ${atmoCls}`,
        html: `
          <div class="lx04-wx-strip">
            <div class="lx04-wx-strip-left">
              ${renderWeatherIconSVG(wInfo.icon, 20)}
              <span class="lx04-short-val mono">${Math.round(wInfo.temp)}°</span>
            </div>
            <span class="lx04-sub mono">${escapeHTML(localizeWeatherCondition(wInfo.condition, wInfo.icon))} · ↑${Math.round(wInfo.hi)}° ↓${Math.round(wInfo.lo)}°</span>
          </div>`,
      };
    }

    if (mode === "sun_moon") {
      const moon = computeMoonPhase();
      const sr = wInfo?.sunrise || "06:30";
      const ss = wInfo?.sunset || "18:00";
      const solar = computeSolarCycle(sr, ss);
      const nextKind = solar.nextIsSunrise ? "sunrise" : "sunset";
      const nextCol = solar.nextIsSunrise ? riseCol : setCol;
      const nextLbl = solar.nextIsSunrise ? (isZh ? "日出" : "Sunrise") : isZh ? "日落" : "Sunset";
      const nextTime = solar.nextIsSunrise ? sr : ss;
      return {
        extraCls: atmoCls,
        html: `
          <div class="lx04-wx-sm-top">
            <div>
              <div class="lx04-wx-sm-lbl"><span style="color:${nextCol};display:inline-flex">${renderWeatherMicroSVG(nextKind, 12)}</span><span>${nextLbl}</span></div>
              <div class="lx04-wx-sm-time mono">${escapeHTML(nextTime)}</div>
            </div>
            <div class="lx04-wx-sm-moon">
              <div class="lx04-wx-sm-moon-meta">
                <span class="lx04-wx-sm-moon-name" style="color:${moonNameCol}">${escapeHTML(isZh ? moon.zh : moon.en)}</span>
                <span class="lx04-wx-sm-moon-pct mono">${isZh ? `照明 ${moon.illum}%` : `Illum ${moon.illum}%`}</span>
              </div>
              ${renderMoonDiscSVG(moon.phase, 28)}
            </div>
          </div>
          <div class="lx04-sunmoon-arc">${buildSinusoidSunSVG(solar.u24)}</div>
          <div class="lx04-sunmoon-times mono">
            <span class="lx04-inline-ico"><span style="color:${riseCol};display:inline-flex">${renderWeatherMicroSVG("sunrise", 11)}</span><span>${isZh ? "日出" : "Rise"}</span><b style="color:${riseCol}">${escapeHTML(sr)}</b></span>
            <span class="lx04-inline-ico"><span style="color:${setCol};display:inline-flex">${renderWeatherMicroSVG("sunset", 11)}</span><span>${isZh ? "日落" : "Set"}</span><b style="color:${setCol}">${escapeHTML(ss)}</b></span>
          </div>`,
      };
    }

    if (!wInfo) {
      return {
        extraCls: atmoCls,
        html: `<div class="lx04-head"><span>${escapeHTML(c.title || "WEATHER")}</span></div><div class="lx04-sub" style="margin:auto">—</div>`,
      };
    }

    if (mode === "aqi") {
      const aqi = wInfo.aqi || 0;
      const aqiCol = aqiColorFor(aqi);
      const pct = Math.max(4, Math.min(96, (aqi / 300) * 100));
      const pm25Col = pmColorFor(wInfo.pm25, 35, 75);
      const pm10Col = pmColorFor(wInfo.pm10, 50, 150);
      return {
        extraCls: atmoCls,
        html: `
          <div>
            <div class="lx04-wx-aqi-eyebrow">
              <span class="lx04-inline-ico"><span style="color:${loCol};display:inline-flex">${renderWeatherMicroSVG("wind", 12)}</span><span>${escapeHTML(c.title || (isZh ? "空气质量" : "Air Quality"))}</span></span>
              <span>${escapeHTML(wInfo.city || "")}</span>
            </div>
            <div class="lx04-wx-aqi-hero">
              <span class="lx04-wx-aqi-num mono">${aqi > 0 ? aqi : "—"}</span>
              ${aqi > 0 ? `<span class="lx04-wx-aqi-grade" style="color:${aqiCol}">${escapeHTML(localizeAqiLabel(wInfo.aqi_label || "Good", false))}</span>` : ""}
            </div>
            <div class="lx04-aqi-spectrum-wrap">
              <div class="lx04-aqi-spectrum"></div>
              ${aqi > 0 ? `<div class="lx04-aqi-marker" style="left:${pct}%"></div>` : ""}
            </div>
          </div>
          <div class="lx04-aqi-grid mono">
            <div class="lx04-aqi-kv"><span>PM2.5</span><b style="${pm25Col ? `color:${pm25Col}` : ""}">${wInfo.pm25 != null ? Number(wInfo.pm25).toFixed(1) : "—"}</b></div>
            <div class="lx04-aqi-kv"><span>PM10</span><b style="${pm10Col ? `color:${pm10Col}` : ""}">${wInfo.pm10 != null ? Number(wInfo.pm10).toFixed(1) : "—"}</b></div>
            <div class="lx04-aqi-kv"><span>${isZh ? "湿度" : "RH"}</span><b style="color:${rhCol}">${wInfo.humidity ? `${wInfo.humidity}%` : "—"}</b></div>
            <div class="lx04-aqi-kv"><span>${isZh ? "紫外线" : "UV"}</span><b style="color:${uvCol}">${wInfo.uv_index != null ? Number(wInfo.uv_index).toFixed(1) : "—"}</b></div>
          </div>`,
      };
    }

    if (mode === "forecast") {
      const maxN = isHero ? 8 : isWide ? 6 : 4;
      const hours = (wInfo.hourly || []).slice(0, maxN);
      const colsHTML = hours
        .map(
          (h, idx) => `
            <div class="lx04-wx-fc-col ${idx === 0 ? "is-now" : ""}">
              <span class="lx04-wx-fc-time mono">${escapeHTML(fmtHour(h.time, idx === 0))}</span>
              <div class="lx04-wx-fc-ico">
                ${renderWeatherIconSVG(h.icon, 18)}
                ${h.pop >= 20 ? `<span class="lx04-wx-fc-pop mono">${h.pop}%</span>` : ""}
              </div>
            </div>`,
        )
        .join("");
      const tempsHTML = hours
        .map(
          (h, idx) =>
            `<span class="lx04-wx-fc-temp ${idx === 0 ? "is-now" : ""} mono">${Math.round(h.temp)}°</span>`,
        )
        .join("");
      const curveSVG = buildForecastCurveSVG(hours.map((h) => Number(h.temp) || 0));
      return {
        extraCls: atmoCls,
        html: `
          <div class="lx04-wx-fc-head">
            <span class="lx04-wx-fc-head-left">
              <span class="lx04-wx-loc"><span style="color:${loCol};display:inline-flex">${renderWeatherMicroSVG("loc_pin", 10)}</span><span>${escapeHTML(c.title || wInfo.city || "FORECAST")}</span></span>
              <span class="lx04-wx-fc-now mono">${Math.round(wInfo.temp)}°</span>
            </span>
            <span class="lx04-wx-fc-hl mono">${escapeHTML(localizeWeatherCondition(wInfo.condition, wInfo.icon))} · <b style="color:${hiCol}">↑${Math.round(wInfo.hi)}°</b> <b style="color:${loCol}">↓${Math.round(wInfo.lo)}°</b></span>
          </div>
          ${
            hours.length > 0
              ? `<div class="lx04-wx-fc-body">
                  <div class="lx04-wx-fc-cols" style="--fc-n:${hours.length}">${colsHTML}</div>
                  <div class="lx04-wx-fc-curve-zone">${curveSVG}</div>
                  <div class="lx04-wx-fc-temps" style="--fc-n:${hours.length}">${tempsHTML}</div>
                </div>`
              : `<div class="lx04-sub" style="margin:auto">Forecast pending…</div>`
          }`,
      };
    }

    const cityLabel = c.title || wInfo.city || "WEATHER";
    const locCond = localizeWeatherCondition(wInfo.condition, wInfo.icon);
    const hiLoHTML = isZh
      ? `<span style="color:${hiCol}">最高 ${Math.round(wInfo.hi)}°</span> · <span style="color:${loCol}">最低 ${Math.round(wInfo.lo)}°</span>`
      : `<span style="color:${hiCol}">H:${Math.round(wInfo.hi)}°</span> <span style="color:${loCol}">L:${Math.round(wInfo.lo)}°</span>`;
    const tempStyle = accent
      ? `color:${escapeHTML(adaptAccentForTheme(accent, currentPreviewTheme))}`
      : "";
    if (isNarrow && !isTall && !isHero) {
      return {
        extraCls: atmoCls,
        html: `
          <div>
            <div class="lx04-wx-loc"><span style="color:${loCol};display:inline-flex">${renderWeatherMicroSVG("loc_pin", 10)}</span><span>${escapeHTML(cityLabel)}</span></div>
            <div class="lx04-wx-ov-temp narrow mono" style="${tempStyle}">${Math.round(wInfo.temp)}°</div>
          </div>
          <div class="lx04-wx-ov-narrow-bot">
            <div>
              <div class="lx04-wx-ov-cond">${escapeHTML(locCond)}</div>
              <div class="lx04-wx-ov-hl mono">${hiLoHTML}</div>
            </div>
            ${renderWeatherIconSVG(wInfo.icon, 26)}
          </div>`,
      };
    }
    const aqiCol = aqiColorFor(wInfo.aqi || 0);
    const locAqiCompact = localizeAqiLabel(wInfo.aqi_label, true);
    const aqiChip =
      wInfo.aqi > 0
        ? `<span class="lx04-meta-pill mono" style="--pill-accent:${aqiCol}">AQI ${wInfo.aqi}${locAqiCompact ? ` ${escapeHTML(locAqiCompact)}` : ""}</span>`
        : "";
    const feelsHTML = `<span>${isZh ? "体感" : "Feels"} <b class="lx04-wx-foot-val">${Math.round(wInfo.feels_like)}°</b>${wInfo.humidity ? ` · ${isZh ? "湿度" : "RH"} <b style="color:${rhCol}">${wInfo.humidity}%</b>` : ""}</span>`;
    return {
      extraCls: atmoCls,
      html: `
        <div class="lx04-wx-ov-top">
          <div>
            <div class="lx04-wx-loc"><span style="color:${loCol};display:inline-flex">${renderWeatherMicroSVG("loc_pin", 10)}</span><span>${escapeHTML(cityLabel)}</span></div>
            <div class="lx04-wx-ov-temp mono" style="${tempStyle}">${Math.round(wInfo.temp)}°</div>
          </div>
          <div class="lx04-wx-ov-right">
            ${renderWeatherIconSVG(wInfo.icon, isHero ? 46 : isTall ? 40 : 34)}
            <div class="lx04-wx-ov-cond">${escapeHTML(locCond)}</div>
            <div class="lx04-wx-ov-hl mono">${hiLoHTML}</div>
          </div>
        </div>
        <div class="lx04-wx-ov-foot mono">
          ${feelsHTML}
          ${aqiChip}
        </div>`,
    };
  }

  if (c.type === "push") {
    const hit = (pushItems || []).find((p) => p.id === c.push_id);
    if (hit?.widget) {
      return { extraCls: "", html: renderMetricWidgetInner(hit.widget, isWide) };
    }
    return {
      extraCls: "",
      html: `
        <div class="lx04-head">
          <span>${escapeHTML(c.title || c.push_id || "PUSH")}</span>
          <span class="lx04-meta mono">${escapeHTML(c.push_id || "")}</span>
        </div>
        <div class="lx04-sub" style="margin:auto">—</div>`,
    };
  }

  if (c.type === "stats_quad") {
    const metrics = c.metrics?.length ? c.metrics : ["cpu", "gpu", "ram", "net"];
    const semColors = {
      cpu: "#34d399",
      gpu: "#a3e635",
      ram: "#a78bfa",
      net: "#f59e0b",
      disk: "#94a3b8",
      battery: "#34d399",
      uptime: "#94a3b8",
    };
    const tiles = metrics
      .slice(0, 4)
      .map((m) => {
        const tile = synthesizeQuadTile(m, snap, thresholds);
        const stripe = adaptAccentForTheme(semColors[m] || "#38bdf8", currentPreviewTheme);
        const pct =
          m === "cpu"
            ? Math.round(snap?.cpu_percent || 0)
            : m === "gpu"
              ? Math.round(snap?.gpu_percent || 0)
              : m === "ram"
                ? Math.round(snap?.ram_percent || 0)
                : m === "disk"
                  ? Math.round(snap?.disk_percent || 0)
                  : 35;
        const inlineSub =
          m === "ram" && snap?.ram_total_gb
            ? `<span class="lx04-quad-sub-inline mono">${(snap.ram_used_gb || 0).toFixed(1)}G</span>`
            : "";
        return `
          <div class="lx04-quad-item capsule">
            <div class="lx04-quad-top">
              <span class="lx04-quad-lbl-wrap">
                <span class="lx04-quad-dot" style="background:${stripe}"></span>
                <span class="lx04-quad-lbl" style="color:${stripe}">${escapeHTML(tile.label)}</span>
                ${inlineSub}
              </span>
              <span class="lx04-quad-val mono ${escapeHTML(tile.level)}">${escapeHTML(tile.value)}</span>
            </div>
            <div class="lx04-quad-bar"><span style="width:${Math.min(100, Math.max(4, pct))}%;--bar-color:${stripe}"></span></div>
          </div>`;
      })
      .join("");
    return {
      extraCls: isShort ? "compact-row" : "",
      html: `${!isShort && c.title ? `<div class="lx04-head"><span>${escapeHTML(c.title)}</span></div>` : ""}<div class="lx04-bento-quad ${isShort ? "strip" : ""}">${tiles}</div>`,
    };
  }

  if (c.type === "host") {
    const osBadgeRaw = snap?.os_version || String(os || "").toUpperCase();
    const osBadge = compactHardwareLabel(osBadgeRaw, isNarrow || !isWide);
    const batCol = adaptAccentForTheme("#34d399", currentPreviewTheme);
    const batBadge =
      snap?.battery_pct != null
        ? `<span class="lx04-meta-pill mono lx04-inline-ico" style="--pill-accent:${batCol}">${renderBatterySVG(Boolean(snap.battery_charging), 11)}<span>${Math.round(snap.battery_pct)}%</span></span>`
        : "";
    const fields =
      Array.isArray(c.host_fields) && c.host_fields.length > 0
        ? c.host_fields
        : ["cpu", "mem", "gpu", "disk", "ip", "uptime"];
    if (isShort) {
      const inlineKVs = fields
        .map((f) => previewHostKV(f, snap, os, true))
        .filter(Boolean)
        .slice(0, isWide ? 3 : 1)
        .map(
          (kv) =>
            `<span class="lx04-ff-kv"><span class="lx04-ff-dot" style="background:${adaptAccentForTheme(kv.color, currentPreviewTheme)}"></span><span class="lx04-ff-k" style="color:${adaptAccentForTheme(kv.color, currentPreviewTheme)}">${escapeHTML(kv.k)}</span><span class="lx04-ff-v mono">${escapeHTML(kv.v)}</span></span>`,
        )
        .join("");
      return {
        extraCls: "compact-row",
        html: `
          <div class="lx04-host-strip">
            <span class="lx04-bento-host-name" style="font-size:13px">${escapeHTML(hostName || "ondee")}</span>
            <div class="lx04-host-strip-kvs">${inlineKVs}</div>
            ${batBadge || `<span class="lx04-meta-pill">${escapeHTML(osBadge)}</span>`}
          </div>`,
      };
    }
    const maxItems = isTall ? 12 : isHero ? 12 : isNarrow ? 4 : widthFrac >= 0.72 ? 8 : 6;
    const rawItems = fields
      .map((f) => previewHostKV(f, snap, os, isNarrow || !isHero))
      .filter(Boolean)
      .slice(0, maxItems);
    const singleCol = isNarrow || rawItems.length <= 4;
    const renderKV = (kv) => {
      const cCol = adaptAccentForTheme(kv.color, currentPreviewTheme);
      return `<div class="lx04-ff-kv"><span class="lx04-ff-k-wrap"><span class="lx04-ff-dot" style="background:${cCol}"></span><span class="lx04-ff-k" style="color:${cCol}">${escapeHTML(kv.k)}</span></span><span class="lx04-ff-v mono">${escapeHTML(kv.v)}</span></div>`;
    };
    const useDualTrays = (isTall || isHero) && !singleCol && rawItems.length > 4;
    let bodyHTML = "";
    if (useDualTrays) {
      const mid = Math.ceil(rawItems.length / 2);
      bodyHTML = `
        <div class="lx04-ff-trays">
          <div class="lx04-ff-tray">${rawItems.slice(0, mid).map(renderKV).join("")}</div>
          <div class="lx04-ff-tray">${rawItems.slice(mid).map(renderKV).join("")}</div>
        </div>`;
    } else {
      bodyHTML = `<div class="lx04-ff-grid ${singleCol ? "single" : ""}">${rawItems.map(renderKV).join("")}</div>`;
    }
    return {
      extraCls: "",
      html: `
        <div class="lx04-ff-header">
          <span class="lx04-bento-host-name">${escapeHTML(hostName || "ondee")}</span>
          <div class="lx04-ff-badges">
            <span class="lx04-meta-pill">${escapeHTML(osBadge)}</span>
            ${batBadge}
          </div>
        </div>
        ${bodyHTML}`,
    };
  }

  if (c.type === "volume") {
    const avail = audio ? Boolean(audio.available) : true;
    const vol = audio?.available ? Math.max(0, Math.min(100, Math.round(audio.volume))) : 65;
    const muted = Boolean(audio?.muted);
    const fillColor = adaptAccentForTheme(
      muted ? "#f5b041" : accent || "#38bdf8",
      currentPreviewTheme,
    );
    if (isShort) {
      return {
        extraCls: "compact-row",
        html: `
          <div class="lx04-vol-inline">
            <button type="button" class="lx04-vol-btn ${muted ? "muted" : ""}" style="width:26px;flex:0 0 26px" data-vol-op="mute_toggle" title="Mute">${renderSystemIconSVG(muted ? "mute_toggle" : "volume_up", 12)}</button>
            <div class="lx04-vol-pill-track" style="flex:1;height:14px;margin:0"><div class="lx04-vol-pill-fill" style="width:${avail ? vol : 0}%;--bar-color:${fillColor}"></div><span class="lx04-vol-pill-txt mono">${avail ? (muted ? escapeHTML(t("home.muted")) : `${vol}%`) : "N/A"}</span></div>
            <button type="button" class="lx04-vol-btn" style="width:26px;flex:0 0 26px" data-vol-op="down" title="-5%">−</button>
            <button type="button" class="lx04-vol-btn" style="width:26px;flex:0 0 26px" data-vol-op="up" title="+5%">+</button>
          </div>`,
      };
    }
    return {
      extraCls: "lx04-vol-card",
      html: `
        <div class="lx04-head">
          <span>${escapeHTML(c.title || "VOLUME")}</span>
          <span class="lx04-vol-hero mono ${muted ? "warn" : ""}">${avail ? (muted ? escapeHTML(t("home.muted")) : `${vol}%`) : "N/A"}</span>
        </div>
        <div class="lx04-vol-pill-track">
          <div class="lx04-vol-pill-fill" style="width:${avail ? vol : 0}%;--bar-color:${fillColor}"></div>
        </div>
        <div class="lx04-vol-btns">
          <button type="button" class="lx04-vol-btn" data-vol-op="down" title="-5%">− 5</button>
          <button type="button" class="lx04-vol-btn ${muted ? "muted" : ""}" data-vol-op="mute_toggle" title="Mute">${renderSystemIconSVG(muted ? "mute_toggle" : "volume_up", 15)}</button>
          <button type="button" class="lx04-vol-btn" data-vol-op="up" title="+5%">+ 5</button>
        </div>`,
    };
  }

  if (c.type === "action_grid" || c.type === "actions") {
    const cap = actionGridCapacity(w12, h4, c.density || "auto", c.grid_cols, c.grid_rows);
    const resolved = (c.action_ids || [])
      .map((id) => resolveActionMeta(id, actions, systemActions))
      .filter(Boolean);
    const visible = resolved.slice(0, cap.capacity);
    const overflow = Math.max(0, resolved.length - cap.capacity);
    const effRows = Math.max(1, Math.min(cap.rows, Math.ceil(visible.length / cap.cols)));
    const denseGrid = cap.rows >= 3 || (cap.cols >= 4 && cap.rows >= 2 && (c.w < 10 || c.h < 3));
    const iconPx = isShort ? 20 : denseGrid ? 28 : 38;
    const fontPx = isShort || denseGrid ? 10.5 : 11.5;
    const itemsHTML =
      visible.length > 0
        ? visible
            .map((a) => {
              const tileColor = accent || a.color || "";
              const iconHTML = renderActionIconHTML(a, iconPx, tileColor);
              return `
                <div class="lx04-mini-act ${isShort ? "row" : ""}" style="--tile-icon:${iconPx}px;--tile-font:${fontPx}px;${tileColor ? `--tile-accent:${escapeHTML(adaptAccentForTheme(tileColor, currentPreviewTheme))}` : ""}">
                  <span class="lx04-mini-act-ico">${iconHTML}</span>
                  <span class="lx04-mini-act-lbl">${escapeHTML(a.label)}</span>
                </div>`;
            })
            .join("")
        : `<div class="lx04-sub" style="margin:auto">${escapeHTML(t("canvas.bindActionsHint"))}</div>`;
    const overflowBadge =
      overflow > 0 ? `<span class="lx04-overflow-pill mono">+${overflow}</span>` : "";
    return {
      extraCls: "",
      html: `${overflowBadge}<div class="lx04-bento-actions" style="--act-cols:${cap.cols};--act-rows:${effRows}">${itemsHTML}</div>`,
    };
  }

  if (c.type === "action_tile") {
    const resolved = c.action_id ? resolveActionMeta(c.action_id, actions, systemActions) : null;
    if (!resolved) {
      return {
        extraCls: "",
        html: `<div class="lx04-sub" style="margin:auto">${escapeHTML(t("canvas.bindSingleAction"))}</div>`,
      };
    }
    const label = c.title || resolved.label;
    const color = accent || resolved.color || "";
    const iconPx = isShort ? 20 : c.w >= 3 && c.h >= 2 ? 38 : 30;
    const fontPx = isShort ? 11 : 12;
    const iconHTML = renderActionIconHTML(resolved, iconPx, color);
    return {
      extraCls: "tile-card",
      html: `
        <div class="lx04-single-tile ${isShort ? "row" : ""}" style="--tile-icon:${iconPx}px;--tile-font:${fontPx}px;${color ? `--tile-accent:${escapeHTML(adaptAccentForTheme(color, currentPreviewTheme))}` : ""}">
          <span class="lx04-single-tile-ico">${iconHTML}</span>
          <span class="lx04-single-tile-lbl">${escapeHTML(label)}</span>
        </div>`,
    };
  }

  if (c.type === "metric") {
    const slot = {
      metric: c.metric || "cpu",
      style: c.style || "sparkline",
      label: c.title || "",
      fields: c.fields,
      unit: c.unit || "",
      color: c.color || "",
      target: c.target || "",
    };
    const w = synthesizeSlotWidget(slot, snap, hist, thresholds);
    const alertCls = w.level === "crit" ? "level-crit" : w.level === "warn" ? "level-warn" : "";
    if (isShort && w.kind === "metric") {
      const color = barColorFor(w);
      const pct = Math.max(0, Math.min(100, Math.round((w.progress ?? 0) * 100)));
      return {
        extraCls: `compact-row ${alertCls}`.trim(),
        html: `
          <div class="lx04-short-metric">
            <div class="lx04-short-metric-top">
              <span class="lx04-head-lbl lx04-head-title"><span class="lx04-metric-dot" style="background:${escapeHTML(color)}"></span>${escapeHTML(w.label)}</span>
              <span class="lx04-short-val mono ${escapeHTML(w.level || "")}">${escapeHTML(w.value)}<span class="lx04-unit">${escapeHTML(w.unit || "")}</span></span>
            </div>
            <div class="lx04-bar"><div class="lx04-bar-fill" style="width:${pct}%;--bar-color:${escapeHTML(color)}"></div></div>
          </div>`,
      };
    }
    if (isShort && w.kind === "sparkline") {
      const colA = primaryColorFor(w);
      const valHTML = w.a_label
        ? `<span class="lx04-short-val mono" style="font-size:12px">${escapeHTML(w.a_label)}${escapeHTML(w.a_value)} ${escapeHTML(w.b_label)}${escapeHTML(w.b_value)}</span>`
        : `<span class="lx04-short-val mono ${escapeHTML(w.level || "")}">${escapeHTML(w.value)}<span class="lx04-unit">${escapeHTML(w.unit || "")}</span></span>`;
      return {
        extraCls: `compact-row ${alertCls}`.trim(),
        html: `
          <div class="lx04-spark-strip">
            <div class="lx04-spark-strip-left">
              <span class="lx04-head-lbl lx04-head-title"><span class="lx04-metric-dot" style="background:${escapeHTML(colA)}"></span>${escapeHTML(w.label)}</span>
              ${valHTML}
            </div>
            <div class="lx04-spark-strip-svg">${buildSparkSVG(w.series, w.series_b, colA, false, w.color_b)}</div>
          </div>`,
      };
    }
    if (isShort && w.kind === "stat_pair") {
      const colA = primaryColorFor(w);
      const colB = adaptAccentForTheme(w.color_b || "#f59e0b", currentPreviewTheme);
      return {
        extraCls: "compact-row",
        html: `
          <div class="lx04-spark-strip">
            <span class="lx04-head-lbl">${escapeHTML(w.label)}</span>
            <span class="mono" style="font-size:11.5px;color:${colA}">${escapeHTML(w.a_label)} <b>${escapeHTML(w.a_value)}</b></span>
            <span class="mono" style="font-size:11.5px;color:${colB}">${escapeHTML(w.b_label)} <b>${escapeHTML(w.b_value)}</b></span>
          </div>`,
      };
    }
    return {
      extraCls: `${isNarrow ? "dense-card" : ""} ${alertCls}`.trim(),
      html: renderMetricWidgetInner(w, isWide),
    };
  }

  if (c.type === "media") {
    const ms = ctx.media;
    const avail = Boolean(ms?.available);
    const title = avail ? ms.title : t("canvas.mediaIdle");
    const artist = avail ? ms.artist || ms.app || "" : t("canvas.mediaControlsOnly");
    const showArt = c.show_art !== false;
    const artHTML =
      showArt && avail && ms.art
        ? `<img class="lx04-media-art" src="/api/console/media/art/${encodeURIComponent(ms.art)}.jpg" alt="" />`
        : showArt
          ? `<div class="lx04-media-art placeholder">${renderMediaIconSVG("note", 18)}</div>`
          : "";
    const pct =
      avail && ms.duration_ms > 0
        ? Math.min(100, Math.max(0, Math.round((ms.position_ms / ms.duration_ms) * 100)))
        : 0;
    const barCol = adaptAccentForTheme(accent || "#38bdf8", currentPreviewTheme);
    if (isShort) {
      return {
        extraCls: "compact-row",
        html: `
          <div class="lx04-media-strip">
            <div class="lx04-media-strip-info">
              <div class="lx04-media-title">${escapeHTML(title)}</div>
              <div class="lx04-bar" style="height:3.5px;margin-top:3px"><div class="lx04-bar-fill" style="width:${pct}%;--bar-color:${barCol}"></div></div>
            </div>
            <div class="lx04-media-btns compact">
              <span>${renderMediaIconSVG("prev", 11)}</span><span class="play-hero">${renderMediaIconSVG(avail && ms.playing ? "pause" : "play", 11)}</span><span>${renderMediaIconSVG("next", 11)}</span>
            </div>
          </div>`,
      };
    }
    const srcLabel =
      avail && ms.app ? `${ms.app.toUpperCase()} · ${ms.playing ? "PLAYING" : "PAUSED"}` : "MEDIA";
    const fmtMS = (v) => {
      const s = Math.max(0, Math.floor((Number(v) || 0) / 1000));
      return `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`;
    };
    const timesHTML =
      avail && ms.duration_ms > 0
        ? `<div class="lx04-media-times mono"><span>${fmtMS(ms.position_ms)}</span><span>${fmtMS(ms.duration_ms)}</span></div>`
        : "";
    const showLyrics = Boolean(c.show_lyrics);
    const isWideLyrics = showLyrics && c.w / Math.max(1, ctx.cols || 12) >= 0.62 && !isShort;
    const lyricsPaneHTML = showLyrics
      ? `<div class="lx04-media-lyrics ${isWideLyrics ? "wide" : ""}">
          <div class="lx04-lyric-dim">${escapeHTML(t("canvas.mediaLyricsPrev"))}</div>
          <div class="lx04-lyric-cur">${escapeHTML(t("canvas.mediaLyricsActive"))}</div>
          <div class="lx04-lyric-dim">${escapeHTML(t("canvas.mediaLyricsNext"))}</div>
        </div>`
      : "";
    const mainBlock = `
        <div class="lx04-media-top ${isTall && !isWideLyrics ? "tall" : ""}">
          ${artHTML}
          <div class="lx04-media-meta">
            <div class="lx04-media-src">${avail && ms.playing ? `<span class="lx04-metric-dot" style="background:${adaptAccentForTheme("#34d399", currentPreviewTheme)}"></span>` : ""}${escapeHTML(srcLabel)}</div>
            <div class="lx04-media-title">${escapeHTML(title)}</div>
            <div class="lx04-media-artist">${escapeHTML(artist)}</div>
          </div>
        </div>
        <div class="lx04-bar" style="height:4.5px;margin:5px 0 2px"><div class="lx04-bar-fill" style="width:${pct}%;--bar-color:${barCol}"></div></div>
        ${timesHTML}
        ${isWideLyrics ? "" : lyricsPaneHTML}
        <div class="lx04-media-btns circle"><span>${renderMediaIconSVG("prev", 12)}</span><span class="play-hero">${renderMediaIconSVG(avail && ms.playing ? "pause" : "play", 13)}</span><span>${renderMediaIconSVG("next", 12)}</span></div>`;
    return {
      extraCls: `lx04-media-ambient${isWideLyrics ? " lx04-media-split" : ""}`,
      html: isWideLyrics
        ? `<div class="lx04-media-left">${mainBlock}</div>${lyricsPaneHTML}`
        : mainBlock,
    };
  }

  if (c.type === "pomodoro") {
    const focus = c.focus_min || 25;
    const col = adaptAccentForTheme(accent || "#f43f5e", currentPreviewTheme);
    const timeHTML = `${String(focus).padStart(2, "0")}<span class="lx04-clock-colon">:</span>00`;
    if (isShort) {
      return {
        extraCls: "compact-row",
        html: `
          <div class="lx04-pomo-strip">
            <span class="lx04-meta-pill" style="--pill-accent:${col}">FOCUS</span>
            <span class="lx04-pomo-time mono">${timeHTML}</span>
            <div class="lx04-pomo-btns">
              <span class="lx04-pomo-btn primary" style="--pomo-accent:${col}">${renderMediaIconSVG("play", 10)}</span>
              <span class="lx04-pomo-btn">${renderMediaIconSVG("reset", 10)}</span>
            </div>
          </div>`,
      };
    }
    return {
      extraCls: "",
      html: `
        <div class="lx04-head">
          <span>${escapeHTML(c.title || "POMODORO")}</span>
          <span class="lx04-meta-pill" style="--pill-accent:${col}">FOCUS</span>
        </div>
        <div class="lx04-pomo-time mono">${timeHTML}</div>
        <div class="lx04-bar lx04-pomo-bar"><div class="lx04-bar-fill" style="width:65%;--bar-color:${col}"></div></div>
        <div class="lx04-pomo-btns">
          <span class="lx04-pomo-btn primary" style="--pomo-accent:${col}">${renderMediaIconSVG("play", 11)}</span>
          <span class="lx04-pomo-btn">${renderMediaIconSVG("reset", 11)}</span>
        </div>`,
    };
  }

  if (c.type === "note") {
    const align = c.align === "center" ? "center" : "left";
    const fontCls = c.font_size === "lg" ? "sz-lg" : c.font_size === "sm" ? "sz-sm" : "sz-md";
    const maxNoteLines = isShort ? 2 : isTall ? 12 : 6;
    const dashCol = adaptAccentForTheme(accent || "#7dd3fc", currentPreviewTheme);
    const lines = String(c.body || "")
      .split("\n")
      .filter((l) => l.length > 0)
      .slice(0, maxNoteLines)
      .map((line) => {
        const trimmed = line.trim();
        if (trimmed.startsWith("- [x] ") || trimmed.startsWith("- [X] ")) {
          return `<div class="lx04-note-check-row done"><span class="lx04-note-chk checked"></span><span class="lx04-note-line done">${escapeHTML(trimmed.slice(6))}</span></div>`;
        }
        if (trimmed.startsWith("- [ ] ")) {
          return `<div class="lx04-note-check-row"><span class="lx04-note-chk"></span><span class="lx04-note-line">${escapeHTML(trimmed.slice(6))}</span></div>`;
        }
        return `<div class="lx04-note-line">${escapeHTML(line)}</div>`;
      })
      .join("");
    const poeticDash =
      align === "center" && !c.title && !isShort
        ? `<div class="lx04-note-dash" style="background:${dashCol}"></div>`
        : "";
    return {
      extraCls: "",
      html: `
        ${c.title ? `<div class="lx04-head"><span style="${accent ? `color:${adaptAccentForTheme(accent, currentPreviewTheme)}` : ""}">${escapeHTML(c.title)}</span></div>` : ""}
        <div class="lx04-note-body ${fontCls}" style="text-align:${align}">${poeticDash}${lines || `<span class="lx04-sub">—</span>`}</div>`,
    };
  }

  if (c.type === "photo") {
    const frameWidgets = (ctx.frame?.pages || []).flatMap((p) => p.widgets || []);
    const liveW = frameWidgets.find((w) => w.id === c.id && w.kind === "photo");
    const items = liveW?.photo?.items || [];
    const firstHash = items[0]?.hash || "";
    const fit = c.fit === "contain" ? "contain" : "cover";
    if (firstHash) {
      const counterPill =
        items.length > 1
          ? `<span class="lx04-photo-counter mono">01 / ${String(items.length).padStart(2, "0")}</span>`
          : "";
      return {
        extraCls: "lx04-photo-card",
        html: `<img class="lx04-photo-img" style="object-fit:${fit}" src="/api/console/photos/${encodeURIComponent(firstHash)}.jpg" alt="" />${counterPill}`,
      };
    }
    return {
      extraCls: "lx04-photo-card",
      html: `<div class="lx04-photo-empty">${renderMediaIconSVG("photo", 22)}<span>${escapeHTML(c.photo_dir ? t("canvas.photoEmptyHint") : t("canvas.photoNoDir"))}</span></div>`,
    };
  }

  if (c.type === "notification_center") {
    const maxVisible = isShort
      ? 1
      : isTall
        ? Math.min(c.max_items || 15, 9)
        : Math.min(c.max_items || 15, 4);
    const list = (ctx.notifications || []).slice(0, maxVisible);
    const unread = ctx.unreadNotifications || 0;
    const rows = list
      .map(
        (n) => `
          <div class="lx04-nf-row ${n.read ? "read" : ""}">
            <span class="lx04-nf-stripe ${escapeHTML(n.level || "info")}"></span>
            <span class="lx04-nf-title">${escapeHTML(n.title)}</span>
          </div>`,
      )
      .join("");
    return {
      extraCls: "",
      html: `
        <div class="lx04-head">
          <span>${escapeHTML(c.title || "NOTIFICATIONS")}</span>
          <span class="lx04-meta-pill mono">${unread > 0 ? `${unread}` : "0"} · Clear</span>
        </div>
        <div class="lx04-nf-list">${rows || `<div class="lx04-sub" style="margin:auto">${escapeHTML(t("notify.emptyShort"))}</div>`}</div>`,
    };
  }

  return { extraCls: "", html: "" };
}

export function renderCanvasPreview(container, opts) {
  const {
    hostName,
    os,
    panelTheme = "lueur",
    page,
    pageIndex = 0,
    totalPages = 1,
    deviceMode = "lx04",
    actions,
    systemActions,
    snap,
    hist,
    audio,
    weather,
    media,
    frame,
    notifications,
    unreadNotifications = 0,
    pushItems,
    thresholds,
    selectedCardId,
    onSelectCard,
    onClickEmptyCell,
    onDropCard,
    onResizeCard,
    onVolumeOp,
    onResizeStateChange,
  } = opts;

  currentPreviewTheme = normalizeThemeId(panelTheme);
  const cols = page?.cols || 12;
  const rows = page?.rows || 4;
  const cards = page?.cards || [];
  const isPortrait = deviceMode === "phone_portrait";
  const dims = DEVICE_DIMS[deviceMode] || DEVICE_DIMS.lx04;

  const sortedCards = isPortrait ? [...cards].sort((a, b) => a.y - b.y || a.x - b.x) : cards;

  const dots = Array.from(
    { length: Math.max(totalPages, 1) },
    (_, i) => `<span class="${i === pageIndex ? "active" : ""}"></span>`,
  ).join("");

  const cardCtx = {
    cols,
    rows,
    hostName,
    os,
    actions,
    systemActions,
    snap,
    hist,
    audio,
    weather,
    media,
    frame,
    notifications,
    unreadNotifications,
    pushItems,
    thresholds,
  };

  const cardEls = sortedCards.map((c) => {
    const sel = c.id === selectedCardId ? "selected" : "";
    const borderlessCls = c.borderless ? "borderless" : "";
    const wFrac = c.w / Math.max(1, cols);
    const hFrac = c.h / Math.max(1, rows);
    const tierCls = wFrac >= 0.72 && hFrac >= 0.7 ? "tier-hero" : hFrac >= 0.7 ? "tier-tall" : "";
    const accent = adaptAccentForTheme((c.color || "").trim(), currentPreviewTheme);
    const posStyle = isPortrait
      ? `${c.w > cols / 2 ? "grid-column:span 2" : "grid-column:span 1"}`
      : `grid-column:${c.x + 1} / span ${c.w};grid-row:${c.y + 1} / span ${c.h}`;
    const style = `${posStyle}${accent ? `;--card-accent:${escapeHTML(accent)}` : ""}`;
    const { extraCls, html } = renderCanvasCardInner(c, cardCtx);
    const handlesHTML = isPortrait
      ? ""
      : `<span class="resize-handle handle-se" data-resize-card="${escapeHTML(c.id)}" data-resize-dir="se" title="Drag to resize"></span>`;
    return `<div class="lx04-slot lx04-bento-card ${extraCls} ${tierCls} ${borderlessCls} ${sel}" data-card-id="${escapeHTML(c.id)}" data-x="${c.x}" data-y="${c.y}" style="${style}">${html}${handlesHTML}</div>`;
  });

  // Subtle background 12x4 guide cells for drop targets in landscape modes.
  const guideCells = [];
  if (!isPortrait) {
    const occ = buildOccWithout(cards, cols, rows, null);
    for (let r = 0; r < rows; r++) {
      for (let col = 0; col < cols; col++) {
        if (occ[r][col]) continue;
        guideCells.push(
          `<div class="lx04-canvas-cell" data-drop-x="${col}" data-drop-y="${r}" style="grid-column:${col + 1};grid-row:${r + 1}"></div>`,
        );
      }
    }
  }

  const hostBatPill = (() => {
    if (snap?.battery_pct == null) return "";
    const pct = Math.max(0, Math.min(100, Math.round(snap.battery_pct)));
    const chg = Boolean(snap.battery_charging);
    const cls = chg ? "is-charging" : pct <= 10 ? "is-crit" : pct <= 20 ? "is-warn" : "";
    return `<span class="lx04-chrome-bat mono ${cls}">${renderBatterySVG(chg, 13)}<span>${pct}%</span></span>`;
  })();

  const hasNotifCard = cards.some((c) => c.type === "notification_center");
  const unreadPill =
    unreadNotifications > 0 && !hasNotifCard
      ? `<span class="lx04-chrome-unread mono">${unreadNotifications}</span>`
      : "";

  container.innerHTML = `
    <div class="cv-scale-wrap">
      <div class="lx04-bezel exact-dp device-${escapeHTML(deviceMode)}">
        <div class="lx04-screen exact-dp device-${escapeHTML(deviceMode)}" data-panel-theme="${escapeHTML(currentPreviewTheme)}" style="width:${dims.w}px;height:${dims.h}px">
          <div class="lx04-chrome-bar">
            <div class="lx04-chrome-left">
              <span class="lx04-chrome-host"><span class="lx04-pill-dot"></span><span>${escapeHTML(hostName || "ondee")}</span></span>
              ${hostBatPill}
            </div>
            <div class="lx04-dots">${dots}</div>
            <div class="lx04-chrome-right">
              ${unreadPill}
              <span class="lx04-chrome-moon" title="Standby">${renderSystemIconSVG("display_off", 12)}</span>
            </div>
          </div>
          <div class="lx04-canvas-grid ${isPortrait ? "portrait" : ""}" style="--cv-cols:${cols};--cv-rows:${rows}">
            ${guideCells.join("")}
            ${cardEls.join("")}
          </div>
        </div>
      </div>
    </div>`;

  applyStageScale(container, dims, isPortrait);

  container.querySelectorAll("[data-vol-op]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      onVolumeOp?.(btn.dataset.volOp);
    });
  });

  const gridEl = container.querySelector(".lx04-canvas-grid");

  container.querySelectorAll("[data-card-id]").forEach((cardEl) => {
    const id = cardEl.dataset.cardId;
    if (isPortrait) {
      cardEl.addEventListener("click", () => onSelectCard?.(id));
      return;
    }

    // Pointer-based drag-move with live magnetic grid snapping and real-time swap preview.
    cardEl.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      if (e.target.closest("[data-resize-dir]") || e.target.closest("[data-vol-op]")) return;
      const card = cards.find((item) => item.id === id);
      if (!card || !gridEl) return;

      e.preventDefault();
      const startX = e.clientX;
      const startY = e.clientY;
      let dragging = false;
      let occ = null;
      let gridRect = null;
      let cellW = 1;
      let cellH = 1;
      let originEl = null;
      let pillEl = null;
      let activeSwapEl = null;
      let activeSwapOrig = null;
      let curSnap = { kind: "move", x: card.x, y: card.y };

      const restoreSwapped = () => {
        if (activeSwapEl && activeSwapOrig) {
          activeSwapEl.style.gridColumn = `${activeSwapOrig.x + 1} / span ${activeSwapOrig.w}`;
          activeSwapEl.style.gridRow = `${activeSwapOrig.y + 1} / span ${activeSwapOrig.h}`;
          activeSwapEl.classList.remove("swap-target");
        }
        activeSwapEl = null;
        activeSwapOrig = null;
      };

      const startDrag = () => {
        dragging = true;
        onResizeStateChange?.(true);
        occ = buildOccWithout(cards, cols, rows, card.id);
        gridRect = gridEl.getBoundingClientRect();
        cellW = Math.max(8, gridRect.width / cols);
        cellH = Math.max(8, gridRect.height / rows);

        container.querySelectorAll("[data-card-id].selected").forEach((el) => {
          el.classList.remove("selected");
        });
        cardEl.classList.add("selected", "dragging");

        originEl = document.createElement("div");
        originEl.className = "lx04-drag-origin";
        originEl.style.gridColumn = `${card.x + 1} / span ${card.w}`;
        originEl.style.gridRow = `${card.y + 1} / span ${card.h}`;
        gridEl.appendChild(originEl);

        pillEl = document.createElement("div");
        pillEl.className = "lx04-resize-pill mono";
        pillEl.textContent = `(${card.x},${card.y})`;
        cardEl.appendChild(pillEl);
      };

      const onMove = (mv) => {
        if (!dragging) {
          if (Math.hypot(mv.clientX - startX, mv.clientY - startY) < 5) return;
          startDrag();
        }
        const rawX = card.x + Math.round((mv.clientX - startX) / cellW);
        const rawY = card.y + Math.round((mv.clientY - startY) / cellH);
        const ptrCol = Math.floor((mv.clientX - gridRect.left) / cellW);
        const ptrRow = Math.floor((mv.clientY - gridRect.top) / cellH);

        const next = resolveDragSnap(cards, occ, card, rawX, rawY, ptrCol, ptrRow, cols, rows);
        if (!next) return;

        const same =
          next.kind === curSnap.kind &&
          (next.kind === "move"
            ? next.x === curSnap.x && next.y === curSnap.y
            : next.otherId === curSnap.otherId &&
              next.cardX === curSnap.cardX &&
              next.cardY === curSnap.cardY);
        if (same) return;

        restoreSwapped();
        curSnap = next;

        if (next.kind === "move") {
          cardEl.style.gridColumn = `${next.x + 1} / span ${card.w}`;
          cardEl.style.gridRow = `${next.y + 1} / span ${card.h}`;
          pillEl.textContent = `(${next.x},${next.y})`;
        } else {
          const other = cards.find((item) => item.id === next.otherId);
          const otherEl = gridEl.querySelector(`[data-card-id="${CSS.escape(next.otherId)}"]`);
          cardEl.style.gridColumn = `${next.cardX + 1} / span ${card.w}`;
          cardEl.style.gridRow = `${next.cardY + 1} / span ${card.h}`;
          if (other && otherEl) {
            activeSwapEl = otherEl;
            activeSwapOrig = other;
            otherEl.style.gridColumn = `${next.otherX + 1} / span ${other.w}`;
            otherEl.style.gridRow = `${next.otherY + 1} / span ${other.h}`;
            otherEl.classList.add("swap-target");
          }
          pillEl.textContent = `⇄ (${next.cardX},${next.cardY})`;
        }
      };

      const onUp = () => {
        window.removeEventListener("pointermove", onMove);
        window.removeEventListener("pointerup", onUp);
        window.removeEventListener("pointercancel", onUp);
        if (!dragging) {
          onSelectCard?.(id);
          return;
        }
        restoreSwapped();
        originEl?.remove();
        pillEl?.remove();
        cardEl.classList.remove("dragging");
        onResizeStateChange?.(false);

        const moved = curSnap.kind === "swap" || curSnap.x !== card.x || curSnap.y !== card.y;
        if (moved) {
          onDropCard?.(card.id, curSnap);
        } else if (id !== selectedCardId) {
          onSelectCard?.(id);
        }
      };

      window.addEventListener("pointermove", onMove);
      window.addEventListener("pointerup", onUp);
      window.addEventListener("pointercancel", onUp);
    });
  });

  if (!isPortrait) {
    container.querySelectorAll("[data-drop-x]").forEach((el) => {
      const x = Number(el.dataset.dropX);
      const y = Number(el.dataset.dropY);
      el.addEventListener("click", () => {
        onClickEmptyCell?.(x, y);
      });
    });

    // Hard-clamped SE corner drag-resize with live visual preview & max-expandable footprint.
    container.querySelectorAll("[data-resize-dir]").forEach((handle) => {
      handle.addEventListener("pointerdown", (e) => {
        e.preventDefault();
        e.stopPropagation();
        const cardId = handle.dataset.resizeCard;
        const card = cards.find((item) => item.id === cardId);
        const cardEl = handle.closest("[data-card-id]");
        if (!card || !cardEl || !gridEl) return;

        // Defer selection rerender until pointerup so DOM stays mounted during live drag preview.
        onResizeStateChange?.(true);
        container.querySelectorAll("[data-card-id].selected").forEach((el) => {
          el.classList.remove("selected");
        });
        cardEl.classList.add("selected", "resizing");

        const env = computeResizeEnvelope(cards, card, "se", cols, rows);
        const gridRect = gridEl.getBoundingClientRect();
        const cellW = Math.max(8, gridRect.width / cols);
        const cellH = Math.max(8, gridRect.height / rows);

        // Highlight maximum collision-free expansion footprint.
        const guideEl = document.createElement("div");
        guideEl.className = "lx04-resize-guide";
        guideEl.style.gridColumn = `${card.x + 1} / span ${env.maxW}`;
        guideEl.style.gridRow = `${card.y + 1} / span ${env.maxH}`;
        gridEl.appendChild(guideEl);

        const pillEl = document.createElement("div");
        pillEl.className = "lx04-resize-pill mono";
        pillEl.textContent = `${card.w}×${card.h}`;
        cardEl.appendChild(pillEl);

        const startX = e.clientX;
        const startY = e.clientY;
        let curW = card.w;
        let curH = card.h;

        const onMove = (mv) => {
          const dxCells = Math.round((mv.clientX - startX) / cellW);
          const dyCells = Math.round((mv.clientY - startY) / cellH);
          let nextW = Math.max(env.minW, Math.min(env.maxW, card.w + dxCells));
          let nextH = Math.max(env.minH, Math.min(env.maxH, card.h + dyCells));
          // Hard-clamp against L-shaped neighbor corners while dragging diagonally.
          if (!rectFree(env.occ, card.x, card.y, nextW, nextH, cols, rows)) {
            if (rectFree(env.occ, card.x, card.y, nextW, curH, cols, rows)) {
              nextH = curH;
            } else if (rectFree(env.occ, card.x, card.y, curW, nextH, cols, rows)) {
              nextW = curW;
            } else {
              nextW = curW;
              nextH = curH;
            }
          }
          if (nextW !== curW || nextH !== curH) {
            curW = nextW;
            curH = nextH;
            cardEl.style.gridColumn = `${card.x + 1} / span ${curW}`;
            cardEl.style.gridRow = `${card.y + 1} / span ${curH}`;
            pillEl.textContent = `${curW}×${curH}`;
          }
        };

        const onUp = () => {
          window.removeEventListener("pointermove", onMove);
          window.removeEventListener("pointerup", onUp);
          window.removeEventListener("pointercancel", onUp);
          guideEl.remove();
          pillEl.remove();
          cardEl.classList.remove("resizing");
          onResizeStateChange?.(false);
          if (curW !== card.w || curH !== card.h) {
            onResizeCard?.(card.id, curW, curH);
          } else if (cardId !== selectedCardId) {
            onSelectCard?.(cardId);
          }
        };

        window.addEventListener("pointermove", onMove);
        window.addEventListener("pointerup", onUp);
        window.addEventListener("pointercancel", onUp);
      });
    });
  }
}
