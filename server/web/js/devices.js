import { t } from "./i18n.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function fmtTime(iso) {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString();
}

function tlsPortFromAddr(addr) {
  if (!addr) return "9091";
  const idx = addr.lastIndexOf(":");
  return idx >= 0 ? addr.slice(idx + 1) : "9091";
}

function normalizedLanAddrs(status) {
  if (Array.isArray(status?.lan_addrs) && status.lan_addrs.length > 0) {
    return status.lan_addrs;
  }
  return (status?.lan_ips || []).map((ip) => ({ ip, label: "LAN" }));
}

export function renderDevices(root, ctx) {
  const { pending, devices, status, onApprove, onReject, onRevoke, toast } = ctx;
  const lanAddrs = normalizedLanAddrs(status);
  const tlsPort = tlsPortFromAddr(status?.tls_addr);

  const pendingHTML =
    pending.length === 0
      ? `<div class="hint">${esc(t("devices.noPending"))}</div>`
      : pending
          .map(
            (p) => `
          <div class="list-row" style="border-color:rgba(245,176,65,0.45)">
            <div class="row-main">
              <div>
                <div class="row-title">${esc(p.device_name || p.device_id)}</div>
                <div class="row-sub mono">${esc(p.device_id)}</div>
              </div>
            </div>
            <span class="mono alert-code">${esc(p.code)}</span>
            <div class="btn-group">
              <button type="button" class="btn small primary" data-approve="${esc(p.request_id)}">${esc(t("common.approve"))}</button>
              <button type="button" class="btn small danger" data-reject="${esc(p.request_id)}">${esc(t("common.reject"))}</button>
            </div>
          </div>`,
          )
          .join("");

  const devicesHTML =
    devices.length === 0
      ? `<div class="hint">${esc(t("devices.noPaired"))}</div>`
      : devices
          .map((d) => {
            const onlineBadge = d.online
              ? `<span class="badge ok">${esc(t("common.online"))}</span>`
              : `<span class="badge">${esc(t("common.offline"))}</span>`;
            const pageLabel =
              d.page === "canvas" && (d.page_title || d.page_id)
                ? d.page_title || d.page_id
                : d.page
                  ? t(`devices.page.${d.page}`)
                  : "";
            const pageBadge =
              d.online && pageLabel ? `<span class="badge accent">${esc(pageLabel)}</span>` : "";
            return `
            <div class="list-row">
              <div class="row-main">
                <div>
                  <div class="row-title">
                    <span>${esc(d.device_name || d.device_id)}</span>
                    ${onlineBadge}
                    ${pageBadge}
                  </div>
                  <div class="row-sub">${esc(t("devices.lastSeen", { t: fmtTime(d.last_seen) }))}</div>
                </div>
              </div>
              <button type="button" class="btn small danger" data-revoke="${esc(d.device_id)}">${esc(t("common.revoke"))}</button>
            </div>`;
          })
          .join("");

  const addrsHTML =
    lanAddrs.length > 0
      ? lanAddrs
          .map(
            (a) => `
          <div class="list-row">
            <div class="btn-group">
              <span class="badge ${a.label === "Tailscale" ? "accent" : "ok"}">${esc(a.label)}</span>
              <code class="mono">${esc(a.ip)}:${esc(tlsPort)}</code>
            </div>
            <button type="button" class="btn small" data-copy-addr="${esc(`${a.ip}:${tlsPort}`)}">${esc(t("common.copy"))}</button>
          </div>`,
          )
          .join("")
      : `<div class="hint mono">0.0.0.0:${esc(tlsPort)}</div>`;

  root.innerHTML = `
    <div class="grid-2">
      <section class="card stack">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("devices.pending"))}</h2>
          <span class="badge ${pending.length > 0 ? "warn" : ""}">${pending.length}</span>
        </div>
        <div class="stack">${pendingHTML}</div>
      </section>

      <section class="card stack">
        <div class="card-head" style="margin-bottom:0">
          <h2>${esc(t("devices.paired"))}</h2>
          <span class="badge">${devices.length}</span>
        </div>
        <div class="stack">${devicesHTML}</div>
      </section>
    </div>

    <section class="card stack">
      <div class="card-head" style="margin-bottom:0">
        <div>
          <h2>${esc(t("devices.guide"))}</h2>
          <p class="hint">${esc(t("devices.guideDesc"))}</p>
        </div>
        <span class="badge mono">UDP :${esc(status?.udp_port ?? 9092)}</span>
      </div>
      <div class="stack">${addrsHTML}</div>
    </section>
  `;

  root.querySelectorAll("[data-approve]").forEach((btn) => {
    btn.addEventListener("click", () => onApprove(btn.dataset.approve));
  });
  root.querySelectorAll("[data-reject]").forEach((btn) => {
    btn.addEventListener("click", () => onReject(btn.dataset.reject));
  });
  root.querySelectorAll("[data-revoke]").forEach((btn) => {
    btn.addEventListener("click", () => onRevoke(btn.dataset.revoke));
  });
  root.querySelectorAll("[data-copy-addr]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      await navigator.clipboard.writeText(btn.dataset.copyAddr);
      toast(t("common.copied"));
    });
  });
}
