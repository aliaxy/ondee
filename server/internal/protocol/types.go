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
	PageMetrics  = "metrics"
	PageLauncher = "launcher"
	PageClock    = "clock"
	PageAsleep   = "asleep"
)

// Widget primitive kind constants.
const (
	WidgetKindMetric     = "metric"
	WidgetKindStatPair   = "stat_pair"
	WidgetKindActionGrid = "action_grid"
	WidgetKindText       = "text"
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

// LayoutMessage sends host metadata and configured launcher actions to clients.
type LayoutMessage struct {
	Type    string         `json:"type"`
	Rev     uint64         `json:"rev"`
	Host    HostInfo       `json:"host"`
	Actions []LayoutAction `json:"actions"`
}

// FrameMessage carries a diff-checked telemetry and custom widget snapshot.
type FrameMessage struct {
	Type    string   `json:"type"`
	Rev     uint64   `json:"rev"`
	TS      int64    `json:"ts"`
	Widgets []Widget `json:"widgets"`
}

// Widget represents a Server-Driven UI primitive rendered by native clients.
type Widget struct {
	ID       string         `json:"id"`
	Kind     string         `json:"kind"`
	Label    string         `json:"label"`
	Value    string         `json:"value,omitempty"`
	Unit     string         `json:"unit,omitempty"`
	Sub      string         `json:"sub,omitempty"`
	Progress *float64       `json:"progress,omitempty"`
	Level    string         `json:"level,omitempty"`
	ALabel   string         `json:"a_label,omitempty"`
	AValue   string         `json:"a_value,omitempty"`
	BLabel   string         `json:"b_label,omitempty"`
	BValue   string         `json:"b_value,omitempty"`
	Body     string         `json:"body,omitempty"`
	Items    []LayoutAction `json:"items,omitempty"`
}

// Validate checks that the widget conforms to the v1 primitive schema.
func (w *Widget) Validate() error {
	if strings.TrimSpace(w.ID) == "" {
		return fmt.Errorf("%w: missing id", ErrInvalidWidget)
	}
	if strings.TrimSpace(w.Label) == "" {
		return fmt.Errorf("%w: missing label", ErrInvalidWidget)
	}
	if w.Level != "" && w.Level != LevelOK && w.Level != LevelWarn && w.Level != LevelCrit {
		return fmt.Errorf("%w: invalid level %q", ErrInvalidWidget, w.Level)
	}
	if w.Progress != nil && (*w.Progress < 0 || *w.Progress > 1) {
		return fmt.Errorf("%w: progress must be within [0, 1]", ErrInvalidWidget)
	}

	switch w.Kind {
	case WidgetKindMetric:
		if strings.TrimSpace(w.Value) == "" {
			return fmt.Errorf("%w: metric requires value", ErrInvalidWidget)
		}
	case WidgetKindStatPair:
		if strings.TrimSpace(w.AValue) == "" || strings.TrimSpace(w.BValue) == "" {
			return fmt.Errorf("%w: stat_pair requires a_value and b_value", ErrInvalidWidget)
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

// ValidPage reports whether page is a recognized client.state page value.
func ValidPage(page string) bool {
	switch page {
	case PageMetrics, PageLauncher, PageClock, PageAsleep:
		return true
	default:
		return false
	}
}
