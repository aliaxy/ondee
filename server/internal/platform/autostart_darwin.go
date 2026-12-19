//go:build darwin

package platform

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	launchAgentLabel    = "dev.ondee.server"
	launchAgentFileName = launchAgentLabel + ".plist"
)

// ErrEphemeralExecutable is returned when attempting to register a temporary
// binary (such as `go run`) as a login autostart item.
var ErrEphemeralExecutable = errors.New("refusing to enable autostart for temporary go-run executable")

type darwinAutostart struct {
	agentsDir string
	exeFn     func() (string, error)
}

func newDarwinAutostart() (*darwinAutostart, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home dir: %w", err)
	}
	return &darwinAutostart{
		agentsDir: filepath.Join(home, "Library", "LaunchAgents"),
		exeFn:     os.Executable,
	}, nil
}

func (a *darwinAutostart) Supported() bool {
	return true
}

func (a *darwinAutostart) Enabled() (bool, error) {
	_, err := os.Stat(filepath.Join(a.agentsDir, launchAgentFileName))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (a *darwinAutostart) SetEnabled(enabled bool) error {
	plistPath := filepath.Join(a.agentsDir, launchAgentFileName)
	if !enabled {
		err := os.Remove(plistPath)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	exePath, err := a.exeFn()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	exePath, err = filepath.EvalSymlinks(exePath)
	if err != nil {
		return fmt.Errorf("resolve executable symlinks: %w", err)
	}
	if isEphemeralBinary(exePath) {
		return ErrEphemeralExecutable
	}

	if err := os.MkdirAll(a.agentsDir, 0o700); err != nil {
		return fmt.Errorf("create LaunchAgents dir: %w", err)
	}
	content := renderLaunchAgentPlist(launchAgentLabel, exePath)
	return os.WriteFile(plistPath, content, 0o600)
}

func isEphemeralBinary(exePath string) bool {
	clean := filepath.Clean(exePath)
	tmp := filepath.Clean(os.TempDir())
	if strings.HasPrefix(clean, tmp+string(filepath.Separator)) {
		return true
	}
	return strings.Contains(clean, string(filepath.Separator)+"go-build")
}

func renderLaunchAgentPlist(label, exePath string) []byte {
	var escapedExe bytes.Buffer
	_ = xml.EscapeText(&escapedExe, []byte(exePath))
	var escapedLabel bytes.Buffer
	_ = xml.EscapeText(&escapedLabel, []byte(label))

	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <false/>
</dict>
</plist>
`, escapedLabel.String(), escapedExe.String())
}
