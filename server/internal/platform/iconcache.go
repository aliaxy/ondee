package platform

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

var (
	// ErrInvalidIconHash indicates a malformed icon hash parameter.
	ErrInvalidIconHash = errors.New("invalid icon hash")
	// ErrInvalidPNG indicates the supplied bytes are not a valid PNG image.
	ErrInvalidPNG = errors.New("invalid png payload")
	// ErrIconNotFound indicates no cached icon exists for the given hash.
	ErrIconNotFound = errors.New("icon not found")

	pngSignature    = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	validIconHashRe = regexp.MustCompile(`^[0-9a-f]{16,64}$`)
)

type sourceMemo struct {
	mtime time.Time
	hash  string
}

// IconCache stores deduplicated 64x64 PNG icons addressed by SHA-256 content hash.
type IconCache struct {
	dir string

	mu   sync.RWMutex
	memo map[string]sourceMemo
}

// NewIconCache creates or opens an on-disk icon cache in dir.
func NewIconCache(dir string) (*IconCache, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create icon cache dir: %w", err)
	}
	return &IconCache{
		dir:  dir,
		memo: make(map[string]sourceMemo),
	}, nil
}

// PutPNG validates data as a PNG, hashes it, writes it once to disk if absent,
// and returns its 16-character lowercase hex hash.
func (c *IconCache) PutPNG(data []byte) (string, error) {
	if !bytes.HasPrefix(data, pngSignature) {
		return "", ErrInvalidPNG
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:8])
	name := hash + ".png"

	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return "", fmt.Errorf("open icon cache dir: %w", err)
	}
	defer root.Close()

	if _, err := root.Stat(name); err == nil {
		return hash, nil
	}

	tmp, err := os.CreateTemp(c.dir, ".icon.*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temp icon: %w", err)
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, filepath.Join(c.dir, name)); err != nil {
		return "", err
	}
	ok = true
	return hash, nil
}

// GetPNG loads the cached PNG bytes for hash.
func (c *IconCache) GetPNG(hash string) ([]byte, error) {
	if !validIconHashRe.MatchString(hash) {
		return nil, ErrInvalidIconHash
	}
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	f, err := root.Open(hash + ".png")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrIconNotFound
		}
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// LookupSource returns a previously extracted hash for sourceKey if mtime matches
// and the cached PNG still exists on disk.
func (c *IconCache) LookupSource(sourceKey string, mtime time.Time) (string, bool) {
	c.mu.RLock()
	m, ok := c.memo[sourceKey]
	c.mu.RUnlock()
	if !ok || !m.mtime.Equal(mtime) {
		return "", false
	}
	if !validIconHashRe.MatchString(m.hash) {
		return "", false
	}
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return "", false
	}
	defer root.Close()
	if _, err := root.Stat(m.hash + ".png"); err != nil {
		return "", false
	}
	return m.hash, true
}

// RememberSource memoizes the content hash produced from sourceKey at mtime.
func (c *IconCache) RememberSource(sourceKey string, mtime time.Time, hash string) {
	c.mu.Lock()
	c.memo[sourceKey] = sourceMemo{mtime: mtime, hash: hash}
	c.mu.Unlock()
}
