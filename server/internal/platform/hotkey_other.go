//go:build !windows && !darwin

package platform

import "github.com/aliaxy/ondee/server/internal/config"

// HotkeyAccessibilityStatus reports OS hotkey injection readiness.
func HotkeyAccessibilityStatus() (supported, granted bool, detail string) {
	return false, false, "hotkey macros are supported on Windows and macOS"
}

func sendHotkeyChord(_ config.ParsedHotkeyChord) error {
	return ErrUnsupported
}
