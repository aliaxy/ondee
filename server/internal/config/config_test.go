package config

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConfigLoadSaveAndValidate(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if cfg.AdminAddr != DefaultAdminAddr || cfg.TLSAddr != DefaultTLSAddr || cfg.UDPPort != DefaultUDPPort {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	// Reload should match.
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !Equal(&cfg, &reloaded) {
		t.Fatalf("reloaded config mismatch: got %+v want %+v", reloaded, cfg)
	}

	// Non-loopback admin_addr must fail validation.
	bad := cfg.Clone()
	bad.AdminAddr = "0.0.0.0:9090"
	if err := bad.Validate(); err == nil {
		t.Fatal("expected non-loopback admin_addr to fail validation")
	}

	// Duplicate action IDs must fail validation.
	dup := cfg.Clone()
	dup.Actions = []Action{
		{ID: "app1", Label: "App 1", Target: "/Applications/App1.app"},
		{ID: "app1", Label: "App 1 Dup", Target: "/Applications/App2.app"},
	}
	if err := dup.Validate(); err == nil {
		t.Fatal("expected duplicate action id to fail validation")
	}

	// Default config.yaml should omit empty windows block.
	rawYAML, err := os.ReadFile(filepath.Join(dir, ConfigFileName))
	if err != nil {
		t.Fatalf("read config.yaml: %v", err)
	}
	if bytes.Contains(rawYAML, []byte("windows:")) {
		t.Fatalf("expected empty windows block to be omitted:\n%s", rawYAML)
	}

	// Valid loopback windows.lhm_url and explicit disable values pass.
	for _, validURL := range []string{"", "off", "disabled", "http://127.0.0.1:8085/data.json", "http://localhost:8085/data.json", "http://[::1]:8085/data.json"} {
		okCfg := cfg.Clone()
		okCfg.Windows.LHMURL = validURL
		if err := okCfg.Validate(); err != nil {
			t.Fatalf("expected windows.lhm_url %q to pass validation: %v", validURL, err)
		}
	}

	// Non-loopback or bad-scheme windows.lhm_url must fail validation.
	for _, badURL := range []string{"http://192.168.1.50:8085/data.json", "file:///etc/passwd", "http://example.com/data.json"} {
		badCfg := cfg.Clone()
		badCfg.Windows.LHMURL = badURL
		if err := badCfg.Validate(); err == nil {
			t.Fatalf("expected windows.lhm_url %q to fail validation", badURL)
		}
	}

	// Default canvas pages & action kind validation.
	if len(cfg.Pages) != 2 || cfg.Pages[0].Cols != CanvasGridCols || cfg.Pages[0].Rows != CanvasGridRows {
		t.Fatalf("unexpected default canvas config: %+v", cfg.Pages)
	}
	multi := cfg.Clone()
	multi.Actions = []Action{
		{ID: "app", Kind: ActionKindApp, Label: "Steam", Target: ` "C:\Program Files\Steam\steam.exe" `},
		{ID: "web", Kind: ActionKindURL, Label: "Docs", Target: "https://example.com"},
		{ID: "dir", Kind: ActionKindFolder, Label: "Home", Target: `"/tmp"`},
		{ID: "cmd", Kind: ActionKindCommand, Label: "Echo", Target: "echo hi"},
	}
	multi.Normalize()
	if multi.Actions[0].Target != `C:\Program Files\Steam\steam.exe` {
		t.Fatalf("expected stripped app quotes, got %q", multi.Actions[0].Target)
	}
	if multi.Actions[2].Target != "/tmp" {
		t.Fatalf("expected stripped folder quotes, got %q", multi.Actions[2].Target)
	}
	if err := multi.Validate(); err != nil {
		t.Fatalf("expected custom actions to pass: %v", err)
	}

	badKind := cfg.Clone()
	badKind.Actions = []Action{{ID: "x", Kind: "evil", Label: "X", Target: "foo"}}
	if err := badKind.Validate(); err == nil {
		t.Fatal("expected invalid action kind to fail validation")
	}

	// Legacy disk_io/disk_space/ping metric aliases normalize cleanly on canvas cards,
	// and explicit empty fields [] survive save/reload.
	legacy := cfg.Clone()
	legacy.Pages = []CanvasPage{
		{
			ID:    "legacy-metrics",
			Title: "Legacy",
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{ID: "d", Type: CanvasCardMetric, X: 0, Y: 0, W: 6, H: 2, Metric: MetricDiskIO, Style: SlotStyleSparkline},
				{ID: "c", Type: CanvasCardMetric, X: 6, Y: 0, W: 6, H: 2, Metric: MetricCPU, Style: SlotStyleRing, Fields: []string{"temp", "fan"}, Color: "#34D399"},
				{ID: "p", Type: CanvasCardMetric, X: 0, Y: 2, W: 6, H: 2, Metric: MetricPing, Style: SlotStyleSparkline},
				{ID: "n", Type: CanvasCardMetric, X: 6, Y: 2, W: 6, H: 2, Metric: MetricNet, Style: SlotStyleSparkline, Fields: []string{}},
			},
		},
	}
	legacy.Normalize()
	if legacy.Pages[0].Cards[0].Metric != MetricDisk {
		t.Fatalf("expected legacy disk_io normalized to disk, got %+v", legacy.Pages[0].Cards[0])
	}
	if legacy.Pages[0].Cards[2].Metric != MetricNet {
		t.Fatalf("expected legacy ping normalized to net, got %+v", legacy.Pages[0].Cards[2])
	}
	if legacy.Pages[0].Cards[3].Fields == nil || len(legacy.Pages[0].Cards[3].Fields) != 0 {
		t.Fatalf("expected explicit empty NET fields [] preserved, got %#v", legacy.Pages[0].Cards[3].Fields)
	}
	if err := SaveAtomic(dir, &legacy); err != nil {
		t.Fatalf("SaveAtomic legacy: %v", err)
	}
	reloadedLegacy, err := Load(dir)
	if err != nil {
		t.Fatalf("Load legacy: %v", err)
	}
	if reloadedLegacy.Pages[0].Cards[3].Fields == nil || len(reloadedLegacy.Pages[0].Cards[3].Fields) != 0 {
		t.Fatalf("expected explicit empty NET fields [] preserved across reload, got %#v", reloadedLegacy.Pages[0].Cards[3].Fields)
	}
}

func TestHomeConfigAndSystemActions(t *testing.T) {
	cfg := Default()
	if !cfg.Pages[0].NeedsTelemetry() || !cfg.Pages[0].NeedsAudio() {
		t.Fatalf("default page 0 (Home) should need both telemetry and audio")
	}
	if !cfg.AllowsVolumeControl() {
		t.Fatalf("default volume card should authorize volume control")
	}

	// System action kind normalization & validation.
	cfg.Actions = []Action{
		{ID: "lock", Kind: ActionKindSystem, Target: SystemTargetLockScreen},
	}
	cfg.Normalize()
	if cfg.Actions[0].Label == "" || cfg.Actions[0].Icon != "sys:lock_screen" {
		t.Fatalf("expected system action defaults filled, got %+v", cfg.Actions[0])
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid system action failed: %v", err)
	}

	badSys := cfg.Clone()
	badSys.Actions = []Action{{ID: "bad", Kind: ActionKindSystem, Label: "Bad", Target: "format_c"}}
	if err := badSys.Validate(); err == nil {
		t.Fatal("expected unknown system action target to fail validation")
	}
}

func TestV040ConfigWeatherStandbyStorageRAMAndPush(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()

	// Fresh default monitor page places storage_ram in bottom-left card (index 2).
	if got := cfg.Pages[1].Cards[2].Metric; got != MetricStorageRAM {
		t.Fatalf("expected default monitor card[2] metric %q, got %q", MetricStorageRAM, got)
	}

	// Default weather is disabled (zero-cost) and standby defaults to minimal + 5% dim.
	if cfg.Weather.Enabled || cfg.Weather.Unit != WeatherUnitC || cfg.Weather.IntervalMin != DefaultWeatherIntervalMin {
		t.Fatalf("unexpected default weather config: %+v", cfg.Weather)
	}
	if cfg.Standby.Style != StandbyStyleMinimal || cfg.Standby.Night.Enabled || cfg.Standby.Night.BrightnessValue() != DefaultNightBrightness {
		t.Fatalf("unexpected default standby config: %+v", cfg.Standby)
	}

	// Canvas page with only clock + weather + push must NOT start hardware telemetry collectors.
	nonTel := cfg.Clone()
	nonTel.Pages = []CanvasPage{
		{
			ID:    "quiet",
			Title: "Quiet",
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{ID: "c", Type: CanvasCardClock, X: 0, Y: 0, W: 6, H: 4, Borderless: true, ShowWeather: true},
				{ID: "w", Type: CanvasCardWeather, X: 6, Y: 0, W: 3, H: 2},
				{ID: "p", Type: CanvasCardPush, X: 9, Y: 0, W: 3, H: 2, PushID: "ai_quota"},
			},
		},
	}
	nonTel.Normalize()
	if err := nonTel.Validate(); err != nil {
		t.Fatalf("valid quiet canvas failed: %v", err)
	}
	if nonTel.Pages[0].NeedsTelemetry() {
		t.Fatal("clock/weather/push-only page must NOT require hardware telemetry")
	}
	mounted := nonTel.MountedPushIDs()
	if _, ok := mounted["ai_quota"]; !ok || len(mounted) != 1 {
		t.Fatalf("unexpected mounted push IDs: %+v", mounted)
	}

	// Canvas page with embedded storage_ram metric card MUST require telemetry.
	srPage := cfg.Clone()
	srPage.Pages = []CanvasPage{
		{
			ID:    "sr",
			Title: "Storage",
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{ID: "sr", Type: CanvasCardMetric, X: 0, Y: 0, W: 6, H: 2, Metric: MetricStorageRAM},
			},
		},
	}
	srPage.Normalize()
	if err := srPage.Validate(); err != nil {
		t.Fatalf("storage_ram canvas metric failed: %v", err)
	}
	if !srPage.Pages[0].NeedsTelemetry() {
		t.Fatal("page with storage_ram card must require hardware telemetry")
	}

	// Reserved or malformed push_id fails validation.
	for _, badPush := range []string{"", "cpu", "gpu", "ram", "net", "bad id!"} {
		bad := nonTel.Clone()
		bad.Pages[0].Cards[2].PushID = badPush
		if err := bad.Validate(); err == nil {
			t.Fatalf("expected push_id %q to fail validation", badPush)
		}
	}

	// Night schedule validation: start == end rejected; explicit brightness 0 or 101 rejected; nil defaults to 5.
	sameTime := cfg.Clone()
	sameTime.Standby.Night.Start = "23:00"
	sameTime.Standby.Night.End = "23:00"
	if err := sameTime.Validate(); err == nil {
		t.Fatal("expected start == end to fail validation")
	}

	zeroBright := 0
	badZero := cfg.Clone()
	badZero.Standby.Night.Brightness = &zeroBright
	badZero.Normalize()
	if err := badZero.Validate(); err == nil {
		t.Fatal("expected explicit brightness 0 to fail validation")
	}

	overBright := 101
	badOver := cfg.Clone()
	badOver.Standby.Night.Brightness = &overBright
	if err := badOver.Validate(); err == nil {
		t.Fatal("expected brightness 101 to fail validation")
	}

	nilBright := cfg.Clone()
	nilBright.Standby.Night.Brightness = nil
	nilBright.Normalize()
	if nilBright.Standby.Night.BrightnessValue() != DefaultNightBrightness {
		t.Fatalf("expected nil brightness to normalize to %d, got %d", DefaultNightBrightness, nilBright.Standby.Night.BrightnessValue())
	}

	// Weather bounds validation & persistence roundtrip.
	customBright := 8
	valid := cfg.Clone()
	valid.Weather = WeatherConfig{Enabled: true, City: "Shanghai", Lat: 31.23, Lon: 121.47, Unit: WeatherUnitC, IntervalMin: 30}
	valid.Standby = StandbyConfig{
		Style: StandbyStyleInfo,
		Night: NightScheduleConfig{Enabled: true, Start: "23:00", End: "07:00", Mode: NightModeSleep, Brightness: &customBright},
	}
	if err := SaveAtomic(dir, &valid); err != nil {
		t.Fatalf("SaveAtomic v0.4.0 config: %v", err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load v0.4.0 config: %v", err)
	}
	if !Equal(&valid, &reloaded) {
		t.Fatalf("roundtrip mismatch:\ngot  %+v\nwant %+v", reloaded, valid)
	}

	badWeather := valid.Clone()
	badWeather.Weather.IntervalMin = 5
	if err := badWeather.Validate(); err == nil {
		t.Fatal("expected weather.interval_min < 15 to fail validation")
	}
}

func TestStateStoreAuthAndRevoke(t *testing.T) {
	dir := t.TempDir()
	store, err := LoadOrCreateState(dir)
	if err != nil {
		t.Fatalf("LoadOrCreateState: %v", err)
	}
	hostID := store.HostID()
	if hostID == "" {
		t.Fatal("expected non-empty host_id")
	}

	now := time.Now().UTC()
	if err := store.UpsertDevice("dev-1", "Xiaomi LX04", "secret-token-123", now); err != nil {
		t.Fatalf("UpsertDevice: %v", err)
	}

	// Reload from disk to verify persistence and hash-only storage.
	raw, err := os.ReadFile(filepath.Join(dir, StateFileName))
	if err != nil {
		t.Fatalf("read state.json: %v", err)
	}
	if len(raw) == 0 || bytes.Contains(raw, []byte("secret-token-123")) {
		t.Fatal("plaintext token must not be written to state.json")
	}

	store2, err := LoadOrCreateState(dir)
	if err != nil {
		t.Fatalf("reload StateStore: %v", err)
	}
	if store2.HostID() != hostID {
		t.Fatalf("host_id changed across reload: got %q want %q", store2.HostID(), hostID)
	}
	dev, ok := store2.VerifyToken("secret-token-123")
	if !ok || dev.DeviceID != "dev-1" {
		t.Fatalf("VerifyToken failed: ok=%v dev=%+v", ok, dev)
	}
	if _, ok := store2.VerifyToken("wrong-token"); ok {
		t.Fatal("expected wrong token to be rejected")
	}

	if err := store2.RevokeDevice("dev-1"); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	if _, ok := store2.VerifyToken("secret-token-123"); ok {
		t.Fatal("expected revoked token to be rejected")
	}
}

func TestWatcherHotReload(t *testing.T) {
	dir := t.TempDir()
	initial, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}

	reloadedCh := make(chan Config, 1)
	w := NewWatcher(dir, &initial, nil, func(c *Config) {
		select {
		case reloadedCh <- c.Clone():
		default:
		}
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- w.Run(ctx)
	}()

	time.Sleep(100 * time.Millisecond)
	updated := initial.Clone()
	updated.HostName = "Renamed-Host"
	if err := SaveAtomic(dir, &updated); err != nil {
		t.Fatalf("SaveAtomic: %v", err)
	}

	select {
	case got := <-reloadedCh:
		if got.HostName != "Renamed-Host" {
			t.Fatalf("unexpected reloaded host_name: %q", got.HostName)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for config hot reload")
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Watcher.Run returned error: %v", err)
	}
}
