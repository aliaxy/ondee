//go:build windows

package platform

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/aliaxy/ondee/server/internal/platform/winsys"
)

const (
	vkMediaNextTrack uint16 = 0xB0
	vkMediaPrevTrack uint16 = 0xB1
)

type windowsMediaController struct {
	logger *slog.Logger
	art    *mediaArtCache
}

func newWindowsMediaController(logger *slog.Logger) *windowsMediaController {
	return &windowsMediaController{
		logger: logger,
		art:    newMediaArtCache(),
	}
}

func (m *windowsMediaController) GetMediaArt(hash string) ([]byte, bool) {
	return m.art.Get(hash)
}

func (m *windowsMediaController) ControlMedia(ctx context.Context, op string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch strings.TrimSpace(op) {
	case "play_pause":
		return sendKeyCombo(vkMediaPlayPause)
	case "next":
		return sendKeyCombo(vkMediaNextTrack)
	case "prev":
		return sendKeyCombo(vkMediaPrevTrack)
	default:
		return ErrInvalidMediaOp
	}
}

func (m *windowsMediaController) GetMediaState(ctx context.Context) (MediaState, error) {
	if err := ctx.Err(); err != nil {
		return MediaState{}, err
	}
	snap, err := winsys.ReadSMTC(func(appID, title, artist string) bool {
		key := cleanMediaAppName(appID) + "|" + strings.TrimSpace(title) + "|" + strings.TrimSpace(artist)
		_, ok := m.art.LookupTrack(key)
		return !ok
	})
	if err != nil || !snap.Available {
		//nolint:nilerr // SMTC unavailable degrades gracefully to controls-only state
		return MediaState{Available: false, CanControl: true}, nil
	}

	appName := cleanMediaAppName(snap.AppID)
	title := strings.TrimSpace(snap.Title)
	artist := strings.TrimSpace(snap.Artist)
	trackKey := appName + "|" + title + "|" + artist

	artHash, ok := m.art.LookupTrack(trackKey)
	if !ok && len(snap.ArtRaw) > 0 {
		if h, putErr := m.art.PutRaw(trackKey, snap.ArtRaw); putErr == nil {
			artHash = h
		}
	}

	return MediaState{
		Available:   true,
		Playing:     snap.Playing,
		Title:       title,
		Artist:      artist,
		App:         appName,
		PositionMS:  max(0, snap.PositionMS),
		DurationMS:  max(0, snap.DurationMS),
		UpdatedAtMS: time.Now().UnixMilli(),
		ArtHash:     artHash,
		CanControl:  true,
	}, nil
}
