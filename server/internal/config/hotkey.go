package config

import (
	"fmt"
	"strings"
)

// Hotkey macro bounds and defaults.
const (
	DefaultHotkeyDelayMS = 80
	MaxHotkeySteps       = 5
	MaxHotkeyDelayMS     = 2000
)

// HotkeyStep defines one key chord step inside a sequential hotkey macro action.
type HotkeyStep struct {
	Keys    string `yaml:"keys" json:"keys"`
	DelayMS int    `yaml:"delay_ms,omitempty" json:"delay_ms,omitempty"`
}

// ParsedHotkeyChord holds canonical modifiers and primary key for a single hotkey step.
type ParsedHotkeyChord struct {
	Ctrl  bool
	Alt   bool
	Shift bool
	Meta  bool
	Key   string
}

// String formats the chord in canonical order: ctrl+alt+shift+meta+<key>.
func (p ParsedHotkeyChord) String() string {
	parts := make([]string, 0, 5)
	if p.Ctrl {
		parts = append(parts, "ctrl")
	}
	if p.Alt {
		parts = append(parts, "alt")
	}
	if p.Shift {
		parts = append(parts, "shift")
	}
	if p.Meta {
		parts = append(parts, "meta")
	}
	if p.Key != "" {
		parts = append(parts, p.Key)
	}
	return strings.Join(parts, "+")
}

// ParseHotkeyChord validates and normalizes a key chord string such as "ctrl+shift+m" or "meta+d".
// Bare modifier combinations and dangerous system-reserved chords (ctrl+alt+delete) are rejected.
func ParseHotkeyChord(raw string) (ParsedHotkeyChord, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ParsedHotkeyChord{}, fmt.Errorf("empty hotkey chord")
	}
	tokens := strings.Split(trimmed, "+")
	var parsed ParsedHotkeyChord
	for _, tok := range tokens {
		t := strings.ToLower(strings.TrimSpace(tok))
		if t == "" {
			return ParsedHotkeyChord{}, fmt.Errorf("empty key token in chord %q", raw)
		}
		switch t {
		case "ctrl", "control":
			parsed.Ctrl = true
		case "alt", "option", "opt":
			parsed.Alt = true
		case "shift":
			parsed.Shift = true
		case "meta", "cmd", "command", "win", "windows", "super":
			parsed.Meta = true
		default:
			key, ok := normalizeHotkeyPrimaryKey(t)
			if !ok {
				return ParsedHotkeyChord{}, fmt.Errorf("unsupported key %q in chord %q", tok, raw)
			}
			if parsed.Key != "" {
				return ParsedHotkeyChord{}, fmt.Errorf("multiple primary keys in chord %q", raw)
			}
			parsed.Key = key
		}
	}
	if parsed.Key == "" {
		return ParsedHotkeyChord{}, fmt.Errorf("hotkey chord %q must include a non-modifier key", raw)
	}
	if parsed.Ctrl && parsed.Alt && !parsed.Shift && !parsed.Meta && parsed.Key == "delete" {
		return ParsedHotkeyChord{}, fmt.Errorf("hotkey chord %q is blocked for safety", raw)
	}
	return parsed, nil
}

// NormalizeHotkeySteps canonicalizes hotkey steps and synthesizes a readable summary target string.
func NormalizeHotkeySteps(steps []HotkeyStep, fallbackTarget string) ([]HotkeyStep, string) {
	if len(steps) == 0 && strings.TrimSpace(fallbackTarget) != "" {
		steps = []HotkeyStep{{Keys: strings.TrimSpace(fallbackTarget)}}
	}
	out := make([]HotkeyStep, 0, len(steps))
	summaries := make([]string, 0, len(steps))
	for i := range steps {
		st := HotkeyStep{
			Keys:    strings.ToLower(strings.TrimSpace(steps[i].Keys)),
			DelayMS: steps[i].DelayMS,
		}
		if st.DelayMS < 0 {
			st.DelayMS = 0
		}
		if parsed, err := ParseHotkeyChord(st.Keys); err == nil {
			st.Keys = parsed.String()
		}
		if st.Keys != "" {
			summaries = append(summaries, st.Keys)
		}
		out = append(out, st)
	}
	if len(summaries) == 0 {
		return out, strings.TrimSpace(fallbackTarget)
	}
	return out, strings.Join(summaries, " → ")
}

// ValidateHotkeySteps verifies step count, chord validity, and per-step delay bounds.
func ValidateHotkeySteps(steps []HotkeyStep) error {
	if len(steps) == 0 {
		return fmt.Errorf("hotkey action requires 1..%d steps", MaxHotkeySteps)
	}
	if len(steps) > MaxHotkeySteps {
		return fmt.Errorf("hotkey action exceeds max %d steps", MaxHotkeySteps)
	}
	for i := range steps {
		if _, err := ParseHotkeyChord(steps[i].Keys); err != nil {
			return fmt.Errorf("step[%d]: %w", i, err)
		}
		if steps[i].DelayMS < 0 || steps[i].DelayMS > MaxHotkeyDelayMS {
			return fmt.Errorf("step[%d]: delay_ms must be 0..%d", i, MaxHotkeyDelayMS)
		}
	}
	return nil
}

func normalizeHotkeyPrimaryKey(token string) (string, bool) {
	if len(token) == 1 {
		ch := token[0]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			return token, true
		}
	}
	switch token {
	case "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12":
		return token, true
	case "enter", "return":
		return "enter", true
	case "tab":
		return "tab", true
	case "space", "spacebar":
		return "space", true
	case "esc", "escape":
		return "esc", true
	case "backspace", "bs":
		return "backspace", true
	case "delete", "del":
		return "delete", true
	case "insert", "ins":
		return "insert", true
	case "home", "end", "pageup", "pagedown", "up", "down", "left", "right":
		return token, true
	case "pgup":
		return "pageup", true
	case "pgdn":
		return "pagedown", true
	case "arrowup":
		return "up", true
	case "arrowdown":
		return "down", true
	case "arrowleft":
		return "left", true
	case "arrowright":
		return "right", true
	case "minus", "-":
		return "minus", true
	case "equal", "=":
		return "equal", true
	case "bracketleft", "[":
		return "bracketleft", true
	case "bracketright", "]":
		return "bracketright", true
	case "backslash", `\`:
		return "backslash", true
	case "semicolon", ";":
		return "semicolon", true
	case "quote", "'":
		return "quote", true
	case "comma", ",":
		return "comma", true
	case "period", ".":
		return "period", true
	case "slash", "/":
		return "slash", true
	case "grave", "`", "backquote":
		return "grave", true
	case "printscreen", "prtsc":
		return "printscreen", true
	case "media_play_pause", "media_next", "media_prev", "volume_up", "volume_down", "volume_mute":
		return token, true
	default:
		return "", false
	}
}
