// Ondée · Liquid Glass — 6 French meteorological & light presets.
// Shared across Web Console chrome, Settings 3x2 swatch gallery, and Studio 1:1 panel preview.

export const THEMES = [
  {
    id: "lueur",
    french: "Lueur",
    isLight: false,
    swatchBg: "linear-gradient(150deg, #0b1120 0%, #152238 58%, #090d16 100%)",
    swatchGlass: "rgba(26, 38, 60, 0.72)",
    swatchRim: "rgba(219, 234, 254, 0.36)",
    swatchAccent: "#7dd3fc",
    swatchText: "#edf2f9",
    semantic: {
      cpu: "#34d399",
      gpu: "#a3e635",
      ram: "#a78bfa",
      disk: "#94a3b8",
      netUp: "#38bdf8",
      netDown: "#f59e0b",
      ok: "#7dd3fc",
      warn: "#f5b041",
      crit: "#f06565",
      grid: "rgba(148, 176, 214, 0.22)",
      track: "rgba(148, 176, 214, 0.16)",
    },
  },
  {
    id: "aube",
    french: "Aube",
    isLight: true,
    swatchBg: "linear-gradient(150deg, #e7eef8 0%, #f6f8fc 56%, #e1eaf6 100%)",
    swatchGlass: "rgba(255, 255, 255, 0.84)",
    swatchRim: "rgba(255, 255, 255, 0.96)",
    swatchAccent: "#0284c7",
    swatchText: "#101b2d",
    semantic: {
      cpu: "#047857",
      gpu: "#4d7c0f",
      ram: "#6d28d9",
      disk: "#475569",
      netUp: "#0369a1",
      netDown: "#b45309",
      ok: "#0284c7",
      warn: "#b45309",
      crit: "#dc2626",
      grid: "rgba(71, 90, 117, 0.18)",
      track: "rgba(71, 90, 117, 0.14)",
    },
  },
  {
    id: "bruine",
    french: "Bruine",
    isLight: true,
    swatchBg: "linear-gradient(150deg, #d8ecf3 0%, #edf7fa 56%, #d2e7f0 100%)",
    swatchGlass: "rgba(247, 252, 255, 0.84)",
    swatchRim: "rgba(255, 255, 255, 0.96)",
    swatchAccent: "#0e7490",
    swatchText: "#0d2230",
    semantic: {
      cpu: "#047857",
      gpu: "#3f6212",
      ram: "#6d28d9",
      disk: "#334155",
      netUp: "#0e7490",
      netDown: "#b45309",
      ok: "#0e7490",
      warn: "#b45309",
      crit: "#b91c1c",
      grid: "rgba(62, 93, 112, 0.18)",
      track: "rgba(62, 93, 112, 0.14)",
    },
  },
  {
    id: "crepuscule",
    french: "Crépuscule",
    isLight: false,
    swatchBg: "linear-gradient(150deg, #171210 0%, #261c16 56%, #120e0c 100%)",
    swatchGlass: "rgba(44, 34, 28, 0.78)",
    swatchRim: "rgba(253, 224, 178, 0.30)",
    swatchAccent: "#f5b971",
    swatchText: "#f5efe8",
    semantic: {
      cpu: "#4ade80",
      gpu: "#c4e855",
      ram: "#c4b5fd",
      disk: "#b8a89a",
      netUp: "#7dd3fc",
      netDown: "#fbbf24",
      ok: "#f5b971",
      warn: "#f59e0b",
      crit: "#f87171",
      grid: "rgba(214, 186, 158, 0.20)",
      track: "rgba(214, 186, 158, 0.15)",
    },
  },
  {
    id: "heure_bleue",
    french: "Heure Bleue",
    isLight: false,
    swatchBg: "linear-gradient(150deg, #0c0f24 0%, #1a2048 56%, #0a0c1c 100%)",
    swatchGlass: "rgba(30, 38, 76, 0.74)",
    swatchRim: "rgba(221, 214, 254, 0.34)",
    swatchAccent: "#a5b4fc",
    swatchText: "#eef0ff",
    semantic: {
      cpu: "#34d399",
      gpu: "#bef264",
      ram: "#c4b5fd",
      disk: "#9ca8c8",
      netUp: "#60a5fa",
      netDown: "#fbbf24",
      ok: "#a5b4fc",
      warn: "#f5b041",
      crit: "#fb7185",
      grid: "rgba(165, 180, 252, 0.22)",
      track: "rgba(165, 180, 252, 0.16)",
    },
  },
  {
    id: "serein",
    french: "Serein",
    isLight: false,
    swatchBg: "linear-gradient(150deg, #000000 0%, #070a0f 58%, #000000 100%)",
    swatchGlass: "rgba(14, 18, 25, 0.90)",
    swatchRim: "rgba(203, 213, 225, 0.24)",
    swatchAccent: "#93c5fd",
    swatchText: "#e4eaf2",
    semantic: {
      cpu: "#34d399",
      gpu: "#a3e635",
      ram: "#a78bfa",
      disk: "#94a3b8",
      netUp: "#38bdf8",
      netDown: "#f59e0b",
      ok: "#93c5fd",
      warn: "#f5b041",
      crit: "#f06565",
      grid: "rgba(148, 163, 184, 0.20)",
      track: "rgba(148, 163, 184, 0.14)",
    },
  },
];

export const NIGHT_THEME_IDS = ["serein", "lueur", "crepuscule", "heure_bleue"];

const BY_ID = Object.fromEntries(THEMES.map((item) => [item.id, item]));

export function normalizeThemeId(raw) {
  const k = String(raw || "")
    .trim()
    .toLowerCase();
  if (!k || k === "dark" || k === "system" || k === "moonlight") return "lueur";
  if (k === "light" || k === "dawn") return "aube";
  if (k === "after_rain") return "bruine";
  if (k === "dusk_rain") return "crepuscule";
  if (k === "blue_hour" || k === "starlight") return "heure_bleue";
  if (k === "ink_rain") return "serein";
  return BY_ID[k] ? k : "lueur";
}

export function getThemeDef(raw) {
  return BY_ID[normalizeThemeId(raw)] || THEMES[0];
}

export function isLightTheme(raw) {
  return getThemeDef(raw).isLight;
}

export function effectivePanelTheme(ui) {
  if (ui?.panel_theme) return normalizeThemeId(ui.panel_theme);
  return normalizeThemeId(ui?.theme);
}

// Clamps overly bright hex accents on light themes so card values and strokes stay >= 4.5:1 legible.
// Matches Android ThemePalette.adaptAccent().
export function adaptAccentForTheme(hex, themeId) {
  if (!hex || typeof hex !== "string") return hex;
  if (!isLightTheme(themeId)) return hex;
  const m = /^#?([0-9a-f]{6})$/i.exec(hex.trim());
  if (!m) return hex;
  const n = Number.parseInt(m[1], 16);
  let r = (n >> 16) & 255;
  let g = (n >> 8) & 255;
  let b = n & 255;

  // Map standard dark semantic colors directly to their deepened light counterparts.
  const lower = `#${m[1].toLowerCase()}`;
  const sem = getThemeDef(themeId).semantic;
  const darkToLight = {
    "#34d399": sem.cpu,
    "#a3e635": sem.gpu,
    "#a78bfa": sem.ram,
    "#94a3b8": sem.disk,
    "#38bdf8": sem.netUp,
    "#7dd3fc": sem.ok,
    "#f59e0b": sem.netDown,
    "#f5b041": sem.warn,
    "#f06565": sem.crit,
  };
  if (darkToLight[lower]) return darkToLight[lower];

  const lum = (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255;
  if (lum <= 0.45) return `#${m[1]}`;
  const scale = 0.42 / lum;
  r = Math.max(0, Math.min(255, Math.round(r * scale)));
  g = Math.max(0, Math.min(255, Math.round(g * scale)));
  b = Math.max(0, Math.min(255, Math.round(b * scale)));
  const toHex = (v) => v.toString(16).padStart(2, "0");
  return `#${toHex(r)}${toHex(g)}${toHex(b)}`;
}
