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

const PRESET_THUMBS = {
  blank: [],
  home: [
    [0, 0, 6, 2],
    [6, 0, 6, 2],
    [0, 2, 6, 2],
    [6, 2, 6, 2],
  ],
  monitor_2x2: [
    [0, 0, 6, 2],
    [6, 0, 6, 2],
    [0, 2, 6, 2],
    [6, 2, 6, 2],
  ],
  monitor_3x2: [
    [0, 0, 4, 2],
    [4, 0, 4, 2],
    [8, 0, 4, 2],
    [0, 2, 4, 2],
    [4, 2, 4, 2],
    [8, 2, 4, 2],
  ],
  launcher: [[0, 0, 12, 4]],
  minimal_clock: [[0, 0, 12, 4]],
};

export function renderMiniWireframe(cards) {
  const rects = (cards || [])
    .map(
      (c) =>
        `<span class="mini-wf-card" style="grid-column:${c.x + 1} / span ${c.w};grid-row:${c.y + 1} / span ${c.h}"></span>`,
    )
    .join("");
  return `<div class="mini-wf">${rects || `<span class="mini-wf-empty">12×4</span>`}</div>`;
}

export function openPresetModal({ presets, onSelect }) {
  const { backdrop, close } = createModalShell("ondee-preset-modal");
  const cardsHTML = presets
    .map((pk) => {
      const rects = (PRESET_THUMBS[pk] || []).map(([x, y, w, h]) => ({ x, y, w, h }));
      return `
        <button type="button" class="preset-gallery-card" data-pick-preset="${pk}">
          ${renderMiniWireframe(rects)}
          <div class="home-pick-title">${esc(t(`canvas.preset.${pk}`))}</div>
          <div class="home-pick-desc">${esc(t(`canvas.presetDesc.${pk}`))}</div>
        </button>`;
    })
    .join("");

  backdrop.innerHTML = `
    <div class="modal-card modal-wide stack" role="dialog" aria-modal="true">
      <div class="card-head" style="margin-bottom:0">
        <h2>${esc(t("canvas.choosePreset"))}</h2>
        <button type="button" class="btn small ghost" id="pm-close">${esc(t("common.close"))}</button>
      </div>
      <div class="preset-gallery-grid">${cardsHTML}</div>
    </div>`;

  backdrop.querySelector("#pm-close")?.addEventListener("click", close);
  backdrop.querySelectorAll("[data-pick-preset]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const preset = btn.dataset.pickPreset;
      close();
      onSelect(preset);
    });
  });
}

export function openCatalogModal({
  categories,
  initialCategory = "hardware",
  cardMinSize,
  onPick,
}) {
  const { backdrop, close } = createModalShell("ondee-catalog-modal");
  let activeCat = initialCategory;

  const render = () => {
    const grp = categories.find((g) => g.category === activeCat) || categories[0];
    backdrop.innerHTML = `
      <div class="modal-card modal-wide stack" role="dialog" aria-modal="true">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("canvas.addCardModalTitle"))}</h2>
          <button type="button" class="btn small ghost" id="cm-close">${esc(t("common.close"))}</button>
        </div>
        <div class="seg-control">
          ${categories
            .map(
              (g) =>
                `<button type="button" class="seg-btn ${g.category === activeCat ? "active" : ""}" data-cm-cat="${g.category}">${esc(t(`canvas.cat.${g.category}`))}</button>`,
            )
            .join("")}
        </div>
        <div class="catalog-modal-grid">
          ${grp.items
            .map((item) => {
              const { minW, minH } = cardMinSize(item.type, item.style || "");
              return `
                <button type="button" class="catalog-modal-item" data-cm-item="${esc(item.key)}">
                  <div class="row-between" style="width:100%">
                    <span class="home-pick-title">${esc(t(`canvas.item.${item.key}`))}</span>
                    <span class="badge small mono">${minW}×${minH}</span>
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
        let hit = null;
        for (const c of categories) {
          const found = c.items.find((x) => x.key === key);
          if (found) {
            hit = found;
            break;
          }
        }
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
