//go:build darwin

package platform

import (
	"context"
	"os/exec"
	"time"
)

// OpenFolder opens a local directory in macOS Finder.
func OpenFolder(ctx context.Context, dir string) error {
	runCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return exec.CommandContext(runCtx, "/usr/bin/open", dir).Run()
}

// OpenAccessibilitySettings opens the macOS Privacy & Security -> Accessibility pane.
func OpenAccessibilitySettings(ctx context.Context) error {
	runCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return exec.CommandContext(
		runCtx,
		"/usr/bin/open",
		"x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility",
	).Run()
}
