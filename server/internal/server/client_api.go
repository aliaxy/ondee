package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/pairing"
	"github.com/aliaxy/ondee/server/internal/photo"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

func (a *App) clientHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/pair/request", a.handlePairRequest)
	mux.HandleFunc("GET /api/v1/pair/status", a.handlePairStatus)
	mux.HandleFunc("GET /api/v1/ws", a.requireBearer(a.handleClientWS))
	mux.HandleFunc("POST /api/v1/actions/exec", a.requireBearer(a.handleActionExec))
	mux.HandleFunc("POST /api/v1/system/volume", a.requireBearer(a.handleClientVolumeControl))
	mux.HandleFunc("POST /api/v1/media/control", a.requireBearer(a.handleClientMediaControl))
	mux.HandleFunc("GET /api/v1/media/art/{file}", a.requireBearer(a.handleClientMediaArtGet))
	mux.HandleFunc("GET /api/v1/media/lyrics/{file}", a.requireBearer(a.handleClientMediaLyricsGet))
	mux.HandleFunc("POST /api/v1/notifications/read", a.requireBearer(a.handleClientNotificationsRead))
	mux.HandleFunc("POST /api/v1/notifications/clear", a.requireBearer(a.handleClientNotificationsClear))
	mux.HandleFunc("POST /api/v1/notes/toggle", a.requireBearer(a.handleClientNoteToggle))
	mux.HandleFunc("GET /api/v1/icons/{file}", a.requireBearer(a.handleIconGet))
	mux.HandleFunc("GET /api/v1/photos/{file}", a.requireBearer(a.handlePhotoGet))
	return mux
}

func (a *App) requireBearer(next func(http.ResponseWriter, *http.Request, *config.PublicDevice)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			writeJSONError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		dev, valid := a.state.VerifyToken(token)
		if !valid {
			writeJSONError(w, http.StatusUnauthorized, "invalid bearer token")
			return
		}
		next(w, r, &dev)
	}
}

func (a *App) handlePairRequest(w http.ResponseWriter, r *http.Request) {
	var req protocol.PairRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := a.pairing.CreateRequest(req)
	if err != nil {
		switch {
		case errors.Is(err, pairing.ErrInvalidRequest):
			writeJSONError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, pairing.ErrTooManyPending):
			writeJSONError(w, http.StatusTooManyRequests, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, "failed to create pairing request")
		}
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) handlePairStatus(w http.ResponseWriter, r *http.Request) {
	reqID := strings.TrimSpace(r.URL.Query().Get("request_id"))
	if reqID == "" {
		writeJSONError(w, http.StatusBadRequest, "missing request_id")
		return
	}
	writeJSON(w, http.StatusOK, a.pairing.PollStatus(reqID))
}

func (a *App) handleClientWS(w http.ResponseWriter, r *http.Request, dev *config.PublicDevice) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	appVersion := strings.TrimSpace(r.Header.Get("X-Ondee-Version"))
	a.hub.ServeClientWithMeta(r.Context(), conn, dev.DeviceID, appVersion)
}

func (a *App) handleActionExec(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
	var req protocol.ActionExecRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.ActionExecResponse{OK: false, Error: err.Error()})
		return
	}

	cfg := a.getConfig()
	var (
		found  bool
		kind   string
		target string
		steps  []config.HotkeyStep
	)
	for i := range cfg.Actions {
		if cfg.Actions[i].ID == req.ActionID {
			found = true
			kind = cfg.Actions[i].Kind
			target = cfg.Actions[i].Target
			steps = cfg.Actions[i].Steps
			break
		}
	}
	if !found {
		if sysTarget, ok := config.ParseSystemActionID(req.ActionID); ok && cfg.HasSystemActionID(req.ActionID) {
			found = true
			kind = config.ActionKindSystem
			target = sysTarget
		}
	}
	if !found || (kind != config.ActionKindHotkey && target == "") {
		writeJSON(w, http.StatusNotFound, protocol.ActionExecResponse{OK: false, Error: "unknown action_id"})
		return
	}

	if kind == config.ActionKindHotkey {
		normSteps, _ := config.NormalizeHotkeySteps(steps, target)
		if err := platform.ExecuteHotkeySteps(r.Context(), normSteps); err != nil {
			writeJSON(w, http.StatusInternalServerError, protocol.ActionExecResponse{OK: false, Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, protocol.ActionExecResponse{OK: true, Mode: string(platform.LaunchModeExecuted)})
		return
	}

	mode, err := a.plat.Launcher.LaunchAction(r.Context(), kind, target)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, protocol.ActionExecResponse{OK: false, Error: err.Error()})
		return
	}
	if kind == config.ActionKindSystem && isAudioSystemTarget(target) && a.plat.System != nil {
		if st, stErr := a.plat.System.GetAudioState(r.Context()); stErr == nil {
			a.hub.NotifyAudioState(st)
		}
	}
	writeJSON(w, http.StatusOK, protocol.ActionExecResponse{OK: true, Mode: string(mode)})
}

func (a *App) handleClientNotificationsRead(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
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

func (a *App) handleClientNotificationsClear(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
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

func (a *App) handleClientNoteToggle(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
	var req protocol.NoteToggleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.NoteToggleResponse{OK: false, Error: err.Error()})
		return
	}
	checked, body, err := a.toggleNoteChecklist(strings.TrimSpace(req.CardID), req.LineIndex)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errNoteCardNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, protocol.NoteToggleResponse{OK: false, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, protocol.NoteToggleResponse{
		OK:      true,
		Checked: checked,
		Body:    body,
	})
}

func (a *App) handleClientVolumeControl(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
	cfg := a.getConfig()
	if !cfg.AllowsVolumeControl() {
		writeJSON(w, http.StatusForbidden, protocol.VolumeControlResponse{
			OK:    false,
			Error: "volume control is not enabled on this host",
		})
		return
	}
	a.executeVolumeControl(w, r)
}

func (a *App) handleClientMediaControl(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
	cfg := a.getConfig()
	if !cfg.AllowsMediaControl() {
		writeJSON(w, http.StatusForbidden, protocol.MediaControlResponse{
			OK:    false,
			Error: "media control is not enabled on this host",
		})
		return
	}
	a.executeMediaControl(w, r)
}

func (a *App) executeMediaControl(w http.ResponseWriter, r *http.Request) {
	if a.plat == nil || a.plat.Media == nil {
		writeJSON(w, http.StatusNotImplemented, protocol.MediaControlResponse{
			OK:    false,
			Error: "media control unavailable",
		})
		return
	}
	var req protocol.MediaControlRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.MediaControlResponse{OK: false, Error: err.Error()})
		return
	}
	op := strings.TrimSpace(req.Op)
	switch op {
	case protocol.MediaOpPrev, protocol.MediaOpPlayPause, protocol.MediaOpNext:
	default:
		writeJSON(w, http.StatusBadRequest, protocol.MediaControlResponse{OK: false, Error: "unsupported media op"})
		return
	}
	if err := a.plat.Media.ControlMedia(r.Context(), op); err != nil {
		writeJSON(w, http.StatusInternalServerError, protocol.MediaControlResponse{OK: false, Error: err.Error()})
		return
	}
	a.hub.TriggerMediaRefresh()
	writeJSON(w, http.StatusOK, protocol.MediaControlResponse{OK: true})
}

func (a *App) handleClientMediaArtGet(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
	a.serveMediaArt(w, r, r.PathValue("file"))
}

func (a *App) handleClientMediaLyricsGet(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
	a.serveMediaLyrics(w, r.PathValue("file"))
}

func (a *App) serveMediaLyrics(w http.ResponseWriter, file string) {
	if a.lyricsStore == nil {
		writeJSONError(w, http.StatusNotFound, "lyrics not found")
		return
	}
	hash, ok := strings.CutSuffix(file, ".json")
	if !ok || hash == "" {
		writeJSONError(w, http.StatusNotFound, "lyrics not found")
		return
	}
	payload, found := a.lyricsStore.GetByHash(hash)
	if !found || payload == nil {
		writeJSONError(w, http.StatusNotFound, "lyrics not found")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) serveMediaArt(w http.ResponseWriter, r *http.Request, file string) {
	if a.plat == nil || a.plat.Media == nil {
		writeJSONError(w, http.StatusNotFound, "artwork not found")
		return
	}
	hash, ok := strings.CutSuffix(file, ".jpg")
	if !ok || hash == "" {
		writeJSONError(w, http.StatusNotFound, "artwork not found")
		return
	}
	data, found := a.plat.Media.GetMediaArt(hash)
	if !found || len(data) == 0 {
		writeJSONError(w, http.StatusNotFound, "artwork not found")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, hash+".jpg", time.Time{}, bytes.NewReader(data))
}

func (a *App) executeVolumeControl(w http.ResponseWriter, r *http.Request) {
	if a.plat == nil || a.plat.System == nil {
		writeJSON(w, http.StatusNotImplemented, protocol.VolumeControlResponse{
			OK:    false,
			Error: "system volume control unavailable",
		})
		return
	}
	var req protocol.VolumeControlRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.VolumeControlResponse{OK: false, Error: err.Error()})
		return
	}

	step := req.Step
	if step <= 0 {
		step = platform.DefaultVolumeStep
	}
	if step > 25 {
		step = 25
	}

	var (
		st  platform.AudioState
		err error
	)
	switch strings.TrimSpace(req.Op) {
	case protocol.VolumeOpUp:
		st, err = a.plat.System.AdjustVolume(r.Context(), step)
	case protocol.VolumeOpDown:
		st, err = a.plat.System.AdjustVolume(r.Context(), -step)
	case protocol.VolumeOpMuteToggle:
		st, err = a.plat.System.ToggleMute(r.Context())
	case protocol.VolumeOpSet:
		if req.Level == nil || *req.Level < 0 || *req.Level > 100 {
			writeJSON(w, http.StatusBadRequest, protocol.VolumeControlResponse{OK: false, Error: "level must be 0..100"})
			return
		}
		st, err = a.plat.System.SetVolume(r.Context(), *req.Level)
	default:
		writeJSON(w, http.StatusBadRequest, protocol.VolumeControlResponse{OK: false, Error: "unsupported volume op"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, protocol.VolumeControlResponse{OK: false, Error: err.Error()})
		return
	}
	a.hub.NotifyAudioState(st)
	writeJSON(w, http.StatusOK, protocol.VolumeControlResponse{
		OK:        true,
		Volume:    st.Volume,
		Muted:     st.Muted,
		Available: st.Available,
	})
}

func isAudioSystemTarget(target string) bool {
	switch strings.TrimSpace(target) {
	case config.SystemTargetMuteToggle, config.SystemTargetVolumeUp, config.SystemTargetVolumeDown:
		return true
	default:
		return false
	}
}

func (a *App) handleIconGet(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
	a.serveCachedIcon(w, r, r.PathValue("file"))
}

func (a *App) handlePhotoGet(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
	a.serveCachedPhoto(w, r, r.PathValue("file"))
}

func (a *App) serveCachedPhoto(w http.ResponseWriter, r *http.Request, file string) {
	hash, ok := strings.CutSuffix(file, ".jpg")
	if !ok {
		writeJSONError(w, http.StatusNotFound, "photo not found")
		return
	}
	data, err := a.photoMgr.GetJPEG(hash)
	if err != nil {
		if errors.Is(err, photo.ErrInvalidHash) {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSONError(w, http.StatusNotFound, "photo not found")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, hash+".jpg", time.Time{}, bytes.NewReader(data))
}

func (a *App) serveCachedIcon(w http.ResponseWriter, r *http.Request, file string) {
	hash, ok := strings.CutSuffix(file, ".png")
	if !ok {
		writeJSONError(w, http.StatusNotFound, "icon not found")
		return
	}
	data, err := a.plat.Icons.GetPNG(hash)
	if err != nil {
		if errors.Is(err, platform.ErrInvalidIconHash) {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSONError(w, http.StatusNotFound, "icon not found")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, hash+".png", time.Time{}, bytes.NewReader(data))
}

func bearerToken(header string) (string, bool) {
	token, ok := strings.CutPrefix(strings.TrimSpace(header), "Bearer ")
	token = strings.TrimSpace(token)
	return token, ok && token != ""
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
