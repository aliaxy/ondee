//go:build darwin

package platform

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestParsePlistAndScanAppDirs(t *testing.T) {
	appsDir := t.TempDir()
	appBundle := filepath.Join(appsDir, "DemoApp.app")
	resDir := filepath.Join(appBundle, "Contents", "Resources")
	if err := os.MkdirAll(resDir, 0o700); err != nil {
		t.Fatalf("mkdir bundle: %v", err)
	}

	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDisplayName</key>
  <string>Demo Studio</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
</dict>
</plist>`
	if err := os.WriteFile(filepath.Join(appBundle, "Contents", "Info.plist"), []byte(plist), 0o600); err != nil {
		t.Fatalf("write Info.plist: %v", err)
	}
	if err := os.WriteFile(filepath.Join(resDir, "AppIcon.png"), makeTestPNG(t), 0o600); err != nil {
		t.Fatalf("write AppIcon.png: %v", err)
	}

	cache, err := NewIconCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewIconCache: %v", err)
	}
	launcher := newDarwinLauncher(cache, slog.Default())

	apps, err := launcher.scanAppDirs(t.Context(), []string{appsDir})
	if err != nil {
		t.Fatalf("scanAppDirs: %v", err)
	}
	if len(apps) != 1 {
		t.Fatalf("expected 1 app, got %+v", apps)
	}
	if apps[0].ID != "demo-studio" || apps[0].Label != "Demo Studio" || apps[0].IconHash == "" {
		t.Fatalf("unexpected scanned app: %+v", apps[0])
	}
	if _, err := cache.GetPNG(apps[0].IconHash); err != nil {
		t.Fatalf("expected icon cached: %v", err)
	}
}
