package platform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	_ "image/gif" // register GIF decoder
	"image/jpeg"
	_ "image/png" // register PNG decoder
	"math"
	"strings"
	"sync"
)

const (
	mediaArtSize     = 96
	mediaArtQuality  = 82
	mediaArtMaxCache = 24
)

// ErrInvalidMediaOp indicates an unsupported media control operation.
var ErrInvalidMediaOp = errors.New("invalid media operation")

// MediaState describes the host's current Now Playing session.
type MediaState struct {
	Available   bool   `json:"available"`
	Playing     bool   `json:"playing"`
	Title       string `json:"title,omitempty"`
	Artist      string `json:"artist,omitempty"`
	App         string `json:"app,omitempty"`
	PositionMS  int64  `json:"position_ms"`
	DurationMS  int64  `json:"duration_ms"`
	UpdatedAtMS int64  `json:"updated_at_ms"`
	ArtHash     string `json:"art,omitempty"`
	CanControl  bool   `json:"can_control"`
}

// MediaController reads host Now Playing state and sends playback controls.
type MediaController interface {
	GetMediaState(ctx context.Context) (MediaState, error)
	ControlMedia(ctx context.Context, op string) error
	GetMediaArt(hash string) ([]byte, bool)
}

// mediaArtCache stores a bounded ring of downscaled 96x96 JPEG album covers in memory.
type mediaArtCache struct {
	mu          sync.RWMutex
	order       []string
	byHash      map[string][]byte
	trackToHash map[string]string
}

func newMediaArtCache() *mediaArtCache {
	return &mediaArtCache{
		byHash:      make(map[string][]byte, mediaArtMaxCache),
		trackToHash: make(map[string]string, mediaArtMaxCache),
	}
}

func (c *mediaArtCache) LookupTrack(trackKey string) (string, bool) {
	if trackKey == "" {
		return "", false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	h, ok := c.trackToHash[trackKey]
	if !ok {
		return "", false
	}
	if _, exists := c.byHash[h]; !exists {
		return "", false
	}
	return h, true
}

func (c *mediaArtCache) RememberTrack(trackKey, hash string) {
	if trackKey == "" || hash == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.trackToHash[trackKey] = hash
}

func (c *mediaArtCache) PutRaw(trackKey string, raw []byte) (string, error) {
	jpg, err := encodeSquareArtJPEG(raw, mediaArtSize)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(jpg)
	hash := hex.EncodeToString(sum[:8])

	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.byHash[hash]; !exists {
		if len(c.order) >= mediaArtMaxCache {
			evict := c.order[0]
			c.order = c.order[1:]
			delete(c.byHash, evict)
		}
		c.order = append(c.order, hash)
		c.byHash[hash] = jpg
	}
	if trackKey != "" {
		c.trackToHash[trackKey] = hash
	}
	return hash, nil
}

func (c *mediaArtCache) Get(hash string) ([]byte, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	data, ok := c.byHash[hash]
	return data, ok
}

func encodeSquareArtJPEG(raw []byte, size int) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, errors.New("empty artwork image")
	}

	// Center-crop to square before downscaling to 96x96.
	side := min(sw, sh)
	offX := b.Min.X + (sw-side)/2
	offY := b.Min.Y + (sh-side)/2

	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	scale := float64(side) / float64(size)
	const bgR, bgG, bgB = 13, 17, 26

	for y := range size {
		sy := min(offY+int(math.Floor((float64(y)+0.5)*scale)), b.Max.Y-1)
		for x := range size {
			sx := min(offX+int(math.Floor((float64(x)+0.5)*scale)), b.Max.X-1)
			r16, g16, b16, a16 := img.At(sx, sy).RGBA()
			a := a16 >> 8
			r := r16 >> 8
			g := g16 >> 8
			bl := b16 >> 8
			if a < 255 {
				inv := 255 - a
				r = min(r+(bgR*inv)/255, 255)
				g = min(g+(bgG*inv)/255, 255)
				bl = min(bl+(bgB*inv)/255, 255)
			}
			//nolint:gosec // channel values are bounded to [0, 255]
			dst.SetRGBA(x, y, color.RGBA{R: uint8(r), G: uint8(g), B: uint8(bl), A: 255})
		}
	}

	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: mediaArtQuality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func cleanMediaAppName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Strip Windows AUMID package suffixes (e.g. "SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify").
	if bang := strings.LastIndex(s, "!"); bang >= 0 && bang+1 < len(s) {
		s = s[bang+1:]
	}
	s = strings.TrimSuffix(s, ".exe")
	s = strings.TrimSuffix(s, ".EXE")
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "spotify"):
		return "Spotify"
	case lower == "music" || strings.Contains(lower, "applemusic"):
		return "Apple Music"
	case strings.Contains(lower, "chrome"):
		return "Chrome"
	case strings.Contains(lower, "msedge") || strings.Contains(lower, "edge"):
		return "Edge"
	case strings.Contains(lower, "firefox"):
		return "Firefox"
	case strings.Contains(lower, "cloudmusic") || strings.Contains(lower, "netease"):
		return "NetEase Music"
	case strings.Contains(lower, "qqmusic"):
		return "QQ Music"
	case strings.Contains(lower, "foobar"):
		return "foobar2000"
	case strings.Contains(lower, "vlc"):
		return "VLC"
	default:
		if len(s) > 24 {
			return s[:24]
		}
		return s
	}
}
