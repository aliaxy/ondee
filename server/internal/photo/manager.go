// Package photo provides lazy, bounded, content-hashed local directory photo
// scanning and <= 400px JPEG downscaling so low-RAM Android panels (LX04)
// can run a photo carousel while staying strictly inside the < 30 MB PSS budget.
package photo

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // register GIF decoder
	"image/jpeg"
	_ "image/png" // register PNG decoder
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

const (
	// MaxPhotosPerDir caps a single photo carousel directory manifest.
	MaxPhotosPerDir = 60
	// MaxPhotoDimension bounds downscaled JPEG width and height in pixels.
	MaxPhotoDimension = 400
	jpegQuality       = 80
	maxSourceBytes    = 25 << 20 // 25 MiB safety bound per source image
	dirCacheTTL       = 30 * time.Second
)

var (
	// ErrInvalidHash indicates a malformed photo hash token.
	ErrInvalidHash = errors.New("invalid photo hash")
	// ErrNotFound indicates the requested photo hash is unknown or missing.
	ErrNotFound = errors.New("photo not found")
	// ErrInvalidDir indicates the configured photo directory is missing or invalid.
	ErrInvalidDir = errors.New("invalid photo directory")

	validHashPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

type cachedDir struct {
	dirMod    time.Time
	checkedAt time.Time
	items     []protocol.PhotoItem
	errMsg    string
}

type sourceRef struct {
	dir  string
	name string
}

// Manager lazily scans configured local photo directories and serves downscaled
// <= 400px JPEGs from an on-disk cache directory. Zero background goroutines.
type Manager struct {
	cacheDir string

	mu      sync.Mutex
	dirs    map[string]cachedDir
	sources map[string]sourceRef
}

// NewManager creates a photo manager rooted at cacheDir.
func NewManager(cacheDir string) (*Manager, error) {
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, fmt.Errorf("create photo cache dir: %w", err)
	}
	return &Manager{
		cacheDir: cacheDir,
		dirs:     make(map[string]cachedDir),
		sources:  make(map[string]sourceRef),
	}, nil
}

// CheckDir validates dir immediately (bypassing TTL cache) and returns the count of usable photos.
func (m *Manager) CheckDir(dir string) (int, error) {
	clean, err := cleanPhotoDir(dir)
	if err != nil {
		return 0, err
	}
	items, refs, scanErr := m.scanDirLockedFree(clean)
	if scanErr != nil {
		return 0, scanErr
	}
	m.mu.Lock()
	m.dirs[clean] = cachedDir{
		dirMod:    dirModTime(clean),
		checkedAt: time.Now(),
		items:     items,
	}
	maps.Copy(m.sources, refs)
	m.mu.Unlock()
	return len(items), nil
}

// Manifest returns the ordered list of photo items for dir without decoding image pixels.
func (m *Manager) Manifest(dir string) ([]protocol.PhotoItem, string) {
	clean, err := cleanPhotoDir(dir)
	if err != nil {
		if strings.TrimSpace(dir) == "" {
			return []protocol.PhotoItem{}, "no_dir"
		}
		return []protocol.PhotoItem{}, "invalid_dir"
	}

	now := time.Now()
	curMod := dirModTime(clean)

	m.mu.Lock()
	if cached, ok := m.dirs[clean]; ok {
		if now.Sub(cached.checkedAt) < dirCacheTTL && cached.dirMod.Equal(curMod) {
			out := slices.Clone(cached.items)
			errMsg := cached.errMsg
			m.mu.Unlock()
			return out, errMsg
		}
	}
	m.mu.Unlock()

	items, refs, scanErr := m.scanDirLockedFree(clean)
	var errMsg string
	if scanErr != nil {
		errMsg = "invalid_dir"
		items = []protocol.PhotoItem{}
	}

	m.mu.Lock()
	m.dirs[clean] = cachedDir{
		dirMod:    curMod,
		checkedAt: now,
		items:     items,
		errMsg:    errMsg,
	}
	maps.Copy(m.sources, refs)
	m.mu.Unlock()

	return slices.Clone(items), errMsg
}

// GetJPEG returns cached <= 400px JPEG bytes for hash, lazily downscaling on first request.
func (m *Manager) GetJPEG(hash string) ([]byte, error) {
	if !validHashPattern.MatchString(hash) {
		return nil, ErrInvalidHash
	}

	fileName := hash + ".jpg"
	cacheRoot, err := os.OpenRoot(m.cacheDir)
	if err != nil {
		return nil, fmt.Errorf("open photo cache dir: %w", err)
	}
	defer cacheRoot.Close()

	if data, readErr := cacheRoot.ReadFile(fileName); readErr == nil && len(data) > 0 {
		return data, nil
	}

	m.mu.Lock()
	ref, ok := m.sources[hash]
	m.mu.Unlock()
	if !ok {
		return nil, ErrNotFound
	}

	srcRoot, err := os.OpenRoot(ref.dir)
	if err != nil {
		return nil, ErrNotFound
	}
	defer srcRoot.Close()

	f, err := srcRoot.Open(ref.name)
	if err != nil {
		return nil, ErrNotFound
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, maxSourceBytes+1))
	_ = f.Close()
	if readErr != nil || len(raw) == 0 || len(raw) > maxSourceBytes {
		return nil, ErrNotFound
	}

	jpegBytes, err := decodeAndDownscaleJPEG(raw, MaxPhotoDimension)
	if err != nil {
		return nil, fmt.Errorf("process photo %s: %w", hash, err)
	}

	if writeErr := writeFileAtomic(m.cacheDir, fileName, jpegBytes); writeErr != nil {
		// Return rendered bytes even if cache write fails transiently.
		return jpegBytes, nil
	}
	return jpegBytes, nil
}

func (m *Manager) scanDirLockedFree(cleanDir string) ([]protocol.PhotoItem, map[string]sourceRef, error) {
	entries, err := os.ReadDir(cleanDir)
	if err != nil {
		return nil, nil, err
	}

	type cand struct {
		name string
		size int64
		mod  int64
	}
	var cands []cand
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if !isSupportedPhotoExt(entry.Name()) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxSourceBytes {
			continue
		}
		cands = append(cands, cand{
			name: entry.Name(),
			size: info.Size(),
			mod:  info.ModTime().UnixNano(),
		})
	}
	slices.SortFunc(cands, func(a, b cand) int {
		return cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
	if len(cands) > MaxPhotosPerDir {
		cands = cands[:MaxPhotosPerDir]
	}

	items := make([]protocol.PhotoItem, 0, len(cands))
	refs := make(map[string]sourceRef, len(cands))
	for _, c := range cands {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d|%d", cleanDir, c.name, c.size, c.mod)))
		h := hex.EncodeToString(sum[:8])
		items = append(items, protocol.PhotoItem{Hash: h})
		refs[h] = sourceRef{dir: cleanDir, name: c.name}
	}
	return items, refs, nil
}

func decodeAndDownscaleJPEG(raw []byte, maxDim int) ([]byte, error) {
	orient := readJPEGEXIFOrientation(raw)
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	rgba := applyEXIFOrientation(img, orient)
	resized := downscaleBilinear(rgba, maxDim)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, resized, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func downscaleBilinear(src *image.RGBA, maxDim int) *image.RGBA {
	b := src.Bounds()
	sw := b.Dx()
	sh := b.Dy()
	if sw <= 0 || sh <= 0 || (sw <= maxDim && sh <= maxDim) {
		return src
	}

	var dw, dh int
	if sw >= sh {
		dw = maxDim
		dh = max(1, int(math.Round(float64(sh)*float64(maxDim)/float64(sw))))
	} else {
		dh = maxDim
		dw = max(1, int(math.Round(float64(sw)*float64(maxDim)/float64(sh))))
	}

	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	scaleX := float64(sw) / float64(dw)
	scaleY := float64(sh) / float64(dh)

	for y := range dh {
		fy := (float64(y)+0.5)*scaleY - 0.5
		y0 := max(0, int(math.Floor(fy)))
		y1 := min(sh-1, y0+1)
		wy := max(0, fy-float64(y0))
		for x := range dw {
			fx := (float64(x)+0.5)*scaleX - 0.5
			x0 := max(0, int(math.Floor(fx)))
			x1 := min(sw-1, x0+1)
			wx := max(0, fx-float64(x0))

			c00 := src.RGBAAt(b.Min.X+x0, b.Min.Y+y0)
			c10 := src.RGBAAt(b.Min.X+x1, b.Min.Y+y0)
			c01 := src.RGBAAt(b.Min.X+x0, b.Min.Y+y1)
			c11 := src.RGBAAt(b.Min.X+x1, b.Min.Y+y1)

			r := bilerp(c00.R, c10.R, c01.R, c11.R, wx, wy)
			g := bilerp(c00.G, c10.G, c01.G, c11.G, wx, wy)
			bl := bilerp(c00.B, c10.B, c01.B, c11.B, wx, wy)
			dst.SetRGBA(x, y, color.RGBA{R: r, G: g, B: bl, A: 255})
		}
	}
	return dst
}

func bilerp(c00, c10, c01, c11 uint8, wx, wy float64) uint8 {
	top := float64(c00)*(1-wx) + float64(c10)*wx
	bot := float64(c01)*(1-wx) + float64(c11)*wx
	v := math.Round(top*(1-wy) + bot*wy)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func cleanPhotoDir(raw string) (string, error) {
	s := config.StripWrappingQuotes(raw)
	if s == "" {
		return "", ErrInvalidDir
	}
	if strings.HasPrefix(s, "~/") || s == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if s == "~" {
				s = home
			} else {
				s = filepath.Join(home, s[2:])
			}
		}
	}
	clean := filepath.Clean(s)
	if !filepath.IsAbs(clean) {
		return "", ErrInvalidDir
	}
	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return "", ErrInvalidDir
	}
	return clean, nil
}

func dirModTime(dir string) time.Time {
	if info, err := os.Stat(dir); err == nil {
		return info.ModTime()
	}
	return time.Time{}
}

func isSupportedPhotoExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif":
		return true
	default:
		return false
	}
}

func writeFileAtomic(dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, name+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, name)); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
