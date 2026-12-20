//go:build darwin

package platform

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDarwinAutostartLifecycleAndGuard(t *testing.T) {
	agentsDir := filepath.Join(t.TempDir(), "LaunchAgents")

	// Guard against temporary go-run binaries.
	tmpBin := filepath.Join(t.TempDir(), "go-build1234", "exe", "ondee")
	if err := os.MkdirAll(filepath.Dir(tmpBin), 0o700); err != nil {
		t.Fatalf("mkdir tmpBin: %v", err)
	}
	if err := os.WriteFile(tmpBin, []byte("bin"), 0o600); err != nil {
		t.Fatalf("write tmpBin: %v", err)
	}
	aTmp := &darwinAutostart{
		agentsDir: agentsDir,
		exeFn:     func() (string, error) { return tmpBin, nil },
	}
	if err := aTmp.SetEnabled(true); !errors.Is(err, ErrEphemeralExecutable) {
		t.Fatalf("expected ErrEphemeralExecutable, got %v", err)
	}

	// Normal installed path succeeds.
	installDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}
	_ = installDir
	var calls []string
	a := &darwinAutostart{
		agentsDir: agentsDir,
		exeFn:     func() (string, error) { return "/usr/bin/true", nil },
		uidFn:     func() int { return 501 },
		launchctlFn: func(args ...string) error {
			calls = append(calls, strings.Join(args, " "))
			return nil
		},
	}

	enabled, err := a.Enabled()
	if err != nil || enabled {
		t.Fatalf("expected disabled initially: enabled=%v err=%v", enabled, err)
	}

	if err := a.SetEnabled(true); err != nil {
		t.Fatalf("SetEnabled(true): %v", err)
	}
	enabled, err = a.Enabled()
	if err != nil || !enabled {
		t.Fatalf("expected enabled after SetEnabled(true): enabled=%v err=%v", enabled, err)
	}

	raw, err := os.ReadFile(filepath.Join(agentsDir, launchAgentFileName))
	if err != nil {
		t.Fatalf("read plist: %v", err)
	}
	if !bytes.Contains(raw, []byte("<string>dev.ondee.server</string>")) ||
		!bytes.Contains(raw, []byte("<string>--background</string>")) ||
		!bytes.Contains(raw, []byte("<true/>")) {
		t.Fatalf("unexpected plist contents:\n%s", raw)
	}

	if err := a.SetEnabled(false); err != nil {
		t.Fatalf("SetEnabled(false): %v", err)
	}
	enabled, err = a.Enabled()
	if err != nil || enabled {
		t.Fatalf("expected disabled after SetEnabled(false): enabled=%v err=%v", enabled, err)
	}

	wantCalls := []string{
		"enable gui/501/dev.ondee.server",
		"disable gui/501/dev.ondee.server",
	}
	if !slices.Equal(calls, wantCalls) {
		t.Fatalf("launchctl calls = %v, want %v", calls, wantCalls)
	}
}
