import { getLang, t } from "./i18n.js";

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
    fields: ["temp", "clock", "power", "fan"],
    defaultFields: ["temp", "clock", "power"],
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
      const subs = [];
      if (fields.includes("clock") && snap.cpu_clock_mhz != null)
        subs.push(formatClock(snap.cpu_clock_mhz));
      if (fields.includes("fan") && snap.fan_rpm != null)
        subs.push(`${Math.round(snap.fan_rpm)} RPM`);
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
      const badges = [];
      if (fields.includes("temp") && snap.gpu_temp_c != null)
        badges.push(`${Math.round(snap.gpu_temp_c)}°C`);
      if (fields.includes("power") && snap.gpu_power_w != null && snap.gpu_power_w > 0)
        badges.push(`${Math.round(snap.gpu_power_w)}W`);
      const subs = [];
      if (fields.includes("vram")) {
        if (snap.vram_used_gb != null && snap.vram_total_gb) {
          subs.push(`${snap.vram_used_gb.toFixed(1)}/${Math.round(snap.vram_total_gb)} GB`);
        } else if (snap.vram_used_gb != null && snap.vram_used_gb > 0) {
          subs.push(`${snap.vram_used_gb.toFixed(1)} GB`);
        }
      }
      if (fields.includes("clock") && snap.gpu_clock_mhz != null)
        subs.push(formatClock(snap.gpu_clock_mhz));
      if (fields.includes("fan") && snap.gpu_fan_pct != null)
        subs.push(`Fan ${Math.round(snap.gpu_fan_pct)}%`);
      return {
        kind: singleKind(style),
        label: label || "GPU",
        meta: snap.gpu_model || "",
        badge: badges.join(" · "),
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
      const subs = [];
      if (fields.includes("used_total")) subs.push(`${used}/${total} GB`);
      if (fields.includes("free")) subs.push(`${free}G free`);
      if (fields.includes("pct") && unitPref !== "pct") subs.push(`${pct}%`);
      if (fields.includes("swap") && snap.swap_used_gb != null && snap.swap_total_gb > 0) {
        subs.push(`Swap ${snap.swap_used_gb.toFixed(1)}/${Math.round(snap.swap_total_gb)}G`);
      }
      return {
        kind: singleKind(style),
        label: label || "RAM",
        value: unitPref === "pct" ? String(pct) : used,
        unit: unitPref === "pct" ? "%" : "GB",
        sub: subs.join(" · "),
        progress: pct / 100,
        level: levelFor(pct, thresholds?.ram),
        color: color || SEMANTIC_COLORS.ram,
        series: h.ram || [pct],
      };
    }
    case "storage_ram": {
      const ramPct = Math.round(snap.ram_percent || 0);
      const ramColor = color || SEMANTIC_COLORS.storage_ram;
      const bars = [
        {
          label: "RAM",
          value: `${(snap.ram_used_gb || 0).toFixed(1)}/${Math.round(snap.ram_total_gb || 0)}G`,
          progress: ramPct / 100,
          level: levelFor(ramPct, thresholds?.ram),
          color: ramColor,
          group: "mem",
        },
      ];
      if (fields.includes("vram") && snap.vram_total_gb > 0) {
        const vu = Math.max(0, snap.vram_used_gb || 0);
        const vp = Math.min(100, Math.round((vu / snap.vram_total_gb) * 100));
        bars.push({
          label: "VRAM",
          value: `${vu.toFixed(1)}/${Math.round(snap.vram_total_gb)}G`,
          progress: vp / 100,
          level: levelFor(vp, thresholds?.gpu),
          color: SEMANTIC_COLORS.gpu,
          group: "mem",
        });
      }
      if (fields.includes("disks")) {
        const rawVols =
          Array.isArray(snap.disk_volumes) && snap.disk_volumes.length > 0
            ? [...snap.disk_volumes]
            : snap.disk_percent != null
              ? [
                  {
                    id: "/",
                    label: "/",
                    total_gb: snap.disk_total_gb || 0,
                    percent: snap.disk_percent,
                  },
                ]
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
        for (const v of rawVols.slice(0, 3)) {
          const p = Math.round(v.percent || 0);
          const id = String(v.id || "").trim();
          const dLbl =
            id === "/"
              ? "/"
              : id.length >= 2 && id[1] === ":"
                ? id.slice(0, 2).toUpperCase()
                : v.label || id || "DISK";
          bars.push({
            label: dLbl,
            value: `${p}%`,
            progress: p / 100,
            level: levelFor(p, thresholds?.ram),
            color: SEMANTIC_COLORS.disk,
            group: "disk",
          });
        }
      }
      return {
        kind: "storage_ram",
        label: label || "RAM & DISK",
        meta:
          fields.includes("uptime") && snap.uptime_sec != null
            ? `UP ${formatCompactUptime(snap.uptime_sec)}`
            : "",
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
  if (w.level === "crit") return "#f06565";
  if (w.level === "warn") return "#f5b041";
  if (w.color) return w.color;
  return "#7dd3fc";
}

function primaryColorFor(w) {
  return w.color || "#7dd3fc";
}

function buildSparkSVG(seriesA, seriesB, colorA, _showGrid, colorB = "#f59e0b") {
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
  inner += `<line x1="0" y1="15" x2="${W}" y2="15" stroke="#222c3f" stroke-opacity="0.65" stroke-width="0.7" />`;
  inner += `<line x1="0" y1="30" x2="${W}" y2="30" stroke="#222c3f" stroke-opacity="0.65" stroke-width="0.7" />`;
  inner += `<line x1="0" y1="45" x2="${W}" y2="45" stroke="#222c3f" stroke-opacity="0.65" stroke-width="0.7" />`;

  if (seriesB && seriesB.length > 0) {
    const ptsB = toPoints(seriesB);
    const polyB = ptsB.join(" ");
    inner += `<polygon points="0,${H} ${polyB} ${W},${H}" fill="${colorB}" fill-opacity="0.14" />`;
    inner += `<polyline points="${polyB}" fill="none" stroke="${colorB}" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />`;
  }

  const ptsA = toPoints(seriesA);
  const polyA = ptsA.join(" ");
  inner += `<polygon points="0,${H} ${polyA} ${W},${H}" fill="${colorA}" fill-opacity="0.16" />`;
  inner += `<polyline points="${polyA}" fill="none" stroke="${colorA}" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />`;

  return `<svg class="lx04-spark" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">${inner}</svg>`;
}

function buildRingSVG(progress, color) {
  const r = 36;
  const cx = 46;
  const cy = 46;
  const circ = 2 * Math.PI * r;
  const arcLen = circ * 0.75; // 270 deg open-bottom gauge
  const filled = arcLen * Math.max(0, Math.min(1, Number(progress) || 0));
  return `
    <svg class="lx04-ring-svg" viewBox="0 0 92 92">
      <circle cx="${cx}" cy="${cy}" r="${r}" fill="none" stroke="#1c2434" stroke-width="7.5"
        stroke-dasharray="${arcLen.toFixed(2)} ${circ.toFixed(2)}" stroke-linecap="round"
        transform="rotate(135 ${cx} ${cy})" />
      <circle cx="${cx}" cy="${cy}" r="${r}" fill="none" stroke="${color}" stroke-width="7.5"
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
    default:
      return `<svg ${common}><circle cx="12" cy="12" r="8"/></svg>`;
  }
}

export function renderWeatherIconSVG(icon, size = 18) {
  const common = `width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"`;
  switch (icon) {
    case "sun":
      return `<svg ${common} style="color:#fbbf24"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.93 4.93l1.41 1.41m11.32 11.32 1.41 1.41M2 12h2m16 0h2M4.93 19.07l1.41-1.41m11.32-11.32 1.41-1.41"/></svg>`;
    case "moon":
      return `<svg ${common} style="color:#93c5fd"><path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/></svg>`;
    case "partly_cloudy":
      return `<svg ${common} style="color:#cbd5e1"><path d="M12 3v1.5M5.6 5.6l1.1 1.1M18.4 5.6l-1.1 1.1" stroke="#fbbf24"/><circle cx="12" cy="10" r="3" stroke="#fbbf24"/><path d="M7 18h10a3.5 3.5 0 0 0 .5-6.96A5 5 0 0 0 8 11.5 3 3 0 0 0 7 18z" fill="#131823"/></svg>`;
    case "fog":
      return `<svg ${common} style="color:#94a3b8"><path d="M4 10h16M3 14h18M6 18h12"/></svg>`;
    case "rain":
      return `<svg ${common} style="color:#38bdf8"><path d="M6 14h11a3.5 3.5 0 0 0 .5-6.96A5 5 0 0 0 8 7.5 3 3 0 0 0 6 14z" stroke="#94a3b8"/><path d="M8 17l-1 3m5-3-1 3m5-3-1 3"/></svg>`;
    case "snow":
      return `<svg ${common} style="color:#e0f2fe"><path d="M6 13h11a3.5 3.5 0 0 0 .5-6.96A5 5 0 0 0 8 6.5 3 3 0 0 0 6 13z" stroke="#94a3b8"/><circle cx="8" cy="17.5" r="1" fill="currentColor"/><circle cx="12" cy="19" r="1" fill="currentColor"/><circle cx="16" cy="17.5" r="1" fill="currentColor"/></svg>`;
    case "storm":
      return `<svg ${common} style="color:#f59e0b"><path d="M6 13h11a3.5 3.5 0 0 0 .5-6.96A5 5 0 0 0 8 6.5 3 3 0 0 0 6 13z" stroke="#94a3b8"/><polygon points="13 13 9 18 12 18 11 22 15 16 12 16 13 13" fill="currentColor" stroke="none"/></svg>`;
    default:
      return `<svg ${common} style="color:#94a3b8"><path d="M6.5 17h11a3.5 3.5 0 0 0 .5-6.96A5 5 0 0 0 8.5 10.5 3 3 0 0 0 6.5 17z"/></svg>`;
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

function clockNow(showSeconds = false) {
  const d = new Date();
  const hm = `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  return showSeconds ? `${hm}:${String(d.getSeconds()).padStart(2, "0")}` : hm;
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
            <span class="lx04-sr-lbl">${escapeHTML(b.label)}</span>
            <span class="lx04-sr-val mono ${escapeHTML(b.level || "")}">${escapeHTML(b.value)}</span>
          </div>
          <div class="lx04-bar" style="margin-top:2px"><div class="lx04-bar-fill" style="width:${pct}%;background:${escapeHTML(fill)}"></div></div>
        </div>`;
    };
    return `
      <div class="lx04-head">
        <span>${escapeHTML(w.label || "RAM & DISK")}</span>
        <span class="lx04-meta mono">${escapeHTML(w.meta || "")}</span>
      </div>
      <div class="lx04-sr-mem">${memBars.map(renderBar).join("")}</div>
      ${diskBars.length > 0 ? `<div class="lx04-sr-disks" style="--sr-cols:${diskBars.length}">${diskBars.map(renderBar).join("")}</div>` : ""}`;
  }
  if (w.kind === "stat_pair") {
    const cB = w.color_b || "#f59e0b";
    return `
      <div class="lx04-head">
        <span>${escapeHTML(w.label)}</span>
        <span class="lx04-sub">${escapeHTML(w.sub || "")}</span>
      </div>
      <div class="lx04-pair">
        <div><span class="lx04-pair-a" style="${w.color ? `color:${escapeHTML(w.color)}` : ""}">${escapeHTML(w.a_label)}</span>${escapeHTML(w.a_value)}</div>
        <div><span class="lx04-pair-b" style="color:${escapeHTML(cB)}">${escapeHTML(w.b_label)}</span>${escapeHTML(w.b_value)}</div>
      </div>`;
  }
  if (w.kind === "ring") {
    const color = barColorFor(w);
    return `
      <div class="lx04-head">
        <span>${escapeHTML(w.label)}</span>
        ${w.meta ? `<span class="lx04-meta">${escapeHTML(w.meta)}</span>` : ""}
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
    const cB = w.color_b || "#f59e0b";
    const spark = buildSparkSVG(w.series, w.series_b, cA, wide, cB);
    return `
      <div class="lx04-head">
        <span>${escapeHTML(w.label)}</span>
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
      ? `<span class="lx04-meta">${escapeHTML(w.meta)}</span>`
      : `<span class="lx04-sub">${escapeHTML(w.sub || "")}</span>`;
    const rightValStack =
      w.badge || (w.meta && w.sub)
        ? `<div class="lx04-val-side">
            ${w.badge ? `<span class="lx04-badge mono">${escapeHTML(w.badge)}</span>` : ""}
            ${w.meta && w.sub ? `<span class="lx04-sub">${escapeHTML(w.sub)}</span>` : ""}
          </div>`
        : "";
    return `
      <div class="lx04-head">
        <span>${escapeHTML(w.label)}</span>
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
      ? `<div class="lx04-bar"><div class="lx04-bar-fill" style="width:${pct}%;background:${color}"></div></div>`
      : "";
  const rightHeader = w.meta
    ? `<span class="lx04-meta">${escapeHTML(w.meta)}</span>`
    : `<span class="lx04-sub">${escapeHTML(w.sub || "")}</span>`;
  return `
    <div class="lx04-head">
      <span>${escapeHTML(w.label)}</span>
      ${rightHeader}
    </div>
    <div class="lx04-val-row">
      <span class="lx04-val ${escapeHTML(w.level || "")}">${escapeHTML(w.value)}</span>
      <span class="lx04-unit">${escapeHTML(w.unit || "")}</span>
      ${w.badge ? `<div class="lx04-val-side"><span class="lx04-badge mono">${escapeHTML(w.badge)}</span></div>` : ""}
    </div>
    ${bar}`;
}

export function renderHomePreview(container, opts) {
  const {
    hostName,
    os,
    home,
    actions,
    systemActions,
    snap,
    hist,
    audio,
    weather,
    pushItems,
    thresholds,
    selectedCardId,
    selectedEmptyCell,
    onSelectCard,
    onSelectEmpty,
    onDropCard,
    onVolumeOp,
  } = opts;

  const cols = home?.cols || 4;
  const rows = home?.rows || 2;
  const cards = home?.cards || [];

  const occ = Array.from({ length: rows }, () => Array(cols).fill(false));
  for (const c of cards) {
    for (let r = c.y; r < c.y + c.h; r++) {
      for (let col = c.x; col < c.x + c.w; col++) {
        if (r >= 0 && r < rows && col >= 0 && col < cols) occ[r][col] = true;
      }
    }
  }

  let dragCardId = null;

  const cardEls = cards.map((c) => {
    const sel = c.id === selectedCardId ? "selected" : "";
    const accent = (c.color || "").trim();
    const style = `grid-column:${c.x + 1} / span ${c.w};grid-row:${c.y + 1} / span ${c.h}${accent ? `;--card-accent:${escapeHTML(accent)}` : ""}`;
    let inner = "";

    let extraCls = "";
    if (c.type === "clock") {
      const compact = c.w === 1;
      if (c.borderless) extraCls = "borderless";
      const wInfo = c.show_weather ? weather : null;
      let weatherHTML = "";
      if (wInfo) {
        const uSym = wInfo.unit === "f" ? "°F" : "°C";
        if (c.h <= 1) {
          weatherHTML = `<div class="lx04-clock-wx compact">${renderWeatherIconSVG(wInfo.icon, compact ? 16 : 20)}<span class="lx04-clock-wx-temp mono">${Math.round(wInfo.temp)}${uSym}</span></div>`;
        } else {
          weatherHTML = `<div class="lx04-clock-wx full">${renderWeatherIconSVG(wInfo.icon, 24)}<span class="lx04-clock-wx-temp mono">${Math.round(wInfo.temp)}${uSym}</span><span class="lx04-clock-wx-detail">${escapeHTML(wInfo.condition || "")} · <span class="mono">${Math.round(wInfo.lo)}°/${Math.round(wInfo.hi)}°</span></span></div>`;
        }
      }
      inner = `
        <div class="lx04-bento-clock ${compact ? "compact" : ""} ${c.borderless ? "hero" : ""}">
          <div class="lx04-bento-clock-time mono" style="${accent ? `color:${escapeHTML(accent)}` : ""}">${renderClockTimeHTML(Boolean(c.show_seconds), Boolean(c.borderless || c.show_weather))}</div>
          <div class="lx04-bento-clock-date">${escapeHTML(dateNowFormatted())}</div>
          ${weatherHTML}
          ${c.title ? `<div class="lx04-bento-clock-sub">${escapeHTML(c.title)}</div>` : ""}
        </div>`;
    } else if (c.type === "weather") {
      const wInfo = weather;
      if (!wInfo) {
        inner = `
          <div class="lx04-head"><span>${escapeHTML(c.title || "WEATHER")}</span></div>
          <div class="lx04-sub" style="margin:auto">—</div>`;
      } else {
        const uSym = wInfo.unit === "f" ? "°F" : "°C";
        inner = `
          <div class="lx04-head">
            <span>${escapeHTML(c.title || wInfo.city || "WEATHER")}</span>
            <span class="lx04-sub">${escapeHTML(wInfo.condition || "")}</span>
          </div>
          <div class="lx04-wx-main">
            ${renderWeatherIconSVG(wInfo.icon, c.w === 1 ? 24 : 30)}
            <span class="lx04-val mono">${Math.round(wInfo.temp)}<span class="lx04-unit">${uSym}</span></span>
          </div>
          ${c.w >= 2 ? `<div class="lx04-sub mono">${Math.round(wInfo.lo)}° / ${Math.round(wInfo.hi)}° · ${Math.round(wInfo.feels_like)}°</div>` : ""}`;
      }
    } else if (c.type === "push") {
      const hit = (pushItems || []).find((p) => p.id === c.push_id);
      if (hit?.widget) {
        inner = renderMetricWidgetInner(hit.widget, c.w >= 2);
      } else {
        inner = `
          <div class="lx04-head">
            <span>${escapeHTML(c.title || c.push_id || "PUSH")}</span>
            <span class="lx04-meta mono">${escapeHTML(c.push_id || "")}</span>
          </div>
          <div class="lx04-sub" style="margin:auto">—</div>`;
      }
    } else if (c.type === "stats_quad") {
      const metrics = c.metrics?.length ? c.metrics : ["cpu", "gpu", "ram", "net"];
      const tiles = metrics
        .slice(0, 4)
        .map((m) => {
          const tile = synthesizeQuadTile(m, snap, thresholds);
          return `
            <div class="lx04-quad-item">
              <span class="lx04-quad-lbl">${escapeHTML(tile.label)}</span>
              <span class="lx04-quad-val mono ${escapeHTML(tile.level)}">${escapeHTML(tile.value)}</span>
            </div>`;
        })
        .join("");
      inner = `
        ${c.title ? `<div class="lx04-head"><span>${escapeHTML(c.title)}</span></div>` : ""}
        <div class="lx04-bento-quad">${tiles}</div>`;
    } else if (c.type === "host") {
      const up = formatCompactUptime(snap?.uptime_sec);
      const hasBat = snap?.battery_pct != null;
      const bLbl = hasBat ? "BAT" : "RAM";
      const bVal = hasBat
        ? `${Math.round(snap.battery_pct)}%${snap.battery_charging ? " ⚡" : ""}`
        : snap
          ? `${Math.round(snap.ram_percent || 0)}%`
          : "—";
      inner = `
        <div class="lx04-head">
          <span>${escapeHTML(c.title || "HOST")}</span>
          <span class="lx04-sub">${escapeHTML(String(os || "").toUpperCase())}</span>
        </div>
        <div class="lx04-bento-host-name">${escapeHTML(hostName || "ondee")}</div>
        <div class="lx04-bento-host-meta mono">
          <span><strong>UP</strong> ${escapeHTML(up)}</span>
          <span><strong>${escapeHTML(bLbl)}</strong> ${escapeHTML(bVal)}</span>
        </div>`;
    } else if (c.type === "volume") {
      const avail = audio ? Boolean(audio.available) : true;
      const vol = audio?.available ? Math.max(0, Math.min(100, Math.round(audio.volume))) : 65;
      const muted = Boolean(audio?.muted);
      const fillColor = muted ? "#f5b041" : accent || "#38bdf8";
      inner = `
        <div class="lx04-head">
          <span>${escapeHTML(c.title || "VOLUME")}</span>
          <span class="lx04-sub mono ${muted ? "warn" : ""}">${avail ? (muted ? escapeHTML(t("home.muted")) : `${vol}%`) : "N/A"}</span>
        </div>
        <div class="lx04-bar" style="margin:3px 0 6px"><div class="lx04-bar-fill" style="width:${avail ? vol : 0}%;background:${fillColor}"></div></div>
        <div class="lx04-vol-btns">
          <button type="button" class="lx04-vol-btn" data-vol-op="down" title="-5%">−</button>
          <button type="button" class="lx04-vol-btn ${muted ? "muted" : ""}" data-vol-op="mute_toggle" title="Mute">${renderSystemIconSVG(muted ? "mute_toggle" : "volume_up", 13)}</button>
          <button type="button" class="lx04-vol-btn" data-vol-op="up" title="+5%">+</button>
        </div>`;
    } else if (c.type === "actions") {
      const resolved = (c.action_ids || [])
        .map((id) => resolveActionMeta(id, actions, systemActions))
        .filter(Boolean)
        .slice(0, 4);
      const btnCols =
        resolved.length <= 1
          ? 1
          : c.w === 1
            ? 1
            : resolved.length === 2
              ? 2
              : c.h >= 2
                ? 2
                : Math.min(resolved.length, 4);
      const itemsHTML =
        resolved.length > 0
          ? resolved
              .map((a) => {
                const iconHTML = String(a.icon || "").startsWith("sys:")
                  ? renderSystemIconSVG(a.icon, resolved.length >= 4 && c.h === 1 ? 14 : 16)
                  : a.icon
                    ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
                    : escapeHTML((a.label || "?").slice(0, 2).toUpperCase());
                return `
                  <div class="lx04-mini-act" style="${a.color ? `--tile-accent:${escapeHTML(a.color)}` : ""}">
                    <span class="lx04-mini-act-ico" style="${a.color ? `color:${escapeHTML(a.color)}` : ""}">${iconHTML}</span>
                    <span class="lx04-mini-act-lbl">${escapeHTML(a.label)}</span>
                  </div>`;
              })
              .join("")
          : `<div class="lx04-sub" style="margin:auto">${escapeHTML(t("home.actionsEmpty"))}</div>`;
      inner = `<div class="lx04-bento-actions" style="--act-cols:${btnCols}">${itemsHTML}</div>`;
    } else if (c.type === "metric") {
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
      inner = renderMetricWidgetInner(w, c.w >= 2);
    }

    return `<div class="lx04-slot lx04-bento-card ${extraCls} ${sel}" draggable="true" data-card-id="${escapeHTML(c.id)}" data-x="${c.x}" data-y="${c.y}" style="${style}">${inner}</div>`;
  });

  const emptyEls = [];
  for (let r = 0; r < rows; r++) {
    for (let col = 0; col < cols; col++) {
      if (occ[r][col]) continue;
      const isSel = selectedEmptyCell && selectedEmptyCell.x === col && selectedEmptyCell.y === r;
      emptyEls.push(
        `<div class="lx04-slot lx04-bento-empty ${isSel ? "selected" : ""}" data-empty-x="${col}" data-empty-y="${r}" style="grid-column:${col + 1};grid-row:${r + 1}">+</div>`,
      );
    }
  }

  container.innerHTML = `
    <div class="lx04-bezel">
      <div class="lx04-screen">
        <div class="lx04-topbar">
          <span class="mono">${clockNow()}</span>
          <span class="lx04-pill"><span>${escapeHTML(hostName || "ondee")}</span><span class="lx04-pill-dot"></span></span>
        </div>
        <div class="lx04-bento">${cardEls.join("")}${emptyEls.join("")}</div>
        <div class="lx04-dots"><span class="active"></span><span></span><span></span></div>
      </div>
    </div>`;

  container.querySelectorAll("[data-vol-op]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      onVolumeOp?.(btn.dataset.volOp);
    });
  });

  container.querySelectorAll("[data-card-id]").forEach((el) => {
    const id = el.dataset.cardId;
    const x = Number(el.dataset.x);
    const y = Number(el.dataset.y);
    el.addEventListener("click", () => onSelectCard?.(id));
    el.addEventListener("dragstart", (e) => {
      dragCardId = id;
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
      if (dragCardId && dragCardId !== id) {
        onDropCard?.(dragCardId, x, y, id);
      }
      dragCardId = null;
    });
  });

  container.querySelectorAll("[data-empty-x]").forEach((el) => {
    const x = Number(el.dataset.emptyX);
    const y = Number(el.dataset.emptyY);
    el.addEventListener("click", () => onSelectEmpty?.(x, y));
    el.addEventListener("dragover", (e) => {
      e.preventDefault();
      el.classList.add("drag-over");
    });
    el.addEventListener("dragleave", () => el.classList.remove("drag-over"));
    el.addEventListener("drop", (e) => {
      e.preventDefault();
      el.classList.remove("drag-over");
      if (dragCardId) {
        onDropCard?.(dragCardId, x, y, null);
      }
      dragCardId = null;
    });
  });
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
      return `<div class="${cls}" draggable="true" data-slot="${idx}">${renderMetricWidgetInner(w, isHero || isWide)}</div>`;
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

export function renderLauncherPreview(container, opts) {
  const {
    hostName,
    actions,
    cols = 4,
    rows = 2,
    pageIndex = 0,
    selectedIndex = -1,
    onSelectAction,
    onClickEmpty,
    onReorder,
  } = opts;

  const perPage = Math.max(1, cols * rows);
  const totalPages = Math.max(1, Math.ceil(((actions?.length || 0) + 1) / perPage));
  const cur = Math.min(pageIndex, totalPages - 1);
  const start = cur * perPage;

  // Auto-scale icon and font size cleanly for 3x2 / 4x2 / 3x3 / 4x3 / 5x2
  const iconPx = rows >= 3 ? (cols >= 4 ? 26 : 28) : cols >= 5 ? 30 : cols <= 3 ? 40 : 34;
  const fontPx = rows >= 3 ? 10 : cols >= 5 ? 10.5 : 11.5;

  let dragFrom = -1;
  const cells = [];
  for (let i = 0; i < perPage; i++) {
    const globalIdx = start + i;
    const a = actions?.[globalIdx];
    if (a) {
      const accent = (a.color || "").trim();
      const tileStyle = accent ? `--tile-accent:${escapeHTML(accent)}` : "";
      const isSysIcon = String(a.icon || "").startsWith("sys:");
      const iconBg =
        a.icon && !isSysIcon
          ? "transparent"
          : accent
            ? `color-mix(in srgb, ${escapeHTML(accent)} 34%, rgba(255,255,255,0.08))`
            : "rgba(30, 58, 95, 0.72)";
      const iconHTML = isSysIcon
        ? `<span style="display:flex;align-items:center;justify-content:center;color:${escapeHTML(accent || "#7dd3fc")}">${renderSystemIconSVG(a.icon, Math.max(16, Math.round(iconPx * 0.58)))}</span>`
        : a.icon
          ? `<img src="/api/console/icons/${encodeURIComponent(a.icon)}.png" alt="" />`
          : escapeHTML((a.label || "?").trim().slice(0, 2).toUpperCase());
      cells.push(`
        <div class="lx04-tile ${accent ? "tinted" : ""} ${globalIdx === selectedIndex ? "selected" : ""}" draggable="true" data-tile-idx="${globalIdx}" style="${tileStyle}">
          <div class="lx04-tile-icon" style="background:${escapeHTML(iconBg)}">${iconHTML}</div>
          <div class="lx04-tile-label">${escapeHTML(a.label)}</div>
        </div>`);
    } else {
      cells.push(`<div class="lx04-tile empty-add" data-empty-add="1" title="+">+</div>`);
    }
  }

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
        <div class="lx04-launcher-grid" style="--lc-cols:${cols};--lc-rows:${rows};--lc-icon:${iconPx}px;--lc-font:${fontPx}px">
          ${cells.join("")}
        </div>
        <div class="lx04-dots">${dots}</div>
      </div>
    </div>`;

  container.querySelectorAll("[data-tile-idx]").forEach((el) => {
    const idx = Number(el.dataset.tileIdx);
    el.addEventListener("click", () => onSelectAction?.(idx));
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
        onReorder?.(dragFrom, idx);
      }
      dragFrom = -1;
    });
  });

  container.querySelectorAll("[data-empty-add]").forEach((el) => {
    el.addEventListener("click", () => onClickEmpty?.());
  });
}
