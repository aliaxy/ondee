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

	// Custom action target validators.
	if _, err := ValidateURLTarget("https://github.com/aliaxy/ondee"); err != nil {
		t.Fatalf("expected valid https URL: %v", err)
	}
	for _, bad := range []string{"", "file:///etc/passwd", "javascript:alert(1)", "https://"} {
		if _, err := ValidateURLTarget(bad); err == nil {
			t.Fatalf("expected invalid URL %q to fail", bad)
		}
	}
	dir := t.TempDir()
	if _, err := ValidateFolderTarget(dir); err != nil {
		t.Fatalf("expected valid folder %q: %v", dir, err)
	}
	if _, err := ValidateFolderTarget("relative/dir"); err == nil {
		t.Fatal("expected relative folder path to fail")
	}
	if _, err := ValidateCommandTarget("echo hello"); err != nil {
		t.Fatalf("expected valid command: %v", err)
	}
	if _, err := ValidateCommandTarget("   "); err == nil {
		t.Fatal("expected blank command to fail")
	}
}
