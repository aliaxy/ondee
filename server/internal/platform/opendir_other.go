//go:build !darwin && !windows

package platform

import (
	"context"
	"os/exec"
	"time"
)

// OpenFolder opens a local directory using xdg-open on Linux/BSD systems.
func OpenFolder(ctx context.Context, dir string) error {
	runCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return exec.CommandContext(runCtx, "xdg-open", dir).Run()
}
