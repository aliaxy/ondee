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

	// Monitor template & action kind validation.
	if len(cfg.Monitor.Pages) != 1 || cfg.Monitor.Pages[0].Template != TemplateGrid2x2 || len(cfg.Monitor.Pages[0].Slots) != 4 {
		t.Fatalf("unexpected default monitor config: %+v", cfg.Monitor)
	}
	multi := cfg.Clone()
	multi.Monitor.Pages = []MonitorPage{
		{
			ID:       "p1",
			Title:    "Core",
			Template: TemplateHeroLeft2,
			Slots: []MonitorSlot{
				{Metric: MetricCPU, Style: SlotStyleSparkline},
				{Metric: MetricNet, Style: SlotStyleStatPair},
				{Metric: MetricEmpty},
			},
		},
		{
			ID:       "p2",
			Title:    "Sensors",
			Template: TemplateGrid3x2,
			Slots: []MonitorSlot{
				{Metric: MetricDiskIO},
				{Metric: MetricDiskSpace},
				{Metric: MetricBattery},
				{Metric: MetricPowerFan},
				{Metric: MetricTemps},
				{Metric: MetricRAM},
			},
		},
	}
	multi.Actions = []Action{
		{ID: "web", Kind: ActionKindURL, Label: "Docs", Target: "https://example.com"},
		{ID: "dir", Kind: ActionKindFolder, Label: "Home", Target: "/tmp"},
		{ID: "cmd", Kind: ActionKindCommand, Label: "Echo", Target: "echo hi"},
	}
	multi.Normalize()
	if err := multi.Validate(); err != nil {
		t.Fatalf("expected multi-page monitor + custom actions to pass: %v", err)
	}

	badTemplate := cfg.Clone()
	badTemplate.Monitor.Pages[0].Template = "free_99x99"
	if err := badTemplate.Validate(); err == nil {
		t.Fatal("expected unsupported template to fail validation")
	}

	badKind := cfg.Clone()
	badKind.Actions = []Action{{ID: "x", Kind: "evil", Label: "X", Target: "foo"}}
	if err := badKind.Validate(); err == nil {
		t.Fatal("expected invalid action kind to fail validation")
	}

	// Legacy disk_io/disk_space/ping normalize cleanly, and explicit empty fields [] survive save/reload.
	legacy := cfg.Clone()
	legacy.Launcher = LauncherGridConfig{Cols: 3, Rows: 3}
	legacy.Monitor.Pages[0].Slots[0] = MonitorSlot{Metric: MetricDiskIO, Style: SlotStyleSparkline}
	legacy.Monitor.Pages[0].Slots[1] = MonitorSlot{Metric: MetricCPU, Style: SlotStyleRing, Fields: []string{"temp", "fan"}, Color: "#34D399"}
	legacy.Monitor.Pages[0].Slots[2] = MonitorSlot{Metric: MetricPing, Style: SlotStyleSparkline}
	legacy.Monitor.Pages[0].Slots[3] = MonitorSlot{Metric: MetricNet, Style: SlotStyleSparkline, Fields: []string{}}
	legacy.Normalize()
	if legacy.Monitor.Pages[0].Slots[0].Metric != MetricDisk {
		t.Fatalf("expected legacy disk_io normalized to disk, got %+v", legacy.Monitor.Pages[0].Slots[0])
	}
	if legacy.Monitor.Pages[0].Slots[2].Metric != MetricNet {
		t.Fatalf("expected legacy ping normalized to net, got %+v", legacy.Monitor.Pages[0].Slots[2])
	}
	if legacy.Monitor.Pages[0].Slots[3].Fields == nil || len(legacy.Monitor.Pages[0].Slots[3].Fields) != 0 {
		t.Fatalf("expected explicit empty NET fields [] preserved, got %#v", legacy.Monitor.Pages[0].Slots[3].Fields)
	}
	if err := SaveAtomic(dir, &legacy); err != nil {
		t.Fatalf("SaveAtomic legacy: %v", err)
	}
	reloadedLegacy, err := Load(dir)
	if err != nil {
		t.Fatalf("Load legacy: %v", err)
	}
	if reloadedLegacy.Monitor.Pages[0].Slots[3].Fields == nil || len(reloadedLegacy.Monitor.Pages[0].Slots[3].Fields) != 0 {
		t.Fatalf("expected explicit empty NET fields [] preserved across reload, got %#v", reloadedLegacy.Monitor.Pages[0].Slots[3].Fields)
	}
	badGrid := cfg.Clone()
	badGrid.Launcher = LauncherGridConfig{Cols: 9, Rows: 9}
	if err := badGrid.Validate(); err == nil {
		t.Fatal("expected 9x9 launcher grid to fail validation")
	}
}

func TestHomeConfigAndSystemActions(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	if !cfg.Home.IsEnabled() || cfg.Home.Cols != HomeGridCols || cfg.Home.Rows != HomeGridRows || len(cfg.Home.Cards) != 4 {
		t.Fatalf("unexpected default home config: %+v", cfg.Home)
	}
	if !cfg.Home.NeedsTelemetry() || !cfg.Home.NeedsAudio() {
		t.Fatalf("default home should need both telemetry and audio")
	}
	if !cfg.Home.AllowsVolumeControl(cfg.Actions) {
		t.Fatalf("default home volume card should authorize volume control")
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

	// Overlapping cards must fail validation.
	overlap := cfg.Clone()
	overlap.Home.Cards = []HomeCard{
		{ID: "a", Type: HomeCardClock, X: 0, Y: 0, W: 2, H: 1},
		{ID: "b", Type: HomeCardVolume, X: 1, Y: 0, W: 2, H: 1},
	}
	if err := overlap.Validate(); err == nil {
		t.Fatal("expected overlapping home cards to fail validation")
	}

	// Out-of-bounds card must fail validation.
	oob := cfg.Clone()
	oob.Home.Cards = []HomeCard{
		{ID: "a", Type: HomeCardClock, X: 3, Y: 0, W: 2, H: 1},
	}
	if err := oob.Validate(); err == nil {
		t.Fatal("expected out-of-bounds home card to fail validation")
	}

	// Explicit enabled=false, explicit empty cards=[], and metric card explicit empty fields=[] survive save/reload.
	custom := cfg.Clone()
	disabled := false
	custom.Home = HomeConfig{
		Enabled: &disabled,
		Cols:    HomeGridCols,
		Rows:    HomeGridRows,
		Cards:   []HomeCard{},
	}
	if err := SaveAtomic(dir, &custom); err != nil {
		t.Fatalf("SaveAtomic empty disabled home: %v", err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load empty disabled home: %v", err)
	}
	if reloaded.Home.IsEnabled() {
		t.Fatal("expected home.enabled=false to survive reload")
	}
	if reloaded.Home.Cards == nil || len(reloaded.Home.Cards) != 0 {
		t.Fatalf("expected explicit empty home.cards [] to survive reload, got %#v", reloaded.Home.Cards)
	}

	// Pure clock+actions home requires zero telemetry and zero audio.
	enabled := true
	clockOnly := cfg.Clone()
	clockOnly.Home = HomeConfig{
		Enabled: &enabled,
		Cols:    HomeGridCols,
		Rows:    HomeGridRows,
		Cards: []HomeCard{
			{ID: "c", Type: HomeCardClock, X: 0, Y: 0, W: 2, H: 2},
			{ID: "m", Type: HomeCardMetric, X: 2, Y: 0, W: 2, H: 1, Metric: MetricCPU, Style: SlotStyleRing, Fields: []string{}},
		},
	}
	if err := SaveAtomic(dir, &clockOnly); err != nil {
		t.Fatalf("SaveAtomic metric home: %v", err)
	}
	reloadedMetric, err := Load(dir)
	if err != nil {
		t.Fatalf("Load metric home: %v", err)
	}
	if reloadedMetric.Home.Cards[1].Fields == nil || len(reloadedMetric.Home.Cards[1].Fields) != 0 {
		t.Fatalf("expected explicit empty HomeCard.Fields [] preserved, got %#v", reloadedMetric.Home.Cards[1].Fields)
	}
	if reloadedMetric.Home.NeedsAudio() {
		t.Fatal("home without volume card should not need audio")
	}
	if !reloadedMetric.Home.NeedsTelemetry() {
		t.Fatal("home with metric card should need telemetry")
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
