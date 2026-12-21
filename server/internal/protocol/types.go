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
	PageHome     = "home"
	PageMetrics  = "metrics"
	PageLauncher = "launcher"
	PageClock    = "clock"
	PageAsleep   = "asleep"
)

// Widget primitive kind constants.
const (
	WidgetKindMetric     = "metric"
	WidgetKindRing       = "ring"
	WidgetKindSparkline  = "sparkline"
	WidgetKindStatPair   = "stat_pair"
	WidgetKindStatsQuad  = "stats_quad"
	WidgetKindHost       = "host"
	WidgetKindVolume     = "volume"
	WidgetKindClock      = "clock"
	WidgetKindActionGrid = "action_grid"
	WidgetKindText       = "text"
	WidgetKindEmpty      = "empty"
)

// Monitor page template constants.
const (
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

// ClientMessage represents inbound WebSocket messages from an Android client.
type ClientMessage struct {
	Type string `json:"type"`
	Page string `json:"page,omitempty"`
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

// LayoutMessage sends host metadata, optional launcher grid sizing, and configured actions.
type LayoutMessage struct {
	Type     string         `json:"type"`
	Rev      uint64         `json:"rev"`
	Host     HostInfo       `json:"host"`
	Launcher *LauncherGrid  `json:"launcher,omitempty"`
	Actions  []LayoutAction `json:"actions"`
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
	Label string `json:"label"`
	Value string `json:"value"`
	Level string `json:"level,omitempty"`
	Color string `json:"color,omitempty"`
}

// FrameMessage carries a diff-checked telemetry and custom widget snapshot.
type FrameMessage struct {
	Type    string             `json:"type"`
	Rev     uint64             `json:"rev"`
	TS      int64              `json:"ts"`
	Widgets []Widget           `json:"widgets"`
	Pages   []MonitorPageFrame `json:"pages,omitempty"`
}

// Widget represents a Server-Driven UI primitive rendered by native clients.
type Widget struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	X           int            `json:"x,omitempty"`
	Y           int            `json:"y,omitempty"`
	W           int            `json:"w,omitempty"`
	H           int            `json:"h,omitempty"`
	Label       string         `json:"label,omitempty"`
	Value       string         `json:"value,omitempty"`
	Unit        string         `json:"unit,omitempty"`
	Sub         string         `json:"sub,omitempty"`
	Progress    *float64       `json:"progress,omitempty"`
	Level       string         `json:"level,omitempty"`
	Color       string         `json:"color,omitempty"`
	ALabel      string         `json:"a_label,omitempty"`
	AValue      string         `json:"a_value,omitempty"`
	BLabel      string         `json:"b_label,omitempty"`
	BValue      string         `json:"b_value,omitempty"`
	Body        string         `json:"body,omitempty"`
	Items       []LayoutAction `json:"items,omitempty"`
	Stats       []StatTile     `json:"stats,omitempty"`
	Series      []int          `json:"series,omitempty"`
	SeriesB     []int          `json:"series_b,omitempty"`
	ShowSeconds bool           `json:"show_seconds,omitempty"`
	Muted       bool           `json:"muted,omitempty"`
	Available   *bool          `json:"available,omitempty"`
}

// Validate checks that the widget conforms to the v1 primitive schema.
func (w *Widget) Validate() error {
	if strings.TrimSpace(w.ID) == "" {
		return fmt.Errorf("%w: missing id", ErrInvalidWidget)
	}
	if w.Kind == WidgetKindEmpty || w.Kind == WidgetKindClock {
		return nil
	}
	if w.Kind != WidgetKindStatsQuad && w.Kind != WidgetKindActionGrid && strings.TrimSpace(w.Label) == "" {
		return fmt.Errorf("%w: missing label", ErrInvalidWidget)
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
	case WidgetKindActionGrid:
		if len(w.Items) == 0 {
			return fmt.Errorf("%w: action_grid requires at least one item", ErrInvalidWidget)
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
	case PageHome, PageMetrics, PageLauncher, PageClock, PageAsleep:
		return true
	default:
		return false
	}
}
