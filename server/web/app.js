const state = {
  status: null,
  config: null,
  scannedApps: [],
  dragIndex: -1,
};

const el = (id) => document.getElementById(id);

let toastTimer = null;
function showToast(msg, isError = false) {
  const node = el("toast");
  node.textContent = msg;
  node.classList.toggle("error", isError);
  if (toastTimer) {
    clearTimeout(toastTimer);
  }
  toastTimer = setTimeout(() => {
    node.textContent = "";
  }, 3500);
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const text = await res.text();
  let data = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { error: text };
    }
  }
  if (!res.ok) {
    throw new Error((data && data.error) || `HTTP ${res.status}`);
  }
  return data;
}

function makeIconNode(iconHash, label, color) {
  if (iconHash) {
    const img = document.createElement("img");
    img.className = "app-icon";
    img.src = `/api/admin/icons/${encodeURIComponent(iconHash)}.png`;
    img.alt = label;
    return img;
  }
  const div = document.createElement("div");
  div.className = "app-icon";
  div.style.background = color || "#2563eb";
  div.textContent = (label || "?").slice(0, 2).toUpperCase();
  return div;
}

async function refreshStatus() {
  const s = await api("/api/admin/status");
  state.status = s;
  el("host-os").textContent = s.os;
  el("client-count").textContent =
    `${s.connected_clients} clients (${s.active_metrics_clients} active)`;
  el("meta-host").textContent = `${s.host_name} (${s.host_id.slice(0, 8)})`;
  el("meta-ports").textContent = `TLS ${s.tls_addr} · UDP :${s.udp_port}`;
  el("meta-fp").textContent = s.fingerprint;

  const autoWrap = el("autostart-wrap");
  if (s.autostart_supported) {
    autoWrap.hidden = false;
    el("autostart-toggle").checked = Boolean(s.autostart_enabled);
  } else {
    autoWrap.hidden = true;
  }
}

async function refreshPairing() {
  const list = await api("/api/admin/pairing");
  el("pending-count").textContent = String(list.length);
  const root = el("pending-list");
  root.replaceChildren();
  if (list.length === 0) {
    const empty = document.createElement("div");
    empty.className = "empty";
    empty.textContent = "No pending pairing requests.";
    root.append(empty);
    return;
  }
  for (const req of list) {
    const row = document.createElement("div");
    row.className = "row-item";

    const info = document.createElement("div");
    const name = document.createElement("div");
    name.textContent = req.device_name;
    const code = document.createElement("div");
    code.className = "mono pair-code";
    code.textContent = req.code;
    const sub = document.createElement("div");
    sub.className = "item-sub mono";
    sub.textContent = req.device_id;
    info.append(name, code, sub);

    const btns = document.createElement("div");
    btns.className = "btn-group";

    const approve = document.createElement("button");
    approve.type = "button";
    approve.className = "btn ok small";
    approve.textContent = "Approve";
    approve.addEventListener("click", async () => {
      try {
        await api(`/api/admin/pairing/${encodeURIComponent(req.request_id)}/approve`, {
          method: "POST",
        });
        showToast(`Approved ${req.device_name}`);
        await Promise.all([refreshPairing(), refreshDevices()]);
      } catch (err) {
        showToast(err.message, true);
      }
    });

    const reject = document.createElement("button");
    reject.type = "button";
    reject.className = "btn danger small";
    reject.textContent = "Reject";
    reject.addEventListener("click", async () => {
      try {
        await api(`/api/admin/pairing/${encodeURIComponent(req.request_id)}/reject`, {
          method: "POST",
        });
        showToast(`Rejected ${req.device_name}`);
        await refreshPairing();
      } catch (err) {
        showToast(err.message, true);
      }
    });

    btns.append(approve, reject);
    row.append(info, btns);
    root.append(row);
  }
}

async function refreshDevices() {
  const list = await api("/api/admin/devices");
  el("device-count").textContent = String(list.length);
  const root = el("device-list");
  root.replaceChildren();
  if (list.length === 0) {
    const empty = document.createElement("div");
    empty.className = "empty";
    empty.textContent = "No paired devices yet.";
    root.append(empty);
    return;
  }
  for (const dev of list) {
    const row = document.createElement("div");
    row.className = "row-item";

    const info = document.createElement("div");
    const name = document.createElement("div");
    name.textContent = dev.device_name;
    const sub = document.createElement("div");
    sub.className = "item-sub mono";
    sub.textContent = `${dev.device_id} · last seen ${new Date(dev.last_seen).toLocaleString()}`;
    info.append(name, sub);

    const revoke = document.createElement("button");
    revoke.type = "button";
    revoke.className = "btn danger small";
    revoke.textContent = "Revoke";
    revoke.addEventListener("click", async () => {
      try {
        await api(`/api/admin/devices/${encodeURIComponent(dev.device_id)}`, {
          method: "DELETE",
        });
        showToast(`Revoked ${dev.device_name}`);
        await Promise.all([refreshDevices(), refreshStatus()]);
      } catch (err) {
        showToast(err.message, true);
      }
    });

    row.append(info, revoke);
    root.append(row);
  }
}

function renderSettings() {
  const cfg = state.config;
  if (!cfg) {
    return;
  }
  el("cfg-hostname").value = cfg.host_name;
  el("cfg-interval").value = cfg.interval_ms;
  el("th-cpu-warn").value = cfg.thresholds.cpu.warn;
  el("th-cpu-crit").value = cfg.thresholds.cpu.crit;
  el("th-gpu-warn").value = cfg.thresholds.gpu.warn;
  el("th-gpu-crit").value = cfg.thresholds.gpu.crit;
  el("th-ram-warn").value = cfg.thresholds.ram.warn;
  el("th-ram-crit").value = cfg.thresholds.ram.crit;
}

function renderActions() {
  const root = el("action-list");
  root.replaceChildren();
  const actions = (state.config && state.config.actions) || [];
  if (actions.length === 0) {
    const empty = document.createElement("div");
    empty.className = "empty";
    empty.textContent = "No launcher apps configured. Click 'Scan Installed Apps' to add.";
    root.append(empty);
    return;
  }

  actions.forEach((act, idx) => {
    const row = document.createElement("div");
    row.className = "row-item action-row";
    row.draggable = true;

    row.addEventListener("dragstart", () => {
      state.dragIndex = idx;
      row.classList.add("dragging");
    });
    row.addEventListener("dragend", () => {
      state.dragIndex = -1;
      row.classList.remove("dragging");
    });
    row.addEventListener("dragover", (e) => {
      e.preventDefault();
    });
    row.addEventListener("drop", (e) => {
      e.preventDefault();
      if (state.dragIndex >= 0 && state.dragIndex !== idx) {
        const [moved] = actions.splice(state.dragIndex, 1);
        actions.splice(idx, 0, moved);
        renderActions();
      }
    });

    const handle = document.createElement("span");
    handle.className = "drag-handle";
    handle.textContent = "⋮⋮";

    const icon = makeIconNode(act.icon, act.label, act.color);

    const fields = document.createElement("div");
    fields.className = "action-fields";
    const labelInput = document.createElement("input");
    labelInput.type = "text";
    labelInput.value = act.label;
    labelInput.addEventListener("input", () => {
      act.label = labelInput.value;
    });
    const targetText = document.createElement("div");
    targetText.className = "action-target mono";
    targetText.textContent = act.target;
    fields.append(labelInput, targetText);

    const colorInput = document.createElement("input");
    colorInput.type = "color";
    colorInput.value = act.color && /^#[0-9a-fA-F]{6}$/.test(act.color) ? act.color : "#38bdf8";
    colorInput.addEventListener("input", () => {
      act.color = colorInput.value;
    });

    const controls = document.createElement("div");
    controls.className = "btn-group";

    const up = document.createElement("button");
    up.type = "button";
    up.className = "btn small";
    up.textContent = "↑";
    up.disabled = idx === 0;
    up.addEventListener("click", () => {
      [actions[idx - 1], actions[idx]] = [actions[idx], actions[idx - 1]];
      renderActions();
    });

    const down = document.createElement("button");
    down.type = "button";
    down.className = "btn small";
    down.textContent = "↓";
    down.disabled = idx === actions.length - 1;
    down.addEventListener("click", () => {
      [actions[idx + 1], actions[idx]] = [actions[idx], actions[idx + 1]];
      renderActions();
    });

    const testBtn = document.createElement("button");
    testBtn.type = "button";
    testBtn.className = "btn small";
    testBtn.textContent = "Test";
    testBtn.addEventListener("click", async () => {
      try {
        const res = await api("/api/admin/actions/test", {
          method: "POST",
          body: JSON.stringify({ target: act.target }),
        });
        showToast(`${act.label}: ${res.mode}`);
      } catch (err) {
        showToast(err.message, true);
      }
    });

    const rm = document.createElement("button");
    rm.type = "button";
    rm.className = "btn danger small";
    rm.textContent = "Remove";
    rm.addEventListener("click", () => {
      actions.splice(idx, 1);
      renderActions();
      renderScannedApps();
    });

    controls.append(up, down, testBtn, rm);
    row.append(handle, icon, fields, colorInput, controls);
    root.append(row);
  });
}

function uniqueActionID(base) {
  const used = new Set((state.config.actions || []).map((a) => a.id));
  if (!used.has(base)) {
    return base;
  }
  let n = 2;
  while (used.has(`${base}-${n}`)) {
    n += 1;
  }
  return `${base}-${n}`;
}

function renderScannedApps() {
  const root = el("scanned-list");
  root.replaceChildren();
  const q = el("app-search").value.trim().toLowerCase();
  const existingTargets = new Set(
    ((state.config && state.config.actions) || []).map((a) => a.target),
  );
  const filtered = state.scannedApps.filter(
    (a) => !q || a.label.toLowerCase().includes(q) || a.target.toLowerCase().includes(q),
  );
  if (filtered.length === 0) {
    const empty = document.createElement("div");
    empty.className = "empty";
    empty.textContent = "No matching apps found.";
    root.append(empty);
    return;
  }

  for (const app of filtered) {
    const card = document.createElement("div");
    card.className = "scanned-item";

    const icon = makeIconNode(app.icon, app.label, "#334155");
    const name = document.createElement("span");
    name.className = "scanned-name";
    name.title = app.target;
    name.textContent = app.label;

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn small";
    const added = existingTargets.has(app.target);
    btn.textContent = added ? "Added" : "Add";
    btn.disabled = added;
    btn.addEventListener("click", () => {
      state.config.actions.push({
        id: uniqueActionID(app.id),
        label: app.label,
        target: app.target,
        icon: app.icon || "",
        color: "#38bdf8",
      });
      renderActions();
      renderScannedApps();
    });

    card.append(icon, name, btn);
    root.append(card);
  }
}

async function loadConfig() {
  state.config = await api("/api/admin/config");
  renderSettings();
  renderActions();
}

async function saveConfig() {
  const cfg = structuredClone(state.config);
  cfg.host_name = el("cfg-hostname").value.trim();
  cfg.interval_ms = Number(el("cfg-interval").value);
  cfg.thresholds = {
    cpu: { warn: Number(el("th-cpu-warn").value), crit: Number(el("th-cpu-crit").value) },
    gpu: { warn: Number(el("th-gpu-warn").value), crit: Number(el("th-gpu-crit").value) },
    ram: { warn: Number(el("th-ram-warn").value), crit: Number(el("th-ram-crit").value) },
  };
  const saved = await api("/api/admin/config", {
    method: "PUT",
    body: JSON.stringify(cfg),
  });
  state.config = saved;
  renderSettings();
  renderActions();
  await refreshStatus();
  showToast("Saved config.yaml");
}

function bindEvents() {
  el("copy-fp").addEventListener("click", async () => {
    if (!state.status) {
      return;
    }
    try {
      await navigator.clipboard.writeText(state.status.fingerprint);
      showToast("Fingerprint copied");
    } catch {
      showToast("Copy failed", true);
    }
  });

  el("autostart-toggle").addEventListener("change", async (e) => {
    const enabled = e.target.checked;
    try {
      await api("/api/admin/autostart", {
        method: "PUT",
        body: JSON.stringify({ enabled }),
      });
      showToast(enabled ? "Launch at login enabled" : "Launch at login disabled");
    } catch (err) {
      e.target.checked = !enabled;
      showToast(err.message, true);
    }
  });

  el("save-settings").addEventListener("click", async () => {
    try {
      await saveConfig();
    } catch (err) {
      showToast(err.message, true);
    }
  });

  el("save-actions").addEventListener("click", async () => {
    try {
      await saveConfig();
    } catch (err) {
      showToast(err.message, true);
    }
  });

  el("scan-apps").addEventListener("click", async () => {
    const btn = el("scan-apps");
    btn.disabled = true;
    btn.textContent = "Scanning...";
    try {
      state.scannedApps = await api("/api/admin/apps/scan");
      el("scanner-panel").hidden = false;
      renderScannedApps();
      showToast(`Found ${state.scannedApps.length} apps`);
    } catch (err) {
      showToast(err.message, true);
    } finally {
      btn.disabled = false;
      btn.textContent = "Scan Installed Apps";
    }
  });

  el("close-scanner").addEventListener("click", () => {
    el("scanner-panel").hidden = true;
  });

  el("app-search").addEventListener("input", renderScannedApps);
}

function connectSSE() {
  const es = new EventSource("/api/admin/events");
  es.addEventListener("update", async () => {
    try {
      await Promise.all([refreshStatus(), refreshPairing(), refreshDevices()]);
    } catch {
      // Transient reconnects are handled automatically by EventSource.
    }
  });
}

async function init() {
  bindEvents();
  try {
    await Promise.all([refreshStatus(), refreshPairing(), refreshDevices(), loadConfig()]);
    connectSSE();
  } catch (err) {
    showToast(err.message, true);
  }
}

init();
