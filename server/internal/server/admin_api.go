package server

import (
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/pairing"
	"github.com/aliaxy/ondee/server/internal/protocol"
	"github.com/aliaxy/ondee/server/internal/push"
	"github.com/aliaxy/ondee/server/web"
)

func (a *App) adminHandler() http.Handler {
	mux := http.NewServeMux()

	// Local Push API (PROTOCOL.md §7).
	mux.HandleFunc("POST /api/push/{id}", a.handlePushUpsert)
	mux.HandleFunc("DELETE /api/push/{id}", a.handlePushDelete)

	// Decoupled Admin JSON API.
	mux.HandleFunc("GET /api/admin/status", a.handleAdminStatus)
	mux.HandleFunc("GET /api/admin/config", a.handleAdminConfigGet)
	mux.HandleFunc("PUT /api/admin/config", a.handleAdminConfigPut)
	mux.HandleFunc("GET /api/admin/devices", a.handleAdminDevicesGet)
	mux.HandleFunc("DELETE /api/admin/devices/{id}", a.handleAdminDeviceRevoke)
	mux.HandleFunc("GET /api/admin/pairing", a.handleAdminPairingList)
	mux.HandleFunc("POST /api/admin/pairing/{id}/approve", a.handleAdminPairingApprove)
	mux.HandleFunc("POST /api/admin/pairing/{id}/reject", a.handleAdminPairingReject)
	mux.HandleFunc("GET /api/admin/apps/scan", a.handleAdminAppsScan)
	mux.HandleFunc("POST /api/admin/actions/test", a.handleAdminActionTest)
	mux.HandleFunc("GET /api/admin/icons/{file}", a.handleAdminIconGet)
	mux.HandleFunc("PUT /api/admin/autostart", a.handleAdminAutostartPut)
	mux.HandleFunc("GET /api/admin/events", a.handleAdminEventsSSE)

	// Zero-build embedded Admin UI.
	mux.Handle("/", http.FileServerFS(web.Assets))
	return mux
}

func (a *App) handlePushUpsert(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var ttl time.Duration
	if rawTTL := r.URL.Query().Get("ttl"); rawTTL != "" {
		secs, err := strconv.Atoi(rawTTL)
		if err != nil || secs < 0 {
			writeJSONError(w, http.StatusBadRequest, "invalid ttl query parameter")
			return
		}
		ttl = time.Duration(secs) * time.Second
	}

	var widget protocol.Widget
	if err := decodeJSON(w, r, &widget); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.pushStore.Upsert(id, &widget, ttl); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (a *App) handlePushDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.pushStore.Delete(id); err != nil {
		if errors.Is(err, push.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (a *App) handleAdminStatus(w http.ResponseWriter, _ *http.Request) {
	cfg := a.getConfig()
	total, active := a.hub.Stats()
	autoSupported := a.plat.Autostart.Supported()
	autoEnabled := false
	if autoSupported {
		if enabled, err := a.plat.Autostart.Enabled(); err == nil {
			autoEnabled = enabled
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version":                a.version,
		"host_id":                a.state.HostID(),
		"host_name":              cfg.HostName,
		"os":                     runtime.GOOS,
		"admin_addr":             a.adminAddr,
		"tls_addr":               a.tlsAddr,
		"udp_port":               cfg.UDPPort,
		"fingerprint":            a.tlsID.Fingerprint,
		"connected_clients":      total,
		"active_metrics_clients": active,
		"autostart_supported":    autoSupported,
		"autostart_enabled":      autoEnabled,
	})
}

func (a *App) handleAdminConfigGet(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.getConfig())
}

func (a *App) handleAdminConfigPut(w http.ResponseWriter, r *http.Request) {
	var next config.Config
	if err := decodeJSON(w, r, &next); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := a.updateConfigFromAdmin(&next)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (a *App) handleAdminDevicesGet(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.state.ListDevices())
}

func (a *App) handleAdminDeviceRevoke(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if err := a.state.RevokeDevice(deviceID); err != nil {
		if errors.Is(err, config.ErrDeviceNotFound) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.hub.DisconnectDevice(deviceID)
	a.notifyAdminEvent()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleAdminPairingList(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.pairing.ListPending())
}

func (a *App) handleAdminPairingApprove(w http.ResponseWriter, r *http.Request) {
	reqID := r.PathValue("id")
	if err := a.pairing.Approve(reqID); err != nil {
		switch {
		case errors.Is(err, pairing.ErrSessionNotFound):
			writeJSONError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, pairing.ErrSessionNotPending):
			writeJSONError(w, http.StatusConflict, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleAdminPairingReject(w http.ResponseWriter, r *http.Request) {
	reqID := r.PathValue("id")
	if err := a.pairing.Reject(reqID); err != nil {
		switch {
		case errors.Is(err, pairing.ErrSessionNotFound):
			writeJSONError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, pairing.ErrSessionNotPending):
			writeJSONError(w, http.StatusConflict, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleAdminAppsScan(w http.ResponseWriter, r *http.Request) {
	apps, err := a.plat.Launcher.ScanApps(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer debug.FreeOSMemory()
	writeJSON(w, http.StatusOK, apps)
}

func (a *App) handleAdminActionTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target string `json:"target"`
	}
	if err := decodeJSON(w, r, &body); err != nil || body.Target == "" {
		writeJSONError(w, http.StatusBadRequest, "missing target")
		return
	}
	mode, err := a.plat.Launcher.LaunchOrFocus(r.Context(), body.Target)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": mode})
}

func (a *App) handleAdminIconGet(w http.ResponseWriter, r *http.Request) {
	a.serveCachedIcon(w, r, r.PathValue("file"))
}

func (a *App) handleAdminAutostartPut(w http.ResponseWriter, r *http.Request) {
	if !a.plat.Autostart.Supported() {
		writeJSONError(w, http.StatusNotImplemented, "autostart not supported on this platform")
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.plat.Autostart.SetEnabled(body.Enabled); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.notifyAdminEvent()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": body.Enabled})
}

func (a *App) handleAdminEventsSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	ch, unsub := a.subscribeAdminEvents()
	defer unsub()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if _, err := fmt.Fprint(w, "event: update\ndata: {}\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
