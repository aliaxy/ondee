package hub

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

func TestBuildFramePagesFullGoldenJSON(t *testing.T) {
	cpuTemp := 69.0
	cpuClk := 4800.0
	cpuPwr := 48.0
	gpuPct := 58.0
	gpuTemp := 66.0
	gpuPwr := 165.0
	vramUsed := 6.0
	vramTot := 12.0
	pingMs := 18.2
	pingLoss := 3.3
	upSec := uint64(14*3600 + 22*60)

	snap := &platform.Snapshot{
		CPUModel:     "Ryzen 7 7800X3D",
		GPUModel:     "RTX 4070",
		CPUPercent:   34.0,
		CPUTempC:     &cpuTemp,
		CPUClockMHz:  &cpuClk,
		CPUPowerW:    &cpuPwr,
		GPUPercent:   &gpuPct,
		GPUTempC:     &gpuTemp,
		GPUPowerW:    &gpuPwr,
		VRAMUsedGB:   &vramUsed,
		VRAMTotalGB:  &vramTot,
		RAMUsedGB:    14.2,
		RAMTotalGB:   32.0,
		RAMPercent:   44.4,
		NetTxBytesPS: 2 * 1024 * 1024,
		NetRxBytesPS: 8 * 1024 * 1024,
		PingMs:       &pingMs,
		PingLossPct:  &pingLoss,
		UptimeSec:    &upSec,
		// 4 volumes: C: (system, 500G) must come first, then E: (2000G), D: (1000G); F: (250G) dropped (max 3).
		DiskVolumes: []platform.DiskVolume{
			{ID: "D:", Label: "Games", UsedGB: 420, TotalGB: 1000, Percent: 42},
			{ID: "F:", Label: "Scratch", UsedGB: 25, TotalGB: 250, Percent: 10},
			{ID: "C:", Label: "System", UsedGB: 340, TotalGB: 500, Percent: 68},
			{ID: "E:", Label: "Archive", UsedGB: 500, TotalGB: 2000, Percent: 25},
		},
	}

	hist := &HistorySnapshot{
		CPU:   []int{30, 34},
		GPU:   []int{50, 58},
		NetTx: []int{25},
		NetRx: []int{100},
	}

	weatherInfo := &protocol.WeatherInfo{
		Temp:      23.5,
		Unit:      "c",
		Code:      0,
		Icon:      "sun",
		Condition: "Clear",
		Hi:        27,
		Lo:        18,
		FeelsLike: 24,
		City:      "Shanghai",
		FetchedAt: 1735000000,
	}

	quotaProg := 0.74
	pushed := []protocol.Widget{
		{
			ID:       "ai_quota",
			Kind:     protocol.WidgetKindRing,
			Label:    "AI Quota",
			Value:    "74",
			Unit:     "%",
			Sub:      "reset 2h",
			Progress: &quotaProg,
			Level:    protocol.LevelOK,
			Color:    "#38BDF8",
		},
		{
			ID:    "ha_temp",
			Kind:  protocol.WidgetKindMetric,
			Label: "Room",
			Value: "24.5",
			Unit:  "°C",
			Level: protocol.LevelOK,
		},
	}

	cfg := config.Default()
	cfg.HostName = "WORKSTATION"
	cfg.UI.Lang = "en"
	cfg.Pages = []config.CanvasPage{
		{
			ID:    "home",
			Title: "Home",
			Cols:  config.CanvasGridCols,
			Rows:  config.CanvasGridRows,
			Cards: []config.CanvasCard{
				{ID: "home-clock", Type: config.CanvasCardClock, X: 0, Y: 0, W: 6, H: 4, ShowSeconds: true, Borderless: true, ShowWeather: true},
				{ID: "home-weather", Type: config.CanvasCardWeather, X: 6, Y: 0, W: 3, H: 2},
				{ID: "home-push-live", Type: config.CanvasCardPush, X: 9, Y: 0, W: 3, H: 2, PushID: "ai_quota"},
				{ID: "home-push-wait", Type: config.CanvasCardPush, X: 6, Y: 2, W: 3, H: 2, Title: "Pending Feed", PushID: "missing_feed"},
				{ID: "home-tile", Type: config.CanvasCardActionTile, X: 9, Y: 2, W: 3, H: 2, ActionID: "sys:lock_screen"},
			},
		},
		config.PagePreset(config.PresetMonitor2x2, "monitor", "Monitor", nil),
	}

	pages, flat := BuildFramePagesFull(snap, hist, nil, weatherInfo, &cfg, pushed)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Pages []protocol.MonitorPageFrame `json:"pages"`
		Flat  []protocol.Widget           `json:"flat"`
	}{
		Pages: pages,
		Flat:  flat,
	}); err != nil {
		t.Fatalf("marshal golden payload: %v", err)
	}
	got := buf.Bytes()

	goldenPath := filepath.Join("testdata", "formatter_v050.golden.json")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(goldenPath, got, 0o600); err != nil {
			t.Fatalf("write golden file %s: %v", goldenPath, err)
		}
	}
	wantRaw, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden file %s: %v", goldenPath, err)
	}
	var gotCompact, wantCompact bytes.Buffer
	if err := json.Compact(&gotCompact, got); err != nil {
		t.Fatalf("compact got: %v", err)
	}
	if err := json.Compact(&wantCompact, wantRaw); err != nil {
		t.Fatalf("compact want: %v", err)
	}
	if !bytes.Equal(gotCompact.Bytes(), wantCompact.Bytes()) {
		t.Fatalf("formatter output drifted from golden %s:\n--- got ---\n%s\n--- want ---\n%s", goldenPath, got, wantRaw)
	}
}

func TestBuildHostBatteryAndDigest(t *testing.T) {
	if got := BuildHostBattery(nil); got != nil {
		t.Fatalf("expected nil battery for nil snapshot, got %+v", got)
	}
	if got := BuildHostBattery(&platform.Snapshot{}); got != nil {
		t.Fatalf("expected nil battery for desktop host, got %+v", got)
	}

	pct := 87.6
	charging := true
	bat := BuildHostBattery(&platform.Snapshot{
		BatteryPct:      &pct,
		BatteryCharging: &charging,
	})
	if bat == nil || bat.Pct != 88 || !bat.Charging {
		t.Fatalf("unexpected battery info: %+v", bat)
	}

	d1, err := FrameDigestWithBattery(nil, nil, 0, bat)
	if err != nil {
		t.Fatalf("digest 1: %v", err)
	}
	bat2 := &protocol.BatteryInfo{Pct: 87, Charging: false}
	d2, err := FrameDigestWithBattery(nil, nil, 0, bat2)
	if err != nil {
		t.Fatalf("digest 2: %v", err)
	}
	if d1 == d2 {
		t.Fatal("expected different frame digests when host_battery changes")
	}
}
