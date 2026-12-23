import { t } from "./i18n.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function createModalShell(id) {
  document.querySelector(`#${id}`)?.remove();
  const backdrop = document.createElement("div");
  backdrop.id = id;
  backdrop.className = "modal-backdrop";

  const onKey = (e) => {
    if (e.key === "Escape") close();
  };
  const close = () => {
    window.removeEventListener("keydown", onKey);
    backdrop.remove();
  };
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });
  window.addEventListener("keydown", onKey);
  document.body.appendChild(backdrop);
  return { backdrop, close };
}

const WF_TONE = {
  clock: ["#38bdf8", "rgba(56,189,248,0.22)"],
  cpu: ["#34d399", "rgba(52,211,153,0.22)"],
  gpu: ["#a3e635", "rgba(163,230,53,0.22)"],
  ram: ["#a78bfa", "rgba(167,139,250,0.22)"],
  net: ["#f59e0b", "rgba(245,158,11,0.22)"],
  disk: ["#94a3b8", "rgba(148,163,184,0.22)"],
  wx: ["#22d3ee", "rgba(34,211,238,0.22)"],
  pomo: ["#fb7185", "rgba(251,113,133,0.24)"],
  note: ["#e2e8f0", "rgba(226,232,240,0.16)"],
  media: ["#f472b6", "rgba(244,114,182,0.22)"],
  vol: ["#60a5fa", "rgba(96,165,250,0.22)"],
  act: ["#818cf8", "rgba(129,140,248,0.22)"],
  inbox: ["#fbbf24", "rgba(251,191,36,0.22)"],
  photo: ["#fb923c", "rgba(251,146,60,0.22)"],
  host: ["#2dd4bf", "rgba(45,212,191,0.22)"],
  push: ["#c084fc", "rgba(192,132,252,0.22)"],
};

const PRESET_SPECS = {
  home: {
    cat: "desk",
    cols: 12,
    rows: 4,
    rects: [
      [0, 0, 6, 2, "CLOCK", "clock"],
      [6, 0, 6, 2, "VOL", "vol"],
      [0, 2, 6, 2, "QUAD", "cpu"],
      [6, 2, 6, 2, "ACT", "act"],
    ],
  },
  focus_desk: {
    cat: "desk",
    cols: 12,
    rows: 4,
    borderless: true,
    zeroPoll: true,
    rects: [
      [0, 0, 6, 1, "CLOCK", "clock"],
      [0, 1, 6, 3, "POMO", "pomo"],
      [6, 0, 6, 3, "NOTE", "note"],
      [6, 3, 6, 1, "MEDIA", "media"],
    ],
  },
  morning_brief: {
    cat: "desk",
    cols: 12,
    rows: 4,
    borderless: true,
    zeroPoll: true,
    rects: [
      [0, 0, 6, 2, "CLOCK", "clock"],
      [0, 2, 6, 1, "FC", "wx"],
      [0, 3, 6, 1, "SUN", "inbox"],
      [6, 0, 6, 2, "NOTE", "note"],
      [6, 2, 6, 2, "INBOX", "inbox"],
    ],
  },
  command_hub: {
    cat: "desk",
    cols: 12,
    rows: 6,
    borderless: true,
    rects: [
      [0, 0, 6, 3, "CLOCK", "clock"],
      [6, 0, 6, 3, "INBOX", "inbox"],
      [0, 3, 12, 1, "QUAD", "cpu"],
      [0, 4, 6, 2, "MEDIA", "media"],
      [6, 4, 6, 2, "ACT", "act"],
    ],
  },
  monitor_2x2: {
    cat: "hardware",
    cols: 12,
    rows: 4,
    rects: [
      [0, 0, 6, 2, "CPU", "cpu"],
      [6, 0, 6, 2, "GPU", "gpu"],
      [0, 2, 6, 2, "RAM", "ram"],
      [6, 2, 6, 2, "NET", "net"],
    ],
  },
  monitor_3x2: {
    cat: "hardware",
    cols: 12,
    rows: 4,
    rects: [
      [0, 0, 4, 2, "CPU", "cpu"],
      [4, 0, 4, 2, "GPU", "gpu"],
      [8, 0, 4, 2, "RAM", "ram"],
      [0, 2, 4, 2, "DISK", "ram"],
      [4, 2, 4, 2, "NET", "net"],
      [8, 2, 4, 2, "IO", "disk"],
    ],
  },
  system_overview: {
    cat: "hardware",
    cols: 12,
    rows: 4,
    rects: [
      [0, 0, 12, 1, "QUAD 1×4", "cpu"],
      [0, 1, 6, 3, "HOST", "host"],
      [6, 1, 6, 2, "CPU", "cpu"],
      [6, 3, 6, 1, "NET", "net"],
    ],
  },
  gaming_hud: {
    cat: "hardware",
    cols: 12,
    rows: 6,
    rects: [
      [0, 0, 6, 3, "GPU", "gpu"],
      [6, 0, 6, 3, "CPU", "cpu"],
      [0, 3, 6, 3, "RAM", "ram"],
      [6, 3, 6, 2, "NET", "net"],
      [6, 5, 6, 1, "VOL", "vol"],
    ],
  },
  dev_ops: {
    cat: "hardware",
    cols: 12,
    rows: 4,
    rects: [
      [0, 0, 12, 1, "QUAD 1×4", "cpu"],
      [0, 1, 6, 3, "CI", "inbox"],
      [6, 1, 6, 2, "NOTE", "note"],
      [6, 3, 3, 1, "P1", "push"],
      [9, 3, 3, 1, "P2", "push"],
    ],
  },
  media_deck: {
    cat: "showcase",
    cols: 12,
    rows: 4,
    borderless: true,
    zeroPoll: true,
    rects: [
      [0, 0, 6, 4, "MEDIA", "media"],
      [6, 0, 6, 2, "VOL", "vol"],
      [6, 2, 6, 2, "ACT", "act"],
    ],
  },
  weather_station: {
    cat: "showcase",
    cols: 12,
    rows: 4,
    borderless: true,
    zeroPoll: true,
    rects: [
      [0, 0, 6, 2, "NOW", "wx"],
      [6, 0, 6, 2, "AQI", "cpu"],
      [0, 2, 12, 1, "FORECAST", "wx"],
      [0, 3, 6, 1, "SUN", "inbox"],
      [6, 3, 6, 1, "CLK", "clock"],
    ],
  },
  photo_frame: {
    cat: "showcase",
    cols: 12,
    rows: 4,
    borderless: true,
    zeroPoll: true,
    rects: [
      [0, 0, 7, 4, "PHOTO", "photo"],
      [7, 0, 5, 2, "CLK", "clock"],
      [7, 2, 5, 2, "WX", "wx"],
    ],
  },
  launcher: {
    cat: "basic",
    cols: 12,
    rows: 4,
    zeroPoll: true,
    rects: [
      [0, 0, 3, 2, "", "act"],
      [3, 0, 3, 2, "", "act"],
      [6, 0, 3, 2, "", "act"],
      [9, 0, 3, 2, "", "act"],
      [0, 2, 3, 2, "", "act"],
      [3, 2, 3, 2, "", "act"],
      [6, 2, 3, 2, "", "act"],
      [9, 2, 3, 2, "", "act"],
    ],
  },
  minimal_clock: {
    cat: "basic",
    cols: 12,
    rows: 4,
    borderless: true,
    zeroPoll: true,
    rects: [[0, 0, 12, 4, "CLOCK", "clock"]],
  },
  blank: {
    cat: "basic",
    cols: 12,
    rows: 4,
    zeroPoll: true,
    rects: [],
  },
};

export function renderMiniWireframe(cards, cols = 12, rows = 4) {
  const c = cols || 12;
  const r = rows || 4;
  const rects = (cards || [])
    .map((card) => {
      const tone = card.tone ? WF_TONE[card.tone] : null;
      const colorStyle = tone
        ? `;background:${tone[1]};border-color:${tone[0]}66;color:${tone[0]}`
        : "";
      const lbl = card.label ? `<span>${esc(card.label)}</span>` : "";
      return `<span class="mini-wf-card ${lbl ? "labeled" : ""}" style="grid-column:${card.x + 1} / span ${card.w};grid-row:${card.y + 1} / span ${card.h}${colorStyle}">${lbl}</span>`;
    })
    .join("");
  return `<div class="mini-wf" style="--wf-cols:${c};--wf-rows:${r}">${rects || `<span class="mini-wf-empty">${c}×${r}</span>`}</div>`;
}

export function openPresetModal({ presets, onSelect }) {
  const { backdrop, close } = createModalShell("ondee-preset-modal");
  const cats = ["all", "desk", "hardware", "showcase", "basic"];
  let activeCat = "all";

  const render = () => {
    const visible =
      activeCat === "all"
        ? presets
        : presets.filter((pk) => (PRESET_SPECS[pk]?.cat || "basic") === activeCat);
    const tabsHTML = cats
      .map((cat) => {
        const count =
          cat === "all"
            ? presets.length
            : presets.filter((pk) => (PRESET_SPECS[pk]?.cat || "basic") === cat).length;
        return `<button type="button" class="seg-btn ${cat === activeCat ? "active" : ""}" data-pm-cat="${cat}">${esc(t(`canvas.presetCat.${cat}`))} <span class="mono" style="opacity:.7">(${count})</span></button>`;
      })
      .join("");

    const cardsHTML = visible
      .map((pk) => {
        const spec = PRESET_SPECS[pk] || { cols: 12, rows: 4, rects: [] };
        const rects = spec.rects.map(([x, y, w, h, label, tone]) => ({
          x,
          y,
          w,
          h,
          label,
          tone,
        }));
        const badges = [
          `<span class="badge small mono">${spec.cols}×${spec.rows}</span>`,
          spec.zeroPoll
            ? `<span class="badge small ok">${esc(t("canvas.presetBadge.zeroPoll"))}</span>`
            : "",
          spec.borderless
            ? `<span class="badge small">${esc(t("canvas.presetBadge.borderless"))}</span>`
            : "",
        ]
          .filter(Boolean)
          .join("");
        return `
          <button type="button" class="preset-gallery-card" data-pick-preset="${pk}">
            ${renderMiniWireframe(rects, spec.cols, spec.rows)}
            <div class="row-between" style="width:100%;gap:4px">
              <span class="home-pick-title">${esc(t(`canvas.preset.${pk}`))}</span>
              <span class="preset-badges">${badges}</span>
            </div>
            <div class="home-pick-desc">${esc(t(`canvas.presetDesc.${pk}`))}</div>
          </button>`;
      })
      .join("");

    backdrop.innerHTML = `
      <div class="modal-card modal-wide stack" role="dialog" aria-modal="true" style="max-width:780px">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("canvas.choosePreset"))}</h2>
          <button type="button" class="btn small ghost" id="pm-close">${esc(t("common.close"))}</button>
        </div>
        <div class="seg-control" style="flex-wrap:wrap">${tabsHTML}</div>
        <div class="preset-gallery-grid">${cardsHTML}</div>
      </div>`;

    backdrop.querySelector("#pm-close")?.addEventListener("click", close);
    backdrop.querySelectorAll("[data-pm-cat]").forEach((btn) => {
      btn.addEventListener("click", () => {
        activeCat = btn.dataset.pmCat;
        render();
      });
    });
    backdrop.querySelectorAll("[data-pick-preset]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const preset = btn.dataset.pickPreset;
        close();
        onSelect(preset);
      });
    });
  };
  render();
}

function renderCatalogThumb(item) {
  switch (item.key) {
    case "metric_cpu":
    case "metric_gpu": {
      const col = item.key === "metric_gpu" ? "#a3e635" : "#34d399";
      const lbl = item.key === "metric_gpu" ? "GPU" : "CPU";
      const val = item.key === "metric_gpu" ? "58%" : "34%";
      return `<div class="cat-thumb">
        <div class="cat-th-row"><span class="cat-th-lbl">${lbl}</span><span class="cat-th-pill">64°C</span></div>
        <div class="cat-th-val" style="color:${col}">${val}</div>
        <svg class="cat-th-svg" viewBox="0 0 100 22" preserveAspectRatio="none">
          <path d="M0,18 L18,14 L36,16 L54,8 L72,11 L100,6 L100,22 L0,22 Z" fill="${col}" opacity="0.22"/>
          <path d="M0,18 L18,14 L36,16 L54,8 L72,11 L100,6" fill="none" stroke="${col}" stroke-width="2"/>
        </svg>
      </div>`;
    }
    case "metric_ram":
      return `<div class="cat-thumb cat-thumb-center">
        <svg width="40" height="40" viewBox="0 0 40 40">
          <circle cx="20" cy="20" r="14" fill="none" stroke="#1e293b" stroke-width="4" stroke-dasharray="66 24" transform="rotate(135 20 20)"/>
          <circle cx="20" cy="20" r="14" fill="none" stroke="#a78bfa" stroke-width="4" stroke-linecap="round" stroke-dasharray="36 54" transform="rotate(135 20 20)"/>
          <text x="20" y="23" text-anchor="middle" fill="#edf2f9" font-size="9" font-weight="700">48%</text>
        </svg>
      </div>`;
    case "metric_storage_ram":
      return `<div class="cat-thumb" style="justify-content:space-between">
        <div class="cat-th-bar"><span style="width:52%;background:#a78bfa"></span></div>
        <div class="cat-th-bar"><span style="width:38%;background:#a3e635"></span></div>
        <div style="display:grid;grid-template-columns:1fr 1fr 1fr;gap:4px">
          <div class="cat-th-bar"><span style="width:68%;background:#94a3b8"></span></div>
          <div class="cat-th-bar"><span style="width:42%;background:#94a3b8"></span></div>
          <div class="cat-th-bar"><span style="width:24%;background:#94a3b8"></span></div>
        </div>
      </div>`;
    case "metric_net":
      return `<div class="cat-thumb">
        <div class="cat-th-row"><span style="color:#38bdf8;font-weight:700;font-size:10px">↑ 1.8M</span><span style="color:#f59e0b;font-weight:700;font-size:10px">↓ 12M</span></div>
        <svg class="cat-th-svg" viewBox="0 0 100 24" preserveAspectRatio="none">
          <path d="M0,20 L25,16 L50,18 L75,10 L100,12" fill="none" stroke="#38bdf8" stroke-width="1.8"/>
          <path d="M0,18 L25,10 L50,14 L75,5 L100,8" fill="none" stroke="#f59e0b" stroke-width="1.8"/>
        </svg>
      </div>`;
    case "metric_disk":
      return `<div class="cat-thumb" style="justify-content:space-between">
        <div class="cat-th-row"><span class="cat-th-lbl">DISK C:</span><span class="cat-th-pill">340/500G</span></div>
        <div class="cat-th-val">68%</div>
        <div class="cat-th-bar"><span style="width:68%;background:#94a3b8"></span></div>
      </div>`;
    case "stats_quad":
      return `<div class="cat-thumb" style="display:grid;grid-template-columns:1fr 1fr;gap:4px">
        <span class="cat-th-quad" style="border-left:2px solid #34d399">CPU <b>34%</b></span>
        <span class="cat-th-quad" style="border-left:2px solid #a3e635">GPU <b>58%</b></span>
        <span class="cat-th-quad" style="border-left:2px solid #a78bfa">RAM <b>44%</b></span>
        <span class="cat-th-quad" style="border-left:2px solid #38bdf8">NET <b>12M</b></span>
      </div>`;
    case "host":
      return `<div class="cat-thumb" style="justify-content:space-between">
        <div class="cat-th-row"><span class="cat-th-lbl">HOST</span><span class="cat-th-pill">macOS 15</span></div>
        <div style="font-size:10.5px;font-weight:700;color:#edf2f9">MacBook-Air</div>
        <div style="display:grid;grid-template-columns:1fr 1fr;gap:2px;font-size:8.5px;color:#94a3b8">
          <span><b style="color:#34d399">CPU</b> M4</span><span><b style="color:#a78bfa">MEM</b> 13/16G</span>
          <span><b style="color:#38bdf8">IP</b> .1.189</span><span><b style="color:#38bdf8">UP</b> 5d 11h</span>
        </div>
      </div>`;
    case "clock":
      return `<div class="cat-thumb" style="justify-content:center;gap:2px">
        <div style="font-size:18px;font-weight:300;letter-spacing:1px;color:#edf2f9;line-height:1">00<span style="opacity:.45">:</span>58<sup style="font-size:8px;opacity:.7">09</sup></div>
        <div class="cat-th-lbl">12月23日 · ☀ 18° · 体感17°</div>
      </div>`;
    case "weather":
      return `<div class="cat-thumb cat-thumb-center">
        <div style="display:flex;align-items:center;gap:6px">
          <span style="color:#fbbf24;font-size:16px">☀</span>
          <span style="font-size:16px;font-weight:700;color:#edf2f9">24°</span>
          <span class="cat-th-pill" style="color:#34d399">AQI 32</span>
        </div>
        <div class="cat-th-lbl">↑28° ↓19° · 湿度 48%</div>
      </div>`;
    case "weather_forecast":
      return `<div class="cat-thumb" style="justify-content:space-between">
        <div class="cat-th-row"><span style="font-size:11px;font-weight:700;color:#edf2f9">☀ 18°</span><span class="cat-th-pill">14°/22°</span></div>
        <div style="display:grid;grid-template-columns:repeat(4,1fr);gap:3px;text-align:center;font-size:8.5px;color:#cbd5e1">
          <span class="cat-th-btn">09h<br/>18°</span><span class="cat-th-btn">12h<br/>21°</span><span class="cat-th-btn">15h<br/>22°</span><span class="cat-th-btn">18h<br/>19°</span>
        </div>
      </div>`;
    case "weather_aqi":
      return `<div class="cat-thumb" style="justify-content:space-between">
        <div class="cat-th-row"><span class="cat-th-lbl">AQI</span><span class="cat-th-pill" style="color:#34d399">32 · Good</span></div>
        <div class="cat-th-bar"><span style="width:22%;background:#34d399"></span></div>
        <div class="cat-th-lbl">PM2.5 8.2 · 湿度 48% · UV 3</div>
      </div>`;
    case "weather_sun_moon":
      return `<div class="cat-thumb" style="justify-content:space-between">
        <div class="cat-th-row"><span class="cat-th-lbl">☀ 06:42</span><span class="cat-th-lbl">☾ 17:18</span></div>
        <svg viewBox="0 0 100 22" style="width:100%;height:20px">
          <path d="M8,20 Q50,-4 92,20" fill="none" stroke="#f59e0b" stroke-width="1.8" stroke-dasharray="3 2"/>
          <circle cx="58" cy="7" r="4" fill="#fbbf24"/>
        </svg>
        <div class="cat-th-lbl">盈凸月 · 78%</div>
      </div>`;
    case "pomodoro":
      return `<div class="cat-thumb cat-thumb-center">
        <div style="display:flex;align-items:center;gap:8px">
          <span style="display:inline-block;width:24px;height:24px;border-radius:999px;border:3px solid #f43f5e;border-top-color:#1e293b"></span>
          <div>
            <div style="font-size:13px;font-weight:700;color:#edf2f9;line-height:1">25:00</div>
            <div class="cat-th-lbl" style="color:#fb7185">FOCUS</div>
          </div>
        </div>
      </div>`;
    case "note":
      return `<div class="cat-thumb" style="justify-content:center;gap:3px">
        <div class="cat-th-lbl" style="color:#38bdf8">NOTE</div>
        <div style="font-size:9.5px;color:#edf2f9">☐ Ship ondee v0.6.0</div>
        <div style="font-size:9.5px;color:#94a3b8;text-decoration:line-through">☑ Polish LX04 cards</div>
      </div>`;
    case "photo":
      return `<div class="cat-thumb cat-thumb-photo">
        <svg viewBox="0 0 120 48" preserveAspectRatio="xMidYMid slice" style="width:100%;height:100%;display:block;border-radius:6px">
          <defs><linearGradient id="catSky" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="#1e3a5f"/><stop offset="100%" stop-color="#f59e0b" stop-opacity=".45"/></linearGradient></defs>
          <rect width="120" height="48" fill="url(#catSky)"/>
          <circle cx="90" cy="14" r="6" fill="#fbbf24"/>
          <path d="M0,48 L34,22 L64,40 L88,26 L120,48 Z" fill="#0f172a" opacity=".88"/>
        </svg>
      </div>`;
    case "media":
      return `<div class="cat-thumb" style="justify-content:space-between">
        <div style="display:flex;align-items:center;gap:6px">
          <span style="width:20px;height:20px;border-radius:4px;background:linear-gradient(135deg,#38bdf8,#a78bfa);flex-shrink:0"></span>
          <div style="min-width:0;flex:1">
            <div style="font-size:10px;font-weight:700;color:#edf2f9;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">Midnight City</div>
            <div class="cat-th-lbl">M83</div>
          </div>
        </div>
        <div class="cat-th-bar"><span style="width:55%;background:#38bdf8"></span></div>
        <div style="display:flex;justify-content:center;gap:10px;font-size:9px;color:#cbd5e1"><span>⏮</span><span>⏸</span><span>⏭</span></div>
      </div>`;
    case "volume":
      return `<div class="cat-thumb" style="justify-content:space-between">
        <div class="cat-th-row"><span class="cat-th-lbl">VOLUME</span><span style="font-size:10px;font-weight:700;color:#edf2f9">65%</span></div>
        <div class="cat-th-bar"><span style="width:65%;background:#38bdf8"></span></div>
        <div style="display:grid;grid-template-columns:1fr 1fr 1fr;gap:4px">
          <span class="cat-th-btn">−</span><span class="cat-th-btn">🔇</span><span class="cat-th-btn">+</span>
        </div>
      </div>`;
    case "action_tile":
      return `<div class="cat-thumb cat-thumb-center">
        <span style="width:22px;height:22px;border-radius:6px;background:#1e3a5f;border:1px solid #38bdf8;display:inline-flex;align-items:center;justify-content:center;font-size:10px;font-weight:700;color:#7dd3fc">VS</span>
        <div class="cat-th-lbl" style="margin-top:3px;color:#edf2f9">VS Code</div>
      </div>`;
    case "action_grid":
      return `<div class="cat-thumb" style="display:grid;grid-template-columns:repeat(3,1fr);gap:4px;align-items:center">
        <span class="cat-th-btn">A</span><span class="cat-th-btn">B</span><span class="cat-th-btn">C</span>
        <span class="cat-th-btn">D</span><span class="cat-th-btn">E</span><span class="cat-th-btn">F</span>
      </div>`;
    case "notification_center":
      return `<div class="cat-thumb" style="justify-content:space-between">
        <div class="cat-th-row"><span class="cat-th-lbl">ALERTS</span><span class="cat-th-pill" style="color:#38bdf8">2</span></div>
        <div style="font-size:9px;color:#edf2f9">● Build Passed · 2m</div>
        <div style="font-size:9px;color:#94a3b8">○ Backup Done · 1h</div>
      </div>`;
    default:
      return `<div class="cat-thumb cat-thumb-center">
        <span class="cat-th-pill">POST /api/push/{id}</span>
        <div class="cat-th-lbl" style="margin-top:4px">Custom Widget</div>
      </div>`;
  }
}

export function openCatalogModal({
  categories,
  initialCategory = "all",
  pageCols = 12,
  pageRows = 4,
  cardMinSize,
  onPick,
}) {
  const { backdrop, close } = createModalShell("ondee-catalog-modal");
  const allItems = categories.flatMap((g) => g.items);
  const tabs = [{ category: "all", items: allItems }, ...categories];
  let activeCat = tabs.some((g) => g.category === initialCategory) ? initialCategory : "all";

  const render = () => {
    const grp = tabs.find((g) => g.category === activeCat) || tabs[0];
    backdrop.innerHTML = `
      <div class="modal-card modal-wide stack" role="dialog" aria-modal="true" style="max-width:740px">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("canvas.addCardModalTitle"))}</h2>
          <button type="button" class="btn small ghost" id="cm-close">${esc(t("common.close"))}</button>
        </div>
        <div class="seg-control" style="flex-wrap:wrap">
          ${tabs
            .map(
              (g) =>
                `<button type="button" class="seg-btn ${g.category === activeCat ? "active" : ""}" data-cm-cat="${g.category}">${esc(t(`canvas.cat.${g.category}`))} <span class="mono" style="opacity:.7">(${g.items.length})</span></button>`,
            )
            .join("")}
        </div>
        <div class="catalog-modal-grid">
          ${grp.items
            .map((item) => {
              const { minW, minH } = cardMinSize(item.type, item.style || "", pageCols, pageRows);
              const defW = Math.max(minW, Math.min(pageCols, Math.round((item.w * pageCols) / 12)));
              const defH = Math.max(minH, Math.min(pageRows, Math.round((item.h * pageRows) / 4)));
              const sizeLabel =
                defW === minW && defH === minH
                  ? `${defW}×${defH}`
                  : `${defW}×${defH} · min ${minW}×${minH}`;
              return `
                <button type="button" class="catalog-modal-item" data-cm-item="${esc(item.key)}">
                  ${renderCatalogThumb(item)}
                  <div class="row-between" style="width:100%;margin-top:2px">
                    <span class="home-pick-title">${esc(t(`canvas.item.${item.key}`))}</span>
                    <span class="badge small mono">${sizeLabel}</span>
                  </div>
                  <span class="home-pick-desc">${esc(t(`canvas.itemDesc.${item.key}`))}</span>
                </button>`;
            })
            .join("")}
        </div>
      </div>`;

    backdrop.querySelector("#cm-close")?.addEventListener("click", close);
    backdrop.querySelectorAll("[data-cm-cat]").forEach((btn) => {
      btn.addEventListener("click", () => {
        activeCat = btn.dataset.cmCat;
        render();
      });
    });
    backdrop.querySelectorAll("[data-cm-item]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const key = btn.dataset.cmItem;
        const hit = allItems.find((x) => x.key === key);
        close();
        if (hit) onPick(hit, activeCat);
      });
    });
  };
  render();
}

export function openThresholdsModal({ thresholds, onSave }) {
  const { backdrop, close } = createModalShell("ondee-thresholds-modal");
  const cur = {
    cpu: { warn: thresholds?.cpu?.warn ?? 75, crit: thresholds?.cpu?.crit ?? 90 },
    gpu: { warn: thresholds?.gpu?.warn ?? 75, crit: thresholds?.gpu?.crit ?? 90 },
    ram: { warn: thresholds?.ram?.warn ?? 80, crit: thresholds?.ram?.crit ?? 92 },
  };

  backdrop.innerHTML = `
    <div class="modal-card stack" role="dialog" aria-modal="true">
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("monitor.thresholds"))}</h2>
        <button type="button" class="btn small ghost" id="tm-close">${esc(t("common.close"))}</button>
      </div>
      <p class="hint" style="margin:0">${esc(t("monitor.thresholdsHint"))}</p>
      <div class="stack">
        ${["cpu", "gpu", "ram"]
          .map(
            (k) => `
            <div class="kpi-card">
              <div class="row-between">
                <strong>${k.toUpperCase()}</strong>
                <div class="btn-group">
                  <label class="field" style="width:92px">
                    <span>${esc(t("monitor.warn"))}</span>
                    <input type="number" min="1" max="99" id="tm-${k}-warn" value="${cur[k].warn}" />
                  </label>
                  <label class="field" style="width:92px">
                    <span>${esc(t("monitor.crit"))}</span>
                    <input type="number" min="2" max="100" id="tm-${k}-crit" value="${cur[k].crit}" />
                  </label>
                </div>
              </div>
            </div>`,
          )
          .join("")}
      </div>
      <div class="row-between">
        <span></span>
        <div class="btn-group">
          <button type="button" class="btn small" id="tm-cancel">${esc(t("common.close"))}</button>
          <button type="button" class="btn small primary" id="tm-apply">${esc(t("launcher.form.apply"))}</button>
        </div>
      </div>
    </div>`;

  backdrop.querySelector("#tm-close")?.addEventListener("click", close);
  backdrop.querySelector("#tm-cancel")?.addEventListener("click", close);
  backdrop.querySelector("#tm-apply")?.addEventListener("click", () => {
    const next = {};
    for (const k of ["cpu", "gpu", "ram"]) {
      const w = Number(backdrop.querySelector(`#tm-${k}-warn`)?.value);
      const c = Number(backdrop.querySelector(`#tm-${k}-crit`)?.value);
      next[k] = {
        warn: Number.isFinite(w) ? w : cur[k].warn,
        crit: Number.isFinite(c) ? c : cur[k].crit,
      };
    }
    close();
    onSave(next);
  });
}

export function openRenamePageModal({ currentTitle, onSave }) {
  const { backdrop, close } = createModalShell("ondee-rename-modal");
  backdrop.innerHTML = `
    <div class="modal-card stack" style="max-width:380px" role="dialog" aria-modal="true">
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("canvas.renamePage"))}</h2>
        <button type="button" class="btn small ghost" id="rn-close">${esc(t("common.close"))}</button>
      </div>
      <label class="field">
        <span>${esc(t("monitor.pageTitle"))}</span>
        <input type="text" id="rn-input" value="${esc(currentTitle || "")}" maxlength="24" />
      </label>
      <div class="row-between">
        <span></span>
        <div class="btn-group">
          <button type="button" class="btn small" id="rn-cancel">${esc(t("common.close"))}</button>
          <button type="button" class="btn small primary" id="rn-ok">${esc(t("launcher.form.apply"))}</button>
        </div>
      </div>
    </div>`;

  const input = backdrop.querySelector("#rn-input");
  setTimeout(() => {
    input?.focus();
    input?.select();
  }, 10);
  const submit = () => {
    const val = input?.value.trim();
    close();
    if (val) onSave(val);
  };
  backdrop.querySelector("#rn-close")?.addEventListener("click", close);
  backdrop.querySelector("#rn-cancel")?.addEventListener("click", close);
  backdrop.querySelector("#rn-ok")?.addEventListener("click", submit);
  input?.addEventListener("keydown", (e) => {
    if (e.key === "Enter") submit();
  });
}

const GRID_PRESETS = [
  [12, 4],
  [12, 6],
  [8, 4],
  [6, 3],
  [16, 6],
];

export function openPageGridModal({ cols = 12, rows = 4, onApply }) {
  const { backdrop, close } = createModalShell("ondee-grid-modal");
  let curCols = cols || 12;
  let curRows = rows || 4;

  const presetsHTML = GRID_PRESETS.map(
    ([c, r]) =>
      `<button type="button" class="btn small ${c === curCols && r === curRows ? "primary" : ""}" data-grid-preset="${c}x${r}">${c}×${r}</button>`,
  ).join("");

  backdrop.innerHTML = `
    <form class="modal-card stack" id="gm-form" role="dialog" aria-modal="true" style="max-width:420px">
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("canvas.pageGridTitle"))}</h2>
        <button type="button" class="btn small ghost" id="gm-close">${esc(t("common.close"))}</button>
      </div>
      <div class="hint" style="margin:0">${esc(t("canvas.pageGridHint"))}</div>
      <div class="btn-group" style="flex-wrap:wrap">${presetsHTML}</div>
      <div class="grid-2">
        <label class="field">
          <span>${esc(t("canvas.pageGridCols"))}</span>
          <input type="number" id="gm-cols" min="4" max="16" value="${curCols}" />
        </label>
        <label class="field">
          <span>${esc(t("canvas.pageGridRows"))}</span>
          <input type="number" id="gm-rows" min="2" max="8" value="${curRows}" />
        </label>
      </div>
      <div class="btn-group" style="justify-content:flex-end">
        <button type="button" class="btn small" id="gm-cancel">${esc(t("common.cancel"))}</button>
        <button type="submit" class="btn small primary">${esc(t("canvas.pageGridApply"))}</button>
      </div>
    </form>`;

  backdrop.querySelector("#gm-close")?.addEventListener("click", close);
  backdrop.querySelector("#gm-cancel")?.addEventListener("click", close);
  const colsInput = backdrop.querySelector("#gm-cols");
  const rowsInput = backdrop.querySelector("#gm-rows");

  backdrop.querySelectorAll("[data-grid-preset]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const [c, r] = btn.dataset.gridPreset.split("x").map(Number);
      curCols = c;
      curRows = r;
      if (colsInput) colsInput.value = String(c);
      if (rowsInput) rowsInput.value = String(r);
      backdrop.querySelectorAll("[data-grid-preset]").forEach((b) => {
        b.classList.toggle("primary", b === btn);
      });
    });
  });

  backdrop.querySelector("#gm-form")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const nextCols = Math.max(4, Math.min(16, Number(colsInput?.value) || 12));
    const nextRows = Math.max(2, Math.min(8, Number(rowsInput?.value) || 4));
    close();
    onApply(nextCols, nextRows);
  });
}
