//go:build (darwin && cgo) || windows

package tray

import (
	"context"
	"strings"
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
		applyPlatformIcon()
		systray.SetTooltip("ondee desk panel server")

		if hooks.OnStart != nil {
			if err := hooks.OnStart(); err != nil {
				startErr = err
				systray.Quit()
				return
			}
		}

		statusTitle := formatStatusTitle(hooks.Version, hooks.AdminURL)
		mStatus := systray.AddMenuItem(statusTitle, "Local console address")
		mStatus.Disable()

		mOpen := systray.AddMenuItem("Open ondee Console", "Open ondee console in default browser")

		var mAuto *systray.MenuItem
		if hooks.AutostartSupported {
			checked := hooks.AutostartEnabled != nil && hooks.AutostartEnabled()
			mAuto = systray.AddMenuItemCheckbox("Launch at Login", "Start ondee automatically at login", checked)
		}

		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit ondee", "Stop ondee server")

		go func() {
			eventsCh := hooks.Events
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
							syncCheckbox(mAuto, next)
						}
					}
				case _, ok := <-eventsCh:
					if !ok {
						eventsCh = nil
						continue
					}
					if mAuto != nil && hooks.AutostartEnabled != nil {
						syncCheckbox(mAuto, hooks.AutostartEnabled())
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

func formatStatusTitle(version, adminURL string) string {
	ver := strings.TrimSpace(version)
	prefix := "ondee"
	if ver != "" && ver != "dev" {
		if strings.HasPrefix(ver, "v") {
			prefix = "ondee " + ver
		} else {
			prefix = "ondee v" + ver
		}
	}
	if adminURL != "" {
		return prefix + " — " + adminURL
	}
	return prefix + " running"
}

func syncCheckbox(item *systray.MenuItem, checked bool) {
	if checked {
		item.Check()
	} else {
		item.Uncheck()
	}
}
