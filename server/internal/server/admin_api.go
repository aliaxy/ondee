package server

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/instance"
	"github.com/aliaxy/ondee/server/internal/pairing"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
	"github.com/aliaxy/ondee/server/internal/push"
	"github.com/aliaxy/ondee/server/web"
)

const (
	defaultLogTailLines = 200
	maxLogTailLines     = 500
	maxLogTailBytes     = 64 << 10 // 64 KiB
)

func (a *App) adminHandler() http.Handler {
	mux := http.NewServeMux()

	// Local Push & Notification APIs (127.0.0.1 loopback only).
	mux.HandleFunc("POST /api/push/{id}", a.handlePushUpsert)
	mux.HandleFunc("DELETE /api/push/{id}", a.handlePushDelete)
	mux.HandleFunc("POST /api/notify", a.handleNotifyCreate)

	// Decoupled Console JSON API (plus /api/admin/* backward-compatible aliases).
	for _, prefix := range []string{"/api/console", "/api/admin"} {
		mux.HandleFunc("GET "+prefix+"/status", a.handleAdminStatus)
		mux.HandleFunc("GET "+prefix+"/config", a.handleAdminConfigGet)
		mux.HandleFunc("PUT "+prefix+"/config", a.handleAdminConfigPut)
		mux.HandleFunc("GET "+prefix+"/devices", a.handleAdminDevicesGet)
		mux.HandleFunc("DELETE "+prefix+"/devices/{id}", a.handleAdminDeviceRevoke)
		mux.HandleFunc("GET "+prefix+"/pairing", a.handleAdminPairingList)
		mux.HandleFunc("POST "+prefix+"/pairing/{id}/approve", a.handleAdminPairingApprove)
		mux.HandleFunc("POST "+prefix+"/pairing/{id}/reject", a.handleAdminPairingReject)
		mux.HandleFunc("GET "+prefix+"/apps/scan", a.handleAdminAppsScan)
		mux.HandleFunc("POST "+prefix+"/actions/test", a.handleAdminActionTest)
		mux.HandleFunc("POST "+prefix+"/volume", a.handleAdminVolumeControl)
		mux.HandleFunc("POST "+prefix+"/media/control", a.handleAdminMediaControl)
		mux.HandleFunc("GET "+prefix+"/media/art/{file}", a.handleAdminMediaArtGet)
		mux.HandleFunc("GET "+prefix+"/media/lyrics/{file}", a.handleAdminMediaLyricsGet)
		mux.HandleFunc("GET "+prefix+"/icons/{file}", a.handleAdminIconGet)
		mux.HandleFunc("GET "+prefix+"/photos/{file}", a.handleAdminPhotoGet)
		mux.HandleFunc("POST "+prefix+"/photos/check", a.handleAdminPhotoCheck)
		mux.HandleFunc("PUT "+prefix+"/autostart", a.handleAdminAutostartPut)
		mux.HandleFunc("GET "+prefix+"/events", a.handleAdminEventsSSE)
		mux.HandleFunc("GET "+prefix+"/preview", a.handleConsolePreviewSSE)
		mux.HandleFunc("GET "+prefix+"/diagnostics", a.handleConsoleDiagnostics)
		mux.HandleFunc("GET "+prefix+"/logs", a.handleConsoleLogs)
		mux.HandleFunc("GET "+prefix+"/push", a.handleConsolePushList)
		mux.HandleFunc("GET "+prefix+"/notifications", a.handleConsoleNotificationsList)
		mux.HandleFunc("POST "+prefix+"/notifications/read", a.handleConsoleNotificationsRead)
		mux.HandleFunc("POST "+prefix+"/notifications/clear", a.handleConsoleNotificationsClear)
		mux.HandleFunc("GET "+prefix+"/weather/search", a.handleConsoleWeatherSearch)
		mux.HandleFunc("POST "+prefix+"/weather/refresh", a.handleConsoleWeatherRefresh)
		mux.HandleFunc("GET "+prefix+"/export", a.handleConsoleExport)
		mux.HandleFunc("POST "+prefix+"/import/preview", a.handleConsoleImportPreview)
		mux.HandleFunc("POST "+prefix+"/import/apply", a.handleConsoleImportApply)
		mux.HandleFunc("GET "+prefix+"/update-check", a.handleConsoleUpdateCheck)
		mux.HandleFunc("POST "+prefix+"/open-dir", a.handleConsoleOpenDir)
		mux.HandleFunc("POST "+prefix+"/open-accessibility", a.handleConsoleOpenAccessibility)
	}

	// Zero-build embedded Web Console UI.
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

func (a *App) handleNotifyCreate(w http.ResponseWriter, r *http.Request) {
	var req protocol.NotifyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := a.notifyStore.Add(&req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"notification": item,
		"unread_count": a.notifyStore.UnreadCount(),
	})
}

func (a *App) handleConsoleNotificationsList(w http.ResponseWriter, _ *http.Request) {
	items, unread := a.notifyStore.Snapshot(config.MaxNotifyMaxItems)
	writeJSON(w, http.StatusOK, map[string]any{
		"notifications": items,
		"unread_count":  unread,
	})
}

func (a *App) handleConsoleNotificationsRead(w http.ResponseWriter, r *http.Request) {
	var req protocol.NotificationReadRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	changed, err := a.notifyStore.MarkRead(req.ID, req.All)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"changed":      changed,
		"unread_count": a.notifyStore.UnreadCount(),
	})
}

func (a *App) handleConsoleNotificationsClear(w http.ResponseWriter, r *http.Request) {
	var req protocol.NotificationClearRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	changed, err := a.notifyStore.Clear(req.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"changed":      changed,
		"unread_count": a.notifyStore.UnreadCount(),
	})
}

func (a *App) handleAdminPhotoGet(w http.ResponseWriter, r *http.Request) {
	a.serveCachedPhoto(w, r, r.PathValue("file"))
}

func (a *App) handleAdminMediaControl(w http.ResponseWriter, r *http.Request) {
	a.executeMediaControl(w, r)
}

func (a *App) handleAdminMediaArtGet(w http.ResponseWriter, r *http.Request) {
	a.serveMediaArt(w, r, r.PathValue("file"))
}

func (a *App) handleAdminMediaLyricsGet(w http.ResponseWriter, r *http.Request) {
	a.serveMediaLyrics(w, r.PathValue("file"))
}

func (a *App) handleConsoleExport(w http.ResponseWriter, r *http.Request) {
	cfg := a.getConfig()
	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	if mode == "" {
		mode = config.BundleModeFull
	}
	pageID := strings.TrimSpace(r.URL.Query().Get("page_id"))
	bundle, err := config.BuildExportBundle(&cfg, mode, pageID, runtime.GOOS)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	filename := "ondee-backup.json"
	if mode == config.BundleModePage {
		filename = "ondee-page.json"
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	writeJSON(w, http.StatusOK, bundle)
}

func (a *App) handleConsoleImportPreview(w http.ResponseWriter, r *http.Request) {
	var bundle config.ExportBundle
	if err := decodeJSON(w, r, &bundle); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg := a.getConfig()
	_, preview, err := config.AnalyzeImportBundle(&cfg, &bundle, runtime.GOOS, nil)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (a *App) handleConsoleImportApply(w http.ResponseWriter, r *http.Request) {
	var bundle config.ExportBundle
	if err := decodeJSON(w, r, &bundle); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg := a.getConfig()
	next, preview, err := config.AnalyzeImportBundle(&cfg, &bundle, runtime.GOOS, nil)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if preview.WillBackup {
		if bakErr := config.BackupConfigFile(a.configDir); bakErr != nil {
			writeJSONError(w, http.StatusInternalServerError, bakErr.Error())
			return
		}
	}
	//nolint:contextcheck // hub collector lifetime outlives this HTTP config import request
	saved, err := a.updateConfigFromAdmin(&next)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"config":  saved,
		"preview": preview,
	})
}

func (a *App) handleConsoleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
	states := a.hub.ClientStates()
	clientVers := make(map[string]string, len(states))
	for devID, st := range states {
		if st.AppVersion != "" {
			clientVers[devID] = st.AppVersion
		}
	}
	res := a.updateChecker.Check(r.Context(), force, clientVers)
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleConsoleOpenDir(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target string `json:"target"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Strictly allowlist config/logs directories (never accept arbitrary paths).
	switch strings.ToLower(strings.TrimSpace(body.Target)) {
	case "config", "logs":
	default:
		writeJSONError(w, http.StatusBadRequest, "target must be config or logs")
		return
	}
	if err := platform.OpenFolder(r.Context(), a.configDir); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dir": a.configDir})
}

func (a *App) handleConsoleOpenAccessibility(w http.ResponseWriter, r *http.Request) {
	if err := platform.OpenAccessibilitySettings(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleAdminPhotoCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir string `json:"dir"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	count, err := a.photoMgr.CheckDir(req.Dir)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    false,
			"count": 0,
			"error": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"count": count,
	})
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

	lanAddrs := detectLANAddrs()
	lanIPs := make([]string, len(lanAddrs))
	for i := range lanAddrs {
		lanIPs[i] = lanAddrs[i].IP
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version":                a.version,
		"host_id":                a.state.HostID(),
		"host_name":              cfg.HostName,
		"os":                     runtime.GOOS,
		"admin_addr":             a.adminAddr,
		"console_addr":           a.adminAddr,
		"tls_addr":               a.tlsAddr,
		"udp_port":               cfg.UDPPort,
		"lan_ips":                lanIPs,
		"lan_addrs":              lanAddrs,
		"fingerprint":            a.tlsID.Fingerprint,
		"connected_clients":      total,
		"active_metrics_clients": active,
		"push_count":             len(a.pushStore.Snapshot()),
		"autostart_supported":    autoSupported,
		"autostart_enabled":      autoEnabled,
		"migrated_from_legacy":   cfg.MigratedFromLegacy,
		"system_actions":         config.SystemActionPresets(),
		"missing_action_ids":     config.FindMissingActionIDs(cfg.Actions, nil),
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
	//nolint:contextcheck // hub collector lifetime outlives this HTTP config save request
	saved, err := a.updateConfigFromAdmin(&next)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type consoleDeviceView struct {
	config.PublicDevice
	Online     bool   `json:"online"`
	Page       string `json:"page,omitempty"`
	PageID     string `json:"page_id,omitempty"`
	PageTitle  string `json:"page_title,omitempty"`
	AppVersion string `json:"app_version,omitempty"`
}

func (a *App) handleAdminDevicesGet(w http.ResponseWriter, _ *http.Request) {
	cfg := a.getConfig()
	devices := a.state.ListDevices()
	states := a.hub.ClientStates()
	out := make([]consoleDeviceView, len(devices))
	for i := range devices {
		st, online := states[devices[i].DeviceID]
		pageTitle := ""
		if st.PageID != "" {
			if p := cfg.PageByID(st.PageID); p != nil {
				pageTitle = p.Title
			} else if strings.HasPrefix(st.PageID, "push-") {
				pageTitle = "Push"
			}
		}
		out[i] = consoleDeviceView{
			PublicDevice: devices[i],
			Online:       online,
			Page:         st.Page,
			PageID:       st.PageID,
			PageTitle:    pageTitle,
			AppVersion:   st.AppVersion,
		}
	}
	writeJSON(w, http.StatusOK, out)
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
		Kind   string              `json:"kind"`
		Target string              `json:"target"`
		Steps  []config.HotkeyStep `json:"steps,omitempty"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.Kind == config.ActionKindHotkey {
		normSteps, _ := config.NormalizeHotkeySteps(body.Steps, body.Target)
		if err := platform.ExecuteHotkeySteps(r.Context(), normSteps); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": platform.LaunchModeExecuted})
		return
	}
	if strings.TrimSpace(body.Target) == "" {
		writeJSONError(w, http.StatusBadRequest, "missing target")
		return
	}
	mode, err := a.plat.Launcher.LaunchAction(r.Context(), body.Kind, body.Target)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.Kind == config.ActionKindSystem && isAudioSystemTarget(body.Target) && a.plat.System != nil {
		if st, stErr := a.plat.System.GetAudioState(r.Context()); stErr == nil {
			a.hub.NotifyAudioState(st)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": mode})
}

func (a *App) handleAdminVolumeControl(w http.ResponseWriter, r *http.Request) {
	a.executeVolumeControl(w, r)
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

func (a *App) handleConsolePreviewSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, ": preview connected\n\n")
	flusher.Flush()

	//nolint:contextcheck // collector lifetime is scoped to Hub, not a single preview HTTP request
	ch, unsub := a.hub.SubscribePreview()
	defer unsub()

	for {
		select {
		case <-r.Context().Done():
			return
		case payload, open := <-ch:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "event: preview\ndata: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (a *App) handleConsoleDiagnostics(w http.ResponseWriter, _ *http.Request) {
	cfg := a.getConfig()
	total, active := a.hub.Stats()
	var sources []platform.SensorSourceStatus
	if dp, ok := a.plat.Collector.(platform.DiagnosticsProvider); ok {
		sources = dp.Diagnostics()
	}
	if sources == nil {
		sources = []platform.SensorSourceStatus{}
	}
	lanAddrs := detectLANAddrs()
	lanIPs := make([]string, len(lanAddrs))
	for i := range lanAddrs {
		lanIPs[i] = lanAddrs[i].IP
	}
	axSupported, axGranted, axDetail := platform.HotkeyAccessibilityStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"version":                 a.version,
		"go_version":              runtime.Version(),
		"os":                      runtime.GOOS,
		"arch":                    runtime.GOARCH,
		"config_dir":              a.configDir,
		"log_path":                filepath.Join(a.configDir, instance.DefaultLogFileName),
		"lhm_url":                 cfg.Windows.LHMURL,
		"uptime_sec":              int64(time.Since(a.startedAt).Seconds()),
		"lan_ips":                 lanIPs,
		"lan_addrs":               lanAddrs,
		"connected_clients":       total,
		"active_metrics_clients":  active,
		"accessibility_supported": axSupported,
		"accessibility_granted":   axGranted,
		"accessibility_detail":    axDetail,
		"sources":                 sources,
	})
}

func (a *App) handleConsoleLogs(w http.ResponseWriter, r *http.Request) {
	maxLines := defaultLogTailLines
	if raw := strings.TrimSpace(r.URL.Query().Get("lines")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			maxLines = min(parsed, maxLogTailLines)
		}
	}
	lines, exists, err := readBoundedLogTail(a.configDir, instance.DefaultLogFileName, maxLines)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":   filepath.Join(a.configDir, instance.DefaultLogFileName),
		"exists": exists,
		"lines":  lines,
	})
}

func (a *App) handleConsolePushList(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.pushStore.List())
}

func (a *App) handleConsoleWeatherSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSONError(w, http.StatusBadRequest, "missing q query parameter")
		return
	}
	lang := strings.TrimSpace(r.URL.Query().Get("lang"))
	if lang == "" {
		lang = a.getConfig().UI.Lang
	}
	results, err := a.weather.SearchCity(r.Context(), q, lang)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, results)
}

func (a *App) handleConsoleWeatherRefresh(w http.ResponseWriter, r *http.Request) {
	cfg := a.getConfig()
	lat := cfg.Weather.Lat
	lon := cfg.Weather.Lon
	unit := cfg.Weather.Unit
	city := cfg.Weather.City

	var body struct {
		Lat  *float64 `json:"lat"`
		Lon  *float64 `json:"lon"`
		Unit string   `json:"unit"`
		City string   `json:"city"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(w, r, &body); err != nil && !errors.Is(err, io.EOF) {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if body.Lat != nil {
		lat = *body.Lat
	}
	if body.Lon != nil {
		lon = *body.Lon
	}
	if strings.TrimSpace(body.Unit) != "" {
		unit = strings.ToLower(strings.TrimSpace(body.Unit))
	}
	if strings.TrimSpace(body.City) != "" {
		city = strings.TrimSpace(body.City)
	}

	info, err := a.weather.Fetch(r.Context(), lat, lon, unit, city)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if cfg.Weather.Enabled && lat == cfg.Weather.Lat && lon == cfg.Weather.Lon && unit == cfg.Weather.Unit {
		a.hub.NotifyWeather(info)
	}
	writeJSON(w, http.StatusOK, info)
}

func readBoundedLogTail(dir, name string, maxLines int) (lines []string, exists bool, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, false, nil
		}
		return nil, false, err
	}
	defer root.Close()

	f, err := root.Open(name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, false, nil
		}
		return nil, false, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, true, err
	}
	start := max(info.Size()-maxLogTailBytes, 0)
	if start > 0 {
		if _, err := f.Seek(start, io.SeekStart); err != nil {
			return nil, true, err
		}
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxLogTailBytes))
	if err != nil {
		return nil, true, err
	}
	if start > 0 {
		if idx := bytes.IndexByte(raw, '\n'); idx >= 0 && idx+1 < len(raw) {
			raw = raw[idx+1:]
		}
	}
	text := strings.TrimRight(string(raw), "\r\n")
	if text == "" {
		return []string{}, true, nil
	}
	parts := strings.Split(text, "\n")
	for i := range parts {
		parts[i] = strings.TrimRight(parts[i], "\r")
	}
	if len(parts) > maxLines {
		parts = parts[len(parts)-maxLines:]
	}
	return parts, true, nil
}

type lanAddrEntry struct {
	IP    string `json:"ip"`
	Label string `json:"label"`
}

func detectLANAddrs() []lanAddrEntry {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []lanAddrEntry{}
	}
	var out []lanAddrEntry
	seen := make(map[string]struct{})
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, addrErr := iface.Addrs()
		if addrErr != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil {
				continue
			}
			label, keep := classifyReachableIPv4(iface.Name, v4)
			if !keep {
				continue
			}
			s := v4.String()
			if _, dup := seen[s]; dup {
				continue
			}
			seen[s] = struct{}{}
			out = append(out, lanAddrEntry{IP: s, Label: label})
		}
	}
	// Put primary LAN addresses before Tailscale overlays.
	slices.SortStableFunc(out, func(a, b lanAddrEntry) int {
		if a.Label == b.Label {
			return 0
		}
		if a.Label == "LAN" {
			return -1
		}
		return 1
	})
	if out == nil {
		return []lanAddrEntry{}
	}
	return out
}

func classifyReachableIPv4(ifaceName string, v4 net.IP) (label string, keep bool) {
	if len(v4) != net.IPv4len || v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsMulticast() || v4.IsUnspecified() {
		return "", false
	}
	// Reject RFC 2544 benchmark / proxy fake-IP TUN range (198.18.0.0/15, used by Surge/Clash/mihomo).
	if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
		return "", false
	}
	// Tailscale CGNAT overlay (100.64.0.0/10) is useful for cross-subnet manual pairing even on utun*.
	if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return "Tailscale", true
	}
	lower := strings.ToLower(strings.TrimSpace(ifaceName))
	for _, skip := range []string{
		"utun", "awdl", "llw", "bridge", "gif", "stf", "anpi", "ap",
		"docker", "veth", "br-", "virbr", "vmnet", "vboxnet", "vethernet", "wsl", "hyper-v",
	} {
		if strings.HasPrefix(lower, skip) || strings.Contains(lower, "vethernet") || strings.Contains(lower, "wsl") {
			return "", false
		}
	}
	return "LAN", true
}
