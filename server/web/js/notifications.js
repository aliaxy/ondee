import { api } from "./api.js";
import { confirmGlassDialog } from "./confirm-modal.js";
import { t } from "./i18n.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function formatRelTime(tsSec) {
  if (!tsSec) return "";
  const diff = Math.max(0, Math.floor(Date.now() / 1000) - tsSec);
  if (diff < 60) return `${diff}s`;
  if (diff < 3600) return `${Math.floor(diff / 60)}m`;
  if (diff < 86400) return `${Math.floor(diff / 3600)}h`;
  return `${Math.floor(diff / 86400)}d`;
}

export function renderNotifications(root, ctx) {
  const { notifications = [], unreadNotifications = 0, status, uiState, toast, onRefresh } = ctx;
  const addr = status?.console_addr || "127.0.0.1:9090";
  const form = uiState.notifyTestForm || {
    title: "",
    body: "",
    source: "Console",
    level: "info",
  };
  uiState.notifyTestForm = form;

  const curlCmd = `curl -X POST http://${addr}/api/notify \\\n  -H "Content-Type: application/json" \\\n  -d '{"title":"Build Finished","body":"All checks passed","source":"CI","level":"info"}'`;
  const psCmd = `Invoke-RestMethod -Method Post -Uri "http://${addr}/api/notify" -ContentType "application/json" -Body '{"title":"Build Finished","body":"All checks passed","source":"PS","level":"info"}'`;

  const rowsHTML =
    notifications.length === 0
      ? `<div class="empty-state">
          <div class="empty-state-icon" aria-hidden="true">
            <svg aria-hidden="true" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
              <path d="M5.5 13.5h9l-1.1-1.8V8.5a3.4 3.4 0 0 0-6.8 0v3.2L5.5 13.5Z" />
              <path d="M8.5 16a1.6 1.6 0 0 0 3 0" />
            </svg>
          </div>
          <div class="empty-state-title">${esc(t("notify.empty"))}</div>
          <div class="empty-state-sub">${esc(t("notify.emptySub"))}</div>
        </div>`
      : notifications
          .map((n) => {
            const lvlCls = n.level === "crit" ? "danger" : n.level === "warn" ? "warn" : "ok";
            return `
              <div class="list-row ${n.read ? "notify-row-read" : ""}">
                <div class="row-main" style="min-width:0;align-items:flex-start">
                  <span class="notify-dot ${n.read ? "read" : lvlCls}"></span>
                  <div style="min-width:0">
                    <div class="row-title">
                      <span>${esc(n.title)}</span>
                      ${n.source ? `<span class="badge small">${esc(n.source)}</span>` : ""}
                      <span class="badge small ${lvlCls}">${esc(n.level || "info")}</span>
                      <span class="hint mono" style="margin:0;font-size:11px">${esc(formatRelTime(n.ts))}</span>
                    </div>
                    ${n.body ? `<div class="row-sub">${esc(n.body)}</div>` : ""}
                  </div>
                </div>
                <div class="btn-group">
                  ${n.read ? "" : `<button type="button" class="btn small" data-nf-read="${esc(n.id)}">${esc(t("notify.markRead"))}</button>`}
                  <button type="button" class="btn small danger" data-nf-del="${esc(n.id)}">${esc(t("common.delete"))}</button>
                </div>
              </div>`;
          })
          .join("");

  root.innerHTML = `
    <div class="monitor-editor">
      <section class="card stack" style="gap:10px">
        <div class="card-head" style="margin-bottom:0">
          <div class="btn-group">
            <h2>${esc(t("notify.feedTitle"))}</h2>
            <span class="badge ${unreadNotifications > 0 ? "warn" : "ok"} mono">${unreadNotifications} ${esc(t("notify.unread"))}</span>
          </div>
          <div class="btn-group">
            <button type="button" class="btn small" id="nf-read-all" ${unreadNotifications === 0 ? "disabled" : ""}>${esc(t("notify.markAllRead"))}</button>
            <button type="button" class="btn small danger" id="nf-clear-all" ${notifications.length === 0 ? "disabled" : ""}>${esc(t("notify.clearAll"))}</button>
          </div>
        </div>
        <div class="stack" style="gap:7px">${rowsHTML}</div>
      </section>

      <section class="card stack" style="gap:11px">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("notify.sendTest"))}</h2>
          <span class="badge mono">POST /api/notify</span>
        </div>
        <label class="field">
          <span>${esc(t("notify.fieldTitle"))}</span>
          <input type="text" id="nf-title" value="${esc(form.title)}" maxlength="120" placeholder="${esc(t("notify.titlePlaceholder"))}" />
        </label>
        <label class="field">
          <span>${esc(t("notify.fieldBody"))}</span>
          <textarea id="nf-body" rows="2" maxlength="400" placeholder="${esc(t("notify.bodyPlaceholder"))}">${esc(form.body)}</textarea>
        </label>
        <div class="grid-2">
          <label class="field">
            <span>${esc(t("notify.fieldSource"))}</span>
            <input type="text" id="nf-source" value="${esc(form.source)}" maxlength="40" />
          </label>
          <label class="field">
            <span>${esc(t("notify.fieldLevel"))}</span>
            <select id="nf-level">
              <option value="info" ${form.level === "info" ? "selected" : ""}>info</option>
              <option value="warn" ${form.level === "warn" ? "selected" : ""}>warn</option>
              <option value="crit" ${form.level === "crit" ? "selected" : ""}>crit</option>
            </select>
          </label>
        </div>
        <div class="btn-group">
          <button type="button" class="btn small primary" id="nf-send">${esc(t("notify.sendBtn"))}</button>
        </div>

        <div class="stack" style="gap:10px;margin-top:6px">
          <div class="code-box-wrap">
            <div class="code-box-head">
              <div class="kpi-label">curl (macOS / Linux)</div>
              <button type="button" class="btn small ghost" id="nf-copy-curl">${esc(t("common.copy"))}</button>
            </div>
            <pre class="code-box mono">${esc(curlCmd)}</pre>
          </div>
          <div class="code-box-wrap">
            <div class="code-box-head">
              <div class="kpi-label">PowerShell (Windows)</div>
              <button type="button" class="btn small ghost" id="nf-copy-ps">${esc(t("common.copy"))}</button>
            </div>
            <pre class="code-box mono">${esc(psCmd)}</pre>
          </div>
        </div>
      </section>
    </div>
  `;

  root.querySelector("#nf-title")?.addEventListener("input", (e) => {
    form.title = e.target.value;
  });
  root.querySelector("#nf-body")?.addEventListener("input", (e) => {
    form.body = e.target.value;
  });
  root.querySelector("#nf-source")?.addEventListener("input", (e) => {
    form.source = e.target.value;
  });
  root.querySelector("#nf-level")?.addEventListener("change", (e) => {
    form.level = e.target.value;
  });

  root.querySelector("#nf-send")?.addEventListener("click", async () => {
    const title = (form.title || "").trim() || t("notify.sampleTitle");
    const body = (form.body || "").trim() || t("notify.sampleBody");
    try {
      await api.sendNotification({
        title,
        body,
        source: (form.source || "").trim() || "Console",
        level: form.level || "info",
      });
      form.title = "";
      form.body = "";
      toast(t("notify.sentToast"));
      await onRefresh();
    } catch (err) {
      toast(err.message, true);
    }
  });

  root.querySelector("#nf-read-all")?.addEventListener("click", async () => {
    try {
      await api.readNotifications({ all: true });
      await onRefresh();
    } catch (err) {
      toast(err.message, true);
    }
  });

  root.querySelector("#nf-clear-all")?.addEventListener("click", async () => {
    const ok = await confirmGlassDialog({
      title: t("notify.clearTitle"),
      message: t("notify.clearMsg", { n: notifications.length }),
      confirmText: t("notify.clearAll"),
      danger: true,
    });
    if (!ok) return;
    try {
      await api.clearNotifications({});
      await onRefresh();
    } catch (err) {
      toast(err.message, true);
    }
  });

  root.querySelector("#nf-copy-curl")?.addEventListener("click", async () => {
    await navigator.clipboard.writeText(curlCmd);
    toast(t("common.copied"));
  });

  root.querySelector("#nf-copy-ps")?.addEventListener("click", async () => {
    await navigator.clipboard.writeText(psCmd);
    toast(t("common.copied"));
  });

  root.querySelectorAll("[data-nf-read]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        await api.readNotifications({ id: btn.dataset.nfRead });
        await onRefresh();
      } catch (err) {
        toast(err.message, true);
      }
    });
  });

  root.querySelectorAll("[data-nf-del]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        await api.clearNotifications({ id: btn.dataset.nfDel });
        await onRefresh();
      } catch (err) {
        toast(err.message, true);
      }
    });
  });
}
