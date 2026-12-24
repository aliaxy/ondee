package config

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Unified multi-page canvas constants, card types, densities, and presets.
const (
	// ConfigBackupFileName stores the verbatim legacy config.yaml before first v0.5.0 migration save.
	ConfigBackupFileName = "config.yaml.bak"

	CanvasGridCols    = 12
	CanvasGridRows    = 4
	MinCanvasGridCols = 4
	MaxCanvasGridCols = 16
	MinCanvasGridRows = 2
	MaxCanvasGridRows = 8
	MaxActionGridCols = 8
	MaxActionGridRows = 6
	maxCanvasPages    = 8

	CanvasCardClock              = "clock"
	CanvasCardWeather            = "weather"
	CanvasCardStatsQuad          = "stats_quad"
	CanvasCardHost               = "host"
	CanvasCardVolume             = "volume"
	CanvasCardActionGrid         = "action_grid"
	CanvasCardActionTile         = "action_tile"
	CanvasCardMetric             = "metric"
	CanvasCardPush               = "push"
	CanvasCardMedia              = "media"
	CanvasCardPomodoro           = "pomodoro"
	CanvasCardNote               = "note"
	CanvasCardPhoto              = "photo"
	CanvasCardNotificationCenter = "notification_center"

	NoteAlignLeft   = "left"
	NoteAlignCenter = "center"
	NoteFontSM      = "sm"
	NoteFontMD      = "md"
	NoteFontLG      = "lg"

	PhotoFitCover   = "cover"
	PhotoFitContain = "contain"

	WeatherModeOverview = "overview"
	WeatherModeForecast = "forecast"
	WeatherModeAQI      = "aqi"
	WeatherModeSunMoon  = "sun_moon"

	DefaultPomodoroFocusMin = 25
	DefaultPomodoroBreakMin = 5
	DefaultPhotoIntervalSec = 15
	DefaultNotifyMaxItems   = 15
	MaxNotifyMaxItems       = 30

	ActionDensityAuto        = "auto"
	ActionDensityComfortable = "comfortable"
	ActionDensityCompact     = "compact"

	PresetBlank          = "blank"
	PresetHome           = "home"
	PresetMonitor2x2     = "monitor_2x2"
	PresetMonitor3x2     = "monitor_3x2"
	PresetLauncher       = "launcher"
	PresetMinimalClock   = "minimal_clock"
	PresetFocusDesk      = "focus_desk"
	PresetMorningBrief   = "morning_brief"
	PresetCommandHub     = "command_hub"
	PresetSystemOverview = "system_overview"
	PresetGamingHUD      = "gaming_hud"
	PresetDevOps         = "dev_ops"
	PresetMediaDeck      = "media_deck"
	PresetWeatherStation = "weather_station"
	PresetPhotoFrame     = "photo_frame"

	maxCanvasActionGridIDs = 24
)

// AllPresetIDs returns all 15 built-in page preset identifiers in display order.
func AllPresetIDs() []string {
	return []string{
		PresetHome,
		PresetFocusDesk,
		PresetMorningBrief,
		PresetCommandHub,
		PresetMonitor2x2,
		PresetMonitor3x2,
		PresetSystemOverview,
		PresetGamingHUD,
		PresetDevOps,
		PresetMediaDeck,
		PresetWeatherStation,
		PresetPhotoFrame,
		PresetLauncher,
		PresetMinimalClock,
		PresetBlank,
	}
}

// CanvasCard configures one positioned card on a 12x4 multi-page canvas.
type CanvasCard struct {
	ID          string   `yaml:"id" json:"id"`
	Type        string   `yaml:"type" json:"type"`
	X           int      `yaml:"x" json:"x"`
	Y           int      `yaml:"y" json:"y"`
	W           int      `yaml:"w" json:"w"`
	H           int      `yaml:"h" json:"h"`
	Title       string   `yaml:"title,omitempty" json:"title,omitempty"`
	Color       string   `yaml:"color,omitempty" json:"color,omitempty"`
	ShowSeconds bool     `yaml:"show_seconds,omitempty" json:"show_seconds,omitempty"`
	Borderless  bool     `yaml:"borderless,omitempty" json:"borderless,omitempty"`
	ShowWeather bool     `yaml:"show_weather,omitempty" json:"show_weather,omitempty"`
	ShowHostBar bool     `yaml:"show_host_bar,omitempty" json:"show_host_bar,omitempty"`
	WeatherMode string   `yaml:"weather_mode,omitempty" json:"weather_mode,omitempty"`
	HostFields  []string `yaml:"host_fields,omitempty" json:"host_fields,omitempty"`
	PushID      string   `yaml:"push_id,omitempty" json:"push_id,omitempty"`
	Metric      string   `yaml:"metric,omitempty" json:"metric,omitempty"`
	Style       string   `yaml:"style,omitempty" json:"style,omitempty"`
	Fields      []string `yaml:"fields" json:"fields"`
	Unit        string   `yaml:"unit,omitempty" json:"unit,omitempty"`
	Target      string   `yaml:"target,omitempty" json:"target,omitempty"`
	Metrics     []string `yaml:"metrics,omitempty" json:"metrics,omitempty"`
	ActionIDs   []string `yaml:"action_ids,omitempty" json:"action_ids,omitempty"`
	ActionID    string   `yaml:"action_id,omitempty" json:"action_id,omitempty"`
	Density     string   `yaml:"density,omitempty" json:"density,omitempty"`
	GridCols    int      `yaml:"grid_cols,omitempty" json:"grid_cols,omitempty"`
	GridRows    int      `yaml:"grid_rows,omitempty" json:"grid_rows,omitempty"`
	ShowArt     *bool    `yaml:"show_art,omitempty" json:"show_art,omitempty"`
	ShowLyrics  bool     `yaml:"show_lyrics,omitempty" json:"show_lyrics,omitempty"`
	FocusMin    int      `yaml:"focus_min,omitempty" json:"focus_min,omitempty"`
	BreakMin    int      `yaml:"break_min,omitempty" json:"break_min,omitempty"`
	Body        string   `yaml:"body,omitempty" json:"body,omitempty"`
	Align       string   `yaml:"align,omitempty" json:"align,omitempty"`
	FontSize    string   `yaml:"font_size,omitempty" json:"font_size,omitempty"`
	PhotoDir    string   `yaml:"photo_dir,omitempty" json:"photo_dir,omitempty"`
	IntervalSec int      `yaml:"interval_sec,omitempty" json:"interval_sec,omitempty"`
	Fit         string   `yaml:"fit,omitempty" json:"fit,omitempty"`
	Shuffle     bool     `yaml:"shuffle,omitempty" json:"shuffle,omitempty"`
	MaxItems    int      `yaml:"max_items,omitempty" json:"max_items,omitempty"`
}

// ShowArtEnabled returns true when album artwork should be displayed for a media card (default true).
func (c *CanvasCard) ShowArtEnabled() bool {
	if c == nil || c.ShowArt == nil {
		return true
	}
	return *c.ShowArt
}

// CanvasPage defines one 12x4 logical grid page on connected panels.
type CanvasPage struct {
	ID    string       `yaml:"id" json:"id"`
	Title string       `yaml:"title,omitempty" json:"title,omitempty"`
	Cols  int          `yaml:"cols,omitempty" json:"cols"`
	Rows  int          `yaml:"rows,omitempty" json:"rows"`
	Cards []CanvasCard `yaml:"cards" json:"cards"`
}

// CardMinSize returns the baseline minimum (w, h) span in 12x4 logical cells for cardType and style
// so cards remain legible on 4-inch LX04 (533x320 dp) displays.
func CardMinSize(cardType, style string) (int, int) {
	switch strings.TrimSpace(cardType) {
	case CanvasCardMetric:
		switch strings.TrimSpace(style) {
		case SlotStyleStorageRAM:
			return 4, 2
		case SlotStyleRing:
			return 3, 2
		case SlotStyleSparkline:
			return 4, 1
		case SlotStyleMetric, SlotStyleStatPair:
			return 3, 1
		default:
			return 3, 1
		}
	case CanvasCardStatsQuad, CanvasCardHost, CanvasCardClock, CanvasCardWeather,
		CanvasCardPomodoro:
		return 3, 1
	case CanvasCardPhoto:
		return 3, 2
	case CanvasCardVolume, CanvasCardMedia:
		return 4, 1
	case CanvasCardNotificationCenter:
		return 4, 2
	case CanvasCardActionTile:
		return 2, 1
	case CanvasCardActionGrid, CanvasCardPush, CanvasCardNote:
		return 3, 1
	default:
		return 3, 1
	}
}

// CardMinSizeForGrid scales CardMinSize proportionally for custom page grids (4..16 cols x 2..8 rows)
// while preserving exact 12x4 baselines and keeping h=1 compact strips usable on denser grids.
func CardMinSizeForGrid(cardType, style string, pageCols, pageRows int) (int, int) {
	if pageCols <= 0 {
		pageCols = CanvasGridCols
	}
	if pageRows <= 0 {
		pageRows = CanvasGridRows
	}
	baseW, baseH := CardMinSize(cardType, style)
	scaledW := baseW
	if pageCols < CanvasGridCols {
		scaledW = int(math.Round(float64(baseW) * float64(pageCols) / float64(CanvasGridCols)))
	}
	minW := min(max(scaledW, 1), pageCols)
	minH := 1
	if baseH >= 2 && pageRows > 2 {
		minH = min(baseH, pageRows)
	}
	return minW, minH
}

// ActionGridCapacity returns the deterministic (cols, rows, capacity) for an action_grid card
// spanning (w, h) cells on a 12x4 canvas. Kept identical across Go, Web Console, and Android.
func ActionGridCapacity(w, h int, density string) (cols, rows, capacity int) {
	return ActionGridCapacityWithOverride(w, h, density, 0, 0)
}

// ActionGridCapacityWithOverride returns (cols, rows, capacity), honoring explicit user-chosen
// gridCols / gridRows (> 0) before falling back to automatic density rules.
func ActionGridCapacityWithOverride(w, h int, density string, gridCols, gridRows int) (cols, rows, capacity int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	switch strings.TrimSpace(density) {
	case ActionDensityComfortable:
		cols = max(1, w/3)
		rows = max(1, h/2)
	case ActionDensityCompact:
		switch {
		case w >= 10:
			cols = 5
		case w >= 8:
			cols = 4
		case w >= 6:
			cols = 3
		case w >= 4:
			cols = 2
		default:
			cols = 1
		}
		rows = min(h, 3)
	default:
		cols = max(1, w/3)
		switch {
		case h >= 4:
			rows = 3
		case h >= 2:
			rows = 2
		default:
			rows = 1
		}
	}
	if gridCols > 0 {
		cols = min(gridCols, MaxActionGridCols)
	}
	if gridRows > 0 {
		rows = min(gridRows, MaxActionGridRows)
	}
	return cols, rows, cols * rows
}

// NeedsTelemetry reports whether any card on this canvas page requires host hardware telemetry.
func (p *CanvasPage) NeedsTelemetry() bool {
	if p == nil {
		return false
	}
	for i := range p.Cards {
		switch p.Cards[i].Type {
		case CanvasCardMetric, CanvasCardStatsQuad, CanvasCardHost:
			return true
		case CanvasCardClock:
			if p.Cards[i].ShowHostBar {
				return true
			}
		}
	}
	return false
}

// NeedsAudio reports whether any card on this canvas page displays a live system volume control.
func (p *CanvasPage) NeedsAudio() bool {
	if p == nil {
		return false
	}
	for i := range p.Cards {
		if p.Cards[i].Type == CanvasCardVolume {
			return true
		}
	}
	return false
}

// NeedsMedia reports whether any card on this canvas page displays live Now Playing media state.
func (p *CanvasPage) NeedsMedia() bool {
	if p == nil {
		return false
	}
	for i := range p.Cards {
		if p.Cards[i].Type == CanvasCardMedia {
			return true
		}
	}
	return false
}

// NeedsLyrics reports whether any media card on this canvas page has synced lyrics enabled.
func (p *CanvasPage) NeedsLyrics() bool {
	if p == nil {
		return false
	}
	for i := range p.Cards {
		if p.Cards[i].Type == CanvasCardMedia && p.Cards[i].ShowLyrics {
			return true
		}
	}
	return false
}

// PageByID looks up a configured canvas page by its ID.
func (c *Config) PageByID(id string) *CanvasPage {
	if c == nil || id == "" {
		return nil
	}
	for i := range c.Pages {
		if c.Pages[i].ID == id {
			return &c.Pages[i]
		}
	}
	return nil
}

// AnyPageNeedsTelemetry reports whether any configured canvas page needs hardware telemetry.
func (c *Config) AnyPageNeedsTelemetry() bool {
	if c == nil {
		return false
	}
	for i := range c.Pages {
		if c.Pages[i].NeedsTelemetry() {
			return true
		}
	}
	return false
}

// AnyPageNeedsAudio reports whether any configured canvas page needs host master audio polling.
func (c *Config) AnyPageNeedsAudio() bool {
	if c == nil {
		return false
	}
	for i := range c.Pages {
		if c.Pages[i].NeedsAudio() {
			return true
		}
	}
	return false
}

// AnyPageNeedsMedia reports whether any configured canvas page contains a media card.
func (c *Config) AnyPageNeedsMedia() bool {
	if c == nil {
		return false
	}
	for i := range c.Pages {
		if c.Pages[i].NeedsMedia() {
			return true
		}
	}
	return false
}

// AnyPageNeedsLyrics reports whether lyrics are enabled globally and any canvas page has a lyrics-enabled media card.
func (c *Config) AnyPageNeedsLyrics() bool {
	if c == nil || !c.Media.LyricsEnabledValue() {
		return false
	}
	for i := range c.Pages {
		if c.Pages[i].NeedsLyrics() {
			return true
		}
	}
	return false
}

// AllowsMediaControl reports whether connected panels are authorized to call /api/v1/media/control.
func (c *Config) AllowsMediaControl() bool {
	return c.AnyPageNeedsMedia()
}

// HasNotificationCenter reports whether any configured canvas page contains a notification_center card.
func (c *Config) HasNotificationCenter() bool {
	if c == nil {
		return false
	}
	for i := range c.Pages {
		for j := range c.Pages[i].Cards {
			if c.Pages[i].Cards[j].Type == CanvasCardNotificationCenter {
				return true
			}
		}
	}
	return false
}

// PhotoDirs returns the deduplicated list of configured local photo directories across all canvas pages.
func (c *Config) PhotoDirs() []string {
	if c == nil {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	for i := range c.Pages {
		for j := range c.Pages[i].Cards {
			card := &c.Pages[i].Cards[j]
			if card.Type != CanvasCardPhoto || card.PhotoDir == "" {
				continue
			}
			if _, ok := seen[card.PhotoDir]; !ok {
				seen[card.PhotoDir] = struct{}{}
				out = append(out, card.PhotoDir)
			}
		}
	}
	return out
}

// MountedPushIDs returns the set of push widget IDs explicitly mounted on any canvas page.
func (c *Config) MountedPushIDs() map[string]struct{} {
	if c == nil {
		return nil
	}
	var out map[string]struct{}
	for i := range c.Pages {
		for j := range c.Pages[i].Cards {
			card := &c.Pages[i].Cards[j]
			if card.Type == CanvasCardPush && card.PushID != "" {
				if out == nil {
					out = make(map[string]struct{})
				}
				out[card.PushID] = struct{}{}
			}
		}
	}
	return out
}

// HasSystemActionID reports whether any canvas action_grid or action_tile card references
// an inline built-in system action (e.g. "sys:lock_screen").
func (c *Config) HasSystemActionID(actionID string) bool {
	if c == nil || actionID == "" {
		return false
	}
	for i := range c.Pages {
		for j := range c.Pages[i].Cards {
			card := &c.Pages[i].Cards[j]
			switch card.Type {
			case CanvasCardActionGrid:
				if slices.Contains(card.ActionIDs, actionID) {
					return true
				}
			case CanvasCardActionTile:
				if card.ActionID == actionID {
					return true
				}
			}
		}
	}
	return false
}

// AllowsVolumeControl reports whether connected panels are authorized to call /api/v1/system/volume.
func (c *Config) AllowsVolumeControl() bool {
	if c == nil {
		return false
	}
	if c.AnyPageNeedsAudio() {
		return true
	}
	for _, target := range []string{SystemTargetMuteToggle, SystemTargetVolumeUp, SystemTargetVolumeDown} {
		if c.HasSystemActionID(SystemActionIDPrefix + target) {
			return true
		}
	}
	for i := range c.Actions {
		if c.Actions[i].Kind != ActionKindSystem {
			continue
		}
		switch c.Actions[i].Target {
		case SystemTargetMuteToggle, SystemTargetVolumeUp, SystemTargetVolumeDown:
			return true
		}
	}
	return false
}

// DefaultCanvasPages returns the default v0.5.0 multi-page 12x4 canvas layout:
// Page 0 (Home Dashboard) + Page 1 (2x2 Hardware Monitor).
func DefaultCanvasPages() []CanvasPage {
	return []CanvasPage{
		PagePreset(PresetHome, "home", "Home", nil),
		PagePreset(PresetMonitor2x2, "monitor", "Monitor", nil),
	}
}

// PagePreset constructs an editable 12x4 CanvasPage from a built-in preset identifier.
func PagePreset(preset, id, title string, actions []Action) CanvasPage {
	switch preset {
	case PresetBlank:
		if title == "" {
			title = "Blank"
		}
		return CanvasPage{ID: id, Title: title, Cols: CanvasGridCols, Rows: CanvasGridRows, Cards: []CanvasCard{}}
	case PresetMonitor2x2:
		if title == "" {
			title = "Monitor"
		}
		return CanvasPage{
			ID:    id,
			Title: title,
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{
					ID: id + "-cpu", Type: CanvasCardMetric, X: 0, Y: 0, W: 6, H: 2,
					Metric: MetricCPU, Style: SlotStyleSparkline, Fields: []string{"temp", "clock", "power", "load"},
				},
				{
					ID: id + "-gpu", Type: CanvasCardMetric, X: 6, Y: 0, W: 6, H: 2,
					Metric: MetricGPU, Style: SlotStyleSparkline, Fields: []string{"temp", "vram", "power"},
				},
				{
					ID: id + "-storage", Type: CanvasCardMetric, X: 0, Y: 2, W: 6, H: 2,
					Metric: MetricStorageRAM, Style: SlotStyleStorageRAM, Fields: []string{"uptime", "vram", "disks"},
				},
				{
					ID: id + "-net", Type: CanvasCardMetric, X: 6, Y: 2, W: 6, H: 2,
					Metric: MetricNet, Style: SlotStyleSparkline, Fields: []string{"ping"}, Unit: "bytes",
				},
			},
		}
	case PresetMonitor3x2:
		if title == "" {
			title = "Metrics 3×2"
		}
		return CanvasPage{
			ID:    id,
			Title: title,
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{
					ID: id + "-cpu", Type: CanvasCardMetric, X: 0, Y: 0, W: 4, H: 2,
					Metric: MetricCPU, Style: SlotStyleSparkline, Fields: []string{"temp", "clock", "load"},
				},
				{
					ID: id + "-gpu", Type: CanvasCardMetric, X: 4, Y: 0, W: 4, H: 2,
					Metric: MetricGPU, Style: SlotStyleSparkline, Fields: []string{"temp", "vram"},
				},
				{
					ID: id + "-ram", Type: CanvasCardMetric, X: 8, Y: 0, W: 4, H: 2,
					Metric: MetricRAM, Style: SlotStyleRing, Fields: []string{"used_total"}, Unit: "gb",
				},
				{
					ID: id + "-storage", Type: CanvasCardMetric, X: 0, Y: 2, W: 4, H: 2,
					Metric: MetricStorageRAM, Style: SlotStyleStorageRAM, Fields: []string{"uptime", "disks"},
				},
				{
					ID: id + "-net", Type: CanvasCardMetric, X: 4, Y: 2, W: 4, H: 2,
					Metric: MetricNet, Style: SlotStyleSparkline, Fields: []string{"ping"}, Unit: "bytes",
				},
				{
					ID: id + "-disk", Type: CanvasCardMetric, X: 8, Y: 2, W: 4, H: 2,
					Metric: MetricDisk, Style: SlotStyleMetric, Fields: []string{"space", "io"},
				},
			},
		}
	case PresetLauncher:
		if title == "" {
			title = "Launcher"
		}
		const maxTiles = 8
		ids := make([]string, 0, min(len(actions), maxTiles))
		for i := range actions {
			if len(ids) >= maxTiles {
				break
			}
			ids = append(ids, actions[i].ID)
		}
		return CanvasPage{
			ID:    id,
			Title: title,
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: buildLauncherTileCards(id, ids),
		}
	case PresetMinimalClock:
		if title == "" {
			title = "Clock"
		}
		return CanvasPage{
			ID:    id,
			Title: title,
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{
					ID:          id + "-clock",
					Type:        CanvasCardClock,
					X:           0,
					Y:           0,
					W:           CanvasGridCols,
					H:           CanvasGridRows,
					Borderless:  true,
					ShowWeather: true,
				},
			},
		}
	case PresetFocusDesk, PresetMorningBrief, PresetCommandHub,
		PresetSystemOverview, PresetGamingHUD, PresetDevOps,
		PresetMediaDeck, PresetWeatherStation, PresetPhotoFrame:
		return buildV060PagePreset(preset, id, title, actions)
	default: // PresetHome
		if title == "" {
			title = "Home"
		}
		return CanvasPage{
			ID:    id,
			Title: title,
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{
					ID:          id + "-clock",
					Type:        CanvasCardClock,
					X:           0,
					Y:           0,
					W:           6,
					H:           2,
					ShowWeather: true,
				},
				{
					ID:      id + "-stats",
					Type:    CanvasCardStatsQuad,
					X:       0,
					Y:       2,
					W:       6,
					H:       2,
					Metrics: []string{MetricCPU, MetricGPU, MetricRAM, MetricNet},
				},
				{
					ID:   id + "-volume",
					Type: CanvasCardVolume,
					X:    6,
					Y:    0,
					W:    6,
					H:    2,
				},
				{
					ID:      id + "-actions",
					Type:    CanvasCardActionGrid,
					X:       6,
					Y:       2,
					W:       6,
					H:       2,
					Density: ActionDensityAuto,
					ActionIDs: []string{
						SystemActionIDPrefix + SystemTargetLockScreen,
						SystemActionIDPrefix + SystemTargetDisplayOff,
						SystemActionIDPrefix + SystemTargetScreenshot,
						SystemActionIDPrefix + SystemTargetMediaPlayPause,
					},
				},
			},
		}
	}
}

func presetQuickActionIDs(actions []Action, limit int, fallback []string) []string {
	out := make([]string, 0, limit)
	for i := range actions {
		if len(out) >= limit {
			break
		}
		if id := strings.TrimSpace(actions[i].ID); id != "" {
			out = append(out, id)
		}
	}
	for _, fb := range fallback {
		if len(out) >= limit {
			break
		}
		if !slices.Contains(out, fb) {
			out = append(out, fb)
		}
	}
	return out
}

func buildV060PagePreset(preset, id, title string, actions []Action) CanvasPage {
	showArtOn := true
	defaultSys := []string{
		SystemActionIDPrefix + SystemTargetDisplayOff,
		SystemActionIDPrefix + SystemTargetLockScreen,
		SystemActionIDPrefix + SystemTargetScreenshot,
	}
	switch preset {
	case PresetFocusDesk:
		if title == "" {
			title = "Focus Desk"
		}
		return CanvasPage{
			ID: id, Title: title, Cols: CanvasGridCols, Rows: CanvasGridRows,
			Cards: []CanvasCard{
				{ID: id + "-pomo", Type: CanvasCardPomodoro, X: 0, Y: 0, W: 6, H: 4, FocusMin: 25, BreakMin: 5, Borderless: true},
				{
					ID: id + "-note", Type: CanvasCardNote, X: 6, Y: 0, W: 6, H: 4,
					Title: "TODAY", Body: "- [ ] Deep work block\n- [ ] Review key tasks\n- [ ] Stretch & hydrate",
					Align: NoteAlignLeft, FontSize: NoteFontMD, Borderless: true,
				},
			},
		}
	case PresetMorningBrief:
		if title == "" {
			title = "Morning Brief"
		}
		return CanvasPage{
			ID: id, Title: title, Cols: CanvasGridCols, Rows: CanvasGridRows,
			Cards: []CanvasCard{
				{ID: id + "-clock", Type: CanvasCardClock, X: 0, Y: 0, W: 6, H: 2, ShowWeather: true, Borderless: true},
				{ID: id + "-forecast", Type: CanvasCardWeather, X: 0, Y: 2, W: 6, H: 1, WeatherMode: WeatherModeForecast, Borderless: true},
				{ID: id + "-sunmoon", Type: CanvasCardWeather, X: 0, Y: 3, W: 6, H: 1, WeatherMode: WeatherModeSunMoon, Borderless: true},
				{
					ID: id + "-note", Type: CanvasCardNote, X: 6, Y: 0, W: 6, H: 2,
					Title: "TODAY", Body: "- [ ] Check calendar\n- [ ] Top priority task\n- [ ] Clear inbox",
					Align: NoteAlignLeft, FontSize: NoteFontMD, Borderless: true,
				},
				{ID: id + "-inbox", Type: CanvasCardNotificationCenter, X: 6, Y: 2, W: 6, H: 2, Title: "INBOX", MaxItems: 15, Borderless: true},
			},
		}
	case PresetCommandHub:
		if title == "" {
			title = "Command Hub"
		}
		return CanvasPage{
			ID: id, Title: title, Cols: 12, Rows: 6,
			Cards: []CanvasCard{
				{ID: id + "-clock", Type: CanvasCardClock, X: 0, Y: 0, W: 6, H: 3, ShowWeather: true, ShowHostBar: true, Borderless: true},
				{ID: id + "-inbox", Type: CanvasCardNotificationCenter, X: 6, Y: 0, W: 6, H: 3, Title: "INBOX", MaxItems: 15, Borderless: true},
				{ID: id + "-stats", Type: CanvasCardStatsQuad, X: 0, Y: 3, W: 12, H: 1, Metrics: []string{MetricCPU, MetricGPU, MetricRAM, MetricNet}, Borderless: true},
				{ID: id + "-media", Type: CanvasCardMedia, X: 0, Y: 4, W: 6, H: 2, ShowArt: &showArtOn, Borderless: true},
				{
					ID: id + "-actions", Type: CanvasCardActionGrid, X: 6, Y: 4, W: 6, H: 2,
					Density: ActionDensityAuto, GridCols: 3, GridRows: 1, Borderless: true,
					ActionIDs: presetQuickActionIDs(actions, 3, defaultSys),
				},
			},
		}
	case PresetSystemOverview:
		if title == "" {
			title = "System Overview"
		}
		return CanvasPage{
			ID: id, Title: title, Cols: CanvasGridCols, Rows: CanvasGridRows,
			Cards: []CanvasCard{
				{
					ID: id + "-host", Type: CanvasCardHost, X: 0, Y: 0, W: 7, H: 4,
					HostFields: []string{"os", "kernel", "cpu", "gpu", "mem", "disk", "ip", "uptime", "battery", "resolution"},
				},
				{
					ID: id + "-cpu", Type: CanvasCardMetric, X: 7, Y: 0, W: 5, H: 2,
					Metric: MetricCPU, Style: SlotStyleSparkline, Fields: []string{"temp", "clock", "power", "load"},
				},
				{
					ID: id + "-storage", Type: CanvasCardMetric, X: 7, Y: 2, W: 5, H: 2,
					Metric: MetricStorageRAM, Style: SlotStyleStorageRAM, Fields: []string{"vram", "disks"},
				},
			},
		}
	case PresetGamingHUD:
		if title == "" {
			title = "Gaming HUD"
		}
		return CanvasPage{
			ID: id, Title: title, Cols: 12, Rows: 6,
			Cards: []CanvasCard{
				{
					ID: id + "-gpu", Type: CanvasCardMetric, X: 0, Y: 0, W: 6, H: 3,
					Metric: MetricGPU, Style: SlotStyleSparkline, Fields: []string{"temp", "vram", "power"},
				},
				{
					ID: id + "-cpu", Type: CanvasCardMetric, X: 6, Y: 0, W: 6, H: 3,
					Metric: MetricCPU, Style: SlotStyleSparkline, Fields: []string{"temp", "clock", "power", "load"},
				},
				{
					ID: id + "-storage", Type: CanvasCardMetric, X: 0, Y: 3, W: 6, H: 3,
					Metric: MetricStorageRAM, Style: SlotStyleStorageRAM, Fields: []string{"vram", "disks"},
				},
				{
					ID: id + "-net", Type: CanvasCardMetric, X: 6, Y: 3, W: 6, H: 2,
					Metric: MetricNet, Style: SlotStyleSparkline, Fields: []string{"ping"}, Unit: "bytes",
				},
				{ID: id + "-vol", Type: CanvasCardVolume, X: 6, Y: 5, W: 6, H: 1},
			},
		}
	case PresetDevOps:
		if title == "" {
			title = "DevOps & CI"
		}
		return CanvasPage{
			ID: id, Title: title, Cols: CanvasGridCols, Rows: CanvasGridRows,
			Cards: []CanvasCard{
				{ID: id + "-stats", Type: CanvasCardStatsQuad, X: 0, Y: 0, W: 12, H: 1, Metrics: []string{MetricCPU, MetricRAM, MetricDisk, MetricNet}},
				{ID: id + "-alerts", Type: CanvasCardNotificationCenter, X: 0, Y: 1, W: 6, H: 3, Title: "CI / ALERTS", MaxItems: 20},
				{
					ID: id + "-note", Type: CanvasCardNote, X: 6, Y: 1, W: 6, H: 2,
					Title: "CHECKLIST", Body: "- [ ] Run CI tests\n- [ ] Smoke test build\n- [ ] Release notes",
					Align: NoteAlignLeft, FontSize: NoteFontSM,
				},
				{ID: id + "-push-ci", Type: CanvasCardPush, X: 6, Y: 3, W: 3, H: 1, PushID: "ci_status", Title: "CI"},
				{ID: id + "-push-deploy", Type: CanvasCardPush, X: 9, Y: 3, W: 3, H: 1, PushID: "deploy_env", Title: "DEPLOY"},
			},
		}
	case PresetMediaDeck:
		if title == "" {
			title = "Media Deck"
		}
		mediaSys := []string{
			SystemActionIDPrefix + SystemTargetDisplayOff,
			SystemActionIDPrefix + SystemTargetLockScreen,
			SystemActionIDPrefix + SystemTargetMuteToggle,
		}
		return CanvasPage{
			ID: id, Title: title, Cols: CanvasGridCols, Rows: CanvasGridRows,
			Cards: []CanvasCard{
				{ID: id + "-media", Type: CanvasCardMedia, X: 0, Y: 0, W: 6, H: 4, ShowArt: &showArtOn, Borderless: true},
				{ID: id + "-vol", Type: CanvasCardVolume, X: 6, Y: 0, W: 6, H: 2, Borderless: true},
				{
					ID: id + "-actions", Type: CanvasCardActionGrid, X: 6, Y: 2, W: 6, H: 2,
					Density: ActionDensityAuto, GridCols: 3, GridRows: 1, Borderless: true,
					ActionIDs: presetQuickActionIDs(actions, 3, mediaSys),
				},
			},
		}
	case PresetWeatherStation:
		if title == "" {
			title = "Weather Station"
		}
		return CanvasPage{
			ID: id, Title: title, Cols: CanvasGridCols, Rows: CanvasGridRows,
			Cards: []CanvasCard{
				{ID: id + "-wx-now", Type: CanvasCardWeather, X: 0, Y: 0, W: 6, H: 2, WeatherMode: WeatherModeOverview, Borderless: true},
				{ID: id + "-wx-aqi", Type: CanvasCardWeather, X: 6, Y: 0, W: 6, H: 2, WeatherMode: WeatherModeAQI, Borderless: true},
				{ID: id + "-wx-fc", Type: CanvasCardWeather, X: 0, Y: 2, W: 7, H: 2, WeatherMode: WeatherModeForecast, Borderless: true},
				{ID: id + "-wx-sun", Type: CanvasCardWeather, X: 7, Y: 2, W: 5, H: 2, WeatherMode: WeatherModeSunMoon, Borderless: true},
			},
		}
	default: // PresetPhotoFrame
		if title == "" {
			title = "Photo Frame"
		}
		return CanvasPage{
			ID: id, Title: title, Cols: CanvasGridCols, Rows: CanvasGridRows,
			Cards: []CanvasCard{
				{ID: id + "-photo", Type: CanvasCardPhoto, X: 0, Y: 0, W: 7, H: 4, IntervalSec: 15, Fit: PhotoFitCover, Shuffle: true, Borderless: true},
				{ID: id + "-clock", Type: CanvasCardClock, X: 7, Y: 0, W: 5, H: 2, ShowWeather: false, Borderless: true},
				{ID: id + "-weather", Type: CanvasCardWeather, X: 7, Y: 2, W: 5, H: 2, WeatherMode: WeatherModeOverview, Borderless: true},
			},
		}
	}
}

// MigrateLegacyToPages converts a legacy v0.1–v0.4 config (home + monitor + launcher/actions)
// losslessly into unified 12x4 CanvasPage slices.
func MigrateLegacyToPages(c *Config) []CanvasPage {
	if c == nil {
		return DefaultCanvasPages()
	}
	legacyHome := cloneHomeConfig(&c.Home)
	normalizeHomeConfig(&legacyHome)

	pages := make([]CanvasPage, 0, len(c.Monitor.Pages)+3)
	usedPageIDs := make(map[string]struct{})
	uniquePageID := func(base string) string {
		clean := strings.TrimSpace(base)
		if clean == "" {
			clean = "page"
		}
		if _, dup := usedPageIDs[clean]; !dup {
			usedPageIDs[clean] = struct{}{}
			return clean
		}
		for n := 2; ; n++ {
			cand := fmt.Sprintf("%s-%d", clean, n)
			if _, dup := usedPageIDs[cand]; !dup {
				usedPageIDs[cand] = struct{}{}
				return cand
			}
		}
	}

	// 1. Legacy 4x2 Bento Home -> 12x4 canvas (x*3, y*2, w*3, h*2).
	if legacyHome.IsEnabled() {
		cards := make([]CanvasCard, 0, len(legacyHome.Cards))
		for i := range legacyHome.Cards {
			hc := &legacyHome.Cards[i]
			cardType := hc.Type
			if cardType == HomeCardActions {
				cardType = CanvasCardActionGrid
			}
			cc := CanvasCard{
				ID:          hc.ID,
				Type:        cardType,
				X:           hc.X * 3,
				Y:           hc.Y * 2,
				W:           hc.W * 3,
				H:           hc.H * 2,
				Title:       hc.Title,
				Color:       hc.Color,
				ShowSeconds: hc.ShowSeconds,
				Borderless:  hc.Borderless,
				ShowWeather: hc.ShowWeather,
				PushID:      hc.PushID,
				Metric:      hc.Metric,
				Style:       hc.Style,
				Fields:      slices.Clone(hc.Fields),
				Unit:        hc.Unit,
				Target:      hc.Target,
				Metrics:     slices.Clone(hc.Metrics),
				ActionIDs:   slices.Clone(hc.ActionIDs),
			}
			if cc.Type == CanvasCardActionGrid {
				cc.Density = ActionDensityAuto
			}
			ensureCardMeetsMinSize(&cc)
			cards = append(cards, cc)
		}
		pages = append(pages, CanvasPage{
			ID:    uniquePageID("home"),
			Title: "Home",
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: cards,
		})
	}

	// 2. Legacy Monitor pages -> exact 12x4 geometry.
	monPages := c.Monitor.Pages
	if len(monPages) == 0 {
		monPages = DefaultMonitorConfig().Pages
	}
	for i := range monPages {
		mp := monPages[i]
		if strings.TrimSpace(mp.Template) == "" {
			mp.Template = TemplateGrid2x2
		}
		rects := legacyMonitorTemplateRects(mp.Template)
		cards := make([]CanvasCard, 0, len(mp.Slots))
		for j := range mp.Slots {
			if j >= len(rects) {
				break
			}
			sl := mp.Slots[j]
			sl.Fields = slices.Clone(sl.Fields)
			normalizeMonitorSlot(&sl)
			if sl.Metric == MetricEmpty {
				continue
			}
			r := rects[j]
			cc := CanvasCard{
				ID:     fmt.Sprintf("%s-slot-%d", strings.TrimSpace(mp.ID), j+1),
				Type:   CanvasCardMetric,
				X:      r[0],
				Y:      r[1],
				W:      r[2],
				H:      r[3],
				Title:  sl.Label,
				Metric: sl.Metric,
				Style:  sl.Style,
				Fields: sl.Fields,
				Unit:   sl.Unit,
				Color:  sl.Color,
				Target: sl.Target,
			}
			ensureCardMeetsMinSize(&cc)
			cards = append(cards, cc)
		}
		pid := uniquePageID(mp.ID)
		title := strings.TrimSpace(mp.Title)
		if title == "" {
			title = "Monitor"
		}
		pages = append(pages, CanvasPage{
			ID:    pid,
			Title: title,
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: cards,
		})
	}

	// 3. Legacy Launcher actions -> independent 3x2 action_tile cards (8 per 12x4 page, no wrapper).
	if len(c.Actions) > 0 {
		const perPage = 8
		actionIDs := make([]string, len(c.Actions))
		for i := range c.Actions {
			actionIDs[i] = c.Actions[i].ID
		}
		for start := 0; start < len(actionIDs); start += perPage {
			if len(pages) >= maxCanvasPages {
				break
			}
			end := min(start+perPage, len(actionIDs))
			pageNum := start/perPage + 1
			baseID := "launcher"
			title := "Launcher"
			if pageNum > 1 {
				baseID = fmt.Sprintf("launcher-%d", pageNum)
				title = fmt.Sprintf("Launcher %d", pageNum)
			}
			pid := uniquePageID(baseID)
			pages = append(pages, CanvasPage{
				ID:    pid,
				Title: title,
				Cols:  CanvasGridCols,
				Rows:  CanvasGridRows,
				Cards: buildLauncherTileCards(pid, actionIDs[start:end]),
			})
		}
	}

	if len(pages) == 0 {
		return DefaultCanvasPages()
	}
	if len(pages) > maxCanvasPages {
		pages = pages[:maxCanvasPages]
	}
	return pages
}

func legacyMonitorTemplateRects(tmpl string) [][4]int {
	switch tmpl {
	case TemplateGrid3x2:
		return [][4]int{
			{0, 0, 4, 2},
			{4, 0, 4, 2},
			{8, 0, 4, 2},
			{0, 2, 4, 2},
			{4, 2, 4, 2},
			{8, 2, 4, 2},
		}
	case TemplateHeroLeft2:
		return [][4]int{
			{0, 0, 6, 4},
			{6, 0, 6, 2},
			{6, 2, 6, 2},
		}
	case TemplateHeroLeft3:
		return [][4]int{
			{0, 0, 6, 4},
			{6, 0, 6, 2},
			{6, 2, 3, 2},
			{9, 2, 3, 2},
		}
	case TemplateWide2x1:
		return [][4]int{
			{0, 0, 6, 4},
			{6, 0, 6, 4},
		}
	default: // TemplateGrid2x2
		return [][4]int{
			{0, 0, 6, 2},
			{6, 0, 6, 2},
			{0, 2, 6, 2},
			{6, 2, 6, 2},
		}
	}
}

// buildLauncherTileCards lays out up to 8 independent 3x2 action_tile cards in a 4x2 grid on a
// 12x4 canvas so launcher pages behave identically to any other canvas page with no outer wrapper.
func buildLauncherTileCards(pageID string, actionIDs []string) []CanvasCard {
	const (
		tileW = 3
		tileH = 2
		cols  = CanvasGridCols / tileW // 4
		limit = cols * (CanvasGridRows / tileH)
	)
	if len(actionIDs) == 0 {
		cards := make([]CanvasCard, 0, cols)
		for i := range cols {
			cards = append(cards, CanvasCard{
				ID:   fmt.Sprintf("%s-tile-%d", pageID, i+1),
				Type: CanvasCardActionTile,
				X:    i * tileW,
				Y:    0,
				W:    tileW,
				H:    tileH,
			})
		}
		return cards
	}
	n := min(len(actionIDs), limit)
	cards := make([]CanvasCard, 0, n)
	for i := range n {
		cards = append(cards, CanvasCard{
			ID:       fmt.Sprintf("%s-tile-%d", pageID, i+1),
			Type:     CanvasCardActionTile,
			X:        (i % cols) * tileW,
			Y:        (i / cols) * tileH,
			W:        tileW,
			H:        tileH,
			ActionID: actionIDs[i],
		})
	}
	return cards
}

func ensureCardMeetsMinSize(cc *CanvasCard) {
	if cc.Type != CanvasCardMetric {
		return
	}
	minW, minH := CardMinSize(cc.Type, cc.Style)
	if cc.W >= minW && cc.H >= minH {
		return
	}
	// Narrow migrated legacy 1x1 Home or hero_left_3 (3x2) sparkline/storage_ram cards
	// smoothly downgrade to a valid compact style so migration never fails validation.
	switch cc.Metric {
	case MetricNet:
		cc.Style = SlotStyleStatPair
	case MetricStorageRAM:
		cc.Metric = MetricRAM
		cc.Style = SlotStyleMetric
		cc.Fields = defaultSlotFields(MetricRAM)
		cc.Unit = defaultSlotUnit(MetricRAM)
	default:
		cc.Style = SlotStyleMetric
	}
}

func cloneCanvasPages(src []CanvasPage) []CanvasPage {
	if src == nil {
		return nil
	}
	out := make([]CanvasPage, len(src))
	for i := range src {
		p := src[i]
		if src[i].Cards != nil {
			p.Cards = make([]CanvasCard, len(src[i].Cards))
			for j := range src[i].Cards {
				card := src[i].Cards[j]
				card.Fields = slices.Clone(card.Fields)
				card.Metrics = slices.Clone(card.Metrics)
				card.ActionIDs = slices.Clone(card.ActionIDs)
				card.HostFields = slices.Clone(card.HostFields)
				if card.ShowArt != nil {
					v := *card.ShowArt
					card.ShowArt = &v
				}
				p.Cards[j] = card
			}
		}
		out[i] = p
	}
	return out
}

func normalizeCanvasPages(pages []CanvasPage) {
	for i := range pages {
		p := &pages[i]
		p.ID = strings.TrimSpace(p.ID)
		if p.ID == "" {
			p.ID = fmt.Sprintf("page-%d", i+1)
		}
		p.Title = strings.TrimSpace(p.Title)
		if p.Title == "" {
			p.Title = fmt.Sprintf("Page %d", i+1)
		}
		if p.Cols == 0 {
			p.Cols = CanvasGridCols
		}
		if p.Rows == 0 {
			p.Rows = CanvasGridRows
		}
		if p.Cards == nil {
			p.Cards = []CanvasCard{}
		}
		for j := range p.Cards {
			normalizeCanvasCard(&p.Cards[j], p.ID, j)
		}
	}
}

func normalizeCanvasCard(card *CanvasCard, pageID string, idx int) {
	card.ID = strings.TrimSpace(card.ID)
	if card.ID == "" {
		card.ID = fmt.Sprintf("%s-card-%d", pageID, idx+1)
	}
	card.Type = strings.TrimSpace(card.Type)
	if card.Type == HomeCardActions {
		card.Type = CanvasCardActionGrid
	}
	card.Title = strings.TrimSpace(card.Title)
	card.Color = strings.TrimSpace(card.Color)
	card.Metric = strings.TrimSpace(card.Metric)
	card.Style = strings.TrimSpace(card.Style)
	card.Unit = strings.TrimSpace(card.Unit)
	card.Target = strings.TrimSpace(card.Target)
	card.PushID = strings.TrimSpace(card.PushID)
	card.ActionID = strings.TrimSpace(card.ActionID)
	card.Density = strings.ToLower(strings.TrimSpace(card.Density))

	if card.Type != CanvasCardClock {
		card.ShowSeconds = false
		card.ShowWeather = false
		card.ShowHostBar = false
	}
	if card.Type != CanvasCardPush {
		card.PushID = ""
	}
	if card.Type != CanvasCardActionTile {
		card.ActionID = ""
	}
	if card.Type != CanvasCardActionGrid {
		card.Density = ""
		card.GridCols = 0
		card.GridRows = 0
	} else {
		if card.GridCols < 0 {
			card.GridCols = 0
		}
		if card.GridRows < 0 {
			card.GridRows = 0
		}
	}
	if card.Type != CanvasCardMedia {
		card.ShowArt = nil
		card.ShowLyrics = false
	}
	if card.Type != CanvasCardPomodoro {
		card.FocusMin = 0
		card.BreakMin = 0
	}
	if card.Type != CanvasCardNote {
		card.Body = ""
		card.Align = ""
		card.FontSize = ""
	}
	if card.Type != CanvasCardPhoto {
		card.PhotoDir = ""
		card.IntervalSec = 0
		card.Fit = ""
		card.Shuffle = false
	}
	if card.Type != CanvasCardNotificationCenter {
		card.MaxItems = 0
	}

	switch card.Type {
	case CanvasCardMetric:
		sl := MonitorSlot{
			Metric: card.Metric,
			Style:  card.Style,
			Label:  card.Title,
			Fields: card.Fields,
			Unit:   card.Unit,
			Color:  card.Color,
			Target: card.Target,
		}
		if sl.Metric == "" {
			sl.Metric = MetricCPU
		}
		normalizeMonitorSlot(&sl)
		card.Metric = sl.Metric
		card.Style = sl.Style
		card.Fields = sl.Fields
		card.Unit = sl.Unit
		card.Color = sl.Color
		card.Target = sl.Target
		card.Metrics = nil
		card.ActionIDs = nil
	case CanvasCardStatsQuad:
		if len(card.Metrics) == 0 {
			card.Metrics = []string{MetricCPU, MetricGPU, MetricRAM, MetricNet}
		} else {
			cleaned := make([]string, 0, min(len(card.Metrics), 4))
			for _, m := range card.Metrics {
				mt := normalizeQuadMetric(m)
				if mt != "" {
					cleaned = append(cleaned, mt)
				}
				if len(cleaned) == 4 {
					break
				}
			}
			if len(cleaned) == 0 {
				cleaned = []string{MetricCPU, MetricGPU, MetricRAM, MetricNet}
			}
			card.Metrics = cleaned
		}
		card.Metric = ""
		card.Style = ""
		card.Fields = nil
		card.Unit = ""
		card.ActionIDs = nil
	case CanvasCardActionGrid:
		if card.Density == "" {
			card.Density = ActionDensityAuto
		}
		if len(card.ActionIDs) > maxCanvasActionGridIDs {
			card.ActionIDs = slices.Clone(card.ActionIDs[:maxCanvasActionGridIDs])
		}
		cleaned := make([]string, 0, len(card.ActionIDs))
		for _, id := range card.ActionIDs {
			if t := strings.TrimSpace(id); t != "" {
				cleaned = append(cleaned, t)
			}
		}
		card.ActionIDs = cleaned
		card.Metric = ""
		card.Style = ""
		card.Fields = nil
		card.Unit = ""
		card.Metrics = nil
	case CanvasCardWeather:
		switch strings.TrimSpace(card.WeatherMode) {
		case WeatherModeOverview, WeatherModeForecast, WeatherModeAQI, WeatherModeSunMoon:
			card.WeatherMode = strings.TrimSpace(card.WeatherMode)
		default:
			card.WeatherMode = WeatherModeOverview
		}
	case CanvasCardHost:
		if len(card.HostFields) > 0 {
			cleaned := make([]string, 0, len(card.HostFields))
			for _, f := range card.HostFields {
				k := strings.ToLower(strings.TrimSpace(f))
				if isValidHostField(k) && !slices.Contains(cleaned, k) {
					cleaned = append(cleaned, k)
				}
			}
			card.HostFields = cleaned
		}
	case CanvasCardPomodoro:
		if card.FocusMin <= 0 {
			card.FocusMin = DefaultPomodoroFocusMin
		}
		if card.BreakMin <= 0 {
			card.BreakMin = DefaultPomodoroBreakMin
		}
		card.Metric = ""
		card.Style = ""
		card.Fields = nil
		card.Unit = ""
		card.Metrics = nil
		card.ActionIDs = nil
	case CanvasCardNote:
		card.Body = strings.TrimSpace(card.Body)
		card.Align = strings.ToLower(strings.TrimSpace(card.Align))
		if card.Align == "" {
			card.Align = NoteAlignLeft
		}
		card.FontSize = strings.ToLower(strings.TrimSpace(card.FontSize))
		if card.FontSize == "" {
			card.FontSize = NoteFontMD
		}
		card.Metric = ""
		card.Style = ""
		card.Fields = nil
		card.Unit = ""
		card.Metrics = nil
		card.ActionIDs = nil
	case CanvasCardPhoto:
		card.PhotoDir = StripWrappingQuotes(card.PhotoDir)
		if card.IntervalSec <= 0 {
			card.IntervalSec = DefaultPhotoIntervalSec
		}
		card.Fit = strings.ToLower(strings.TrimSpace(card.Fit))
		if card.Fit == "" {
			card.Fit = PhotoFitCover
		}
		card.Metric = ""
		card.Style = ""
		card.Fields = nil
		card.Unit = ""
		card.Metrics = nil
		card.ActionIDs = nil
	case CanvasCardNotificationCenter:
		if card.MaxItems <= 0 {
			card.MaxItems = DefaultNotifyMaxItems
		}
		if card.MaxItems > MaxNotifyMaxItems {
			card.MaxItems = MaxNotifyMaxItems
		}
		card.Metric = ""
		card.Style = ""
		card.Fields = nil
		card.Unit = ""
		card.Metrics = nil
		card.ActionIDs = nil
	default:
		card.Metric = ""
		card.Style = ""
		card.Fields = nil
		card.Unit = ""
		card.Metrics = nil
		card.ActionIDs = nil
	}
}

func validateCanvasPages(pages []CanvasPage) error {
	if len(pages) == 0 {
		return fmt.Errorf("%w: pages must have at least 1 page", ErrInvalidConfig)
	}
	if len(pages) > maxCanvasPages {
		return fmt.Errorf("%w: pages exceeds max %d", ErrInvalidConfig, maxCanvasPages)
	}
	seenPages := make(map[string]struct{}, len(pages))
	for i := range pages {
		p := &pages[i]
		if strings.TrimSpace(p.ID) == "" {
			return fmt.Errorf("%w: pages[%d] missing id", ErrInvalidConfig, i)
		}
		if _, dup := seenPages[p.ID]; dup {
			return fmt.Errorf("%w: duplicate page id %q", ErrInvalidConfig, p.ID)
		}
		seenPages[p.ID] = struct{}{}
		if p.Cols < MinCanvasGridCols || p.Cols > MaxCanvasGridCols ||
			p.Rows < MinCanvasGridRows || p.Rows > MaxCanvasGridRows {
			return fmt.Errorf("%w: pages[%d] (%s) grid must be %d..%dx%d..%d, got %dx%d",
				ErrInvalidConfig, i, p.ID,
				MinCanvasGridCols, MaxCanvasGridCols, MinCanvasGridRows, MaxCanvasGridRows,
				p.Cols, p.Rows)
		}
		if err := validateCanvasPageCards(i, p); err != nil {
			return err
		}
	}
	return nil
}

func validateCanvasPageCards(pageIdx int, p *CanvasPage) error {
	occ := make([][]bool, p.Rows)
	for r := range occ {
		occ[r] = make([]bool, p.Cols)
	}
	seenCards := make(map[string]struct{}, len(p.Cards))

	for j := range p.Cards {
		c := &p.Cards[j]
		if strings.TrimSpace(c.ID) == "" {
			return fmt.Errorf("%w: pages[%d].cards[%d] missing id", ErrInvalidConfig, pageIdx, j)
		}
		if _, dup := seenCards[c.ID]; dup {
			return fmt.Errorf("%w: pages[%d] duplicate card id %q", ErrInvalidConfig, pageIdx, c.ID)
		}
		seenCards[c.ID] = struct{}{}

		if !isValidCanvasCardType(c.Type) {
			return fmt.Errorf("%w: pages[%d].cards[%d] invalid type %q", ErrInvalidConfig, pageIdx, j, c.Type)
		}
		minW, minH := CardMinSizeForGrid(c.Type, c.Style, p.Cols, p.Rows)
		if c.W < minW || c.H < minH {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) size %dx%d below min %dx%d",
				ErrInvalidConfig, pageIdx, j, c.ID, c.W, c.H, minW, minH)
		}
		if c.X < 0 || c.Y < 0 || c.X+c.W > p.Cols || c.Y+c.H > p.Rows {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) bounds (%d,%d,%dx%d) outside %dx%d grid",
				ErrInvalidConfig, pageIdx, j, c.ID, c.X, c.Y, c.W, c.H, p.Cols, p.Rows)
		}
		for row := c.Y; row < c.Y+c.H; row++ {
			for col := c.X; col < c.X+c.W; col++ {
				if occ[row][col] {
					return fmt.Errorf("%w: pages[%d].cards[%d] (%s) overlaps cell (%d,%d)",
						ErrInvalidConfig, pageIdx, j, c.ID, col, row)
				}
				occ[row][col] = true
			}
		}
		if err := validateCanvasCardPayload(pageIdx, j, c); err != nil {
			return err
		}
	}
	return nil
}

func validateCanvasCardPayload(pageIdx, cardIdx int, c *CanvasCard) error {
	switch c.Type {
	case CanvasCardMetric:
		if c.Metric == "" || !isValidMetricKey(c.Metric) {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) invalid metric %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.Metric)
		}
		if c.Style != "" && c.Style != SlotStyleSparkline && c.Style != SlotStyleRing &&
			c.Style != SlotStyleMetric && c.Style != SlotStyleStatPair && c.Style != SlotStyleStorageRAM {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) invalid style %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.Style)
		}
	case CanvasCardPush:
		if !validHomePushIDPattern.MatchString(c.PushID) {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) invalid push_id %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.PushID)
		}
		switch c.PushID {
		case MetricCPU, MetricGPU, MetricRAM, MetricNet:
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) reserved push_id %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.PushID)
		}
	case CanvasCardStatsQuad:
		if len(c.Metrics) == 0 || len(c.Metrics) > 4 {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) stats_quad requires 1..4 metrics", ErrInvalidConfig, pageIdx, cardIdx, c.ID)
		}
		for _, m := range c.Metrics {
			if normalizeQuadMetric(m) == "" {
				return fmt.Errorf("%w: pages[%d].cards[%d] (%s) unsupported stats_quad metric %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, m)
			}
		}
	case CanvasCardActionGrid:
		switch c.Density {
		case "", ActionDensityAuto, ActionDensityComfortable, ActionDensityCompact:
		default:
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) invalid density %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.Density)
		}
		if c.GridCols < 0 || c.GridCols > MaxActionGridCols {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) grid_cols must be 0..%d", ErrInvalidConfig, pageIdx, cardIdx, c.ID, MaxActionGridCols)
		}
		if c.GridRows < 0 || c.GridRows > MaxActionGridRows {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) grid_rows must be 0..%d", ErrInvalidConfig, pageIdx, cardIdx, c.ID, MaxActionGridRows)
		}
		if len(c.ActionIDs) > maxCanvasActionGridIDs {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) exceeds max %d actions", ErrInvalidConfig, pageIdx, cardIdx, c.ID, maxCanvasActionGridIDs)
		}
		for _, id := range c.ActionIDs {
			if strings.HasPrefix(id, SystemActionIDPrefix) {
				if _, ok := ParseSystemActionID(id); !ok {
					return fmt.Errorf("%w: pages[%d].cards[%d] (%s) unknown system action %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, id)
				}
			}
		}
	case CanvasCardActionTile:
		if strings.HasPrefix(c.ActionID, SystemActionIDPrefix) {
			if _, ok := ParseSystemActionID(c.ActionID); !ok {
				return fmt.Errorf("%w: pages[%d].cards[%d] (%s) unknown system action %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.ActionID)
			}
		}
	case CanvasCardWeather:
		switch c.WeatherMode {
		case "", WeatherModeOverview, WeatherModeForecast, WeatherModeAQI, WeatherModeSunMoon:
		default:
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) invalid weather_mode %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.WeatherMode)
		}
	case CanvasCardHost:
		for _, f := range c.HostFields {
			if !isValidHostField(f) {
				return fmt.Errorf("%w: pages[%d].cards[%d] (%s) invalid host field %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, f)
			}
		}
	case CanvasCardPomodoro:
		if c.FocusMin < 1 || c.FocusMin > 180 {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) focus_min must be 1..180", ErrInvalidConfig, pageIdx, cardIdx, c.ID)
		}
		if c.BreakMin < 1 || c.BreakMin > 60 {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) break_min must be 1..60", ErrInvalidConfig, pageIdx, cardIdx, c.ID)
		}
	case CanvasCardNote:
		switch c.Align {
		case "", NoteAlignLeft, NoteAlignCenter:
		default:
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) invalid align %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.Align)
		}
		switch c.FontSize {
		case "", NoteFontSM, NoteFontMD, NoteFontLG:
		default:
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) invalid font_size %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.FontSize)
		}
	case CanvasCardPhoto:
		if c.IntervalSec < 5 || c.IntervalSec > 3600 {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) interval_sec must be 5..3600", ErrInvalidConfig, pageIdx, cardIdx, c.ID)
		}
		switch c.Fit {
		case "", PhotoFitCover, PhotoFitContain:
		default:
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) invalid fit %q", ErrInvalidConfig, pageIdx, cardIdx, c.ID, c.Fit)
		}
	case CanvasCardNotificationCenter:
		if c.MaxItems < 1 || c.MaxItems > MaxNotifyMaxItems {
			return fmt.Errorf("%w: pages[%d].cards[%d] (%s) max_items must be 1..%d", ErrInvalidConfig, pageIdx, cardIdx, c.ID, MaxNotifyMaxItems)
		}
	}
	return nil
}

func isValidHostField(key string) bool {
	switch key {
	case "os", "kernel", "cpu", "gpu", "mem", "disk", "swap", "ip", "uptime", "battery", "load", "resolution":
		return true
	default:
		return false
	}
}

// DefaultHostFields returns the default Fastfetch-style fields shown on a host card.
func DefaultHostFields() []string {
	return []string{"cpu", "mem", "gpu", "disk", "ip", "uptime"}
}

func isValidCanvasCardType(kind string) bool {
	switch kind {
	case CanvasCardClock, CanvasCardWeather, CanvasCardStatsQuad, CanvasCardHost,
		CanvasCardVolume, CanvasCardActionGrid, CanvasCardActionTile, CanvasCardMetric, CanvasCardPush,
		CanvasCardMedia, CanvasCardPomodoro, CanvasCardNote, CanvasCardPhoto, CanvasCardNotificationCenter:
		return true
	default:
		return false
	}
}

// yamlHasTopLevelKey checks whether raw YAML bytes define a given top-level mapping key.
func yamlHasTopLevelKey(data []byte, key string) bool {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Content) == 0 {
		return false
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			return true
		}
	}
	return false
}
