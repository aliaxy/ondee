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
	// LaunchModeExecuted means a built-in system control action was executed.
	LaunchModeExecuted LaunchMode = "executed"
)

// DefaultVolumeStep is the default percentage step for volume_up / volume_down.
const DefaultVolumeStep = 5

// AudioState represents the host's default output master audio volume and mute state.
type AudioState struct {
	Volume    int  `json:"volume"`
	Muted     bool `json:"muted"`
	Available bool `json:"available"`
}

// SystemController provides in-process host audio volume control and built-in
// cross-platform system quick actions without per-tick subprocess polling.
type SystemController interface {
	GetAudioState(ctx context.Context) (AudioState, error)
	AdjustVolume(ctx context.Context, delta int) (AudioState, error)
	SetVolume(ctx context.Context, level int) (AudioState, error)
	ToggleMute(ctx context.Context) (AudioState, error)
	ExecuteSystemAction(ctx context.Context, target string) error
}

// DiskVolume summarizes capacity for one mounted fixed disk or volume.
type DiskVolume struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	UsedGB  float64 `json:"used_gb"`
	TotalGB float64 `json:"total_gb"`
	Percent float64 `json:"percent"`
}

// NetInterface summarizes instantaneous throughput for one active physical network adapter.
type NetInterface struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	RxBytesPS float64 `json:"rx_bytes_ps"`
	TxBytesPS float64 `json:"tx_bytes_ps"`
}

// Snapshot contains one instantaneous sample of host telemetry.
type Snapshot struct {
	CPUModel         string         `json:"cpu_model,omitempty"`
	GPUModel         string         `json:"gpu_model,omitempty"`
	CPUCores         int            `json:"cpu_cores,omitempty"`
	Load1            *float64       `json:"load_1,omitempty"`
	OSVersion        string         `json:"os_version,omitempty"`
	KernelVersion    string         `json:"kernel_version,omitempty"`
	Resolution       string         `json:"resolution,omitempty"`
	LocalIP          string         `json:"local_ip,omitempty"`
	CPUPercent       float64        `json:"cpu_percent"`
	CPUTempC         *float64       `json:"cpu_temp_c,omitempty"`
	CPUClockMHz      *float64       `json:"cpu_clock_mhz,omitempty"`
	CPUPowerW        *float64       `json:"cpu_power_w,omitempty"`
	GPUPercent       *float64       `json:"gpu_percent,omitempty"`
	GPUTempC         *float64       `json:"gpu_temp_c,omitempty"`
	GPUClockMHz      *float64       `json:"gpu_clock_mhz,omitempty"`
	GPUPowerW        *float64       `json:"gpu_power_w,omitempty"`
	GPUFanPct        *float64       `json:"gpu_fan_pct,omitempty"`
	FanRPM           *float64       `json:"fan_rpm,omitempty"`
	VRAMUsedGB       *float64       `json:"vram_used_gb,omitempty"`
	VRAMTotalGB      *float64       `json:"vram_total_gb,omitempty"`
	RAMUsedGB        float64        `json:"ram_used_gb"`
	RAMTotalGB       float64        `json:"ram_total_gb"`
	RAMPercent       float64        `json:"ram_percent"`
	SwapUsedGB       *float64       `json:"swap_used_gb,omitempty"`
	SwapTotalGB      *float64       `json:"swap_total_gb,omitempty"`
	SwapPercent      *float64       `json:"swap_percent,omitempty"`
	NetRxBytesPS     float64        `json:"net_rx_bytes_ps"`
	NetTxBytesPS     float64        `json:"net_tx_bytes_ps"`
	NetInterfaces    []NetInterface `json:"net_interfaces,omitempty"`
	PingMs           *float64       `json:"ping_ms,omitempty"`
	PingLossPct      *float64       `json:"ping_loss_pct,omitempty"`
	PingTarget       string         `json:"ping_target,omitempty"`
	DiskReadBytesPS  *float64       `json:"disk_read_bytes_ps,omitempty"`
	DiskWriteBytesPS *float64       `json:"disk_write_bytes_ps,omitempty"`
	DiskUsedGB       *float64       `json:"disk_used_gb,omitempty"`
	DiskTotalGB      *float64       `json:"disk_total_gb,omitempty"`
	DiskPercent      *float64       `json:"disk_percent,omitempty"`
	DiskVolumes      []DiskVolume   `json:"disk_volumes,omitempty"`
	BatteryPct       *float64       `json:"battery_pct,omitempty"`
	BatteryCharging  *bool          `json:"battery_charging,omitempty"`
	UptimeSec        *uint64        `json:"uptime_sec,omitempty"`
}

// SensorSourceStatus describes the active telemetry backend for one hardware domain.
type SensorSourceStatus struct {
	Key       string `json:"key"`
	Source    string `json:"source"`
	Available bool   `json:"available"`
	Detail    string `json:"detail,omitempty"`
}

// DiagnosticsProvider is optionally implemented by collectors to report active sensor backends.
type DiagnosticsProvider interface {
	Diagnostics() []SensorSourceStatus
}

// Collector samples host CPU, GPU, RAM, and network metrics without per-tick subprocesses.
type Collector interface {
	Collect(ctx context.Context) (Snapshot, error)
	Reset()
}

// BatterySampler is optionally implemented by collectors to read host battery status
// without running full CPU/GPU/RAM/disk/network telemetry sampling.
type BatterySampler interface {
	ReadBattery() (pct float64, charging, ok bool)
}

// AppInfo describes an installed desktop application discovered by Launcher.ScanApps.
type AppInfo struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Target   string `json:"target"`
	IconHash string `json:"icon,omitempty"`
}

// Launcher scans installed applications, extracts icons, and launches or focuses apps
// as well as user-configured URL, folder, and command actions.
type Launcher interface {
	ScanApps(ctx context.Context) ([]AppInfo, error)
	LaunchOrFocus(ctx context.Context, target string) (LaunchMode, error)
	LaunchAction(ctx context.Context, kind, target string) (LaunchMode, error)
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
	System    SystemController
	Media     MediaController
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
