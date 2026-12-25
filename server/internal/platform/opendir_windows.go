//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modShell32OpenDir = windows.NewLazySystemDLL("shell32.dll")
	procOpenDirShellW = modShell32OpenDir.NewProc("ShellExecuteW")
)

const openDirSWShowNormal = 1

// OpenFolder opens a local directory in Windows Explorer via ShellExecuteW.
func OpenFolder(ctx context.Context, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	pathPtr, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	r, _, callErr := procOpenDirShellW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		0,
		openDirSWShowNormal,
	)
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW open folder failed (%d): %w", r, callErr)
	}
	return nil
}

// OpenAccessibilitySettings is only applicable on macOS.
func OpenAccessibilitySettings(_ context.Context) error {
	return errors.New("accessibility settings shortcut is only available on macOS")
}
