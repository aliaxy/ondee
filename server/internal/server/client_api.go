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
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

func (a *App) clientHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/pair/request", a.handlePairRequest)
	mux.HandleFunc("GET /api/v1/pair/status", a.handlePairStatus)
	mux.HandleFunc("GET /api/v1/ws", a.requireBearer(a.handleClientWS))
	mux.HandleFunc("POST /api/v1/actions/exec", a.requireBearer(a.handleActionExec))
	mux.HandleFunc("GET /api/v1/icons/{file}", a.requireBearer(a.handleIconGet))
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
	a.hub.ServeClient(r.Context(), conn, dev.DeviceID)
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
	)
	for i := range cfg.Actions {
		if cfg.Actions[i].ID == req.ActionID {
			found = true
			kind = cfg.Actions[i].Kind
			target = cfg.Actions[i].Target
			break
		}
	}
	if !found || target == "" {
		writeJSON(w, http.StatusNotFound, protocol.ActionExecResponse{OK: false, Error: "unknown action_id"})
		return
	}

	mode, err := a.plat.Launcher.LaunchAction(r.Context(), kind, target)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, protocol.ActionExecResponse{OK: false, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, protocol.ActionExecResponse{OK: true, Mode: string(mode)})
}

func (a *App) handleIconGet(w http.ResponseWriter, r *http.Request, _ *config.PublicDevice) {
	a.serveCachedIcon(w, r, r.PathValue("file"))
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
