//go:build !darwin && !windows

package platform

import (
	"context"
	"log/slog"
)

func newPlatform(icons *IconCache, _ *slog.Logger, _ platformOptions) (*Provider, error) {
	return &Provider{
		Collector: stubCollector{},
		Launcher:  stubLauncher{},
		System:    stubSystemController{},
		Media:     stubMediaController{},
		Autostart: stubAutostart{},
		Icons:     icons,
	}, nil
}

type stubCollector struct{}

func (stubCollector) Collect(context.Context) (Snapshot, error) { return Snapshot{}, ErrUnsupported }
func (stubCollector) Reset()                                    {}

type stubLauncher struct{}

func (stubLauncher) ScanApps(context.Context) ([]AppInfo, error) { return nil, ErrUnsupported }
func (stubLauncher) LaunchOrFocus(context.Context, string) (LaunchMode, error) {
	return "", ErrUnsupported
}

func (stubLauncher) LaunchAction(context.Context, string, string) (LaunchMode, error) {
	return "", ErrUnsupported
}

func (stubLauncher) ExtractIcon(context.Context, string) (string, error) { return "", ErrUnsupported }

type stubAutostart struct{}

func (stubAutostart) Supported() bool        { return false }
func (stubAutostart) Enabled() (bool, error) { return false, nil }
func (stubAutostart) SetEnabled(bool) error  { return ErrUnsupported }

type stubSystemController struct{}

func (stubSystemController) GetAudioState(context.Context) (AudioState, error) {
	return AudioState{Available: false}, nil
}

func (stubSystemController) AdjustVolume(context.Context, int) (AudioState, error) {
	return AudioState{}, ErrUnsupported
}

func (stubSystemController) SetVolume(context.Context, int) (AudioState, error) {
	return AudioState{}, ErrUnsupported
}

func (stubSystemController) ToggleMute(context.Context) (AudioState, error) {
	return AudioState{}, ErrUnsupported
}

func (stubSystemController) ExecuteSystemAction(context.Context, string) error { return ErrUnsupported }

type stubMediaController struct{}

func (stubMediaController) GetMediaState(context.Context) (MediaState, error) {
	return MediaState{Available: false, CanControl: false}, nil
}

func (stubMediaController) ControlMedia(context.Context, string) error { return ErrUnsupported }
func (stubMediaController) GetMediaArt(string) ([]byte, bool)          { return nil, false }
