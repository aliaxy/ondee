//go:build !(darwin && cgo) && !windows

package tray

import "context"

// Supported reports whether this binary was compiled with native system tray support.
func Supported() bool {
	return false
}

func runPlatform(ctx context.Context, hooks *Hooks) error {
	return runHeadless(ctx, hooks)
}
