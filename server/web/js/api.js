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
  testAction: (kind, target, steps = undefined) =>
    requestJSON("/api/console/actions/test", {
      method: "POST",
      body: JSON.stringify(steps ? { kind, target, steps } : { kind, target }),
    }),
  controlVolume: (payload) =>
    requestJSON("/api/console/volume", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  controlMedia: (op) =>
    requestJSON("/api/console/media/control", {
      method: "POST",
      body: JSON.stringify({ op }),
    }),
  checkPhotoDir: (dir) =>
    requestJSON("/api/console/photos/check", {
      method: "POST",
      body: JSON.stringify({ dir }),
    }),
  listNotifications: () => requestJSON("/api/console/notifications"),
  sendNotification: (payload) =>
    requestJSON("/api/notify", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  readNotifications: (payload) =>
    requestJSON("/api/console/notifications/read", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  clearNotifications: (payload = {}) =>
    requestJSON("/api/console/notifications/clear", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  setAutostart: (enabled) =>
    requestJSON("/api/console/autostart", { method: "PUT", body: JSON.stringify({ enabled }) }),
  diagnostics: () => requestJSON("/api/console/diagnostics"),
  logs: (lines = 200) => requestJSON(`/api/console/logs?lines=${encodeURIComponent(lines)}`),
  listPush: () => requestJSON("/api/console/push"),
  upsertPush: (id, widget, ttl = 0) =>
    requestJSON(
      `/api/push/${encodeURIComponent(id)}${ttl > 0 ? `?ttl=${encodeURIComponent(ttl)}` : ""}`,
      { method: "POST", body: JSON.stringify(widget) },
    ),
  deletePush: (id) => requestJSON(`/api/push/${encodeURIComponent(id)}`, { method: "DELETE" }),
  searchWeather: (q, lang = "") =>
    requestJSON(
      `/api/console/weather/search?q=${encodeURIComponent(q)}${lang ? `&lang=${encodeURIComponent(lang)}` : ""}`,
    ),
  refreshWeather: (payload = {}) =>
    requestJSON("/api/console/weather/refresh", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  exportBundle: (mode = "full", pageId = "") => {
    const qs = new URLSearchParams({ mode });
    if (pageId) qs.set("page_id", pageId);
    return requestJSON(`/api/console/export?${qs.toString()}`);
  },
  previewImport: (bundle) =>
    requestJSON("/api/console/import/preview", {
      method: "POST",
      body: JSON.stringify(bundle),
    }),
  applyImport: (bundle) =>
    requestJSON("/api/console/import/apply", {
      method: "POST",
      body: JSON.stringify(bundle),
    }),
  checkUpdates: (force = false) =>
    requestJSON(`/api/console/update-check${force ? "?force=1" : ""}`),
  openDir: (target) =>
    requestJSON("/api/console/open-dir", {
      method: "POST",
      body: JSON.stringify({ target }),
    }),
  openAccessibility: () =>
    requestJSON("/api/console/open-accessibility", {
      method: "POST",
    }),
};
