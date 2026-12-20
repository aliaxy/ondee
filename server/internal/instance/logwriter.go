package instance

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const (
	// DefaultLogFileName is the bounded desktop log file name inside the config directory.
	DefaultLogFileName = "ondee.log"
	// DefaultMaxLogBytes caps the active log file size before single-backup rotation.
	DefaultMaxLogBytes int64 = 1 << 20 // 1 MiB
)

// RotatingFileWriter is a lightweight, zero-goroutine, size-bounded log file writer
// that keeps at most one rotated backup (<name>.1).
type RotatingFileWriter struct {
	mu       sync.Mutex
	dir      string
	name     string
	maxBytes int64
	file     *os.File
	size     int64
}

// NewRotatingFileWriter opens or creates <dir>/<name> with bounded size rotation.
func NewRotatingFileWriter(dir, name string, maxBytes int64) (*RotatingFileWriter, error) {
	if name == "" {
		name = DefaultLogFileName
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxLogBytes
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}

	w := &RotatingFileWriter{
		dir:      dir,
		name:     name,
		maxBytes: maxBytes,
	}
	if err := w.openLocked(os.O_CREATE | os.O_WRONLY | os.O_APPEND); err != nil {
		return nil, err
	}
	return w, nil
}

// Path returns the full filesystem path to the active log file.
func (w *RotatingFileWriter) Path() string {
	return filepath.Join(w.dir, w.name)
}

// Write appends p to the log file, rotating to <name>.1 when the size limit would be exceeded.
func (w *RotatingFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		return 0, os.ErrClosed
	}
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

// Close closes the underlying log file.
func (w *RotatingFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	f := w.file
	w.file = nil
	return f.Close()
}

func (w *RotatingFileWriter) openLocked(flags int) error {
	root, err := os.OpenRoot(w.dir)
	if err != nil {
		return fmt.Errorf("open log dir: %w", err)
	}
	defer root.Close()

	f, err := root.OpenFile(w.name, flags, 0o600)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("stat log file: %w", err)
	}
	w.file = f
	w.size = info.Size()
	return nil
}

func (w *RotatingFileWriter) rotateLocked() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	activePath := filepath.Join(w.dir, w.name)
	backupPath := activePath + ".1"
	_ = os.Remove(backupPath)
	_ = os.Rename(activePath, backupPath)
	return w.openLocked(os.O_CREATE | os.O_WRONLY | os.O_TRUNC)
}
