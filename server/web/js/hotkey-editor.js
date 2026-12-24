import { t } from "./i18n.js";

const MAX_STEPS = 5;
const DEFAULT_DELAY_MS = 80;

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

const CODE_KEY_MAP = {
  Enter: "enter",
  NumpadEnter: "enter",
  Tab: "tab",
  Space: "space",
  Escape: "esc",
  Backspace: "backspace",
  Delete: "delete",
  Insert: "insert",
  Home: "home",
  End: "end",
  PageUp: "pageup",
  PageDown: "pagedown",
  ArrowUp: "up",
  ArrowDown: "down",
  ArrowLeft: "left",
  ArrowRight: "right",
  Minus: "minus",
  Equal: "equal",
  BracketLeft: "bracketleft",
  BracketRight: "bracketright",
  Backslash: "backslash",
  Semicolon: "semicolon",
  Quote: "quote",
  Comma: "comma",
  Period: "period",
  Slash: "slash",
  Backquote: "grave",
  PrintScreen: "printscreen",
};

const MOD_KEYS = new Set(["Control", "Alt", "Shift", "Meta"]);

export function captureChordFromKeyEvent(e) {
  if (MOD_KEYS.has(e.key)) return null;
  let key = "";
  if (/^Key([A-Z])$/.test(e.code)) {
    key = e.code.slice(3).toLowerCase();
  } else if (/^Digit([0-9])$/.test(e.code)) {
    key = e.code.slice(5);
  } else if (/^F([1-9]|1[0-2])$/.test(e.code)) {
    key = e.code.toLowerCase();
  } else if (CODE_KEY_MAP[e.code]) {
    key = CODE_KEY_MAP[e.code];
  } else if (e.key && e.key.length === 1 && /^[a-z0-9]$/i.test(e.key)) {
    key = e.key.toLowerCase();
  }
  if (!key) return null;

  const parts = [];
  if (e.ctrlKey) parts.push("ctrl");
  if (e.altKey) parts.push("alt");
  if (e.shiftKey) parts.push("shift");
  if (e.metaKey) parts.push("meta");
  parts.push(key);
  return parts.join("+");
}

export function formatChordForOS(chord, os) {
  const tokens = String(chord || "")
    .split("+")
    .map((s) => s.trim().toLowerCase())
    .filter(Boolean);
  if (tokens.length === 0) return "";
  const isMac = os === "darwin";
  return tokens
    .map((tok) => {
      if (tok === "ctrl") return isMac ? "⌃" : "Ctrl";
      if (tok === "alt") return isMac ? "⌥" : "Alt";
      if (tok === "shift") return isMac ? "⇧" : "Shift";
      if (tok === "meta") return isMac ? "⌘" : "Win";
      if (tok === "enter") return "↵";
      if (tok === "esc") return "Esc";
      if (tok === "space") return "Space";
      if (tok.length === 1) return tok.toUpperCase();
      return tok.toUpperCase();
    })
    .join(isMac ? " " : "+");
}

export function ensureHotkeySteps(steps, fallbackTarget = "") {
  if (Array.isArray(steps) && steps.length > 0) {
    return steps.slice(0, MAX_STEPS).map((s) => ({
      keys: String(s?.keys || "").trim(),
      delay_ms: Number(s?.delay_ms ?? DEFAULT_DELAY_MS) || 0,
    }));
  }
  const first = String(fallbackTarget || "")
    .split("→")[0]
    .trim();
  return [{ keys: first, delay_ms: DEFAULT_DELAY_MS }];
}

export function summarizeHotkeySteps(steps) {
  return (steps || [])
    .map((s) => String(s?.keys || "").trim())
    .filter(Boolean)
    .join(" → ");
}

export function renderHotkeyEditorHTML(steps, os, prefix) {
  const list = ensureHotkeySteps(steps);
  const rows = list
    .map((st, idx) => {
      const pretty = formatChordForOS(st.keys, os);
      return `
        <div class="hk-step-row" data-hk-row="${idx}">
          <span class="hk-step-idx mono">${idx + 1}</span>
          <input type="text" class="hk-keys-input mono" data-hk-keys="${idx}" value="${esc(st.keys)}" placeholder="${esc(os === "darwin" ? "meta+shift+4" : "ctrl+shift+m")}" />
          <button type="button" class="btn small hk-rec-btn" data-hk-rec="${idx}" title="${esc(t("hotkey.recordTip"))}">${esc(t("hotkey.record"))}</button>
          ${
            idx < list.length - 1
              ? `<label class="hk-delay-wrap" title="${esc(t("hotkey.delayTip"))}">
                   <input type="number" class="hk-delay-input mono" data-hk-delay="${idx}" min="0" max="2000" step="10" value="${esc(st.delay_ms ?? DEFAULT_DELAY_MS)}" />
                   <span class="muted">ms</span>
                 </label>`
              : ""
          }
          ${
            list.length > 1
              ? `<button type="button" class="btn small ghost" data-hk-del="${idx}" aria-label="Remove">×</button>`
              : ""
          }
        </div>
        ${pretty ? `<div class="hk-pretty-line">${esc(pretty)}</div>` : ""}`;
    })
    .join("");

  return `
    <div class="hk-editor" id="${esc(prefix)}-hk-editor">
      <div class="row-between" style="margin-bottom:6px">
        <span class="kpi-label">${esc(t("hotkey.stepsLabel"))} (${list.length}/${MAX_STEPS})</span>
        ${
          list.length < MAX_STEPS
            ? `<button type="button" class="btn small" data-hk-add="1">+ ${esc(t("hotkey.addStep"))}</button>`
            : ""
        }
      </div>
      <div class="stack" style="gap:6px">${rows}</div>
      <div class="hint" style="margin-top:6px">${esc(t("hotkey.hint"))}</div>
    </div>`;
}

export function bindHotkeyEditor(root, { prefix, steps, onChange }) {
  const wrap = root.querySelector(`#${prefix}-hk-editor`);
  if (!wrap) return;

  const list = ensureHotkeySteps(steps);
  let recordingIdx = -1;
  let activeKeyHandler = null;

  const stopRecording = () => {
    if (activeKeyHandler) {
      window.removeEventListener("keydown", activeKeyHandler, true);
      activeKeyHandler = null;
    }
    recordingIdx = -1;
    wrap.querySelectorAll("[data-hk-rec]").forEach((b) => {
      b.classList.remove("recording");
      b.textContent = t("hotkey.record");
    });
  };

  wrap.querySelectorAll("[data-hk-keys]").forEach((inp) => {
    inp.addEventListener("input", (e) => {
      const idx = Number(inp.dataset.hkKeys);
      list[idx].keys = e.target.value;
      onChange(list, false);
    });
  });

  wrap.querySelectorAll("[data-hk-delay]").forEach((inp) => {
    inp.addEventListener("input", (e) => {
      const idx = Number(inp.dataset.hkDelay);
      list[idx].delay_ms = Math.max(0, Math.min(2000, Number(e.target.value) || 0));
      onChange(list, false);
    });
  });

  wrap.querySelectorAll("[data-hk-rec]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const idx = Number(btn.dataset.hkRec);
      if (recordingIdx === idx) {
        stopRecording();
        return;
      }
      stopRecording();
      recordingIdx = idx;
      btn.classList.add("recording");
      btn.textContent = t("hotkey.listening");

      activeKeyHandler = (e) => {
        e.preventDefault();
        e.stopPropagation();
        if (e.key === "Escape" && !e.ctrlKey && !e.altKey && !e.shiftKey && !e.metaKey) {
          stopRecording();
          return;
        }
        const chord = captureChordFromKeyEvent(e);
        if (!chord) return;
        list[idx].keys = chord;
        stopRecording();
        onChange(list, true);
      };
      window.addEventListener("keydown", activeKeyHandler, true);
    });
  });

  wrap.querySelectorAll("[data-hk-del]").forEach((btn) => {
    btn.addEventListener("click", () => {
      stopRecording();
      const idx = Number(btn.dataset.hkDel);
      if (list.length > 1) {
        list.splice(idx, 1);
        onChange(list, true);
      }
    });
  });

  wrap.querySelector("[data-hk-add]")?.addEventListener("click", () => {
    stopRecording();
    if (list.length < MAX_STEPS) {
      list.push({ keys: "", delay_ms: DEFAULT_DELAY_MS });
      onChange(list, true);
    }
  });
}
