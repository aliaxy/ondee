// Progressive Liquid Glass <select> & subtle pointer-tracking sheen helpers.
// - Chrome 135+, Edge 135+, Safari 27+: uses native CSS `appearance: base-select` top-layer pickers.
// - Firefox / older engines: transparently upgrades <select> to an accessible floating glass menu.

const SUPPORTS_BASE_SELECT =
  typeof CSS !== "undefined" &&
  typeof CSS.supports === "function" &&
  CSS.supports("appearance", "base-select");

let activeMenu = null;

function closeActiveMenu(restoreFocus = false) {
  if (!activeMenu) return;
  const { menu, trigger, cleanup } = activeMenu;
  cleanup();
  menu.remove();
  trigger.setAttribute("aria-expanded", "false");
  trigger.classList.remove("open");
  activeMenu = null;
  if (restoreFocus) trigger.focus();
}

function positionMenu(trigger, menu) {
  const rect = trigger.getBoundingClientRect();
  const margin = 10;
  const gap = 6;
  const width = Math.max(rect.width, 160);
  menu.style.minWidth = `${Math.round(width)}px`;
  menu.style.maxWidth = `${Math.max(240, Math.round(window.innerWidth - margin * 2))}px`;

  const menuRect = menu.getBoundingClientRect();
  const spaceBelow = window.innerHeight - rect.bottom - margin;
  const spaceAbove = rect.top - margin;
  const openUp = spaceBelow < Math.min(menuRect.height, 260) && spaceAbove > spaceBelow;

  const maxHeight = Math.max(120, Math.min(280, (openUp ? spaceAbove : spaceBelow) - gap));
  menu.style.maxHeight = `${Math.floor(maxHeight)}px`;

  const actualH = Math.min(menuRect.height, maxHeight);
  const top = openUp ? Math.max(margin, rect.top - actualH - gap) : rect.bottom + gap;
  let left = rect.left;
  if (left + menuRect.width > window.innerWidth - margin) {
    left = Math.max(margin, window.innerWidth - menuRect.width - margin);
  }
  menu.style.top = `${Math.round(top)}px`;
  menu.style.left = `${Math.round(left)}px`;
}

function openFallbackMenu(select, trigger, syncLabel) {
  if (activeMenu?.select === select) {
    closeActiveMenu(true);
    return;
  }
  closeActiveMenu(false);

  const menu = document.createElement("div");
  menu.className = "glass-select-menu";
  menu.setAttribute("role", "listbox");

  const appendOption = (opt) => {
    const idx = opt.index;
    const item = document.createElement("button");
    item.type = "button";
    item.className = `glass-select-opt${opt.selected ? " selected" : ""}`;
    item.setAttribute("role", "option");
    item.setAttribute("aria-selected", String(opt.selected));
    item.disabled = opt.disabled;
    item.dataset.idx = String(idx);

    const lbl = document.createElement("span");
    lbl.className = "glass-select-opt-label";
    lbl.textContent = opt.textContent || opt.value;
    item.appendChild(lbl);

    if (opt.selected) {
      const check = document.createElement("span");
      check.className = "glass-select-check";
      check.setAttribute("aria-hidden", "true");
      check.textContent = "✓";
      item.appendChild(check);
    }

    item.addEventListener("click", () => {
      if (opt.disabled) return;
      const changed = select.selectedIndex !== idx;
      select.selectedIndex = idx;
      syncLabel();
      closeActiveMenu(true);
      if (changed) {
        select.dispatchEvent(new Event("change", { bubbles: true }));
      }
    });
    menu.appendChild(item);
  };

  for (const child of Array.from(select.children)) {
    if (child.tagName === "OPTGROUP") {
      const hdr = document.createElement("div");
      hdr.className = "glass-select-group";
      hdr.textContent = child.label || "";
      menu.appendChild(hdr);
      for (const opt of Array.from(child.children)) {
        if (opt.tagName === "OPTION") appendOption(opt);
      }
    } else if (child.tagName === "OPTION") {
      appendOption(child);
    }
  }

  document.body.appendChild(menu);
  positionMenu(trigger, menu);
  trigger.setAttribute("aria-expanded", "true");
  trigger.classList.add("open");

  const focusIdx = (idx) => {
    const btns = Array.from(menu.querySelectorAll(".glass-select-opt:not(:disabled)"));
    if (btns.length === 0) return;
    const clamped = ((idx % btns.length) + btns.length) % btns.length;
    btns[clamped].focus();
  };

  const selectedBtn = menu.querySelector(".glass-select-opt.selected");
  if (selectedBtn) {
    selectedBtn.scrollIntoView({ block: "nearest" });
    selectedBtn.focus();
  }

  const onPointerDown = (e) => {
    if (!menu.contains(e.target) && !trigger.contains(e.target)) {
      closeActiveMenu(false);
    }
  };
  const onKeyDown = (e) => {
    const btns = Array.from(menu.querySelectorAll(".glass-select-opt:not(:disabled)"));
    const cur = btns.indexOf(document.activeElement);
    if (e.key === "Escape") {
      e.preventDefault();
      closeActiveMenu(true);
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      focusIdx(cur < 0 ? 0 : cur + 1);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      focusIdx(cur <= 0 ? btns.length - 1 : cur - 1);
    } else if (e.key === "Home") {
      e.preventDefault();
      focusIdx(0);
    } else if (e.key === "End") {
      e.preventDefault();
      focusIdx(btns.length - 1);
    } else if (e.key === "Tab") {
      closeActiveMenu(false);
    }
  };
  const onViewportChange = () => closeActiveMenu(false);

  window.addEventListener("pointerdown", onPointerDown, true);
  window.addEventListener("keydown", onKeyDown, true);
  window.addEventListener("resize", onViewportChange);
  window.addEventListener("scroll", onViewportChange, true);

  activeMenu = {
    select,
    menu,
    trigger,
    cleanup: () => {
      window.removeEventListener("pointerdown", onPointerDown, true);
      window.removeEventListener("keydown", onKeyDown, true);
      window.removeEventListener("resize", onViewportChange);
      window.removeEventListener("scroll", onViewportChange, true);
    },
  };
}

function upgradeSelect(select) {
  if (select.dataset.glassEnhanced === "1" || select.multiple || select.size > 1) return;
  select.dataset.glassEnhanced = "1";

  const wrap = document.createElement("div");
  wrap.className = "glass-select-wrap";
  if (select.classList.contains("compact-select")) {
    wrap.classList.add("compact");
  }

  const trigger = document.createElement("button");
  trigger.type = "button";
  trigger.className = "glass-select-trigger";
  trigger.setAttribute("aria-haspopup", "listbox");
  trigger.setAttribute("aria-expanded", "false");
  trigger.disabled = select.disabled;

  const textEl = document.createElement("span");
  textEl.className = "glass-select-value";
  const caretEl = document.createElement("span");
  caretEl.className = "glass-select-caret";
  caretEl.setAttribute("aria-hidden", "true");
  caretEl.textContent = "▾";

  trigger.appendChild(textEl);
  trigger.appendChild(caretEl);

  const syncLabel = () => {
    const opt = select.options[select.selectedIndex];
    textEl.textContent = opt ? opt.textContent || opt.value : "";
    trigger.disabled = select.disabled;
  };
  syncLabel();

  select.parentNode?.insertBefore(wrap, select);
  wrap.appendChild(select);
  wrap.appendChild(trigger);
  select.classList.add("glass-select-native-hidden");
  select.tabIndex = -1;

  select.addEventListener("change", syncLabel);
  trigger.addEventListener("click", (e) => {
    e.preventDefault();
    e.stopPropagation();
    if (!select.disabled) openFallbackMenu(select, trigger, syncLabel);
  });
  trigger.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === " " || e.key === "Enter") {
      e.preventDefault();
      if (!select.disabled) openFallbackMenu(select, trigger, syncLabel);
    }
  });
}

export function enhanceGlassSelects(root = document) {
  if (SUPPORTS_BASE_SELECT || !root?.querySelectorAll) return;
  root.querySelectorAll("select:not([data-glass-enhanced='1'])").forEach(upgradeSelect);
}

export function initGlassSelectObserver() {
  if (SUPPORTS_BASE_SELECT) return;
  enhanceGlassSelects(document);
  const obs = new MutationObserver((mutations) => {
    for (const m of mutations) {
      for (const node of m.addedNodes) {
        if (node.nodeType !== Node.ELEMENT_NODE) continue;
        if (node.tagName === "SELECT") {
          upgradeSelect(node);
        } else if (node.querySelectorAll) {
          enhanceGlassSelects(node);
        }
      }
    }
  });
  obs.observe(document.body, { childList: true, subtree: true });
}

export function initGlassOpticalEffects() {
  // Progressive SVG backdrop refraction for Chromium engines only (Safari/Firefox keep crisp CSS blur+specular).
  const ua = navigator.userAgent || "";
  const isChromium = /Chrome\/|Edg\/|Chromium\//.test(ua) && !/OPR\//.test(ua);
  if (isChromium && typeof CSS !== "undefined" && CSS.supports("backdrop-filter", "blur(10px)")) {
    document.documentElement.classList.add("supports-backdrop-svg");
  }

  // Subtle pointer-following specular sheen on floating glass vessels (respects reduced motion).
  if (window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) return;
  let rafId = 0;
  let lastEv = null;
  const update = () => {
    rafId = 0;
    const ev = lastEv;
    if (!ev) return;
    const target = ev.target?.closest?.(".glass-vessel");
    if (!target) return;
    const rect = target.getBoundingClientRect();
    target.style.setProperty("--mx", `${Math.round(ev.clientX - rect.left)}px`);
    target.style.setProperty("--my", `${Math.round(ev.clientY - rect.top)}px`);
  };
  document.addEventListener(
    "pointermove",
    (ev) => {
      if (!ev.target?.closest?.(".glass-vessel")) return;
      lastEv = ev;
      if (!rafId) rafId = requestAnimationFrame(update);
    },
    { passive: true },
  );
}
