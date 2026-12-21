async function requestJSON(path, opts = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(opts.headers || {}) },
    ...opts,
  });
  const text = await res.text();
  let data = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = { error: text };
  }
  if (!res.ok) {
    throw new Error(data?.error || `HTTP ${res.status}`);
  }
  return data;
}

export const api = {
  status: () => requestJSON("/api/console/status"),
  getConfig: () => requestJSON("/api/console/config"),
  saveConfig: (cfg) =>
    requestJSON("/api/console/config", { method: "PUT", body: JSON.stringify(cfg) }),
  devices: () => requestJSON("/api/console/devices"),
  revokeDevice: (id) =>
    requestJSON(`/api/console/devices/${encodeURIComponent(id)}`, { method: "DELETE" }),
  pairing: () => requestJSON("/api/console/pairing"),
  approvePairing: (id) =>
    requestJSON(`/api/console/pairing/${encodeURIComponent(id)}/approve`, { method: "POST" }),
  rejectPairing: (id) =>
    requestJSON(`/api/console/pairing/${encodeURIComponent(id)}/reject`, { method: "POST" }),
  scanApps: () => requestJSON("/api/console/apps/scan"),
  testAction: (kind, target) =>
    requestJSON("/api/console/actions/test", {
      method: "POST",
      body: JSON.stringify({ kind, target }),
    }),
  controlVolume: (payload) =>
    requestJSON("/api/console/volume", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  setAutostart: (enabled) =>
    requestJSON("/api/console/autostart", { method: "PUT", body: JSON.stringify({ enabled }) }),
  diagnostics: () => requestJSON("/api/console/diagnostics"),
  logs: (lines = 200) => requestJSON(`/api/console/logs?lines=${encodeURIComponent(lines)}`),
};
