// Package tray abstracts the optional OS system tray icon lifecycle,
// falling back cleanly to headless CLI execution when built with CGO_ENABLED=0
// or when --no-tray is specified.
package tray

import "context"

// Hooks connects system tray actions and lifecycle callbacks to the core server.
type Hooks struct {
	Version            string
	AdminURL           string
	OpenAdmin          func()
	AutostartSupported bool
	AutostartEnabled   func() bool
	ToggleAutostart    func(enabled bool) error
	Events             <-chan struct{}
	OnStart            func() error
	OnStop             func()
}

// Run starts the server either inside the native tray event loop or headlessly
// when noTray is true or the current binary was built without tray support.
func Run(ctx context.Context, noTray bool, hooks *Hooks) error {
	if noTray {
		return runHeadless(ctx, hooks)
	}
	return runPlatform(ctx, hooks)
}

func runHeadless(ctx context.Context, hooks *Hooks) error {
	if hooks.OnStart != nil {
		if err := hooks.OnStart(); err != nil {
			return err
		}
	}
	defer func() {
		if hooks.OnStop != nil {
			hooks.OnStop()
		}
	}()
	<-ctx.Done()
	return nil
}
