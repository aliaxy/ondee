package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCanvasDefaultsPresetsAndValidation(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if len(cfg.Pages) != 2 {
		t.Fatalf("expected 2 default canvas pages, got %d", len(cfg.Pages))
	}
	if cfg.Pages[0].ID != "home" || cfg.Pages[1].ID != "monitor" {
		t.Fatalf("unexpected default page IDs: %q, %q", cfg.Pages[0].ID, cfg.Pages[1].ID)
	}
	if cfg.MigratedFromLegacy {
		t.Fatal("fresh install should not be marked MigratedFromLegacy")
	}

	rawYAML, err := os.ReadFile(filepath.Join(dir, ConfigFileName))
	if err != nil {
		t.Fatalf("read config.yaml: %v", err)
	}
	if !bytes.Contains(rawYAML, []byte("pages:")) {
		t.Fatalf("expected pages: in default config.yaml:\n%s", rawYAML)
	}
	for _, legacyKey := range []string{"\nhome:", "\nmonitor:", "\nlauncher:"} {
		if bytes.Contains(rawYAML, []byte(legacyKey)) {
			t.Fatalf("expected deprecated key %q omitted in fresh config.yaml:\n%s", legacyKey, rawYAML)
		}
	}

	// All built-in presets must validate cleanly.
	sampleActions := []Action{
		{ID: "app1", Kind: ActionKindApp, Label: "App 1", Target: "/Applications/App1.app"},
		{ID: "app2", Kind: ActionKindURL, Label: "Docs", Target: "https://example.com"},
	}
	for _, preset := range []string{
		PresetBlank,
		PresetHome,
		PresetMonitor2x2,
		PresetMonitor3x2,
		PresetLauncher,
		PresetMinimalClock,
	} {
		p := PagePreset(preset, "p-"+preset, "", sampleActions)
		testCfg := cfg.Clone()
		testCfg.Actions = sampleActions
		testCfg.Pages = []CanvasPage{p}
		testCfg.Normalize()
		if err := testCfg.Validate(); err != nil {
			t.Fatalf("preset %q failed validation: %v", preset, err)
		}
	}

	// Explicit empty pages [] must fail validation.
	emptyPages := cfg.Clone()
	emptyPages.Pages = []CanvasPage{}
	if err := emptyPages.Validate(); err == nil {
		t.Fatal("expected explicit empty pages [] to fail validation")
	}

	// Blank page with explicit empty cards [] and metric card with explicit empty fields [] survive roundtrip.
	custom := cfg.Clone()
	custom.Pages = []CanvasPage{
		{ID: "blank", Title: "Blank", Cols: CanvasGridCols, Rows: CanvasGridRows, Cards: []CanvasCard{}},
		{
			ID:    "custom",
			Title: "Custom",
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{ID: "net", Type: CanvasCardMetric, X: 0, Y: 0, W: 4, H: 2, Metric: MetricNet, Style: SlotStyleSparkline, Fields: []string{}},
				{ID: "bar", Type: CanvasCardMetric, X: 4, Y: 0, W: 3, H: 1, Metric: MetricCPU, Style: SlotStyleMetric, Fields: []string{}},
				{ID: "vol", Type: CanvasCardVolume, X: 7, Y: 0, W: 4, H: 1},
				{ID: "tile", Type: CanvasCardActionTile, X: 4, Y: 1, W: 3, H: 1, ActionID: SystemActionIDPrefix + SystemTargetLockScreen},
			},
		},
	}
	if err := SaveAtomic(dir, &custom); err != nil {
		t.Fatalf("SaveAtomic custom canvas: %v", err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load custom canvas: %v", err)
	}
	if reloaded.Pages[0].Cards == nil || len(reloaded.Pages[0].Cards) != 0 {
		t.Fatalf("expected explicit empty cards [] preserved, got %#v", reloaded.Pages[0].Cards)
	}
	if reloaded.Pages[1].Cards[0].Fields == nil || len(reloaded.Pages[1].Cards[0].Fields) != 0 {
		t.Fatalf("expected explicit empty fields [] preserved, got %#v", reloaded.Pages[1].Cards[0].Fields)
	}
	if !reloaded.HasSystemActionID(SystemActionIDPrefix + SystemTargetLockScreen) {
		t.Fatal("expected action_tile system action to be recognized by HasSystemActionID")
	}
	if !reloaded.AllowsVolumeControl() {
		t.Fatal("expected volume card to authorize volume control")
	}
}

func TestCanvasMinSizeAndOverlapValidation(t *testing.T) {
	base := Default()
	cases := []struct {
		name    string
		cards   []CanvasCard
		wantErr bool
	}{
		{
			name: "sparkline too narrow 3x2",
			cards: []CanvasCard{
				{ID: "c1", Type: CanvasCardMetric, X: 0, Y: 0, W: 3, H: 2, Metric: MetricCPU, Style: SlotStyleSparkline},
			},
			wantErr: true,
		},
		{
			name: "sparkline min 4x2 ok",
			cards: []CanvasCard{
				{ID: "c1", Type: CanvasCardMetric, X: 0, Y: 0, W: 4, H: 2, Metric: MetricCPU, Style: SlotStyleSparkline},
			},
			wantErr: false,
		},
		{
			name: "storage_ram too narrow 3x2",
			cards: []CanvasCard{
				{ID: "c1", Type: CanvasCardMetric, X: 0, Y: 0, W: 3, H: 2, Metric: MetricStorageRAM, Style: SlotStyleStorageRAM},
			},
			wantErr: true,
		},
		{
			name: "compact metric bar 3x1 ok",
			cards: []CanvasCard{
				{ID: "c1", Type: CanvasCardMetric, X: 0, Y: 0, W: 3, H: 1, Metric: MetricCPU, Style: SlotStyleMetric},
			},
			wantErr: false,
		},
		{
			name: "volume too narrow 3x1",
			cards: []CanvasCard{
				{ID: "c1", Type: CanvasCardVolume, X: 0, Y: 0, W: 3, H: 1},
			},
			wantErr: true,
		},
		{
			name: "action_tile 1x1 too narrow",
			cards: []CanvasCard{
				{ID: "c1", Type: CanvasCardActionTile, X: 0, Y: 0, W: 1, H: 1},
			},
			wantErr: true,
		},
		{
			name: "action_tile 2x1 ok",
			cards: []CanvasCard{
				{ID: "c1", Type: CanvasCardActionTile, X: 0, Y: 0, W: 2, H: 1},
			},
			wantErr: false,
		},
		{
			name: "invalid action_grid density",
			cards: []CanvasCard{
				{ID: "c1", Type: CanvasCardActionGrid, X: 0, Y: 0, W: 6, H: 2, Density: "ultra"},
			},
			wantErr: true,
		},
		{
			name: "overlapping cards",
			cards: []CanvasCard{
				{ID: "a", Type: CanvasCardClock, X: 0, Y: 0, W: 6, H: 2},
				{ID: "b", Type: CanvasCardVolume, X: 5, Y: 0, W: 4, H: 1},
			},
			wantErr: true,
		},
		{
			name: "out of bounds right edge",
			cards: []CanvasCard{
				{ID: "a", Type: CanvasCardClock, X: 9, Y: 0, W: 4, H: 2},
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := base.Clone()
			c.Pages = []CanvasPage{{ID: "p1", Title: "P1", Cols: CanvasGridCols, Rows: CanvasGridRows, Cards: tc.cards}}
			c.Normalize()
			err := c.Validate()
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.name, err)
			}
		})
	}
}

func TestActionGridCapacityMatrix(t *testing.T) {
	tests := []struct {
		w, h       int
		density    string
		cols, rows int
	}{
		{12, 4, ActionDensityComfortable, 4, 2},
		{12, 4, ActionDensityAuto, 4, 3},
		{12, 4, ActionDensityCompact, 5, 3},
		{6, 2, ActionDensityComfortable, 2, 1},
		{6, 2, ActionDensityAuto, 2, 2},
		{6, 2, ActionDensityCompact, 3, 2},
		{12, 2, ActionDensityAuto, 4, 2},
		{3, 1, ActionDensityCompact, 1, 1},
	}
	for _, tc := range tests {
		cols, rows, capN := ActionGridCapacity(tc.w, tc.h, tc.density)
		if cols != tc.cols || rows != tc.rows || capN != tc.cols*tc.rows {
			t.Fatalf("ActionGridCapacity(%d,%d,%q) = (%d,%d,%d), want (%d,%d,%d)",
				tc.w, tc.h, tc.density, cols, rows, capN, tc.cols, tc.rows, tc.cols*tc.rows)
		}
	}
}

func TestPerPageTelemetryAndAudioRequirements(t *testing.T) {
	cfg := Default()
	cfg.Pages = []CanvasPage{
		PagePreset(PresetMinimalClock, "clock-only", "Clock", nil),
		{
			ID:    "vol-only",
			Title: "Audio",
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{ID: "v", Type: CanvasCardVolume, X: 0, Y: 0, W: 6, H: 2},
				{ID: "p", Type: CanvasCardPush, X: 6, Y: 0, W: 6, H: 2, PushID: "quota"},
			},
		},
		PagePreset(PresetMonitor2x2, "mon", "Monitor", nil),
	}

	if cfg.PageByID("clock-only").NeedsTelemetry() || cfg.PageByID("clock-only").NeedsAudio() {
		t.Fatal("clock-only page should need neither telemetry nor audio")
	}
	if cfg.PageByID("vol-only").NeedsTelemetry() {
		t.Fatal("vol+push page should not need hardware telemetry")
	}
	if !cfg.PageByID("vol-only").NeedsAudio() {
		t.Fatal("vol-only page should need audio")
	}
	if !cfg.PageByID("mon").NeedsTelemetry() || cfg.PageByID("mon").NeedsAudio() {
		t.Fatal("monitor page should need telemetry only")
	}
	mounted := cfg.MountedPushIDs()
	if _, ok := mounted["quota"]; !ok || len(mounted) != 1 {
		t.Fatalf("expected quota in MountedPushIDs, got %+v", mounted)
	}
}

func TestLegacyMigrationAndBackupOnFirstSave(t *testing.T) {
	dir := t.TempDir()

	// Build a rich v0.4.0 legacy config.yaml without any pages: key, including:
	// - enabled Home with 1x1 sparkline edge case + actions + push
	// - Monitor with hero_left_3 (narrow slot 2 sparkline) + grid_3x2 + blank slot
	// - 14 actions with 4x3 launcher grid (should split into 2 launcher canvas pages: 12 + 2)
	var actionsYAML bytes.Buffer
	for i := 1; i <= 14; i++ {
		fmt.Fprintf(&actionsYAML, "  - id: app-%02d\n    kind: app\n    label: App %d\n    target: /Applications/App%d.app\n", i, i, i)
	}
	legacyYAML := `host_name: LEGACY-PC
admin_addr: 127.0.0.1:9090
tls_addr: 0.0.0.0:9091
udp_port: 9092
interval_ms: 1000
thresholds:
  cpu: { warn: 75, crit: 90 }
  gpu: { warn: 75, crit: 90 }
  ram: { warn: 80, crit: 92 }
home:
  enabled: true
  cols: 4
  rows: 2
  cards:
    - id: h-clock
      type: clock
      x: 0
      y: 0
      w: 2
      h: 1
      borderless: true
      show_weather: true
    - id: h-narrow-spark
      type: metric
      x: 2
      y: 0
      w: 1
      h: 1
      metric: cpu
      style: sparkline
    - id: h-push
      type: push
      x: 3
      y: 0
      w: 1
      h: 1
      push_id: claude_quota
    - id: h-act
      type: actions
      x: 0
      y: 1
      w: 2
      h: 1
      action_ids: ["sys:lock_screen", "app-01"]
monitor:
  pages:
    - id: hero
      title: Hero
      template: hero_left_3
      slots:
        - metric: cpu
          style: sparkline
        - metric: gpu
          style: sparkline
        - metric: net
          style: sparkline
        - metric: ""
    - id: dense
      title: Dense
      template: grid_3x2
      slots:
        - metric: cpu
          style: sparkline
        - metric: gpu
          style: sparkline
        - metric: ram
          style: ring
        - metric: storage_ram
          style: storage_ram
        - metric: net
          style: sparkline
          fields: []
        - metric: disk
          style: metric
launcher:
  cols: 4
  rows: 3
actions:
` + actionsYAML.String()

	origPath := filepath.Join(dir, ConfigFileName)
	if err := os.WriteFile(origPath, []byte(legacyYAML), 0o600); err != nil {
		t.Fatalf("write legacy config.yaml: %v", err)
	}

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load legacy config: %v", err)
	}
	if !cfg.MigratedFromLegacy {
		t.Fatal("expected MigratedFromLegacy=true on in-memory migration")
	}

	// Expected pages: home + hero + dense + launcher (12) + launcher-2 (2) = 5 pages.
	if len(cfg.Pages) != 5 {
		t.Fatalf("expected 5 migrated pages, got %d: %+v", len(cfg.Pages), cfg.Pages)
	}

	// Verify home 4x2 -> 12x4 scaling and narrow sparkline downgrade.
	home := cfg.Pages[0]
	if home.ID != "home" || len(home.Cards) != 4 {
		t.Fatalf("unexpected migrated home page: %+v", home)
	}
	if home.Cards[0].W != 6 || home.Cards[0].H != 2 || !home.Cards[0].Borderless {
		t.Fatalf("expected 2x1 home clock scaled to 6x2: %+v", home.Cards[0])
	}
	if home.Cards[1].X != 6 || home.Cards[1].W != 3 || home.Cards[1].Style != SlotStyleMetric {
		t.Fatalf("expected 1x1 home sparkline scaled to 3x2 and normalized to metric: %+v", home.Cards[1])
	}
	if home.Cards[3].Type != CanvasCardActionGrid || len(home.Cards[3].ActionIDs) != 2 {
		t.Fatalf("expected legacy actions migrated to action_grid: %+v", home.Cards[3])
	}

	// Verify hero_left_3 blank slot omitted and narrow net sparkline downgraded to stat_pair.
	hero := cfg.Pages[1]
	if len(hero.Cards) != 3 {
		t.Fatalf("expected 3 non-empty hero_left_3 cards, got %d", len(hero.Cards))
	}
	if hero.Cards[2].X != 6 || hero.Cards[2].W != 3 || hero.Cards[2].Style != SlotStyleStatPair {
		t.Fatalf("expected hero_left_3 narrow net card downgraded to stat_pair: %+v", hero.Cards[2])
	}

	// Verify explicit empty fields [] survived migration on grid_3x2 net card.
	dense := cfg.Pages[2]
	if len(dense.Cards) != 6 || dense.Cards[4].Fields == nil || len(dense.Cards[4].Fields) != 0 {
		t.Fatalf("expected explicit empty net fields [] preserved in migration: %+v", dense.Cards[4])
	}

	// Verify 14 launcher actions split 8 + 6 as independent 3x2 action_tile cards across two 12x4 pages.
	l1, l2 := cfg.Pages[3], cfg.Pages[4]
	if len(l1.Cards) != 8 || l1.Cards[0].Type != CanvasCardActionTile || l1.Cards[0].W != 3 || l1.Cards[0].H != 2 {
		t.Fatalf("expected 8 independent 3x2 action_tile cards on first launcher page, got %+v", l1)
	}
	if len(l2.Cards) != 6 || l2.Cards[0].Type != CanvasCardActionTile || l2.Cards[0].ActionID != "app-09" {
		t.Fatalf("expected 6 overflow action_tile cards starting at app-09 on second launcher page, got %+v", l2)
	}

	// Backup file must NOT exist yet before user saves.
	bakPath := filepath.Join(dir, ConfigBackupFileName)
	if _, err := os.Stat(bakPath); !os.IsNotExist(err) {
		t.Fatalf("expected no config.yaml.bak before SaveAtomic, stat err=%v", err)
	}

	// First SaveAtomic backs up legacy config.yaml verbatim to config.yaml.bak and writes clean pages schema.
	if err := SaveAtomic(dir, &cfg); err != nil {
		t.Fatalf("SaveAtomic migrated config: %v", err)
	}
	bakBytes, err := os.ReadFile(bakPath)
	if err != nil {
		t.Fatalf("read config.yaml.bak: %v", err)
	}
	if string(bakBytes) != legacyYAML {
		t.Fatal("config.yaml.bak does not match verbatim original legacy config.yaml")
	}

	// Reloading after save must yield MigratedFromLegacy=false and clean new schema.
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load post-migration config: %v", err)
	}
	if reloaded.MigratedFromLegacy {
		t.Fatal("expected MigratedFromLegacy=false after saving unified pages config")
	}
	if len(reloaded.Pages) != 5 {
		t.Fatalf("expected 5 pages after reload, got %d", len(reloaded.Pages))
	}
}

func TestCanvasV060CardTypesNormalizeAndValidate(t *testing.T) {
	cfg := Default()
	showArt := false
	cfg.Pages = []CanvasPage{
		{
			ID:    "desk",
			Title: "Desk",
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{ID: "m1", Type: CanvasCardMedia, X: 0, Y: 0, W: 4, H: 1, ShowArt: &showArt},
				{ID: "n1", Type: CanvasCardNote, X: 4, Y: 0, W: 4, H: 1, Body: "Hello"},
				{ID: "p1", Type: CanvasCardPomodoro, X: 0, Y: 1, W: 3, H: 2},
				{ID: "ph1", Type: CanvasCardPhoto, X: 3, Y: 1, W: 3, H: 2, PhotoDir: `"/tmp/photos"`},
				{ID: "nc1", Type: CanvasCardNotificationCenter, X: 6, Y: 1, W: 6, H: 2},
			},
		},
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected v0.6.0 canvas cards to validate, got %v", err)
	}
	if !cfg.AnyPageNeedsMedia() || !cfg.AllowsMediaControl() {
		t.Fatal("expected AnyPageNeedsMedia and AllowsMediaControl to be true")
	}
	if !cfg.HasNotificationCenter() {
		t.Fatal("expected HasNotificationCenter to be true")
	}
	c := cfg.Pages[0].Cards
	if c[0].ShowArtEnabled() {
		t.Fatal("expected explicit ShowArt=false preserved")
	}
	if c[1].Align != NoteAlignLeft || c[1].FontSize != NoteFontMD {
		t.Fatalf("unexpected note defaults: align=%q font=%q", c[1].Align, c[1].FontSize)
	}
	if c[2].FocusMin != DefaultPomodoroFocusMin || c[2].BreakMin != DefaultPomodoroBreakMin {
		t.Fatalf("unexpected pomodoro defaults: %d/%d", c[2].FocusMin, c[2].BreakMin)
	}
	if c[3].PhotoDir != "/tmp/photos" || c[3].IntervalSec != DefaultPhotoIntervalSec || c[3].Fit != PhotoFitCover {
		t.Fatalf("unexpected photo defaults: dir=%q interval=%d fit=%q", c[3].PhotoDir, c[3].IntervalSec, c[3].Fit)
	}
	if c[4].MaxItems != DefaultNotifyMaxItems {
		t.Fatalf("unexpected notification max_items default: %d", c[4].MaxItems)
	}
}

func TestCanvasFlexGridBorderlessAndActionGridOverride(t *testing.T) {
	cfg := Default()
	cfg.Pages = []CanvasPage{
		{
			ID:    "custom-6x3",
			Title: "Compact",
			Cols:  6,
			Rows:  3,
			Cards: []CanvasCard{
				{ID: "w1", Type: CanvasCardWeather, X: 0, Y: 0, W: 3, H: 1, Borderless: true, WeatherMode: WeatherModeForecast},
				{ID: "c1", Type: CanvasCardClock, X: 3, Y: 0, W: 3, H: 1, Borderless: true},
				{ID: "s1", Type: CanvasCardStatsQuad, X: 0, Y: 1, W: 6, H: 1, Borderless: true},
				{ID: "ag1", Type: CanvasCardActionGrid, X: 0, Y: 2, W: 6, H: 1, GridCols: 5, GridRows: 1, Borderless: true},
			},
		},
		{
			ID:    "dense-12x6",
			Title: "Dense",
			Cols:  12,
			Rows:  6,
			Cards: []CanvasCard{
				{ID: "m1", Type: CanvasCardMetric, X: 0, Y: 0, W: 6, H: 1, Metric: MetricCPU, Style: SlotStyleSparkline, Borderless: true},
				{ID: "p1", Type: CanvasCardPomodoro, X: 6, Y: 0, W: 6, H: 1},
				{ID: "h1", Type: CanvasCardHost, X: 0, Y: 1, W: 12, H: 1},
				{ID: "ph1", Type: CanvasCardPhoto, X: 0, Y: 2, W: 6, H: 2},
			},
		},
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected custom flex grids and borderless cards to validate, got %v", err)
	}
	// Borderless preserved on non-clock cards.
	if !cfg.Pages[0].Cards[0].Borderless || !cfg.Pages[0].Cards[2].Borderless || !cfg.Pages[1].Cards[0].Borderless {
		t.Fatalf("expected borderless preserved across all card types: %+v", cfg.Pages)
	}
	// ActionGridCapacityWithOverride honors explicit GridCols/GridRows.
	cols, rows, capN := ActionGridCapacityWithOverride(6, 1, ActionDensityAuto, 5, 1)
	if cols != 5 || rows != 1 || capN != 5 {
		t.Fatalf("expected explicit 5x1 capacity, got %dx%d=%d", cols, rows, capN)
	}
	// CardMinSizeForGrid scales minW down for narrow grids and keeps photo at minH=2 on rows>=3.
	if w, h := CardMinSizeForGrid(CanvasCardPhoto, "", 6, 3); w != 2 || h != 2 {
		t.Fatalf("expected photo on 6x3 min 2x2, got %dx%d", w, h)
	}
	if w, h := CardMinSizeForGrid(CanvasCardWeather, "", 12, 4); w != 3 || h != 1 {
		t.Fatalf("expected weather on 12x4 min 3x1, got %dx%d", w, h)
	}

	// Out-of-range page grid must fail validation.
	bad := Default()
	bad.Pages = []CanvasPage{{ID: "bad", Cols: 3, Rows: 4, Cards: []CanvasCard{}}}
	bad.Normalize()
	if err := bad.Validate(); err == nil {
		t.Fatal("expected cols=3 to fail validation")
	}

	// Out-of-range action_grid override must fail validation.
	badAG := Default()
	badAG.Pages = []CanvasPage{{
		ID: "bad-ag", Cols: 12, Rows: 4,
		Cards: []CanvasCard{{ID: "ag", Type: CanvasCardActionGrid, X: 0, Y: 0, W: 6, H: 2, GridCols: 9}},
	}}
	badAG.Normalize()
	if err := badAG.Validate(); err == nil {
		t.Fatal("expected action_grid grid_cols=9 to fail validation")
	}
}

func TestAllPagePresetsNormalizeAndValidate(t *testing.T) {
	presets := AllPresetIDs()
	if len(presets) != 15 {
		t.Fatalf("expected 15 presets, got %d", len(presets))
	}
	zeroPollPresets := map[string]bool{
		PresetBlank:          true,
		PresetMinimalClock:   true,
		PresetFocusDesk:      true,
		PresetMorningBrief:   true,
		PresetMediaDeck:      true,
		PresetWeatherStation: true,
		PresetPhotoFrame:     true,
		PresetLauncher:       true,
	}
	sampleActions := []Action{
		{ID: "term", Label: "Terminal", Kind: ActionKindApp, Target: "/bin/sh"},
		{ID: "browser", Label: "Browser", Kind: ActionKindURL, Target: "https://example.com"},
	}

	for _, preset := range presets {
		cfg := Default()
		cfg.Actions = sampleActions
		page := PagePreset(preset, "p-"+preset, "", sampleActions)
		cfg.Pages = []CanvasPage{page}
		cfg.Normalize()
		if err := cfg.Validate(); err != nil {
			t.Fatalf("preset %q failed validation: %v", preset, err)
		}
		if zeroPollPresets[preset] && cfg.Pages[0].NeedsTelemetry() {
			t.Fatalf("preset %q must preserve 0%% hardware telemetry polling, got NeedsTelemetry=true", preset)
		}
	}
}
