package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSharedPlatformHelpers(t *testing.T) {
	if bytesPerGiB != 1024*1024*1024 {
		t.Fatalf("unexpected bytesPerGiB: %d", bytesPerGiB)
	}
	if clampPercent(-5) != 0 || clampPercent(42.5) != 42.5 || clampPercent(150) != 100 {
		t.Fatal("unexpected clampPercent behavior")
	}
	if got := firstNonEmpty("  ", "", "VS Code", "fallback"); got != "VS Code" {
		t.Fatalf("firstNonEmpty = %q, want %q", got, "VS Code")
	}
	if got := slugifyAppID("Visual Studio Code 1.96!"); got != "visual-studio-code-1-96" {
		t.Fatalf("slugifyAppID = %q", got)
	}
	if got := slugifyAppID("!!!"); got != "app" {
		t.Fatalf("slugifyAppID empty fallback = %q", got)
	}

	tmpPath := filepath.Join(os.TempDir(), "go-build999", "exe", "ondee")
	if !isEphemeralBinary(tmpPath) {
		t.Fatalf("expected %q to be detected as ephemeral", tmpPath)
	}
	if isEphemeralBinary(filepath.Join("opt", "ondee", "ondee")) {
		t.Fatal("expected normal install path not to be ephemeral")
	}
}
