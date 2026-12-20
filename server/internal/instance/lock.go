// Package instance provides per-config-dir single-instance locking,
// loopback liveness probing, and bounded log file rotation.
package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// LockFileName is the per-config-dir lock file name.
	LockFileName = "ondee.lock"

	maxMetadataBytes = 4096
	probeTimeout     = 800 * time.Millisecond
)

// ErrAlreadyRunning reports that another ondee process holds the lock for this config directory.
var ErrAlreadyRunning = errors.New("another ondee instance is already running")

// Metadata stores diagnostic details about the active ondee instance inside ondee.lock.
type Metadata struct {
	PID      int    `json:"pid"`
	AdminURL string `json:"admin_url,omitempty"`
}

// Lock represents an exclusive OS-level lock for a single ondee server instance.
type Lock struct {
	mu   sync.Mutex
	file *os.File
	path string
}

// Acquire takes a non-blocking exclusive lock on <dir>/ondee.lock.
// If another live process holds the lock, ErrAlreadyRunning is returned.
func Acquire(dir string) (*Lock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open config dir: %w", err)
	}
	defer root.Close()

	f, err := root.OpenFile(LockFileName, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	if err := tryLockFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}

	l := &Lock{
		file: f,
		path: filepath.Join(dir, LockFileName),
	}
	_ = l.WriteMetadata("")
	return l, nil
}

// WriteMetadata persists the current PID and active loopback admin URL into the lock file.
func (l *Lock) WriteMetadata(adminURL string) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}

	raw, err := json.Marshal(Metadata{
		PID:      os.Getpid(),
		AdminURL: strings.TrimSpace(adminURL),
	})
	if err != nil {
		return fmt.Errorf("marshal lock metadata: %w", err)
	}
	raw = append(raw, '\n')

	if _, err := l.file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("seek lock file: %w", err)
	}
	if err := l.file.Truncate(0); err != nil {
		return fmt.Errorf("truncate lock file: %w", err)
	}
	if _, err := l.file.Write(raw); err != nil {
		return fmt.Errorf("write lock metadata: %w", err)
	}
	return l.file.Sync()
}

// Close releases the OS lock and closes the lock file handle.
func (l *Lock) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	f := l.file
	l.file = nil
	_ = unlockFile(f)
	return f.Close()
}

// ReadMetadata reads the instance metadata stored inside <dir>/ondee.lock.
func ReadMetadata(dir string) (Metadata, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Metadata{}, err
	}
	defer root.Close()

	f, err := root.Open(LockFileName)
	if err != nil {
		return Metadata{}, err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, maxMetadataBytes))
	if err != nil {
		return Metadata{}, err
	}
	var meta Metadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return Metadata{}, err
	}
	return meta, nil
}

// ProbeRunning checks whether a live ondee server is responding on a loopback adminURL.
func ProbeRunning(ctx context.Context, adminURL string) bool {
	u, err := url.Parse(strings.TrimSpace(adminURL))
	if err != nil || u.Scheme != "http" || u.Host == "" {
		return false
	}
	if !isLoopbackHost(u.Hostname()) {
		return false
	}

	probeURL := strings.TrimRight(u.String(), "/") + "/api/admin/status"
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, probeURL, http.NoBody)
	if err != nil {
		return false
	}
	client := &http.Client{Timeout: probeTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}
	var status struct {
		HostID string `json:"host_id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxMetadataBytes)).Decode(&status); err != nil {
		return false
	}
	return strings.TrimSpace(status.HostID) != ""
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
