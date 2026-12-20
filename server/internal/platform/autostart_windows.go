//go:build windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	winRunRegPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	winRunValueName = "ondee"
)

type windowsAutostart struct {
	exeFn func() (string, error)
}

func newWindowsAutostart() *windowsAutostart {
	return &windowsAutostart{exeFn: os.Executable}
}

func (a *windowsAutostart) Supported() bool {
	return true
}

func (a *windowsAutostart) Enabled() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, winRunRegPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("open HKCU Run key: %w", err)
	}
	defer key.Close()

	val, _, err := key.GetStringValue(winRunValueName)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("read HKCU Run value: %w", err)
	}
	return strings.TrimSpace(val) != "", nil
}

func (a *windowsAutostart) SetEnabled(enabled bool) error {
	if !enabled {
		key, err := registry.OpenKey(registry.CURRENT_USER, winRunRegPath, registry.SET_VALUE)
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("open HKCU Run key: %w", err)
		}
		defer key.Close()

		if err := key.DeleteValue(winRunValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("delete HKCU Run value: %w", err)
		}
		return nil
	}

	exePath, err := a.exeFn()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	if resolved, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil {
		exePath = resolved
	}
	exePath = filepath.Clean(exePath)
	if isEphemeralBinary(exePath) {
		return ErrEphemeralExecutable
	}

	key, _, err := registry.CreateKey(registry.CURRENT_USER, winRunRegPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open/create HKCU Run key: %w", err)
	}
	defer key.Close()

	return key.SetStringValue(winRunValueName, formatWindowsRunCommand(exePath))
}

func formatWindowsRunCommand(exePath string) string {
	return fmt.Sprintf("%q --background", exePath)
}
