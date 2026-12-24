// Package config manages human-editable config.yaml, machine-managed state.json,
// and event-driven hot reload with zero idle polling.
package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	// ConfigFileName is the human-editable configuration file name.
	ConfigFileName = "config.yaml"
	// StateFileName is the machine-managed runtime state file name.
	StateFileName = "state.json"

	// DefaultAdminAddr is the default loopback-only admin UI & Push API address.
	DefaultAdminAddr = "127.0.0.1:9090"
	// DefaultTLSAddr is the default client HTTPS/WSS listen address.
	DefaultTLSAddr = "0.0.0.0:9091"
	// DefaultUDPPort is the default passive UDP discovery port.
	DefaultUDPPort = 9092
	// DefaultIntervalMS is the default telemetry refresh interval in milliseconds.
	DefaultIntervalMS = 1000
	// DefaultPingTarget is the default TCP latency probe target (DNS TCP port, no root ICMP required).
	DefaultPingTarget = "223.5.5.5:53"

	minIntervalMS = 250
	maxIntervalMS = 10000

	minWeatherIntervalMin = 15
	maxWeatherIntervalMin = 60
	minNightBrightness    = 1
	maxNightBrightness    = 100
)

// Weather unit and polling interval defaults.
const (
	WeatherUnitC              = "c"
	WeatherUnitF              = "f"
	DefaultWeatherIntervalMin = 20
)

// Standby clock style and night schedule defaults.
const (
	StandbyStyleMinimal    = "minimal"
	StandbyStyleFlip       = "flip"
	StandbyStyleInfo       = "info"
	NightModeDim           = "dim"
	NightModeSleep         = "sleep"
	DefaultNightStart      = "23:00"
	DefaultNightEnd        = "07:00"
	DefaultNightBrightness = 5
)

// Built-in Liquid Glass theme presets (French meteorological & light lexicon).
const (
	ThemeLueur      = "lueur"       // Default dark: quiet moonlight blue-slate
	ThemeAube       = "aube"        // Bright light: morning mist white glass
	ThemeBruine     = "bruine"      // Crisp light: after-rain pale cyan glass
	ThemeCrepuscule = "crepuscule"  // Warm dark: evening drizzle charcoal + amber glow
	ThemeHeureBleue = "heure_bleue" // Indigo dark: blue-hour dusk + starlight violet rim
	ThemeSerein     = "serein"      // AMOLED pure black: clear-sky night rain, low glare
)

// AllThemeIDs returns all 6 built-in Liquid Glass theme IDs in canonical display order.
func AllThemeIDs() []string {
	return []string{
		ThemeLueur,
		ThemeAube,
		ThemeBruine,
		ThemeCrepuscule,
		ThemeHeureBleue,
		ThemeSerein,
	}
}

// NormalizeTheme maps empty values and legacy v0.6/draft theme names to canonical v0.7 theme IDs.
// Unrecognized non-empty values are returned lowercased so Validate() can reject them explicitly.
func NormalizeTheme(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "dark", "system", "moonlight", ThemeLueur:
		return ThemeLueur
	case "light", "dawn", ThemeAube:
		return ThemeAube
	case "after_rain", ThemeBruine:
		return ThemeBruine
	case "dusk_rain", ThemeCrepuscule:
		return ThemeCrepuscule
	case "blue_hour", "starlight", ThemeHeureBleue:
		return ThemeHeureBleue
	case "ink_rain", ThemeSerein:
		return ThemeSerein
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// IsValidTheme reports whether theme is one of the 6 canonical Liquid Glass presets.
func IsValidTheme(theme string) bool {
	switch theme {
	case ThemeLueur, ThemeAube, ThemeBruine, ThemeCrepuscule, ThemeHeureBleue, ThemeSerein:
		return true
	default:
		return false
	}
}

// Action kinds supported by desktop launchers.
const (
	ActionKindApp     = "app"
	ActionKindURL     = "url"
	ActionKindFolder  = "folder"
	ActionKindCommand = "command"
	ActionKindSystem  = "system"
	ActionKindHotkey  = "hotkey"
)

// Monitor metric identifiers supported in MonitorSlot.Metric.
const (
	MetricEmpty      = ""
	MetricCPU        = "cpu"
	MetricGPU        = "gpu"
	MetricRAM        = "ram"
	MetricStorageRAM = "storage_ram"
	MetricNet        = "net"
	MetricDisk       = "disk"
	MetricBattery    = "battery"
	MetricUptime     = "uptime"
	MetricDiskIO     = "disk_io"    // legacy alias normalized to disk + fields:["io"]
	MetricDiskSpace  = "disk_space" // legacy alias normalized to disk + fields:["space"]
	MetricPing       = "ping"       // legacy alias normalized to net + fields:["ping"]
	MetricPowerFan   = "power_fan"  // legacy compatibility
	MetricTemps      = "temps"      // legacy compatibility
)

// Monitor card visual styles supported in MonitorSlot.Style.
const (
	SlotStyleSparkline  = "sparkline"
	SlotStyleRing       = "ring"
	SlotStyleMetric     = "metric"
	SlotStyleStatPair   = "stat_pair"
	SlotStyleStorageRAM = "storage_ram"
)

// LauncherGridConfig configures the panel launcher grid dimensions (cols x rows).
type LauncherGridConfig struct {
	Cols int `yaml:"cols,omitempty" json:"cols,omitempty"`
	Rows int `yaml:"rows,omitempty" json:"rows,omitempty"`
}

// Monitor page layout templates.
const (
	TemplateGrid2x2   = "grid_2x2"
	TemplateGrid3x2   = "grid_3x2"
	TemplateHeroLeft2 = "hero_left_2"
	TemplateHeroLeft3 = "hero_left_3"
	TemplateWide2x1   = "wide_2x1"
)

// ErrInvalidConfig indicates a configuration validation failure.
var ErrInvalidConfig = errors.New("invalid configuration")

// Threshold defines warn and crit percentages for a metric widget.
type Threshold struct {
	Warn float64 `yaml:"warn" json:"warn"`
	Crit float64 `yaml:"crit" json:"crit"`
}

// Thresholds groups metric alert levels.
type Thresholds struct {
	CPU Threshold `yaml:"cpu" json:"cpu"`
	GPU Threshold `yaml:"gpu" json:"gpu"`
	RAM Threshold `yaml:"ram" json:"ram"`
}

// Action configures an application, URL, folder, command, system control, or hotkey macro button.
type Action struct {
	ID     string       `yaml:"id" json:"id"`
	Kind   string       `yaml:"kind,omitempty" json:"kind,omitempty"`
	Label  string       `yaml:"label" json:"label"`
	Target string       `yaml:"target" json:"target"`
	Steps  []HotkeyStep `yaml:"steps,omitempty" json:"steps,omitempty"`
	Icon   string       `yaml:"icon,omitempty" json:"icon,omitempty"`
	Color  string       `yaml:"color,omitempty" json:"color,omitempty"`
}

// MonitorSlot configures one cell inside a MonitorPage template.
type MonitorSlot struct {
	Metric string   `yaml:"metric" json:"metric"`
	Style  string   `yaml:"style,omitempty" json:"style,omitempty"`
	Label  string   `yaml:"label,omitempty" json:"label,omitempty"`
	Fields []string `yaml:"fields" json:"fields"`
	Unit   string   `yaml:"unit,omitempty" json:"unit,omitempty"`
	Color  string   `yaml:"color,omitempty" json:"color,omitempty"`
	Target string   `yaml:"target,omitempty" json:"target,omitempty"`
}

// MonitorPage defines one template-based telemetry page on connected panels.
type MonitorPage struct {
	ID       string        `yaml:"id" json:"id"`
	Title    string        `yaml:"title,omitempty" json:"title,omitempty"`
	Template string        `yaml:"template" json:"template"`
	Slots    []MonitorSlot `yaml:"slots" json:"slots"`
}

// MonitorConfig holds user-configured monitor pages and templates.
type MonitorConfig struct {
	Pages []MonitorPage `yaml:"pages,omitempty" json:"pages,omitempty"`
}

// UIConfig stores Web Console and synced/decoupled panel display preferences.
type UIConfig struct {
	Lang       string `yaml:"lang,omitempty" json:"lang,omitempty"`
	Theme      string `yaml:"theme,omitempty" json:"theme,omitempty"`
	PanelTheme string `yaml:"panel_theme,omitempty" json:"panel_theme,omitempty"`
}

// EffectivePanelTheme returns the resolved panel theme ID (syncing with ui.theme when panel_theme is empty).
func (u *UIConfig) EffectivePanelTheme() string {
	if u == nil {
		return ThemeLueur
	}
	if strings.TrimSpace(u.PanelTheme) != "" {
		return NormalizeTheme(u.PanelTheme)
	}
	return NormalizeTheme(u.Theme)
}

// MediaConfig configures optional media card integrations such as on-demand synced lyrics.
type MediaConfig struct {
	LyricsEnabled *bool `yaml:"lyrics_enabled,omitempty" json:"lyrics_enabled,omitempty"`
}

// LyricsEnabledValue reports whether on-demand synced lyrics lookup is enabled (default true).
func (m *MediaConfig) LyricsEnabledValue() bool {
	if m == nil || m.LyricsEnabled == nil {
		return true
	}
	return *m.LyricsEnabled
}

// WeatherConfig configures the optional keyless Open-Meteo weather fetcher.
// When Enabled is false, zero goroutines and zero network requests are made.
type WeatherConfig struct {
	Enabled     bool    `yaml:"enabled" json:"enabled"`
	City        string  `yaml:"city,omitempty" json:"city,omitempty"`
	Lat         float64 `yaml:"lat,omitempty" json:"lat,omitempty"`
	Lon         float64 `yaml:"lon,omitempty" json:"lon,omitempty"`
	Unit        string  `yaml:"unit,omitempty" json:"unit,omitempty"`
	IntervalMin int     `yaml:"interval_min,omitempty" json:"interval_min,omitempty"`
}

// NightScheduleConfig configures scheduled night-time dimming, auto-sleep, and optional night theme on panels.
// Brightness uses *int so omitted JSON/YAML defaults to 5 while explicit 0 fails validation.
type NightScheduleConfig struct {
	Enabled    bool   `yaml:"enabled" json:"enabled"`
	Start      string `yaml:"start,omitempty" json:"start,omitempty"`
	End        string `yaml:"end,omitempty" json:"end,omitempty"`
	Mode       string `yaml:"mode,omitempty" json:"mode,omitempty"`
	Brightness *int   `yaml:"brightness,omitempty" json:"brightness,omitempty"`
	Theme      string `yaml:"theme,omitempty" json:"theme,omitempty"`
}

// BrightnessValue returns the configured brightness percentage (1..100) or DefaultNightBrightness.
func (n *NightScheduleConfig) BrightnessValue() int {
	if n == nil || n.Brightness == nil {
		return DefaultNightBrightness
	}
	return *n.Brightness
}

// StandbyConfig configures synced fullscreen standby clock style and night schedule rules.
type StandbyConfig struct {
	Style string              `yaml:"style,omitempty" json:"style,omitempty"`
	Night NightScheduleConfig `yaml:"night,omitempty" json:"night"`
}

// WindowsConfig holds optional Windows-specific telemetry settings.
type WindowsConfig struct {
	LHMURL string `yaml:"lhm_url,omitempty" json:"lhm_url,omitempty"`
}

// Config is the user-editable server configuration persisted in config.yaml.
type Config struct {
	HostName           string             `yaml:"host_name" json:"host_name"`
	AdminAddr          string             `yaml:"admin_addr" json:"admin_addr"`
	TLSAddr            string             `yaml:"tls_addr" json:"tls_addr"`
	UDPPort            int                `yaml:"udp_port" json:"udp_port"`
	IntervalMS         int                `yaml:"interval_ms" json:"interval_ms"`
	PingTarget         string             `yaml:"ping_target,omitempty" json:"ping_target,omitempty"`
	Thresholds         Thresholds         `yaml:"thresholds" json:"thresholds"`
	Pages              []CanvasPage       `yaml:"pages" json:"pages"`
	Home               HomeConfig         `yaml:"home,omitempty" json:"home,omitzero"`
	Monitor            MonitorConfig      `yaml:"monitor,omitempty" json:"monitor,omitzero"`
	Launcher           LauncherGridConfig `yaml:"launcher,omitempty" json:"launcher,omitzero"`
	Actions            []Action           `yaml:"actions" json:"actions"`
	Weather            WeatherConfig      `yaml:"weather,omitempty" json:"weather"`
	Standby            StandbyConfig      `yaml:"standby,omitempty" json:"standby"`
	Media              MediaConfig        `yaml:"media,omitempty" json:"media,omitzero"`
	UI                 UIConfig           `yaml:"ui,omitempty" json:"ui"`
	Windows            WindowsConfig      `yaml:"windows,omitempty" json:"windows,omitzero"`
	MigratedFromLegacy bool               `yaml:"-" json:"-"`
}

// TemplateSlotCount returns the fixed slot capacity for a monitor template, or 0 if invalid.
func TemplateSlotCount(tmpl string) int {
	switch tmpl {
	case TemplateGrid2x2, TemplateHeroLeft3:
		return 4
	case TemplateGrid3x2:
		return 6
	case TemplateHeroLeft2:
		return 3
	case TemplateWide2x1:
		return 2
	default:
		return 0
	}
}

// DefaultMonitorConfig returns the built-in single-page 2x2 overview with the
// composite storage_ram capacity card in the bottom-left slot for fresh installs.
func DefaultMonitorConfig() MonitorConfig {
	return MonitorConfig{
		Pages: []MonitorPage{
			{
				ID:       "overview",
				Title:    "Overview",
				Template: TemplateGrid2x2,
				Slots: []MonitorSlot{
					{Metric: MetricCPU, Style: SlotStyleSparkline, Fields: []string{"temp", "clock", "power"}},
					{Metric: MetricGPU, Style: SlotStyleSparkline, Fields: []string{"temp", "vram", "power"}},
					{Metric: MetricStorageRAM, Style: SlotStyleStorageRAM, Fields: []string{"uptime", "vram", "disks"}},
					{Metric: MetricNet, Style: SlotStyleSparkline, Fields: []string{"ping"}, Unit: "bytes"},
				},
			},
		},
	}
}

// DefaultWeatherConfig returns the disabled zero-cost weather defaults.
func DefaultWeatherConfig() WeatherConfig {
	return WeatherConfig{
		Enabled:     false,
		Unit:        WeatherUnitC,
		IntervalMin: DefaultWeatherIntervalMin,
	}
}

// DefaultStandbyConfig returns the default minimal standby style and disabled night schedule.
func DefaultStandbyConfig() StandbyConfig {
	b := DefaultNightBrightness
	return StandbyConfig{
		Style: StandbyStyleMinimal,
		Night: NightScheduleConfig{
			Enabled:    false,
			Start:      DefaultNightStart,
			End:        DefaultNightEnd,
			Mode:       NightModeDim,
			Brightness: &b,
		},
	}
}

// Default returns a Config populated with safe defaults.
func Default() Config {
	hostName, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostName) == "" {
		hostName = "ondee-host"
	}
	return Config{
		HostName:   hostName,
		AdminAddr:  DefaultAdminAddr,
		TLSAddr:    DefaultTLSAddr,
		UDPPort:    DefaultUDPPort,
		IntervalMS: DefaultIntervalMS,
		PingTarget: DefaultPingTarget,
		Thresholds: Thresholds{
			CPU: Threshold{Warn: 75, Crit: 90},
			GPU: Threshold{Warn: 75, Crit: 90},
			RAM: Threshold{Warn: 90, Crit: 95},
		},
		Pages:   DefaultCanvasPages(),
		Actions: []Action{},
		Weather: DefaultWeatherConfig(),
		Standby: DefaultStandbyConfig(),
		UI: UIConfig{
			Lang:  "zh",
			Theme: ThemeLueur,
		},
	}
}

// ResolveDir resolves the configuration directory from flag override, environment
// variable ONDEE_CONFIG_DIR, or os.UserConfigDir()/ondee.
func ResolveDir(flagDir string) (string, error) {
	if dir := strings.TrimSpace(flagDir); dir != "" {
		return filepath.Abs(dir)
	}
	if dir := strings.TrimSpace(os.Getenv("ONDEE_CONFIG_DIR")); dir != "" {
		return filepath.Abs(dir)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "ondee"), nil
}

// Normalize fills omitted optional fields with defaults and guarantees a non-nil Actions slice.
func (c *Config) Normalize() {
	def := Default()
	if strings.TrimSpace(c.HostName) == "" {
		c.HostName = def.HostName
	}
	if strings.TrimSpace(c.AdminAddr) == "" {
		c.AdminAddr = def.AdminAddr
	}
	if strings.TrimSpace(c.TLSAddr) == "" {
		c.TLSAddr = def.TLSAddr
	}
	if c.UDPPort == 0 {
		c.UDPPort = def.UDPPort
	}
	if c.IntervalMS == 0 {
		c.IntervalMS = def.IntervalMS
	}
	if c.Thresholds.CPU == (Threshold{}) {
		c.Thresholds.CPU = def.Thresholds.CPU
	}
	if c.Thresholds.GPU == (Threshold{}) {
		c.Thresholds.GPU = def.Thresholds.GPU
	}
	if c.Thresholds.RAM == (Threshold{}) {
		c.Thresholds.RAM = def.Thresholds.RAM
	}
	if c.Actions == nil {
		c.Actions = []Action{}
	}
	for i := range c.Actions {
		c.Actions[i].ID = strings.TrimSpace(c.Actions[i].ID)
		c.Actions[i].Kind = strings.TrimSpace(c.Actions[i].Kind)
		c.Actions[i].Label = strings.TrimSpace(c.Actions[i].Label)
		c.Actions[i].Icon = strings.TrimSpace(c.Actions[i].Icon)
		c.Actions[i].Color = strings.TrimSpace(c.Actions[i].Color)
		if c.Actions[i].Kind == "" {
			c.Actions[i].Kind = ActionKindApp
		}
		switch c.Actions[i].Kind {
		case ActionKindApp, ActionKindFolder:
			c.Actions[i].Target = StripWrappingQuotes(c.Actions[i].Target)
		case ActionKindSystem:
			c.Actions[i].Target = strings.TrimSpace(c.Actions[i].Target)
			if preset, ok := LookupSystemActionPreset(c.Actions[i].Target); ok {
				if c.Actions[i].Icon == "" {
					c.Actions[i].Icon = preset.Icon
				}
				if c.Actions[i].Color == "" {
					c.Actions[i].Color = preset.Color
				}
				if c.Actions[i].Label == "" {
					c.Actions[i].Label = preset.Label
				}
			}
		case ActionKindHotkey:
			c.Actions[i].Steps, c.Actions[i].Target = NormalizeHotkeySteps(c.Actions[i].Steps, c.Actions[i].Target)
		default:
			c.Actions[i].Target = strings.TrimSpace(c.Actions[i].Target)
			c.Actions[i].Steps = nil
		}
	}
	if c.Pages == nil {
		if c.hasLegacyLayout() {
			c.normalizeLegacyLayout()
			c.Pages = MigrateLegacyToPages(c)
			c.MigratedFromLegacy = true
		} else {
			c.Pages = DefaultCanvasPages()
		}
	}
	normalizeCanvasPages(c.Pages)
	if strings.TrimSpace(c.PingTarget) == "" {
		c.PingTarget = DefaultPingTarget
	} else {
		c.PingTarget = strings.TrimSpace(c.PingTarget)
	}
	normalizeWeatherConfig(&c.Weather)
	normalizeStandbyConfig(&c.Standby)
	if strings.TrimSpace(c.UI.Lang) == "" {
		c.UI.Lang = def.UI.Lang
	}
	c.UI.Theme = NormalizeTheme(c.UI.Theme)
	if strings.TrimSpace(c.UI.PanelTheme) != "" {
		c.UI.PanelTheme = NormalizeTheme(c.UI.PanelTheme)
	} else {
		c.UI.PanelTheme = ""
	}
}

// StripWrappingQuotes trims whitespace and removes matching surrounding single
// or double quotes (common when pasting Windows Explorer "Copy as path" strings).
func StripWrappingQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// Validate checks security and structural invariants of Config.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.HostName) == "" {
		return fmt.Errorf("%w: host_name must not be empty", ErrInvalidConfig)
	}
	if err := validateLoopbackAddr(c.AdminAddr); err != nil {
		return fmt.Errorf("%w: admin_addr: %w", ErrInvalidConfig, err)
	}
	if _, _, err := net.SplitHostPort(c.TLSAddr); err != nil {
		return fmt.Errorf("%w: tls_addr %q: %w", ErrInvalidConfig, c.TLSAddr, err)
	}
	if c.UDPPort < 0 || c.UDPPort > 65535 {
		return fmt.Errorf("%w: udp_port %d out of range", ErrInvalidConfig, c.UDPPort)
	}
	if c.IntervalMS < minIntervalMS || c.IntervalMS > maxIntervalMS {
		return fmt.Errorf("%w: interval_ms must be between %d and %d", ErrInvalidConfig, minIntervalMS, maxIntervalMS)
	}
	if err := validateThreshold("cpu", c.Thresholds.CPU); err != nil {
		return err
	}
	if err := validateThreshold("gpu", c.Thresholds.GPU); err != nil {
		return err
	}
	if err := validateThreshold("ram", c.Thresholds.RAM); err != nil {
		return err
	}
	if err := validateLHMURL(c.Windows.LHMURL); err != nil {
		return fmt.Errorf("%w: windows.lhm_url: %w", ErrInvalidConfig, err)
	}
	if err := validateCanvasPages(c.Pages); err != nil {
		return err
	}
	if err := validateWeatherConfig(&c.Weather); err != nil {
		return err
	}
	if err := validateStandbyConfig(&c.Standby); err != nil {
		return err
	}
	if err := validateUIConfig(&c.UI); err != nil {
		return err
	}
	seenIDs := make(map[string]struct{}, len(c.Actions))
	for i := range c.Actions {
		a := &c.Actions[i]
		if strings.TrimSpace(a.ID) == "" {
			return fmt.Errorf("%w: action[%d] missing id", ErrInvalidConfig, i)
		}
		if _, dup := seenIDs[a.ID]; dup {
			return fmt.Errorf("%w: duplicate action id %q", ErrInvalidConfig, a.ID)
		}
		seenIDs[a.ID] = struct{}{}
		if !isValidActionKind(a.Kind) {
			return fmt.Errorf("%w: action %q has invalid kind %q", ErrInvalidConfig, a.ID, a.Kind)
		}
		if strings.TrimSpace(a.Label) == "" {
			return fmt.Errorf("%w: action %q missing label", ErrInvalidConfig, a.ID)
		}
		if a.Kind == ActionKindHotkey {
			if err := ValidateHotkeySteps(a.Steps); err != nil {
				return fmt.Errorf("%w: action %q: %w", ErrInvalidConfig, a.ID, err)
			}
			continue
		}
		if strings.TrimSpace(a.Target) == "" {
			return fmt.Errorf("%w: action %q missing target", ErrInvalidConfig, a.ID)
		}
		if a.Kind == ActionKindSystem && !IsValidSystemTarget(a.Target) {
			return fmt.Errorf("%w: action %q has unknown system target %q", ErrInvalidConfig, a.ID, a.Target)
		}
	}
	return nil
}

// Clone returns a deep copy of Config.
func (c *Config) Clone() Config {
	out := *c
	out.Pages = cloneCanvasPages(c.Pages)
	out.Home = cloneHomeConfig(&c.Home)
	if c.Standby.Night.Brightness != nil {
		v := *c.Standby.Night.Brightness
		out.Standby.Night.Brightness = &v
	}
	if c.Media.LyricsEnabled != nil {
		v := *c.Media.LyricsEnabled
		out.Media.LyricsEnabled = &v
	}
	out.Actions = make([]Action, len(c.Actions))
	for i := range c.Actions {
		a := c.Actions[i]
		a.Steps = slices.Clone(a.Steps)
		out.Actions[i] = a
	}
	if len(c.Monitor.Pages) > 0 {
		out.Monitor.Pages = make([]MonitorPage, len(c.Monitor.Pages))
		for i := range c.Monitor.Pages {
			p := c.Monitor.Pages[i]
			p.Slots = make([]MonitorSlot, len(c.Monitor.Pages[i].Slots))
			for j := range c.Monitor.Pages[i].Slots {
				sl := c.Monitor.Pages[i].Slots[j]
				sl.Fields = slices.Clone(sl.Fields)
				p.Slots[j] = sl
			}
			out.Monitor.Pages[i] = p
		}
	} else {
		out.Monitor.Pages = nil
	}
	return out
}

// Equal reports whether two Config values are structurally identical.
func Equal(a, b *Config) bool {
	return reflect.DeepEqual(a, b)
}

// LoadOrCreate reads config.yaml inside dir, creating it with defaults if missing.
func LoadOrCreate(dir string) (Config, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Config{}, fmt.Errorf("create config dir: %w", err)
	}
	cfg, err := Load(dir)
	if errors.Is(err, os.ErrNotExist) {
		cfg = Default()
		if saveErr := SaveAtomic(dir, &cfg); saveErr != nil {
			return Config{}, saveErr
		}
		return cfg, nil
	}
	return cfg, err
}

// Load reads and validates config.yaml from dir.
func Load(dir string) (Config, error) {
	data, err := readFileInDir(dir, ConfigFileName)
	if err != nil {
		return Config{}, err
	}
	cfg := Default()
	cfg.Pages = nil
	cfg.Home = HomeConfig{}
	cfg.Monitor = MonitorConfig{}
	cfg.Launcher = LauncherGridConfig{}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", ConfigFileName, err)
	}
	if !yamlHasTopLevelKey(data, "pages") && cfg.Pages == nil {
		if yamlHasTopLevelKey(data, "home") || yamlHasTopLevelKey(data, "monitor") ||
			yamlHasTopLevelKey(data, "launcher") || len(cfg.Actions) > 0 {
			cfg.normalizeLegacyLayout()
			cfg.Pages = MigrateLegacyToPages(&cfg)
			cfg.MigratedFromLegacy = true
		} else {
			cfg.Pages = DefaultCanvasPages()
		}
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// SaveAtomic validates and atomically persists config.yaml inside dir.
// If an existing config.yaml on disk uses the legacy format (no top-level pages key),
// it is backed up verbatim to config.yaml.bak before writing the unified v0.5.0 schema.
func SaveAtomic(dir string, cfg *Config) error {
	cp := cfg.Clone()
	cp.Normalize()
	if err := cp.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	if existing, err := readFileInDir(dir, ConfigFileName); err == nil && !yamlHasTopLevelKey(existing, "pages") {
		if bakErr := writeFileAtomic(dir, ConfigBackupFileName, existing, 0o600); bakErr != nil {
			return fmt.Errorf("backup legacy %s: %w", ConfigFileName, bakErr)
		}
	}
	cp.Home = HomeConfig{}
	cp.Monitor = MonitorConfig{}
	cp.Launcher = LauncherGridConfig{}
	cp.MigratedFromLegacy = false
	data, err := yaml.Marshal(&cp)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", ConfigFileName, err)
	}
	header := "# ondee server configuration (hot-reloaded on save)\n"
	return writeFileAtomic(dir, ConfigFileName, append([]byte(header), data...), 0o600)
}

func (c *Config) hasLegacyLayout() bool {
	return c.Home.Enabled != nil || len(c.Home.Cards) > 0 || len(c.Monitor.Pages) > 0 ||
		c.Launcher.Cols > 0 || c.Launcher.Rows > 0
}

func (c *Config) normalizeLegacyLayout() {
	normalizeHomeConfig(&c.Home)
	if len(c.Monitor.Pages) == 0 {
		c.Monitor = DefaultMonitorConfig()
	} else {
		for i := range c.Monitor.Pages {
			p := &c.Monitor.Pages[i]
			if strings.TrimSpace(p.ID) == "" {
				p.ID = fmt.Sprintf("page-%d", i+1)
			}
			if strings.TrimSpace(p.Template) == "" {
				p.Template = TemplateGrid2x2
			}
			if capSlots := TemplateSlotCount(p.Template); capSlots > 0 {
				if len(p.Slots) < capSlots {
					padded := make([]MonitorSlot, capSlots)
					copy(padded, p.Slots)
					p.Slots = padded
				} else if len(p.Slots) > capSlots {
					p.Slots = slices.Clone(p.Slots[:capSlots])
				}
			}
			for j := range p.Slots {
				normalizeMonitorSlot(&p.Slots[j])
			}
		}
	}
	if c.Launcher.Cols == 0 && c.Launcher.Rows == 0 {
		c.Launcher = LauncherGridConfig{Cols: 4, Rows: 2}
	}
}

// NewUUIDv4 generates a random RFC 4122 version 4 UUID using crypto/rand.
func NewUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func validateLoopbackAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	return validateLoopbackHost(host)
}

func validateLoopbackHost(host string) error {
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("host %q must be loopback (127.0.0.1, ::1, or localhost)", host)
	}
	return nil
}

func validateLHMURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "off") || strings.EqualFold(trimmed, "disabled") {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("scheme %q must be http or https", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("missing host")
	}
	return validateLoopbackHost(u.Hostname())
}

func validateThreshold(name string, t Threshold) error {
	if t.Warn <= 0 || t.Warn > 100 || t.Crit <= 0 || t.Crit > 100 || t.Warn >= t.Crit {
		return fmt.Errorf("%w: %s thresholds must satisfy 0 < warn < crit <= 100", ErrInvalidConfig, name)
	}
	return nil
}

func isValidActionKind(kind string) bool {
	switch strings.TrimSpace(kind) {
	case "", ActionKindApp, ActionKindURL, ActionKindFolder, ActionKindCommand, ActionKindSystem, ActionKindHotkey:
		return true
	default:
		return false
	}
}

func isValidMetricKey(metric string) bool {
	switch metric {
	case MetricEmpty, MetricCPU, MetricGPU, MetricRAM, MetricStorageRAM, MetricNet, MetricPing, MetricDisk, MetricBattery, MetricUptime,
		MetricDiskIO, MetricDiskSpace, MetricPowerFan, MetricTemps:
		return true
	default:
		return false
	}
}

func normalizeMonitorSlot(sl *MonitorSlot) {
	sl.Metric = strings.TrimSpace(sl.Metric)
	sl.Label = strings.TrimSpace(sl.Label)
	sl.Unit = strings.TrimSpace(sl.Unit)
	sl.Color = strings.TrimSpace(sl.Color)
	sl.Target = strings.TrimSpace(sl.Target)

	// Migrate legacy disk_io / disk_space / ping slots into unified cards.
	switch sl.Metric {
	case MetricDiskIO:
		sl.Metric = MetricDisk
		if len(sl.Fields) == 0 {
			sl.Fields = []string{"io"}
		}
	case MetricDiskSpace:
		sl.Metric = MetricDisk
		if len(sl.Fields) == 0 {
			sl.Fields = []string{"space"}
		}
	case MetricPing:
		sl.Metric = MetricNet
		sl.Fields = []string{"ping"}
	}

	sl.Style = normalizeSlotStyle(sl.Metric, sl.Style, sl.Fields)
	if sl.Metric == MetricEmpty {
		sl.Fields = nil
		sl.Unit = ""
		sl.Color = ""
		return
	}
	if sl.Fields == nil {
		sl.Fields = defaultSlotFields(sl.Metric)
	}
	if sl.Unit == "" {
		sl.Unit = defaultSlotUnit(sl.Metric)
	}
}

func defaultSlotFields(metric string) []string {
	switch metric {
	case MetricCPU:
		return []string{"temp", "clock", "power", "load"}
	case MetricGPU:
		return []string{"temp", "vram", "power"}
	case MetricRAM:
		return []string{"used_total"}
	case MetricStorageRAM:
		return []string{"uptime", "vram", "disks"}
	case MetricNet:
		return []string{"ping"}
	case MetricDisk:
		return []string{"space", "io"}
	case MetricBattery:
		return []string{"status"}
	default:
		return []string{}
	}
}

func defaultSlotUnit(metric string) string {
	switch metric {
	case MetricRAM:
		return "gb"
	case MetricNet:
		return "bytes"
	default:
		return ""
	}
}

func normalizeSlotStyle(metric, style string, fields []string) string {
	if metric == MetricEmpty {
		return ""
	}
	s := strings.TrimSpace(style)
	switch metric {
	case MetricPowerFan, MetricTemps:
		return SlotStyleStatPair
	case MetricUptime:
		return SlotStyleMetric
	case MetricStorageRAM:
		return SlotStyleStorageRAM
	case MetricNet:
		if s == SlotStyleStatPair {
			return SlotStyleStatPair
		}
		return SlotStyleSparkline
	case MetricDisk:
		if len(fields) == 1 && fields[0] == "io" {
			if s == SlotStyleStatPair {
				return SlotStyleStatPair
			}
			return SlotStyleSparkline
		}
		if s == SlotStyleMetric || s == SlotStyleRing || s == SlotStyleStatPair {
			return s
		}
		return SlotStyleSparkline
	default:
		if s == SlotStyleMetric || s == SlotStyleRing {
			return s
		}
		return SlotStyleSparkline
	}
}

func validateUIConfig(u *UIConfig) error {
	switch u.Lang {
	case "", "zh", "en":
	default:
		return fmt.Errorf("%w: ui.lang must be zh or en", ErrInvalidConfig)
	}
	if u.Theme != "" && !IsValidTheme(u.Theme) {
		return fmt.Errorf("%w: ui.theme %q is not a supported theme preset", ErrInvalidConfig, u.Theme)
	}
	if u.PanelTheme != "" && !IsValidTheme(u.PanelTheme) {
		return fmt.Errorf("%w: ui.panel_theme %q is not a supported theme preset", ErrInvalidConfig, u.PanelTheme)
	}
	return nil
}

func normalizeWeatherConfig(w *WeatherConfig) {
	w.City = strings.TrimSpace(w.City)
	w.Unit = strings.ToLower(strings.TrimSpace(w.Unit))
	if w.Unit == "" {
		w.Unit = WeatherUnitC
	}
	if w.IntervalMin == 0 {
		w.IntervalMin = DefaultWeatherIntervalMin
	}
}

func validateWeatherConfig(w *WeatherConfig) error {
	switch w.Unit {
	case WeatherUnitC, WeatherUnitF:
	default:
		return fmt.Errorf("%w: weather.unit must be %q or %q", ErrInvalidConfig, WeatherUnitC, WeatherUnitF)
	}
	if w.IntervalMin < minWeatherIntervalMin || w.IntervalMin > maxWeatherIntervalMin {
		return fmt.Errorf("%w: weather.interval_min must be between %d and %d", ErrInvalidConfig, minWeatherIntervalMin, maxWeatherIntervalMin)
	}
	if w.Lat < -90 || w.Lat > 90 {
		return fmt.Errorf("%w: weather.lat must be between -90 and 90", ErrInvalidConfig)
	}
	if w.Lon < -180 || w.Lon > 180 {
		return fmt.Errorf("%w: weather.lon must be between -180 and 180", ErrInvalidConfig)
	}
	return nil
}

func normalizeStandbyConfig(s *StandbyConfig) {
	s.Style = strings.ToLower(strings.TrimSpace(s.Style))
	if s.Style == "" {
		s.Style = StandbyStyleMinimal
	}
	s.Night.Start = strings.TrimSpace(s.Night.Start)
	if s.Night.Start == "" {
		s.Night.Start = DefaultNightStart
	}
	s.Night.End = strings.TrimSpace(s.Night.End)
	if s.Night.End == "" {
		s.Night.End = DefaultNightEnd
	}
	s.Night.Mode = strings.ToLower(strings.TrimSpace(s.Night.Mode))
	if s.Night.Mode == "" {
		s.Night.Mode = NightModeDim
	}
	if s.Night.Brightness == nil {
		b := DefaultNightBrightness
		s.Night.Brightness = &b
	}
	if strings.TrimSpace(s.Night.Theme) != "" {
		s.Night.Theme = NormalizeTheme(s.Night.Theme)
	} else {
		s.Night.Theme = ""
	}
}

func validateStandbyConfig(s *StandbyConfig) error {
	switch s.Style {
	case StandbyStyleMinimal, StandbyStyleFlip, StandbyStyleInfo:
	default:
		return fmt.Errorf("%w: standby.style must be minimal, flip, or info", ErrInvalidConfig)
	}
	switch s.Night.Mode {
	case NightModeDim, NightModeSleep:
	default:
		return fmt.Errorf("%w: standby.night.mode must be dim or sleep", ErrInvalidConfig)
	}
	if s.Night.Theme != "" && !IsValidTheme(s.Night.Theme) {
		return fmt.Errorf("%w: standby.night.theme %q is not a supported theme preset", ErrInvalidConfig, s.Night.Theme)
	}
	startMin, err := parseHHMM(s.Night.Start)
	if err != nil {
		return fmt.Errorf("%w: standby.night.start: %w", ErrInvalidConfig, err)
	}
	endMin, err := parseHHMM(s.Night.End)
	if err != nil {
		return fmt.Errorf("%w: standby.night.end: %w", ErrInvalidConfig, err)
	}
	if startMin == endMin {
		return fmt.Errorf("%w: standby.night.start and end must not be equal (%q)", ErrInvalidConfig, s.Night.Start)
	}
	b := s.Night.BrightnessValue()
	if b < minNightBrightness || b > maxNightBrightness {
		return fmt.Errorf("%w: standby.night.brightness must be between %d and %d", ErrInvalidConfig, minNightBrightness, maxNightBrightness)
	}
	return nil
}

func parseHHMM(raw string) (int, error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, fmt.Errorf("expected HH:MM, got %q", raw)
	}
	hh, err := strconv.Atoi(parts[0])
	if err != nil || hh < 0 || hh > 23 {
		return 0, fmt.Errorf("invalid hour in %q", raw)
	}
	mm, err := strconv.Atoi(parts[1])
	if err != nil || mm < 0 || mm > 59 {
		return 0, fmt.Errorf("invalid minute in %q", raw)
	}
	return hh*60 + mm, nil
}

func readFileInDir(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func writeFileAtomic(dir, name string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(dir, "."+name+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp %s: %w", name, err)
	}
	tmpPath := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp %s: %w", name, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp %s: %w", name, err)
	}
	dst := filepath.Join(dir, name)
	if err := os.Rename(tmpPath, dst); err != nil {
		return fmt.Errorf("rename %s: %w", name, err)
	}
	success = true
	return nil
}
