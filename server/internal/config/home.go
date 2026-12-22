package config

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var validHomePushIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

// Built-in safe system action targets supported by ActionKindSystem.
const (
	SystemTargetLockScreen     = "lock_screen"
	SystemTargetDisplayOff     = "display_off"
	SystemTargetMuteToggle     = "mute_toggle"
	SystemTargetVolumeUp       = "volume_up"
	SystemTargetVolumeDown     = "volume_down"
	SystemTargetMediaPlayPause = "media_play_pause"
	SystemTargetScreenshot     = "screenshot"

	// SystemActionIDPrefix identifies inline built-in system actions inside Home quick-action cards.
	SystemActionIDPrefix = "sys:"
)

// Home Bento grid dimensions and card types.
const (
	HomeGridCols = 4
	HomeGridRows = 2

	HomeCardClock     = "clock"
	HomeCardStatsQuad = "stats_quad"
	HomeCardHost      = "host"
	HomeCardVolume    = "volume"
	HomeCardActions   = "actions"
	HomeCardMetric    = "metric"
	HomeCardWeather   = "weather"
	HomeCardPush      = "push"

	maxHomeActionIDs = 4
)

// SystemActionPreset describes one built-in cross-platform system quick control.
type SystemActionPreset struct {
	Target  string `json:"target"`
	Label   string `json:"label"`
	LabelZH string `json:"label_zh"`
	Icon    string `json:"icon"`
	Color   string `json:"color"`
}

var systemActionPresets = []SystemActionPreset{
	{
		Target:  SystemTargetLockScreen,
		Label:   "Lock",
		LabelZH: "锁屏",
		Icon:    SystemActionIDPrefix + SystemTargetLockScreen,
		Color:   "#38BDF8",
	},
	{
		Target:  SystemTargetDisplayOff,
		Label:   "Screen Off",
		LabelZH: "息屏",
		Icon:    SystemActionIDPrefix + SystemTargetDisplayOff,
		Color:   "#818CF8",
	},
	{
		Target:  SystemTargetMuteToggle,
		Label:   "Mute",
		LabelZH: "静音",
		Icon:    SystemActionIDPrefix + SystemTargetMuteToggle,
		Color:   "#F59E0B",
	},
	{
		Target:  SystemTargetVolumeUp,
		Label:   "Vol +",
		LabelZH: "音量+",
		Icon:    SystemActionIDPrefix + SystemTargetVolumeUp,
		Color:   "#34D399",
	},
	{
		Target:  SystemTargetVolumeDown,
		Label:   "Vol −",
		LabelZH: "音量−",
		Icon:    SystemActionIDPrefix + SystemTargetVolumeDown,
		Color:   "#60A5FA",
	},
	{
		Target:  SystemTargetMediaPlayPause,
		Label:   "Play/Pause",
		LabelZH: "播放/暂停",
		Icon:    SystemActionIDPrefix + SystemTargetMediaPlayPause,
		Color:   "#A78BFA",
	},
	{
		Target:  SystemTargetScreenshot,
		Label:   "Screenshot",
		LabelZH: "截图",
		Icon:    SystemActionIDPrefix + SystemTargetScreenshot,
		Color:   "#F472B6",
	},
}

// SystemActionPresets returns a copy of the built-in system quick-control catalog.
func SystemActionPresets() []SystemActionPreset {
	return slices.Clone(systemActionPresets)
}

// LookupSystemActionPreset looks up metadata for a built-in system control target.
func LookupSystemActionPreset(target string) (SystemActionPreset, bool) {
	t := strings.TrimSpace(target)
	for _, p := range systemActionPresets {
		if p.Target == t {
			return p, true
		}
	}
	return SystemActionPreset{}, false
}

// IsValidSystemTarget reports whether target is a supported built-in system action target.
func IsValidSystemTarget(target string) bool {
	_, ok := LookupSystemActionPreset(target)
	return ok
}

// ParseSystemActionID parses an inline "sys:<target>" action reference.
func ParseSystemActionID(actionID string) (string, bool) {
	target, ok := strings.CutPrefix(strings.TrimSpace(actionID), SystemActionIDPrefix)
	if !ok || !IsValidSystemTarget(target) {
		return "", false
	}
	return target, true
}

// HomeCard configures one positioned Bento card on the composable Home page.
type HomeCard struct {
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
	PushID      string   `yaml:"push_id,omitempty" json:"push_id,omitempty"`
	Metric      string   `yaml:"metric,omitempty" json:"metric,omitempty"`
	Style       string   `yaml:"style,omitempty" json:"style,omitempty"`
	Fields      []string `yaml:"fields" json:"fields"`
	Unit        string   `yaml:"unit,omitempty" json:"unit,omitempty"`
	Target      string   `yaml:"target,omitempty" json:"target,omitempty"`
	Metrics     []string `yaml:"metrics,omitempty" json:"metrics,omitempty"`
	ActionIDs   []string `yaml:"action_ids,omitempty" json:"action_ids,omitempty"`
}

// HomeConfig configures the composable 4x2 Bento Home landing page.
type HomeConfig struct {
	Enabled *bool      `yaml:"enabled,omitempty" json:"enabled"`
	Cols    int        `yaml:"cols,omitempty" json:"cols"`
	Rows    int        `yaml:"rows,omitempty" json:"rows"`
	Cards   []HomeCard `yaml:"cards" json:"cards"`
}

// IsEnabled reports whether the Home page should be rendered as Page 0.
func (h *HomeConfig) IsEnabled() bool {
	return h == nil || h.Enabled == nil || *h.Enabled
}

// NeedsTelemetry reports whether any card on an enabled Home page requires host hardware telemetry.
func (h *HomeConfig) NeedsTelemetry() bool {
	if !h.IsEnabled() {
		return false
	}
	for i := range h.Cards {
		switch h.Cards[i].Type {
		case HomeCardStatsQuad, HomeCardHost, HomeCardMetric:
			return true
		}
	}
	return false
}

// NeedsAudio reports whether an enabled Home page displays a live system volume card.
func (h *HomeConfig) NeedsAudio() bool {
	if !h.IsEnabled() {
		return false
	}
	for i := range h.Cards {
		if h.Cards[i].Type == HomeCardVolume {
			return true
		}
	}
	return false
}

// MountedPushIDs returns the set of push widget IDs explicitly mounted on an enabled Home page.
func (h *HomeConfig) MountedPushIDs() map[string]struct{} {
	if !h.IsEnabled() {
		return nil
	}
	var out map[string]struct{}
	for i := range h.Cards {
		if h.Cards[i].Type == HomeCardPush && h.Cards[i].PushID != "" {
			if out == nil {
				out = make(map[string]struct{})
			}
			out[h.Cards[i].PushID] = struct{}{}
		}
	}
	return out
}

// HasSystemActionID reports whether an enabled Home actions card references actionID (e.g. "sys:lock_screen").
func (h *HomeConfig) HasSystemActionID(actionID string) bool {
	if !h.IsEnabled() {
		return false
	}
	for i := range h.Cards {
		if h.Cards[i].Type != HomeCardActions {
			continue
		}
		if slices.Contains(h.Cards[i].ActionIDs, actionID) {
			return true
		}
	}
	return false
}

// AllowsVolumeControl reports whether clients are authorized to adjust host volume via /api/v1/system/volume.
func (h *HomeConfig) AllowsVolumeControl(actions []Action) bool {
	if h.NeedsAudio() {
		return true
	}
	for _, target := range []string{SystemTargetMuteToggle, SystemTargetVolumeUp, SystemTargetVolumeDown} {
		if h.HasSystemActionID(SystemActionIDPrefix + target) {
			return true
		}
	}
	for i := range actions {
		if actions[i].Kind != ActionKindSystem {
			continue
		}
		switch actions[i].Target {
		case SystemTargetMuteToggle, SystemTargetVolumeUp, SystemTargetVolumeDown:
			return true
		}
	}
	return false
}

// DefaultHomeConfig returns the PhoneBox-inspired 4x2 Bento Home preset:
// top-left Clock, bottom-left 4-in-1 PC Stats, top-right Volume, bottom-right 4 Quick Actions.
func DefaultHomeConfig() HomeConfig {
	enabled := true
	return HomeConfig{
		Enabled: &enabled,
		Cols:    HomeGridCols,
		Rows:    HomeGridRows,
		Cards: []HomeCard{
			{
				ID:   "home-clock",
				Type: HomeCardClock,
				X:    0,
				Y:    0,
				W:    2,
				H:    1,
			},
			{
				ID:      "home-stats",
				Type:    HomeCardStatsQuad,
				X:       0,
				Y:       1,
				W:       2,
				H:       1,
				Metrics: []string{MetricCPU, MetricGPU, MetricRAM, MetricNet},
			},
			{
				ID:   "home-volume",
				Type: HomeCardVolume,
				X:    2,
				Y:    0,
				W:    2,
				H:    1,
			},
			{
				ID:   "home-actions",
				Type: HomeCardActions,
				X:    2,
				Y:    1,
				W:    2,
				H:    1,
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

func cloneHomeConfig(src *HomeConfig) HomeConfig {
	out := HomeConfig{
		Cols: src.Cols,
		Rows: src.Rows,
	}
	if src.Enabled != nil {
		v := *src.Enabled
		out.Enabled = &v
	}
	if src.Cards != nil {
		out.Cards = make([]HomeCard, len(src.Cards))
		for i := range src.Cards {
			card := src.Cards[i]
			card.Fields = slices.Clone(card.Fields)
			card.Metrics = slices.Clone(card.Metrics)
			card.ActionIDs = slices.Clone(card.ActionIDs)
			out.Cards[i] = card
		}
	}
	return out
}

func normalizeHomeConfig(h *HomeConfig) {
	if h.Enabled == nil {
		enabled := true
		h.Enabled = &enabled
	}
	if h.Cols == 0 {
		h.Cols = HomeGridCols
	}
	if h.Rows == 0 {
		h.Rows = HomeGridRows
	}
	if h.Cards == nil {
		h.Cards = DefaultHomeConfig().Cards
	}
	for i := range h.Cards {
		normalizeHomeCard(&h.Cards[i], i)
	}
}

func normalizeHomeCard(card *HomeCard, idx int) {
	card.ID = strings.TrimSpace(card.ID)
	if card.ID == "" {
		card.ID = fmt.Sprintf("home-card-%d", idx+1)
	}
	card.Type = strings.TrimSpace(card.Type)
	card.Title = strings.TrimSpace(card.Title)
	card.Color = strings.TrimSpace(card.Color)
	card.Metric = strings.TrimSpace(card.Metric)
	card.Style = strings.TrimSpace(card.Style)
	card.Unit = strings.TrimSpace(card.Unit)
	card.Target = strings.TrimSpace(card.Target)
	card.PushID = strings.TrimSpace(card.PushID)

	if card.Type != HomeCardClock {
		card.ShowSeconds = false
		card.Borderless = false
		card.ShowWeather = false
	}
	if card.Type != HomeCardPush {
		card.PushID = ""
	}

	switch card.Type {
	case HomeCardMetric:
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
	case HomeCardStatsQuad:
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
	case HomeCardActions:
		if len(card.ActionIDs) > maxHomeActionIDs {
			card.ActionIDs = slices.Clone(card.ActionIDs[:maxHomeActionIDs])
		}
		for i := range card.ActionIDs {
			card.ActionIDs[i] = strings.TrimSpace(card.ActionIDs[i])
		}
		card.Metric = ""
		card.Style = ""
		card.Fields = nil
		card.Unit = ""
		card.Metrics = nil
	default:
		card.Metric = ""
		card.Style = ""
		card.Fields = nil
		card.Unit = ""
		card.Metrics = nil
		card.ActionIDs = nil
	}
}

func normalizeQuadMetric(raw string) string {
	switch strings.TrimSpace(raw) {
	case MetricCPU, MetricGPU, MetricRAM, MetricNet, MetricDisk, MetricBattery, MetricUptime:
		return strings.TrimSpace(raw)
	case MetricDiskIO, MetricDiskSpace:
		return MetricDisk
	case MetricPing:
		return MetricNet
	default:
		return ""
	}
}
