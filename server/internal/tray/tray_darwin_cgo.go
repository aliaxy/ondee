//go:build darwin && cgo

package tray

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"sync"

	"fyne.io/systray"
)

// Supported reports whether this binary was compiled with native system tray support.
func Supported() bool {
	return true
}

func runPlatform(ctx context.Context, hooks *Hooks) error {
	var (
		startErr error
		stopOnce sync.Once
	)
	stop := func() {
		stopOnce.Do(func() {
			if hooks.OnStop != nil {
				hooks.OnStop()
			}
		})
	}

	onReady := func() {
		icon := buildTemplateIconPNG()
		systray.SetTemplateIcon(icon, icon)
		systray.SetTooltip("ondee desk panel server")

		if hooks.OnStart != nil {
			if err := hooks.OnStart(); err != nil {
				startErr = err
				systray.Quit()
				return
			}
		}

		statusTitle := "ondee running"
		if hooks.AdminURL != "" {
			statusTitle = "ondee — " + hooks.AdminURL
		}
		mStatus := systray.AddMenuItem(statusTitle, "Admin UI address")
		mStatus.Disable()

		mOpen := systray.AddMenuItem("Open Admin UI", "Open web settings in default browser")

		var mAuto *systray.MenuItem
		if hooks.AutostartSupported {
			checked := hooks.AutostartEnabled != nil && hooks.AutostartEnabled()
			mAuto = systray.AddMenuItemCheckbox("Launch at Login", "Start ondee automatically at login", checked)
		}

		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit ondee", "Stop ondee server")

		go func() {
			for {
				var autoCh <-chan struct{}
				if mAuto != nil {
					autoCh = mAuto.ClickedCh
				}
				select {
				case <-ctx.Done():
					systray.Quit()
					return
				case <-mOpen.ClickedCh:
					if hooks.OpenAdmin != nil {
						hooks.OpenAdmin()
					}
				case <-autoCh:
					if mAuto != nil && hooks.ToggleAutostart != nil {
						next := !mAuto.Checked()
						if err := hooks.ToggleAutostart(next); err == nil {
							if next {
								mAuto.Check()
							} else {
								mAuto.Uncheck()
							}
						}
					}
				case <-mQuit.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}

	systray.Run(onReady, stop)
	stop()
	return startErr
}

// buildTemplateIconPNG renders a crisp 22x22 monochrome desk-panel template glyph.
func buildTemplateIconPNG() []byte {
	const size = 22
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{R: 0, G: 0, B: 0, A: 255}

	// Outer display bezel (x: 2..19, y: 4..15)
	for x := 2; x <= 19; x++ {
		img.SetNRGBA(x, 4, ink)
		img.SetNRGBA(x, 5, ink)
		img.SetNRGBA(x, 14, ink)
		img.SetNRGBA(x, 15, ink)
	}
	for y := 4; y <= 15; y++ {
		img.SetNRGBA(2, y, ink)
		img.SetNRGBA(3, y, ink)
		img.SetNRGBA(18, y, ink)
		img.SetNRGBA(19, y, ink)
	}
	// Two small metric bars inside display
	for x := 6; x <= 12; x++ {
		img.SetNRGBA(x, 8, ink)
		img.SetNRGBA(x, 9, ink)
	}
	for x := 6; x <= 15; x++ {
		img.SetNRGBA(x, 11, ink)
		img.SetNRGBA(x, 12, ink)
	}
	// Stand base
	for x := 7; x <= 14; x++ {
		img.SetNRGBA(x, 18, ink)
		img.SetNRGBA(x, 19, ink)
	}
	img.SetNRGBA(10, 16, ink)
	img.SetNRGBA(11, 16, ink)
	img.SetNRGBA(10, 17, ink)
	img.SetNRGBA(11, 17, ink)

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
