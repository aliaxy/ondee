//go:build darwin && cgo

package tray

import "fyne.io/systray"

func applyPlatformIcon() {
	icon := buildTemplateIconPNG()
	systray.SetTemplateIcon(icon, icon)
}
