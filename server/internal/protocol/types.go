// Package protocol defines wire-level JSON payloads shared across UDP discovery,
// HTTPS pairing, WebSocket telemetry streams, and the local Push API.
package protocol

import (
	"errors"
	"fmt"
	"strings"
)

// ProtocolVersion is the current wire protocol version.
const ProtocolVersion = 1

// Page identifiers reported by clients via client.state messages.
const (
	PageCanvas   = "canvas"
	PageHome     = "home"
	PageMetrics  = "metrics"
	PageLauncher = "launcher"
	PageClock    = "clock"
	PageAsleep   = "asleep"
)

// Widget primitive kind constants.
const (
	WidgetKindMetric             = "metric"
	WidgetKindRing               = "ring"
	WidgetKindSparkline          = "sparkline"
	WidgetKindStatPair           = "stat_pair"
	WidgetKindStatsQuad          = "stats_quad"
	WidgetKindHost               = "host"
	WidgetKindVolume             = "volume"
	WidgetKindClock              = "clock"
	WidgetKindStorageRAM         = "storage_ram"
	WidgetKindWeather            = "weather"
	WidgetKindActionGrid         = "action_grid"
	WidgetKindActionTile         = "action_tile"
	WidgetKindMedia              = "media"
	WidgetKindPomodoro           = "pomodoro"
	WidgetKindNote               = "note"
	WidgetKindPhoto              = "photo"
	WidgetKindNotificationCenter = "notification_center"
	WidgetKindText               = "text"
	WidgetKindEmpty              = "empty"
)

// Media playback control operations accepted by POST /api/v1/media/control.
const (
	MediaOpPrev      = "prev"
	MediaOpPlayPause = "play_pause"
	MediaOpNext      = "next"
)

// Notification severity levels accepted by POST /api/notify.
const (
	NotifyLevelInfo = "info"
	NotifyLevelWarn = "warn"
	NotifyLevelCrit = "crit"
)

// Monitor page template constants.
const (
	TemplateCanvas    = "canvas"
	TemplateBento4x2  = "bento_4x2"
	TemplateGrid2x2   = "grid_2x2"
	TemplateGrid3x2   = "grid_3x2"
	TemplateHeroLeft2 = "hero_left_2"
	TemplateHeroLeft3 = "hero_left_3"
	TemplateWide2x1   = "wide_2x1"
)

// Volume control operations accepted by POST /api/v1/system/volume.
const (
	VolumeOpUp         = "up"
	VolumeOpDown       = "down"
	VolumeOpMuteToggle = "mute_toggle"
	VolumeOpSet        = "set"
)

// Metric threshold level constants.
const (
	LevelOK   = "ok"
	LevelWarn = "warn"
	LevelCrit = "crit"
)

// Pairing session status constants.
const (
	PairStatusPending  = "pending"
	PairStatusApproved = "approved"
	PairStatusRejected = "rejected"
	PairStatusExpired  = "expired"
)

// ErrInvalidWidget indicates that a widget payload failed schema validation.
var ErrInvalidWidget = errors.New("invalid widget payload")

// DiscoverMessage is broadcast by clients over UDP port 9092 to discover hosts.
type DiscoverMessage struct {
	Type string `json:"type"`
	V    int    `json:"v"`
}

// AnnounceMessage is returned by hosts in response to a DiscoverMessage.
type AnnounceMessage struct {
	Type   string `json:"type"`
	V      int    `json:"v"`
	HostID string `json:"host_id"`
	Name   string `json:"name"`
	OS     string `json:"os"`
	Port   int    `json:"port"`
	FP     string `json:"fp"`
}

// PairRequest initiates a 6-digit pairing session.
type PairRequest struct {
	DeviceID    string `json:"device_id"`
	DeviceName  string `json:"device_name"`
	ClientNonce string `json:"client_nonce"`
}

// PairResponse returns the newly created pairing session ID and server nonce.
type PairResponse struct {
	RequestID   string `json:"request_id"`
	ServerNonce string `json:"server_nonce"`
}

// PairStatusResponse reports the status of a pairing request and delivers a
// single-use bearer token upon approval.
type PairStatusResponse struct {
	Status   string `json:"status"`
	HostID   string `json:"host_id,omitempty"`
	HostName string `json:"host_name,omitempty"`
	OS       string `json:"os,omitempty"`
	Token    string `json:"token,omitempty"`
}

// ActionExecRequest requests launching or focusing a configured action.
type ActionExecRequest struct {
	ActionID string `json:"action_id"`
}

// ActionExecResponse reports the result of executing an action.
type ActionExecResponse struct {
	OK    bool   `json:"ok"`
	Mode  string `json:"mode,omitempty"`
	Error string `json:"error,omitempty"`
}

// VolumeControlRequest requests a host master audio volume adjustment or mute toggle.
type VolumeControlRequest struct {
	Op    string `json:"op"`
	Step  int    `json:"step,omitempty"`
	Level *int   `json:"level,omitempty"`
}

// VolumeControlResponse reports the resulting host audio state after a volume operation.
type VolumeControlResponse struct {
	OK        bool   `json:"ok"`
	Volume    int    `json:"volume"`
	Muted     bool   `json:"muted"`
	Available bool   `json:"available"`
	Error     string `json:"error,omitempty"`
}

// MediaControlRequest requests a host media playback control operation.
type MediaControlRequest struct {
	Op string `json:"op"`
}

// MediaControlResponse reports the result of a host media control command.
type MediaControlResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// LyricLine represents one timestamped synced lyric line.
type LyricLine struct {
	TimeMS int64  `json:"time_ms"`
	Text   string `json:"text"`
}

// LyricsPayload is returned by GET /api/v1/media/lyrics/{hash}.json.
type LyricsPayload struct {
	Hash   string      `json:"hash"`
	Title  string      `json:"title,omitempty"`
	Artist string      `json:"artist,omitempty"`
	Synced bool        `json:"synced"`
	Lines  []LyricLine `json:"lines"`
}

// MediaInfo holds live host Now Playing metadata and timing for local progress interpolation.
type MediaInfo struct {
	Playing     bool   `json:"playing"`
	PositionMS  int64  `json:"position_ms"`
	DurationMS  int64  `json:"duration_ms"`
	UpdatedAtMS int64  `json:"updated_at_ms"`
	Art         string `json:"art,omitempty"`
	CanControl  bool   `json:"can_control"`
	ShowLyrics  bool   `json:"show_lyrics,omitempty"`
	LyricsHash  string `json:"lyrics_hash,omitempty"`
}

// PomodoroInfo configures a pure-local Android focus/break timer card.
type PomodoroInfo struct {
	FocusMin int `json:"focus_min"`
	BreakMin int `json:"break_min"`
}

// PhotoItem identifies one downscaled, content-hashed photo served by the host.
type PhotoItem struct {
	Hash string `json:"hash"`
	W    int    `json:"w"`
	H    int    `json:"h"`
}

// PhotoInfo carries the photo manifest and display settings for a photo carousel card.
type PhotoInfo struct {
	Items       []PhotoItem `json:"items"`
	IntervalSec int         `json:"interval_sec"`
	Fit         string      `json:"fit,omitempty"`
	Shuffle     bool        `json:"shuffle,omitempty"`
	Error       string      `json:"error,omitempty"`
}

// NotificationItem represents one pushed notification entry in the Notification Center.
type NotificationItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Body   string `json:"body,omitempty"`
	Source string `json:"source,omitempty"`
	Level  string `json:"level,omitempty"`
	TS     int64  `json:"ts"`
	Read   bool   `json:"read"`
}

// NotifyRequest is the loopback POST /api/notify payload.
type NotifyRequest struct {
	ID     string `json:"id,omitempty"`
	Title  string `json:"title"`
	Body   string `json:"body,omitempty"`
	Source string `json:"source,omitempty"`
	Level  string `json:"level,omitempty"`
}

// NotificationReadRequest marks one notification or all notifications as read.
type NotificationReadRequest struct {
	ID  string `json:"id,omitempty"`
	All bool   `json:"all,omitempty"`
}

// NotificationClearRequest deletes one notification (if ID set) or clears all notifications.
type NotificationClearRequest struct {
	ID string `json:"id,omitempty"`
}

// NoteToggleRequest toggles one markdown checklist line (- [ ] / - [x]) on a note card.
type NoteToggleRequest struct {
	CardID    string `json:"card_id"`
	LineIndex int    `json:"line_index"`
}

// NoteToggleResponse reports the updated checklist state after a note toggle.
type NoteToggleResponse struct {
	OK      bool   `json:"ok"`
	Checked bool   `json:"checked"`
	Body    string `json:"body,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ClientMessage represents inbound WebSocket messages from an Android client.
type ClientMessage struct {
	Type       string `json:"type"`
	Page       string `json:"page,omitempty"`
	PageID     string `json:"page_id,omitempty"`
	AppVersion string `json:"app_version,omitempty"`
}

// PongMessage is sent in reply to a WebSocket ping message.
type PongMessage struct {
	Type string `json:"type"`
	TS   int64  `json:"ts"`
}

// HostInfo summarizes the host in WebSocket layout messages.
type HostInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	OS   string `json:"os"`
}

// LayoutAction describes a launcher action exposed to clients.
type LayoutAction struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Icon  string `json:"icon,omitempty"`
	Color string `json:"color,omitempty"`
}

// LauncherGrid carries the user-selected launcher grid dimensions (cols x rows).
type LauncherGrid struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// NightSchedule carries panel night dimming/sleep rules and optional night theme override via LayoutMessage.
type NightSchedule struct {
	Enabled    bool   `json:"enabled"`
	Start      string `json:"start"`
	End        string `json:"end"`
	Mode       string `json:"mode"`
	Brightness int    `json:"brightness"`
	Theme      string `json:"theme,omitempty"`
}

// StandbySettings carries synced fullscreen standby clock style and night schedule rules.
type StandbySettings struct {
	Style string        `json:"style"`
	Night NightSchedule `json:"night"`
}

// WeatherHour summarizes one upcoming hourly forecast entry.
type WeatherHour struct {
	Time string  `json:"time"`
	Temp float64 `json:"temp"`
	Icon string  `json:"icon"`
	Pop  int     `json:"pop,omitempty"`
}

// WeatherDay summarizes one upcoming daily forecast entry.
type WeatherDay struct {
	Date string  `json:"date"`
	Hi   float64 `json:"hi"`
	Lo   float64 `json:"lo"`
	Icon string  `json:"icon"`
	Pop  int     `json:"pop,omitempty"`
}

// WeatherInfo holds one fetched weather snapshot pushed to clients and cached per host_id.
type WeatherInfo struct {
	Temp      float64       `json:"temp"`
	Unit      string        `json:"unit"`
	Code      int           `json:"code"`
	Icon      string        `json:"icon"`
	Condition string        `json:"condition"`
	Hi        float64       `json:"hi"`
	Lo        float64       `json:"lo"`
	FeelsLike float64       `json:"feels_like"`
	City      string        `json:"city,omitempty"`
	FetchedAt int64         `json:"fetched_at"`
	Humidity  int           `json:"humidity,omitempty"`
	WindSpeed float64       `json:"wind_speed,omitempty"`
	UVIndex   float64       `json:"uv_index,omitempty"`
	Sunrise   string        `json:"sunrise,omitempty"`
	Sunset    string        `json:"sunset,omitempty"`
	AQI       int           `json:"aqi,omitempty"`
	AQILabel  string        `json:"aqi_label,omitempty"`
	PM25      float64       `json:"pm25,omitempty"`
	PM10      float64       `json:"pm10,omitempty"`
	Hourly    []WeatherHour `json:"hourly,omitempty"`
	Daily     []WeatherDay  `json:"daily,omitempty"`
}

// WeatherMessage delivers updated host weather over WebSocket without requiring telemetry frames.
type WeatherMessage struct {
	Type    string       `json:"type"`
	Weather *WeatherInfo `json:"weather,omitempty"`
}

// KVItem represents one compact key-value row (Fastfetch host cards and optional clock status bar).
type KVItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Color string `json:"color,omitempty"`
}

// CapacityBar represents one horizontal capacity bar inside a storage_ram composite widget.
type CapacityBar struct {
	Label    string  `json:"label"`
	Tag      string  `json:"tag,omitempty"`
	Value    string  `json:"value"`
	Progress float64 `json:"progress"`
	Level    string  `json:"level,omitempty"`
	Color    string  `json:"color,omitempty"`
	Group    string  `json:"group,omitempty"`
}

// LayoutMessage sends host metadata, active panel theme, optional launcher grid sizing, standby settings, and configured actions.
type LayoutMessage struct {
	Type     string           `json:"type"`
	Rev      uint64           `json:"rev"`
	Host     HostInfo         `json:"host"`
	Theme    string           `json:"theme,omitempty"`
	Launcher *LauncherGrid    `json:"launcher,omitempty"`
	Standby  *StandbySettings `json:"standby,omitempty"`
	Actions  []LayoutAction   `json:"actions"`
}

// MonitorPageFrame describes one template-arranged page in a FrameMessage.
type MonitorPageFrame struct {
	ID       string   `json:"id"`
	Title    string   `json:"title,omitempty"`
	Template string   `json:"template"`
	Cols     int      `json:"cols,omitempty"`
	Rows     int      `json:"rows,omitempty"`
	Widgets  []Widget `json:"widgets"`
}

// StatTile represents one compact metric cell inside a stats_quad widget.
type StatTile struct {
	Label    string   `json:"label"`
	Value    string   `json:"value"`
	Sub      string   `json:"sub,omitempty"`
	Progress *float64 `json:"progress,omitempty"`
	Level    string   `json:"level,omitempty"`
	Color    string   `json:"color,omitempty"`
}

// BatteryInfo carries optional host laptop battery status for the panel top bar.
type BatteryInfo struct {
	Pct      int  `json:"pct"`
	Charging bool `json:"charging,omitempty"`
}

// FrameMessage carries a diff-checked telemetry and custom widget snapshot.
type FrameMessage struct {
	Type                string             `json:"type"`
	Rev                 uint64             `json:"rev"`
	TS                  int64              `json:"ts"`
	UnreadNotifications int                `json:"unread_notifications,omitempty"`
	HostBattery         *BatteryInfo       `json:"host_battery,omitempty"`
	Widgets             []Widget           `json:"widgets"`
	Pages               []MonitorPageFrame `json:"pages,omitempty"`
}

// Widget represents a Server-Driven UI primitive rendered by native clients.
type Widget struct {
	ID            string             `json:"id"`
	Kind          string             `json:"kind"`
	X             int                `json:"x,omitempty"`
	Y             int                `json:"y,omitempty"`
	W             int                `json:"w,omitempty"`
	H             int                `json:"h,omitempty"`
	Label         string             `json:"label,omitempty"`
	Meta          string             `json:"meta,omitempty"`
	Badge         string             `json:"badge,omitempty"`
	Value         string             `json:"value,omitempty"`
	Unit          string             `json:"unit,omitempty"`
	Sub           string             `json:"sub,omitempty"`
	Progress      *float64           `json:"progress,omitempty"`
	Level         string             `json:"level,omitempty"`
	Color         string             `json:"color,omitempty"`
	ColorB        string             `json:"color_b,omitempty"`
	Borderless    bool               `json:"borderless,omitempty"`
	ALabel        string             `json:"a_label,omitempty"`
	AValue        string             `json:"a_value,omitempty"`
	BLabel        string             `json:"b_label,omitempty"`
	BValue        string             `json:"b_value,omitempty"`
	Body          string             `json:"body,omitempty"`
	Align         string             `json:"align,omitempty"`
	FontSize      string             `json:"font_size,omitempty"`
	Items         []LayoutAction     `json:"items,omitempty"`
	Density       string             `json:"density,omitempty"`
	GridCols      int                `json:"grid_cols,omitempty"`
	GridRows      int                `json:"grid_rows,omitempty"`
	Stats         []StatTile         `json:"stats,omitempty"`
	KVItems       []KVItem           `json:"kv_items,omitempty"`
	Bars          []CapacityBar      `json:"bars,omitempty"`
	Weather       *WeatherInfo       `json:"weather,omitempty"`
	WeatherMode   string             `json:"weather_mode,omitempty"`
	Media         *MediaInfo         `json:"media,omitempty"`
	Pomodoro      *PomodoroInfo      `json:"pomodoro,omitempty"`
	Photo         *PhotoInfo         `json:"photo,omitempty"`
	Notifications []NotificationItem `json:"notifications,omitempty"`
	UnreadCount   int                `json:"unread_count,omitempty"`
	Series        []int              `json:"series,omitempty"`
	SeriesB       []int              `json:"series_b,omitempty"`
	ShowSeconds   bool               `json:"show_seconds,omitempty"`
	ShowHostBar   bool               `json:"show_host_bar,omitempty"`
	Muted         bool               `json:"muted,omitempty"`
	Available     *bool              `json:"available,omitempty"`
}

// Validate checks that the widget conforms to the v1 primitive schema.
func (w *Widget) Validate() error {
	if strings.TrimSpace(w.ID) == "" {
		return fmt.Errorf("%w: missing id", ErrInvalidWidget)
	}
	if w.Kind == WidgetKindEmpty || w.Kind == WidgetKindClock || w.Kind == WidgetKindWeather ||
		w.Kind == WidgetKindMedia || w.Kind == WidgetKindPomodoro || w.Kind == WidgetKindNote ||
		w.Kind == WidgetKindPhoto || w.Kind == WidgetKindNotificationCenter {
		return nil
	}
	if w.Kind != WidgetKindStatsQuad && w.Kind != WidgetKindActionGrid && w.Kind != WidgetKindActionTile && strings.TrimSpace(w.Label) == "" {
		return fmt.Errorf("%w: missing label", ErrInvalidWidget)
	}
	if w.Density != "" && w.Density != "auto" && w.Density != "comfortable" && w.Density != "compact" {
		return fmt.Errorf("%w: invalid density %q", ErrInvalidWidget, w.Density)
	}
	if w.Level != "" && w.Level != LevelOK && w.Level != LevelWarn && w.Level != LevelCrit {
		return fmt.Errorf("%w: invalid level %q", ErrInvalidWidget, w.Level)
	}
	if w.Progress != nil && (*w.Progress < 0 || *w.Progress > 1) {
		return fmt.Errorf("%w: progress must be within [0, 1]", ErrInvalidWidget)
	}
	if err := validateSeries("series", w.Series); err != nil {
		return err
	}
	if err := validateSeries("series_b", w.SeriesB); err != nil {
		return err
	}

	switch w.Kind {
	case WidgetKindMetric, WidgetKindRing, WidgetKindVolume:
		if strings.TrimSpace(w.Value) == "" {
			return fmt.Errorf("%w: %s requires value", ErrInvalidWidget, w.Kind)
		}
	case WidgetKindHost:
		if strings.TrimSpace(w.Value) == "" {
			return fmt.Errorf("%w: host requires value", ErrInvalidWidget)
		}
	case WidgetKindSparkline:
		hasSingle := strings.TrimSpace(w.Value) != ""
		hasPair := strings.TrimSpace(w.AValue) != "" && strings.TrimSpace(w.BValue) != ""
		if !hasSingle && !hasPair {
			return fmt.Errorf("%w: sparkline requires value or a_value/b_value", ErrInvalidWidget)
		}
	case WidgetKindStatPair:
		if strings.TrimSpace(w.AValue) == "" || strings.TrimSpace(w.BValue) == "" {
			return fmt.Errorf("%w: stat_pair requires a_value and b_value", ErrInvalidWidget)
		}
	case WidgetKindStatsQuad:
		if len(w.Stats) == 0 || len(w.Stats) > 4 {
			return fmt.Errorf("%w: stats_quad requires 1..4 stats", ErrInvalidWidget)
		}
	case WidgetKindStorageRAM:
		if len(w.Bars) == 0 {
			return fmt.Errorf("%w: storage_ram requires at least one bar", ErrInvalidWidget)
		}
		for i := range w.Bars {
			b := &w.Bars[i]
			if b.Progress < 0 || b.Progress > 1 {
				return fmt.Errorf("%w: storage_ram bar[%d] progress out of [0, 1]", ErrInvalidWidget, i)
			}
			if b.Level != "" && b.Level != LevelOK && b.Level != LevelWarn && b.Level != LevelCrit {
				return fmt.Errorf("%w: storage_ram bar[%d] invalid level %q", ErrInvalidWidget, i, b.Level)
			}
		}
	case WidgetKindActionGrid:
		if len(w.Items) == 0 {
			return fmt.Errorf("%w: action_grid requires at least one item", ErrInvalidWidget)
		}
	case WidgetKindActionTile:
		if len(w.Items) != 1 {
			return fmt.Errorf("%w: action_tile requires exactly one item", ErrInvalidWidget)
		}
	case WidgetKindText:
		if strings.TrimSpace(w.Body) == "" {
			return fmt.Errorf("%w: text requires body", ErrInvalidWidget)
		}
	default:
		return fmt.Errorf("%w: unsupported kind %q", ErrInvalidWidget, w.Kind)
	}
	return nil
}

func validateSeries(field string, pts []int) error {
	if len(pts) > 120 {
		return fmt.Errorf("%w: %s exceeds 120 points", ErrInvalidWidget, field)
	}
	for _, v := range pts {
		if v < 0 || v > 100 {
			return fmt.Errorf("%w: %s value %d out of [0, 100]", ErrInvalidWidget, field, v)
		}
	}
	return nil
}

// ValidPage reports whether page is a recognized client.state page value.
func ValidPage(page string) bool {
	switch page {
	case PageCanvas, PageHome, PageMetrics, PageLauncher, PageClock, PageAsleep:
		return true
	default:
		return false
	}
}
