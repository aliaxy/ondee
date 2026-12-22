import { t } from "./i18n.js";
import { renderLauncher } from "./launcher.js";
import { renderNotifications } from "./notifications.js";
import { renderPush } from "./push.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

export function renderIntegrations(root, ctx) {
  const { uiState, pushItems, notifications = [], unreadNotifications = 0, draft, rerender } = ctx;
  const validTabs = ["actions", "push", "notifications"];
  const tab = validTabs.includes(uiState.integrationsTab) ? uiState.integrationsTab : "actions";
  uiState.integrationsTab = tab;

  const actionsCount = (draft?.actions || []).length;
  const pushCount = (pushItems || []).length;
  const notifCount = notifications.length;
  const hintKey =
    tab === "actions"
      ? "integrations.actionsHint"
      : tab === "push"
        ? "integrations.pushHint"
        : "integrations.notifyHint";

  root.innerHTML = `
    <div class="row-between">
      <div class="seg-control" role="tablist">
        <button type="button" class="seg-btn ${tab === "actions" ? "active" : ""}" data-int-tab="actions">
          ${esc(t("integrations.tabActions"))} <span class="mono" style="opacity:.75">(${actionsCount})</span>
        </button>
        <button type="button" class="seg-btn ${tab === "push" ? "active" : ""}" data-int-tab="push">
          ${esc(t("integrations.tabPush"))} <span class="mono" style="opacity:.75">(${pushCount})</span>
        </button>
        <button type="button" class="seg-btn ${tab === "notifications" ? "active" : ""}" data-int-tab="notifications">
          ${esc(t("integrations.tabNotifications"))} <span class="mono" style="opacity:.75">(${unreadNotifications > 0 ? `${unreadNotifications}/${notifCount}` : notifCount})</span>
        </button>
      </div>
      <span class="hint" style="margin:0">${esc(t(hintKey))}</span>
    </div>
    <div id="int-tab-body" class="stack" style="gap:16px"></div>
  `;

  root.querySelectorAll("[data-int-tab]").forEach((btn) => {
    btn.addEventListener("click", () => {
      uiState.integrationsTab = btn.dataset.intTab;
      rerender();
    });
  });

  const body = root.querySelector("#int-tab-body");
  if (tab === "push") {
    renderPush(body, ctx);
  } else if (tab === "notifications") {
    renderNotifications(body, ctx);
  } else {
    renderLauncher(body, ctx);
  }
}
