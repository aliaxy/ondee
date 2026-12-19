//go:build windows

package platform

import "context"

type stubLauncher struct{}

func (stubLauncher) ScanApps(context.Context) ([]AppInfo, error) { return nil, ErrUnsupported }
func (stubLauncher) LaunchOrFocus(context.Context, string) (LaunchMode, error) {
	return "", ErrUnsupported
}

func (stubLauncher) ExtractIcon(context.Context, string) (string, error) { return "", ErrUnsupported }

type stubAutostart struct{}

func (stubAutostart) Supported() bool        { return false }
func (stubAutostart) Enabled() (bool, error) { return false, nil }
func (stubAutostart) SetEnabled(bool) error  { return ErrUnsupported }
