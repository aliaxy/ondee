//go:build darwin

package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	nxKeyTypeNext     uint32 = 17
	nxKeyTypePrevious uint32 = 18

	darwinMediaCmdTimeout = 2500 * time.Millisecond
	maxMediaArtDownload   = 2 << 20 // 2 MiB
)

type darwinMediaController struct {
	sys      *darwinSystemController
	launcher *darwinLauncher
	logger   *slog.Logger
	art      *mediaArtCache
	httpCli  *http.Client

	mu sync.Mutex
}

func newDarwinMediaController(
	sys *darwinSystemController,
	launcher *darwinLauncher,
	logger *slog.Logger,
) *darwinMediaController {
	return &darwinMediaController{
		sys:      sys,
		launcher: launcher,
		logger:   logger,
		art:      newMediaArtCache(),
		httpCli:  &http.Client{Timeout: 3 * time.Second},
	}
}

func (m *darwinMediaController) GetMediaArt(hash string) ([]byte, bool) {
	return m.art.Get(hash)
}

func (m *darwinMediaController) ControlMedia(ctx context.Context, op string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.sys == nil {
		return errors.New("darwin system controller unavailable")
	}
	switch strings.TrimSpace(op) {
	case "play_pause":
		return m.sys.postHIDAuxKey(nxKeyTypePlay)
	case "next":
		return m.sys.postHIDAuxKey(nxKeyTypeNext)
	case "prev":
		return m.sys.postHIDAuxKey(nxKeyTypePrevious)
	default:
		return ErrInvalidMediaOp
	}
}

type jxaMediaResp struct {
	App        string  `json:"app"`
	Playing    bool    `json:"playing"`
	Title      string  `json:"title"`
	Artist     string  `json:"artist"`
	PositionMS float64 `json:"position_ms"`
	DurationMS float64 `json:"duration_ms"`
	ArtURL     string  `json:"art_url"`
	ArtB64     string  `json:"art_b64"`
}

// GetMediaState implements the layered zero-CGO macOS strategy:
//  1. Check in-process via proc_listallpids whether Apple Music or Spotify is running.
//     If neither is running, return immediately with 0 subprocesses spawned.
//  2. When a supported player is running (and only while Hub's per-page media loop is active),
//     issue a single short JXA query and cache 96x96 artwork per track key.
func (m *darwinMediaController) GetMediaState(ctx context.Context) (MediaState, error) {
	if err := ctx.Err(); err != nil {
		return MediaState{}, err
	}

	musicRunning := m.isPlayerRunning("/System/Applications/Music.app")
	spotifyRunning := m.isPlayerRunning("/Applications/Spotify.app")
	if !spotifyRunning {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			spotifyRunning = m.isPlayerRunning(filepath.Join(home, "Applications", "Spotify.app"))
		}
	}

	// Strictly zero subprocesses when neither dedicated player is running.
	if !musicRunning && !spotifyRunning {
		return MediaState{Available: false, CanControl: true}, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	qCtx, cancel := context.WithTimeout(ctx, darwinMediaCmdTimeout)
	defer cancel()

	// Build single lightweight JXA query targeting only running player(s) so osascript never launches an app.
	cmd := exec.CommandContext(qCtx, "/usr/bin/osascript", "-l", "JavaScript", "-e", darwinMediaJXAScript)
	env := os.Environ()
	if musicRunning {
		env = append(env, "ONDEE_CHECK_MUSIC=1")
	}
	if spotifyRunning {
		env = append(env, "ONDEE_CHECK_SPOTIFY=1")
	}
	cmd.Env = env

	out, err := cmd.Output()
	if err != nil {
		return MediaState{Available: false, CanControl: true}, nil
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return MediaState{Available: false, CanControl: true}, nil
	}

	var parsed jxaMediaResp
	if err := json.Unmarshal(trimmed, &parsed); err != nil {
		return MediaState{Available: false, CanControl: true}, nil
	}
	title := strings.TrimSpace(parsed.Title)
	if title == "" {
		return MediaState{Available: false, CanControl: true}, nil
	}
	artist := strings.TrimSpace(parsed.Artist)
	appName := cleanMediaAppName(parsed.App)
	trackKey := appName + "|" + title + "|" + artist

	artHash, ok := m.art.LookupTrack(trackKey)
	if !ok {
		artHash = m.fetchAndCacheArt(ctx, trackKey, parsed.ArtURL, parsed.ArtB64, musicRunning && appName == "Apple Music")
	}

	return MediaState{
		Available:   true,
		Playing:     parsed.Playing,
		Title:       title,
		Artist:      artist,
		App:         appName,
		PositionMS:  max(0, int64(parsed.PositionMS)),
		DurationMS:  max(0, int64(parsed.DurationMS)),
		UpdatedAtMS: time.Now().UnixMilli(),
		ArtHash:     artHash,
		CanControl:  true,
	}, nil
}

func (m *darwinMediaController) isPlayerRunning(appPath string) bool {
	if m.launcher == nil {
		return false
	}
	if _, err := os.Stat(appPath); err != nil {
		return false
	}
	return m.launcher.isAppRunning(appPath)
}

func (m *darwinMediaController) fetchAndCacheArt(
	ctx context.Context,
	trackKey, artURL, artB64 string,
	tryMusicArt bool,
) string {
	if artB64 != "" {
		if raw, err := base64.StdEncoding.DecodeString(artB64); err == nil && len(raw) > 0 {
			if h, putErr := m.art.PutRaw(trackKey, raw); putErr == nil {
				return h
			}
		}
	}
	if strings.HasPrefix(artURL, "https://") || strings.HasPrefix(artURL, "http://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, artURL, nil)
		if err == nil {
			resp, doErr := m.httpCli.Do(req)
			if doErr == nil {
				raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxMediaArtDownload))
				_ = resp.Body.Close()
				if readErr == nil && len(raw) > 0 {
					if h, putErr := m.art.PutRaw(trackKey, raw); putErr == nil {
						return h
					}
				}
			}
		}
	}
	if tryMusicArt {
		// Fetch Apple Music artwork bytes on track change only (never on steady-state polls).
		qCtx, cancel := context.WithTimeout(ctx, darwinMediaCmdTimeout)
		defer cancel()
		out, err := exec.CommandContext(qCtx, "/usr/bin/osascript", "-l", "JavaScript", "-e", darwinMusicArtJXAScript).Output()
		if err == nil {
			b64 := strings.TrimSpace(string(out))
			if b64 != "" {
				if raw, decErr := base64.StdEncoding.DecodeString(b64); decErr == nil && len(raw) > 0 {
					if h, putErr := m.art.PutRaw(trackKey, raw); putErr == nil {
						return h
					}
				}
			}
		}
	}
	return ""
}

const darwinMediaJXAScript = `
ObjC.import('stdlib');
function querySpotify() {
  try {
    var s = Application('Spotify');
    if (!s.running()) return null;
    var st = String(s.playerState());
    if (st !== 'playing' && st !== 'paused') return null;
    var tr = s.currentTrack;
    var title = String(tr.name() || '');
    if (!title) return null;
    var artUrl = '';
    try { artUrl = String(tr.artworkUrl() || ''); } catch (e) {}
    return {
      app: 'Spotify',
      playing: st === 'playing',
      title: title,
      artist: String(tr.artist() || ''),
      position_ms: Number(s.playerPosition() || 0) * 1000,
      duration_ms: Number(tr.duration() || 0),
      art_url: artUrl
    };
  } catch (e) { return null; }
}
function queryMusic() {
  try {
    var m = Application('Music');
    if (!m.running()) return null;
    var st = String(m.playerState());
    if (st !== 'playing' && st !== 'paused') return null;
    var tr = m.currentTrack;
    var title = String(tr.name() || '');
    if (!title) return null;
    return {
      app: 'Apple Music',
      playing: st === 'playing',
      title: title,
      artist: String(tr.artist() || ''),
      position_ms: Number(m.playerPosition() || 0) * 1000,
      duration_ms: Number(tr.duration() || 0) * 1000
    };
  } catch (e) { return null; }
}
var cands = [];
if ($.getenv('ONDEE_CHECK_SPOTIFY') === '1') { var sp = querySpotify(); if (sp) cands.push(sp); }
if ($.getenv('ONDEE_CHECK_MUSIC') === '1') { var am = queryMusic(); if (am) cands.push(am); }
var pick = null;
for (var i = 0; i < cands.length; i++) {
  if (cands[i].playing) { pick = cands[i]; break; }
}
if (!pick && cands.length > 0) pick = cands[0];
JSON.stringify(pick);
`

const darwinMusicArtJXAScript = `
ObjC.import('Foundation');
try {
  var m = Application('Music');
  if (m.running()) {
    var arts = m.currentTrack.artworks;
    if (arts.length > 0) {
      var raw = arts[0].rawData();
      if (raw && raw.base64EncodedStringWithOptions) {
        ObjC.unwrap(raw.base64EncodedStringWithOptions(0));
      } else { ''; }
    } else { ''; }
  } else { ''; }
} catch (e) { ''; }
`
