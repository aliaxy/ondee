import { t } from "./i18n.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function attachOutsideDismissFallback(dialog) {
  if ("closedBy" in HTMLDialogElement.prototype) return;
  const isOutside = (e) => {
    const r = dialog.getBoundingClientRect();
    return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
  };
  let pressedOutside = false;
  dialog.addEventListener("pointerdown", (e) => {
    pressedOutside = isOutside(e);
  });
  dialog.addEventListener("pointerup", (e) => {
    if (pressedOutside && isOutside(e)) {
      dialog.close("cancel");
    }
    pressedOutside = false;
  });
}

/**
 * Native <dialog> Liquid Glass confirmation sheet.
 * Focuses the safe Cancel action by default for destructive actions.
 */
export function confirmGlassDialog({
  title,
  message = "",
  confirmText = t("common.confirm"),
  cancelText = t("common.cancel"),
  danger = true,
}) {
  return new Promise((resolve) => {
    const titleId = `ondee-confirm-title-${Date.now()}`;
    const dialog = document.createElement("dialog");
    dialog.className = "glass-confirm-dialog";
    dialog.setAttribute("closedby", "any");
    dialog.setAttribute("aria-labelledby", titleId);

    dialog.innerHTML = `
      <div class="glass-confirm-head">
        <h1 class="glass-confirm-title" id="${titleId}">${esc(title)}</h1>
      </div>
      ${message ? `<p class="glass-confirm-msg">${esc(message)}</p>` : ""}
      <form method="dialog" class="glass-confirm-actions">
        <button type="submit" value="cancel" class="btn small" autofocus>${esc(cancelText)}</button>
        <button type="submit" value="confirm" class="btn small ${danger ? "danger" : "primary"}">${esc(confirmText)}</button>
      </form>
    `;

    attachOutsideDismissFallback(dialog);

    dialog.addEventListener(
      "close",
      () => {
        const confirmed = dialog.returnValue === "confirm";
        dialog.returnValue = "";
        dialog.remove();
        resolve(confirmed);
      },
      { once: true },
    );

    document.body.appendChild(dialog);
    dialog.showModal();
  });
}
