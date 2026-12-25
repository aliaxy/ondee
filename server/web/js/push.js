import { api } from "./api.js";
import { t } from "./i18n.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function formatRemaining(item) {
  if (item.expires_at == null) return t("push.permanent");
  const ms = Math.max(0, Number(item.remaining_ms ?? 0));
  const sec = Math.ceil(ms / 1000);
  if (sec < 60) return `${sec}s`;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return s > 0 ? `${m}m ${s}s` : `${m}m`;
}

function formatTime(unixSec) {
  if (!unixSec) return "—";
  return new Date(unixSec * 1000).toLocaleTimeString([], {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

function widgetSummary(w) {
  if (!w) return "—";
  if (w.kind === "text") return w.body || "—";
  if (w.kind === "stat_pair")
    return `${w.a_label || ""} ${w.a_value || ""} · ${w.b_label || ""} ${w.b_value || ""}`;
  return `${w.value || "—"}${w.unit || ""}${w.sub ? ` · ${w.sub}` : ""}`;
}

export function renderPush(root, ctx) {
  const { pushItems, status, draft, onRefresh, toast } = ctx;
  const items = pushItems || [];
  const addr = status?.console_addr || "127.0.0.1:9090";
  const mountedPagesById = new Map();
  for (const p of draft?.pages || []) {
    for (const c of p.cards || []) {
      if (c.type === "push" && c.push_id && !mountedPagesById.has(c.push_id)) {
        mountedPagesById.set(c.push_id, p.title || p.id || t("push.mounted"));
      }
    }
  }

  const curlSample = `curl -X POST "http://${addr}/api/push/ai_quota?ttl=300" \\\n  -H "Content-Type: application/json" \\\n  -d '{"kind":"ring","label":"AI Quota","value":"74","unit":"%","sub":"reset 2h","progress":0.74,"level":"ok","color":"#38BDF8"}'`;

  const rowsHTML =
    items.length === 0
      ? `<div class="empty-state">
          <div class="empty-state-icon" aria-hidden="true">
            <svg aria-hidden="true" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
              <path d="M10 3v9M6.5 8.5 10 12l3.5-3.5M4 15.5h12" />
            </svg>
          </div>
          <div class="empty-state-title">${esc(t("push.empty"))}</div>
          <div class="empty-state-sub">${esc(t("push.activeHint"))}</div>
        </div>`
      : `
      <div style="overflow-x:auto">
        <table class="diag-table">
          <thead>
            <tr>
              <th>ID</th>
              <th>${esc(t("push.col.kind"))}</th>
              <th>${esc(t("push.col.content"))}</th>
              <th>${esc(t("push.col.ttl"))}</th>
              <th>${esc(t("push.col.updated"))}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            ${items
              .map((it) => {
                const mountedPage = mountedPagesById.get(it.id);
                return `
                  <tr>
                    <td class="mono" style="font-weight:650">
                      ${esc(it.id)}
                      ${mountedPage ? `<span class="badge accent" style="margin-left:6px">${esc(mountedPage)}</span>` : ""}
                    </td>
                    <td class="mono">${esc(it.widget?.kind || "—")}</td>
                    <td>
                      <strong>${esc(it.widget?.label || "")}</strong>
                      <span class="muted" style="margin-left:6px">${esc(widgetSummary(it.widget))}</span>
                    </td>
                    <td class="mono">${esc(formatRemaining(it))}</td>
                    <td class="mono muted">${esc(formatTime(it.updated_at))}</td>
                    <td style="text-align:right">
                      <button type="button" class="btn small danger" data-push-del="${esc(it.id)}">${esc(t("common.delete"))}</button>
                    </td>
                  </tr>`;
              })
              .join("")}
          </tbody>
        </table>
      </div>`;

  root.innerHTML = `
    <div class="stack" style="gap:16px">
      <section class="card stack" style="gap:12px">
        <div class="card-head" style="margin-bottom:0">
          <div>
            <h2>${esc(t("push.activeTitle"))}</h2>
            <p class="hint">${esc(t("push.activeHint"))}</p>
          </div>
          <button type="button" class="btn small" id="push-refresh">${esc(t("common.refresh"))}</button>
        </div>
        ${rowsHTML}
      </section>

      <div class="grid-2" style="gap:16px;align-items:start">
        <section class="card stack" style="gap:10px">
          <div class="card-head" style="margin-bottom:0">
            <h2>${esc(t("push.testTitle"))}</h2>
            <div class="btn-group">
              <button type="button" class="btn small" data-push-preset="ai">AI Quota</button>
              <button type="button" class="btn small" data-push-preset="ha">Home Assistant</button>
              <button type="button" class="btn small" data-push-preset="note">Note</button>
            </div>
          </div>
          <div class="grid-2" style="gap:8px">
            <label class="field">
              <span>Push ID</span>
              <input type="text" id="push-id" value="ai_quota" maxlength="64" />
            </label>
            <label class="field">
              <span>${esc(t("push.ttlLabel"))}</span>
              <input type="number" id="push-ttl" min="0" max="86400" value="300" />
            </label>
            <label class="field">
              <span>${esc(t("push.col.kind"))}</span>
              <select id="push-kind">
                <option value="ring" selected>ring</option>
                <option value="metric">metric</option>
                <option value="text">text</option>
              </select>
            </label>
            <label class="field">
              <span>${esc(t("launcher.form.label"))}</span>
              <input type="text" id="push-label" value="AI Quota" maxlength="32" />
            </label>
            <label class="field">
              <span>${esc(t("push.valueLabel"))}</span>
              <input type="text" id="push-val" value="74" maxlength="48" />
            </label>
            <label class="field">
              <span>${esc(t("push.unitSubLabel"))}</span>
              <input type="text" id="push-sub" value="%" maxlength="32" />
            </label>
          </div>
          <div class="btn-group" style="justify-content:flex-end">
            <button type="button" class="btn small primary" id="push-send">${esc(t("push.sendTest"))}</button>
          </div>
        </section>

        <section class="card stack" style="gap:10px">
          <div class="card-head" style="margin-bottom:0">
            <h2>${esc(t("push.curlTitle"))}</h2>
            <button type="button" class="btn small" id="push-copy-curl">${esc(t("common.copy"))}</button>
          </div>
          <p class="hint" style="margin:0">${esc(t("push.curlHint"))}</p>
          <pre class="log-box mono" style="min-height:110px;max-height:180px;font-size:12px">${esc(curlSample)}</pre>
        </section>
      </div>
    </div>
  `;

  root.querySelector("#push-refresh")?.addEventListener("click", onRefresh);

  root.querySelectorAll("[data-push-del]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        await api.deletePush(btn.dataset.pushDel);
        toast(t("push.deleted"));
        await onRefresh();
      } catch (err) {
        toast(err.message, true);
      }
    });
  });

  root.querySelectorAll("[data-push-preset]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const p = btn.dataset.pushPreset;
      const set = (id, v) => {
        const node = root.querySelector(id);
        if (node) node.value = v;
      };
      if (p === "ai") {
        set("#push-id", "ai_quota");
        set("#push-kind", "ring");
        set("#push-label", "AI Quota");
        set("#push-val", "74");
        set("#push-sub", "%");
        set("#push-ttl", "300");
      } else if (p === "ha") {
        set("#push-id", "living_room");
        set("#push-kind", "metric");
        set("#push-label", "Living Room");
        set("#push-val", "24.5");
        set("#push-sub", "°C");
        set("#push-ttl", "600");
      } else {
        set("#push-id", "desk_note");
        set("#push-kind", "text");
        set("#push-label", "Reminder");
        set("#push-val", "Stand up & stretch");
        set("#push-sub", "");
        set("#push-ttl", "0");
      }
    });
  });

  root.querySelector("#push-send")?.addEventListener("click", async () => {
    const id = root.querySelector("#push-id")?.value.trim();
    const ttl = Math.max(0, Number(root.querySelector("#push-ttl")?.value) || 0);
    const kind = root.querySelector("#push-kind")?.value || "metric";
    const label = root.querySelector("#push-label")?.value.trim() || id;
    const val = root.querySelector("#push-val")?.value.trim() || "";
    const unit = root.querySelector("#push-sub")?.value.trim() || "";

    let payload;
    if (kind === "text") {
      payload = { kind: "text", label, body: val || "Hello ondee" };
    } else {
      const num = Number.parseFloat(val);
      const progress =
        !Number.isNaN(num) && unit === "%" ? Math.max(0, Math.min(1, num / 100)) : undefined;
      payload = {
        kind,
        label,
        value: val || "0",
        unit,
        level: "ok",
        color: "#38BDF8",
        ...(progress != null ? { progress } : {}),
      };
    }
    try {
      await api.upsertPush(id, payload, ttl);
      toast(t("push.sent"));
      await onRefresh();
    } catch (err) {
      toast(err.message, true);
    }
  });

  root.querySelector("#push-copy-curl")?.addEventListener("click", async () => {
    await navigator.clipboard.writeText(curlSample);
    toast(t("common.copied"));
  });
}
