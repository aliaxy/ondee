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

	// 1-level subdirectory app (e.g. /System/Applications/Utilities/Terminal.app) should be scanned.
	utilBundle := filepath.Join(appsDir, "Utilities", "DemoUtil.app")
	utilResDir := filepath.Join(utilBundle, "Contents", "Resources")
	if err := os.MkdirAll(utilResDir, 0o700); err != nil {
		t.Fatalf("mkdir util bundle: %v", err)
	}
	if err := os.WriteFile(filepath.Join(utilBundle, "Contents", "Info.plist"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleName</key><string>Demo Util</string><key>CFBundleIconFile</key><string>AppIcon</string></dict></plist>`), 0o600); err != nil {
		t.Fatalf("write util Info.plist: %v", err)
	}
	if err := os.WriteFile(filepath.Join(utilResDir, "AppIcon.png"), makeTestPNG(t), 0o600); err != nil {
		t.Fatalf("write util AppIcon.png: %v", err)
	}

	// Depth-2 app and nested helper .app inside an existing .app must be ignored.
	if err := os.MkdirAll(filepath.Join(appsDir, "Utilities", "Deep", "TooDeep.app", "Contents"), 0o700); err != nil {
		t.Fatalf("mkdir deep bundle: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(appBundle, "Contents", "Helpers", "InnerHelper.app", "Contents"), 0o700); err != nil {
		t.Fatalf("mkdir inner helper: %v", err)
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
	if len(apps) != 2 {
		t.Fatalf("expected 2 apps (top-level + 1-level Utilities), got %+v", apps)
	}
	if apps[0].ID != "demo-studio" || apps[0].Label != "Demo Studio" || apps[0].IconHash == "" {
		t.Fatalf("unexpected scanned app[0]: %+v", apps[0])
	}
	if apps[1].ID != "demo-util" || apps[1].Label != "Demo Util" || apps[1].IconHash == "" {
		t.Fatalf("unexpected scanned app[1]: %+v", apps[1])
	}
	if _, err := cache.GetPNG(apps[0].IconHash); err != nil {
		t.Fatalf("expected icon cached: %v", err)
	}
}

func TestExtractSystemBooksIconViaNSWorkspace(t *testing.T) {
	const booksApp = "/System/Applications/Books.app"
	if _, err := os.Stat(booksApp); err != nil {
		t.Skip("Books.app not present on this host")
	}

	cache, err := NewIconCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewIconCache: %v", err)
	}
	launcher := newDarwinLauncher(cache, slog.Default())

	hash, err := launcher.ExtractIcon(t.Context(), booksApp)
	if err != nil {
		t.Fatalf("ExtractIcon(Books.app): %v", err)
	}
	pngData, err := cache.GetPNG(hash)
	if err != nil {
		t.Fatalf("GetPNG(%s): %v", hash, err)
	}
	// Real NSWorkspace-rendered Books icon is ~6 KB (unlike the ~790B blank AppIcon.icns stub).
	if len(pngData) < 1500 {
		t.Fatalf("expected non-blank Books icon (>1500 bytes), got %d bytes", len(pngData))
	}
}
