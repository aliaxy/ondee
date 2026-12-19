// Package platform defines OS-agnostic interfaces for telemetry collection,
// application launching, icon caching, and login autostart, with build-tagged
// implementations per host OS.
package platform

import (
	"context"
	"errors"
	"log/slog"
)

// ErrUnsupported indicates a platform capability is not implemented on the current OS.
var ErrUnsupported = errors.New("unsupported on this platform")

// LaunchMode indicates whether an app launch focused an existing instance or started a new one.
type LaunchMode string

const (
	// LaunchModeFocused means the application was already running and brought to front.
	LaunchModeFocused LaunchMode = "focused"
	// LaunchModeLaunched means a new application instance was started.
	LaunchModeLaunched LaunchMode = "launched"
)

// Snapshot contains one instantaneous sample of host telemetry.
type Snapshot struct {
	CPUPercent   float64
	CPUTempC     *float64
	GPUPercent   *float64
	GPUTempC     *float64
	VRAMUsedGB   *float64
	VRAMTotalGB  *float64
	RAMUsedGB    float64
	RAMTotalGB   float64
	RAMPercent   float64
	NetRxBytesPS float64
	NetTxBytesPS float64
}

// Collector samples host CPU, GPU, RAM, and network metrics without per-tick subprocesses.
type Collector interface {
	Collect(ctx context.Context) (Snapshot, error)
	Reset()
}

// AppInfo describes an installed desktop application discovered by Launcher.ScanApps.
type AppInfo struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Target   string `json:"target"`
	IconHash string `json:"icon,omitempty"`
}

// Launcher scans installed applications, extracts icons, and launches or focuses apps.
type Launcher interface {
	ScanApps(ctx context.Context) ([]AppInfo, error)
	LaunchOrFocus(ctx context.Context, target string) (LaunchMode, error)
	ExtractIcon(ctx context.Context, target string) (string, error)
}

// Autostart manages starting the ondee server automatically at user login.
type Autostart interface {
	Supported() bool
	Enabled() (bool, error)
	SetEnabled(enabled bool) error
}

// LHMConfigurable is optionally implemented by collectors that support live
// updates to the local LibreHardwareMonitor HTTP endpoint URL.
type LHMConfigurable interface {
	SetLHMURL(url string)
}

type platformOptions struct {
	lhmURL string
}

// Option customizes platform provider initialization.
type Option func(*platformOptions)

// WithLHMURL overrides the local LibreHardwareMonitor HTTP endpoint URL on
// platforms that support it (empty uses default, "off"/"disabled" disables it).
func WithLHMURL(url string) Option {
	return func(o *platformOptions) {
		o.lhmURL = url
	}
}

// Provider bundles all OS-specific services for the host.
type Provider struct {
	Collector Collector
	Launcher  Launcher
	Autostart Autostart
	Icons     *IconCache
}

// New initializes the platform provider with an icon cache rooted at iconCacheDir.
func New(iconCacheDir string, logger *slog.Logger, opts ...Option) (*Provider, error) {
	if logger == nil {
		logger = slog.Default()
	}
	var cfg platformOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	icons, err := NewIconCache(iconCacheDir)
	if err != nil {
		return nil, err
	}
	return newPlatform(icons, logger, cfg)
}
