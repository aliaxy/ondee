package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportBundleSanitizedAndImportModes(t *testing.T) {
	cfg := Default()
	cfg.UI.Theme = ThemeBruine
	cfg.Standby.Night.Theme = ThemeSerein
	cfg.Actions = []Action{
		{ID: "steam", Kind: ActionKindApp, Label: "Steam", Target: `C:\Program Files\Steam\steam.exe`, Icon: "deadbeef1234"},
		{ID: "mute", Kind: ActionKindHotkey, Label: "Mute", Steps: []HotkeyStep{{Keys: "meta+shift+m", DelayMS: 80}}, Icon: "sys:kind_hotkey"},
		{ID: "unused", Kind: ActionKindURL, Label: "Docs", Target: "https://example.com"},
	}
	cfg.Pages = append(cfg.Pages, CanvasPage{
		ID:    "work",
		Title: "Work",
		Cols:  12,
		Rows:  4,
		Cards: []CanvasCard{
			{ID: "t1", Type: CanvasCardActionTile, X: 0, Y: 0, W: 3, H: 2, ActionID: "steam"},
			{ID: "t2", Type: CanvasCardActionTile, X: 3, Y: 0, W: 3, H: 2, ActionID: "mute"},
		},
	})
	cfg.Normalize()

	// 1. Page export includes only referenced actions and strips non-sys icon hashes.
	pageBundle, err := BuildExportBundle(&cfg, BundleModePage, "work", "windows")
	if err != nil {
		t.Fatalf("BuildExportBundle page: %v", err)
	}
	if len(pageBundle.Pages) != 1 || len(pageBundle.Actions) != 2 {
		t.Fatalf("expected 1 page and 2 referenced actions, got pages=%d actions=%d", len(pageBundle.Pages), len(pageBundle.Actions))
	}
	if pageBundle.Actions[0].Icon != "" {
		t.Fatalf("expected non-sys icon hash stripped on export, got %q", pageBundle.Actions[0].Icon)
	}
	if pageBundle.Actions[1].Icon != "sys:kind_hotkey" {
		t.Fatalf("expected sys: icon preserved, got %q", pageBundle.Actions[1].Icon)
	}

	// 2. Full export must never contain secrets or host bind addresses.
	fullBundle, err := BuildExportBundle(&cfg, BundleModeFull, "", "windows")
	if err != nil {
		t.Fatalf("BuildExportBundle full: %v", err)
	}
	rawJSON, err := json.Marshal(fullBundle)
	if err != nil {
		t.Fatalf("marshal full bundle: %v", err)
	}
	for _, forbidden := range []string{"admin_addr", "tls_addr", "device_id", "token"} {
		if strings.Contains(string(rawJSON), forbidden) {
			t.Fatalf("sanitized export must not contain %q", forbidden)
		}
	}

	// 3. Cross-OS import (windows -> darwin) produces non-blocking warnings for missing app and meta hotkey.
	targetCfg := Default()
	targetCfg.HostName = "MY-MAC"
	targetCfg.AdminAddr = "127.0.0.1:9190"
	nextFull, prevFull, err := AnalyzeImportBundle(&targetCfg, fullBundle, "darwin", func(string) bool { return false })
	if err != nil {
		t.Fatalf("AnalyzeImportBundle full: %v", err)
	}
	if !prevFull.WillBackup || len(prevFull.Warnings) != 2 {
		t.Fatalf("expected WillBackup=true and 2 warnings, got %+v", prevFull)
	}
	if nextFull.HostName != "MY-MAC" || nextFull.AdminAddr != "127.0.0.1:9190" {
		t.Fatalf("full import must preserve host-local identity/binds, got host=%q addr=%q", nextFull.HostName, nextFull.AdminAddr)
	}
	if nextFull.UI.Theme != ThemeBruine || nextFull.Standby.Night.Theme != ThemeSerein {
		t.Fatalf("full import did not restore theme settings: %+v %+v", nextFull.UI, nextFull.Standby.Night)
	}

	// 4. Page import appends with deduplicated page ID without wiping existing pages.
	nextPage, prevPage, err := AnalyzeImportBundle(&cfg, pageBundle, "darwin", func(string) bool { return false })
	if err != nil {
		t.Fatalf("AnalyzeImportBundle page: %v", err)
	}
	if prevPage.WillBackup || len(nextPage.Pages) != len(cfg.Pages)+1 {
		t.Fatalf("expected page append without backup, pages=%d prev=%+v", len(nextPage.Pages), prevPage)
	}
	if nextPage.Pages[len(nextPage.Pages)-1].ID != "work-2" {
		t.Fatalf("expected deduplicated page ID work-2, got %q", nextPage.Pages[len(nextPage.Pages)-1].ID)
	}

	// 5. BackupConfigFile creates config.yaml.bak verbatim.
	dir := t.TempDir()
	if err := SaveAtomic(dir, &cfg); err != nil {
		t.Fatalf("SaveAtomic: %v", err)
	}
	if err := BackupConfigFile(dir); err != nil {
		t.Fatalf("BackupConfigFile: %v", err)
	}
	bakData, err := os.ReadFile(filepath.Join(dir, ConfigBackupFileName))
	if err != nil || len(bakData) == 0 {
		t.Fatalf("expected non-empty config.yaml.bak, err=%v len=%d", err, len(bakData))
	}
}
