import { t } from "./i18n.js";
import { renderLauncher } from "./launcher.js";
import { renderPush } from "./push.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

export function renderIntegrations(root, ctx) {
  const { uiState, pushItems, draft, rerender } = ctx;
  const tab = uiState.integrationsTab === "push" ? "push" : "actions";
  uiState.integrationsTab = tab;

  const actionsCount = (draft?.actions || []).length;
  const pushCount = (pushItems || []).length;

  root.innerHTML = `
    <div class="row-between">
      <div class="seg-control" role="tablist">
        <button type="button" class="seg-btn ${tab === "actions" ? "active" : ""}" data-int-tab="actions">
          ${esc(t("integrations.tabActions"))} <span class="mono" style="opacity:.75">(${actionsCount})</span>
        </button>
        <button type="button" class="seg-btn ${tab === "push" ? "active" : ""}" data-int-tab="push">
          ${esc(t("integrations.tabPush"))} <span class="mono" style="opacity:.75">(${pushCount})</span>
        </button>
      </div>
      <span class="hint" style="margin:0">${esc(t(tab === "actions" ? "integrations.actionsHint" : "integrations.pushHint"))}</span>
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
  } else {
    renderLauncher(body, ctx);
  }
}
