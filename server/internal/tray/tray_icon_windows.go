//go:build windows

package tray

import "fyne.io/systray"

func applyPlatformIcon() {
	systray.SetIcon(buildWindowsIconICO())
}
