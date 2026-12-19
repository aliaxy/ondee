package config

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const reloadDebounce = 150 * time.Millisecond

// Watcher observes config.yaml via OS filesystem events (zero idle polling) and
// invokes onReload whenever the parsed configuration changes.
type Watcher struct {
	dir      string
	logger   *slog.Logger
	onReload func(*Config)

	mu   sync.Mutex
	last Config
}

// NewWatcher creates a hot-reload watcher for config.yaml in dir.
func NewWatcher(dir string, initial *Config, logger *slog.Logger, onReload func(*Config)) *Watcher {
	if logger == nil {
		logger = slog.Default()
	}
	return &Watcher{
		dir:      dir,
		logger:   logger,
		onReload: onReload,
		last:     initial.Clone(),
	}
}

// SetLast records a configuration written programmatically so the watcher skips
// duplicate reload notifications for the same content.
func (w *Watcher) SetLast(cfg *Config) {
	w.mu.Lock()
	w.last = cfg.Clone()
	w.mu.Unlock()
}

// Run watches dir until ctx is canceled.
func (w *Watcher) Run(ctx context.Context) error {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("create fsnotify watcher: %w", err)
	}
	defer fsw.Close()

	if err := fsw.Add(w.dir); err != nil {
		return fmt.Errorf("watch config dir %s: %w", w.dir, err)
	}

	var (
		timer   *time.Timer
		timerCh <-chan time.Time
	)
	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
			timerCh = nil
		}
	}
	defer stopTimer()

	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-fsw.Events:
			if !ok {
				return nil
			}
			if filepath.Base(ev.Name) != ConfigFileName {
				continue
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			if timer == nil {
				timer = time.NewTimer(reloadDebounce)
				timerCh = timer.C
			} else {
				stopTimer()
				timer = time.NewTimer(reloadDebounce)
				timerCh = timer.C
			}
		case err, ok := <-fsw.Errors:
			if !ok {
				return nil
			}
			w.logger.Warn("config watcher error", "err", err)
		case <-timerCh:
			timer = nil
			timerCh = nil
			w.reload()
		}
	}
}

func (w *Watcher) reload() {
	cfg, err := Load(w.dir)
	if err != nil {
		w.logger.Warn("ignored invalid config.yaml reload", "err", err)
		return
	}
	w.mu.Lock()
	unchanged := Equal(&w.last, &cfg)
	if !unchanged {
		w.last = cfg.Clone()
	}
	w.mu.Unlock()

	if !unchanged && w.onReload != nil {
		w.onReload(&cfg)
	}
}
