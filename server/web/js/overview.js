import { t } from "./i18n.js";
import { formatRate } from "./preview.js";

function esc(s) {
  return String(s ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function tlsPortFromAddr(addr) {
  if (!addr) return "9091";
  const idx = addr.lastIndexOf(":");
  return idx >= 0 ? addr.slice(idx + 1) : "9091";
}

function maskFingerprint(fp) {
  if (!fp || fp.length < 16) return fp || "—";
  return `${fp.slice(0, 8)} •••••••••••••••• ${fp.slice(-8)}`;
}

function formatOSName(os) {
  if (os === "darwin") return "macOS";
  if (os === "windows") return "Windows";
  if (os === "linux") return "Linux";
  return os || "—";
}

function normalizedLanAddrs(status) {
  if (Array.isArray(status?.lan_addrs) && status.lan_addrs.length > 0) {
    return status.lan_addrs;
  }
  return (status?.lan_ips || []).map((ip) => ({ ip, label: "LAN" }));
}

export function renderOverview(root, ctx) {
  const { status, pending, preview, uiState, navigate, toast, onApprove, onReject, rerender } = ctx;
  const snap = preview?.snapshot || null;
  const lanAddrs = normalizedLanAddrs(status);
  const tlsPort = tlsPortFromAddr(status?.tls_addr);
  const fpVisible = Boolean(uiState?.showFingerprint);

  const bannerHTML =
    pending.length > 0
      ? `
      <div class="alert-banner">
        <div>
          <div style="font-weight:700">${esc(t("overview.pendingBanner", { n: pending.length }))}</div>
          <div class="hint" style="margin-top:4px">${esc(pending[0].device_name)} · <span class="mono alert-code">${esc(pending[0].code)}</span></div>
        </div>
        <div class="btn-group">
          <button type="button" class="btn primary small" id="ov-approve-first">${esc(t("common.approve"))}</button>
          <button type="button" class="btn danger small" id="ov-reject-first">${esc(t("common.reject"))}</button>
          <button type="button" class="btn small" id="ov-go-devices">${esc(t("overview.goDevices"))}</button>
        </div>
      </div>`
      : "";

  const cpuVal = snap ? `${Math.round(snap.cpu_percent || 0)}%` : "—";
  const cpuSub =
    snap?.cpu_temp_c != null ? `${Math.round(snap.cpu_temp_c)}°C` : formatOSName(status?.os);
  const gpuVal = snap?.gpu_percent != null ? `${Math.round(snap.gpu_percent)}%` : "—";
  const gpuSub =
    snap?.gpu_temp_c != null
      ? `${Math.round(snap.gpu_temp_c)}°C`
      : snap?.vram_used_gb != null
        ? `${snap.vram_used_gb.toFixed(1)} GB`
        : "—";
  const ramVal = snap ? `${(snap.ram_used_gb || 0).toFixed(1)} GB` : "—";
  const ramSub = snap
    ? `${Math.round(snap.ram_percent || 0)}% / ${Math.round(snap.ram_total_gb || 0)} GB`
    : "—";
  const netTx = snap ? formatRate(snap.net_tx_bytes_ps) : "—";
  const netRx = snap ? formatRate(snap.net_rx_bytes_ps) : "—";

  const extraChips = [];
  if (snap?.disk_percent != null) {
    extraChips.push(`<span class="badge">DISK ${Math.round(snap.disk_percent)}%</span>`);
  }
  if (snap?.disk_read_bytes_ps != null || snap?.disk_write_bytes_ps != null) {
    extraChips.push(
      `<span class="badge mono">R ${formatRate(snap.disk_read_bytes_ps)} · W ${formatRate(snap.disk_write_bytes_ps)}</span>`,
    );
  }
  if (snap?.battery_pct != null) {
    extraChips.push(
      `<span class="badge ok">BAT ${Math.round(snap.battery_pct)}%${snap.battery_charging ? " ⚡" : ""}</span>`,
    );
  }

  const lanHTML =
    lanAddrs.length > 0
      ? lanAddrs
          .map(
            (a) =>
              `<span class="badge mono" style="margin-right:6px"><strong>${esc(a.label)}</strong> ${esc(a.ip)}:${esc(tlsPort)}</span>`,
          )
          .join("")
      : `<span class="muted">—</span>`;

  const fpText = fpVisible ? status?.fingerprint || "—" : maskFingerprint(status?.fingerprint);

  root.innerHTML = `
    ${bannerHTML}

    <div class="grid-4">
      <div class="kpi-card">
        <div class="kpi-label">${esc(t("overview.host"))}</div>
        <div class="kpi-value" style="font-size:17px">${esc(status?.host_name || "—")}</div>
        <div class="kpi-sub mono">${esc(formatOSName(status?.os))} · ${esc(status?.version || "")}</div>
      </div>
      <button type="button" class="kpi-card clickable" id="ov-kpi-panels">
        <div class="kpi-label">${esc(t("overview.panels"))}</div>
        <div class="kpi-value">${esc(status?.connected_clients ?? 0)}</div>
        <div class="kpi-sub">${esc(t("overview.activeMetrics"))}: ${esc(status?.active_metrics_clients ?? 0)}</div>
      </button>
      <button type="button" class="kpi-card clickable" id="ov-kpi-push">
        <div class="kpi-label">${esc(t("overview.pushCards"))}</div>
        <div class="kpi-value">${esc(status?.push_count ?? 0)}</div>
        <div class="kpi-sub mono">POST /api/push/{id}</div>
      </button>
      <div class="kpi-card">
        <div class="kpi-label">${esc(t("overview.ports"))}</div>
        <div class="kpi-value mono" style="font-size:16px">:${esc(tlsPort)} / UDP ${esc(status?.udp_port ?? 9092)}</div>
        <div class="kpi-sub mono">${esc(status?.console_addr || "127.0.0.1:9090")}</div>
      </div>
    </div>

    <section class="card">
      <div class="card-head">
        <div>
          <h2>${esc(t("overview.livePulse"))}</h2>
          <p class="hint">${esc(t("overview.livePulseHint"))}</p>
        </div>
        <div class="btn-group">
          <button type="button" class="btn small primary" id="ov-go-canvas">${esc(t("overview.quickCanvas"))}</button>
          <button type="button" class="btn small" id="ov-go-actions">${esc(t("overview.quickActions"))}</button>
          <button type="button" class="btn small" id="ov-go-push">${esc(t("overview.quickPush"))}</button>
        </div>
      </div>
      <div class="grid-4" id="ov-pulse-grid">
        <div class="inset-tile"><div class="kpi-label">CPU</div><div class="kpi-value mono" id="ov-cpu">${esc(cpuVal)}</div><div class="kpi-sub mono" id="ov-cpu-sub">${esc(cpuSub)}</div></div>
        <div class="inset-tile"><div class="kpi-label">GPU</div><div class="kpi-value mono" id="ov-gpu">${esc(gpuVal)}</div><div class="kpi-sub mono" id="ov-gpu-sub">${esc(gpuSub)}</div></div>
        <div class="inset-tile"><div class="kpi-label">RAM</div><div class="kpi-value mono" id="ov-ram">${esc(ramVal)}</div><div class="kpi-sub mono" id="ov-ram-sub">${esc(ramSub)}</div></div>
        <div class="inset-tile">
          <div class="kpi-label">NET</div>
          <div class="net-pair-kpi mono">
            <div class="net-pair-row"><span class="net-arrow-up">↑</span><span id="ov-net-tx">${esc(netTx)}</span></div>
            <div class="net-pair-row"><span class="net-arrow-down">↓</span><span id="ov-net-rx">${esc(netRx)}</span></div>
          </div>
        </div>
      </div>
      <div id="ov-extra-chips" style="margin-top:10px;display:flex;gap:6px;flex-wrap:wrap">${extraChips.join("")}</div>
    </section>

    <section class="card">
      <div class="card-head">
        <h2>${esc(t("overview.connection"))}</h2>
      </div>
      <div class="stack">
        <div class="row-between">
          <div>
            <div class="kpi-label">${esc(t("overview.lanIPs"))}</div>
            <div style="margin-top:4px">${lanHTML}</div>
          </div>
          ${lanAddrs[0] ? `<button type="button" class="btn small" id="ov-copy-lan">${esc(t("common.copy"))}</button>` : ""}
        </div>
        <div class="row-between">
          <div style="min-width:0;flex:1">
            <div class="kpi-label">${esc(t("overview.fingerprint"))}</div>
            <code class="mono" style="font-size:12px;word-break:break-all">${esc(fpText)}</code>
          </div>
          <div class="btn-group">
            <button type="button" class="btn small" id="ov-toggle-fp">${esc(t(fpVisible ? "common.hide" : "common.show"))}</button>
            <button type="button" class="btn small" id="ov-copy-fp">${esc(t("common.copy"))}</button>
          </div>
        </div>
      </div>
    </section>
  `;

  root.querySelector("#ov-go-canvas")?.addEventListener("click", () => navigate("canvas"));
  root.querySelector("#ov-go-actions")?.addEventListener("click", () => navigate("actions"));
  root
    .querySelector("#ov-go-push")
    ?.addEventListener("click", () => navigate("sources", { tab: "push" }));
  root.querySelector("#ov-go-devices")?.addEventListener("click", () => navigate("devices"));
  root.querySelector("#ov-kpi-panels")?.addEventListener("click", () => navigate("devices"));
  root
    .querySelector("#ov-kpi-push")
    ?.addEventListener("click", () => navigate("sources", { tab: "push" }));
  root
    .querySelector("#ov-approve-first")
    ?.addEventListener("click", () => onApprove(pending[0].request_id));
  root
    .querySelector("#ov-reject-first")
    ?.addEventListener("click", () => onReject(pending[0].request_id));
  root.querySelector("#ov-toggle-fp")?.addEventListener("click", () => {
    uiState.showFingerprint = !uiState.showFingerprint;
    rerender();
  });
  root.querySelector("#ov-copy-fp")?.addEventListener("click", async () => {
    if (!status?.fingerprint) return;
    await navigator.clipboard.writeText(status.fingerprint);
    toast(t("common.copied"));
  });
  root.querySelector("#ov-copy-lan")?.addEventListener("click", async () => {
    await navigator.clipboard.writeText(`${lanAddrs[0].ip}:${tlsPort}`);
    toast(t("common.copied"));
  });
}

export function patchOverviewPulse(root, preview, status) {
  const snap = preview?.snapshot;
  if (!snap) return;
  const set = (sel, val) => {
    const el = root.querySelector(sel);
    if (el && el.textContent !== val) el.textContent = val;
  };
  set("#ov-cpu", `${Math.round(snap.cpu_percent || 0)}%`);
  set(
    "#ov-cpu-sub",
    snap.cpu_temp_c != null ? `${Math.round(snap.cpu_temp_c)}°C` : formatOSName(status?.os),
  );
  set("#ov-gpu", snap.gpu_percent != null ? `${Math.round(snap.gpu_percent)}%` : "—");
  set(
    "#ov-gpu-sub",
    snap.gpu_temp_c != null
      ? `${Math.round(snap.gpu_temp_c)}°C`
      : snap.vram_used_gb != null
        ? `${snap.vram_used_gb.toFixed(1)} GB`
        : "—",
  );
  set("#ov-ram", `${(snap.ram_used_gb || 0).toFixed(1)} GB`);
  set(
    "#ov-ram-sub",
    `${Math.round(snap.ram_percent || 0)}% / ${Math.round(snap.ram_total_gb || 0)} GB`,
  );
  set("#ov-net-tx", formatRate(snap.net_tx_bytes_ps));
  set("#ov-net-rx", formatRate(snap.net_rx_bytes_ps));

  const chipsEl = root.querySelector("#ov-extra-chips");
  if (chipsEl) {
    const chips = [];
    if (snap.disk_percent != null)
      chips.push(`<span class="badge">DISK ${Math.round(snap.disk_percent)}%</span>`);
    if (snap.disk_read_bytes_ps != null || snap.disk_write_bytes_ps != null) {
      chips.push(
        `<span class="badge mono">R ${formatRate(snap.disk_read_bytes_ps)} · W ${formatRate(snap.disk_write_bytes_ps)}</span>`,
      );
    }
    if (snap.battery_pct != null) {
      chips.push(
        `<span class="badge ok">BAT ${Math.round(snap.battery_pct)}%${snap.battery_charging ? " ⚡" : ""}</span>`,
      );
    }
    chipsEl.innerHTML = chips.join("");
  }
}
