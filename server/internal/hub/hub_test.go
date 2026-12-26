package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
	"github.com/aliaxy/ondee/server/internal/push"
)

type fakeCollector struct {
	mu     sync.Mutex
	snap   platform.Snapshot
	calls  atomic.Int64
	resets atomic.Int64
}

func (f *fakeCollector) Collect(context.Context) (platform.Snapshot, error) {
	f.calls.Add(1)
	f.mu.Lock()
	s := f.snap
	f.mu.Unlock()
	return s, nil
}

func (f *fakeCollector) Reset() {
	f.resets.Add(1)
}

func TestHubZeroPollPageAwareDiffAndHotReload(t *testing.T) {
	cfg := config.Default()
	cfg.IntervalMS = 250
	cfg.PingTarget = "off"
	fc := &fakeCollector{
		snap: platform.Snapshot{
			CPUPercent:   33.8,
			RAMUsedGB:    12.4,
			RAMTotalGB:   32.0,
			RAMPercent:   38.7,
			NetRxBytesPS: 2048,
			NetTxBytesPS: 512,
		},
	}

	var h *Hub
	pStore := push.NewStore(func() {
		if h != nil {
			h.NotifyPushChanged()
		}
	})
	defer pStore.Close()

	h = New("host-1", &cfg, fc, pStore, nil, nil, nil)
	defer h.Close()

	// 1. Zero clients -> strictly zero collector calls.
	time.Sleep(150 * time.Millisecond)
	if got := fc.calls.Load(); got != 0 {
		t.Fatalf("expected 0 collector calls when idle, got %d", got)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		h.ServeClient(r.Context(), conn, "dev-1")
	}))
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("Dial ws: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	msgCh := make(chan map[string]any, 16)
	readErrCh := make(chan error, 1)
	go func() {
		for {
			_, raw, readErr := conn.Read(ctx)
			if readErr != nil {
				readErrCh <- readErr
				return
			}
			var m map[string]any
			if unmarshalErr := json.Unmarshal(raw, &m); unmarshalErr != nil {
				readErrCh <- unmarshalErr
				return
			}
			msgCh <- m
		}
	}()

	readMsg := func() map[string]any {
		t.Helper()
		select {
		case m := <-msgCh:
			return m
		case err := <-readErrCh:
			t.Fatalf("conn.Read failed: %v", err)
			return nil
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for ws message")
			return nil
		}
	}

	// Expect initial layout then initial frame.
	m1 := readMsg()
	if m1["type"] != "layout" {
		t.Fatalf("expected layout first, got %v", m1)
	}
	m2 := readMsg()
	if m2["type"] != "frame" {
		t.Fatalf("expected frame second, got %v", m2)
	}

	// Diff-only check: wait >2 intervals with unchanged snapshot -> must NOT receive duplicate frame.
	select {
	case extra := <-msgCh:
		t.Fatalf("expected diff-only suppression, but received extra frame: %v", extra)
	case err := <-readErrCh:
		t.Fatalf("unexpected ws close during diff check: %v", err)
	case <-time.After(600 * time.Millisecond):
	}

	// Push widget change -> must emit updated frame immediately.
	if err := pStore.Upsert("weather", &protocol.Widget{
		Kind: protocol.WidgetKindText, Label: "Weather", Body: "22°C Clear",
	}, 0); err != nil {
		t.Fatalf("push Upsert: %v", err)
	}
	m3 := readMsg()
	if m3["type"] != "frame" {
		t.Fatalf("expected frame after push upsert, got %v", m3)
	}

	// Heartbeat ping -> pong.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	m4 := readMsg()
	if m4["type"] != "pong" {
		t.Fatalf("expected pong, got %v", m4)
	}

	// Switch client page to launcher -> collector must pause!
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"client.state","page":"launcher"}`)); err != nil {
		t.Fatalf("write client.state: %v", err)
	}
	time.Sleep(150 * time.Millisecond)
	callsAfterPause := fc.calls.Load()
	time.Sleep(600 * time.Millisecond)
	if after := fc.calls.Load(); after != callsAfterPause {
		t.Fatalf("collector kept polling while client on launcher: before=%d after=%d", callsAfterPause, after)
	}

	// Hot reload config -> client receives layout rev 2 even while on launcher.
	updated := cfg.Clone()
	updated.HostName = "HOT-RELOADED"
	h.UpdateConfig(&updated)
	m5 := readMsg()
	if m5["type"] != "layout" || m5["rev"] != float64(2) {
		t.Fatalf("expected layout rev 2 after UpdateConfig, got %v", m5)
	}

	// Disconnect device via revoke -> WS closes.
	h.DisconnectDevice("dev-1")
	select {
	case err := <-readErrCh:
		if err == nil {
			t.Fatal("expected non-nil error after DisconnectDevice")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected WS connection to close after DisconnectDevice")
	}
}

func TestBuildFramePagesNetOrderAndSparklineHistory(t *testing.T) {
	hist := NewMetricHistory()

	// Warmup sample (all zero delta) followed by real reading should reseed cleanly.
	hist.Push(&platform.Snapshot{CPUPercent: 0, RAMPercent: 40, NetTxBytesPS: 0, NetRxBytesPS: 0})
	gpuPct := 62.0
	gpuTemp := 67.0
	cpuTemp := 58.0
	cpuClk := 4800.0
	cpuPwr := 42.0
	gpuPwr := 180.0
	fanRPM := 1350.0
	diskR := 12.0 * 1024 * 1024
	diskW := 6.0 * 1024 * 1024
	diskUsed := 240.0
	diskTot := 500.0
	diskPct := 48.0
	batPct := 84.0
	batChg := true

	snap := &platform.Snapshot{
		CPUPercent:       35.0,
		CPUTempC:         &cpuTemp,
		CPUClockMHz:      &cpuClk,
		CPUPowerW:        &cpuPwr,
		GPUPercent:       &gpuPct,
		GPUTempC:         &gpuTemp,
		GPUPowerW:        &gpuPwr,
		FanRPM:           &fanRPM,
		RAMUsedGB:        16.0,
		RAMTotalGB:       32.0,
		RAMPercent:       50.0,
		NetTxBytesPS:     2 * 1024 * 1024, // 2.0 MB/s upload
		NetRxBytesPS:     8 * 1024 * 1024, // 8.0 MB/s download
		DiskReadBytesPS:  &diskR,
		DiskWriteBytesPS: &diskW,
		DiskUsedGB:       &diskUsed,
		DiskTotalGB:      &diskTot,
		DiskPercent:      &diskPct,
		BatteryPct:       &batPct,
		BatteryCharging:  &batChg,
	}
	hist.Push(snap)

	cfg := config.Default()
	cfg.Pages = []config.CanvasPage{
		{
			ID:    "p1",
			Title: "Core",
			Cols:  config.CanvasGridCols,
			Rows:  config.CanvasGridRows,
			Cards: []config.CanvasCard{
				{ID: "p1-cpu", Type: config.CanvasCardMetric, X: 0, Y: 0, W: 6, H: 2, Metric: config.MetricCPU, Style: config.SlotStyleSparkline},
				{ID: "p1-net", Type: config.CanvasCardMetric, X: 6, Y: 0, W: 6, H: 2, Metric: config.MetricNet, Style: config.SlotStyleSparkline},
				{ID: "p1-dio", Type: config.CanvasCardMetric, X: 0, Y: 2, W: 6, H: 2, Metric: config.MetricDiskIO, Style: config.SlotStyleSparkline},
				{ID: "p1-bat", Type: config.CanvasCardMetric, X: 6, Y: 2, W: 6, H: 2, Metric: config.MetricBattery, Style: config.SlotStyleMetric},
			},
		},
		{
			ID:    "p2",
			Title: "Extra",
			Cols:  config.CanvasGridCols,
			Rows:  config.CanvasGridRows,
			Cards: []config.CanvasCard{
				{ID: "p2-pf", Type: config.CanvasCardMetric, X: 0, Y: 0, W: 6, H: 4, Metric: config.MetricPowerFan},
				{ID: "p2-tmp", Type: config.CanvasCardMetric, X: 6, Y: 0, W: 6, H: 4, Metric: config.MetricTemps},
			},
		},
	}
	cfg.Normalize()

	histSnap := hist.Snapshot()
	pages, flat := BuildFramePages(snap, &histSnap, &cfg, nil)
	if len(pages) != 2 || len(flat) != 6 {
		t.Fatalf("unexpected pages=%d flat=%d", len(pages), len(flat))
	}

	cpuW := pages[0].Widgets[0]
	if cpuW.Kind != protocol.WidgetKindSparkline || len(cpuW.Series) != HistoryLength || cpuW.Series[0] != 35 {
		t.Fatalf("unexpected cpu sparkline widget: %+v", cpuW)
	}
	if cpuW.Badge != "58°C · 42W" || cpuW.Sub != "4.8GHz" {
		t.Fatalf("expected CPU badge %q and sub %q, got badge=%q sub=%q", "58°C · 42W", "4.8GHz", cpuW.Badge, cpuW.Sub)
	}

	// Verify upload (↑) is on top (A) and download (↓) is on bottom (B).
	netW := pages[0].Widgets[1]
	if netW.ALabel != "↑" || netW.AValue != "2.0 MB/s" || netW.BLabel != "↓" || netW.BValue != "8.0 MB/s" {
		t.Fatalf("expected ↑ upload top and ↓ download bottom, got %+v", netW)
	}
	if len(netW.Series) != HistoryLength || len(netW.SeriesB) != HistoryLength {
		t.Fatalf("expected dual net sparkline series, got a=%d b=%d", len(netW.Series), len(netW.SeriesB))
	}
	if netW.Series[HistoryLength-1] != 25 || netW.SeriesB[HistoryLength-1] != 100 {
		t.Fatalf("expected proportional dual net scale (25 vs 100), got a=%d b=%d", netW.Series[HistoryLength-1], netW.SeriesB[HistoryLength-1])
	}

	batW := pages[0].Widgets[3]
	if batW.Value != "84" || batW.Sub != "Charging" {
		t.Fatalf("unexpected battery widget: %+v", batW)
	}
	pwrW := pages[1].Widgets[0]
	if pwrW.AValue != "42W · 180W" || pwrW.BValue != "1350 RPM" {
		t.Fatalf("unexpected power_fan widget: %+v", pwrW)
	}
	tmpW := pages[1].Widgets[1]
	if tmpW.AValue != "58°C" || tmpW.BValue != "67°C" {
		t.Fatalf("unexpected temps widget: %+v", tmpW)
	}

	// Verify ring style, selective fields, RAM pct unit, NET bits (Mbps), and unified disk card.
	cfg2 := config.Default()
	cfg2.Pages = []config.CanvasPage{
		{
			ID:   "custom",
			Cols: config.CanvasGridCols,
			Rows: config.CanvasGridRows,
			Cards: []config.CanvasCard{
				{ID: "c1", Type: config.CanvasCardMetric, X: 0, Y: 0, W: 6, H: 2, Metric: config.MetricCPU, Style: config.SlotStyleRing, Fields: []string{"temp", "fan"}, Color: "#34D399"},
				{ID: "c2", Type: config.CanvasCardMetric, X: 6, Y: 0, W: 6, H: 2, Metric: config.MetricRAM, Style: config.SlotStyleRing, Fields: []string{"free"}, Unit: "pct"},
				{ID: "c3", Type: config.CanvasCardMetric, X: 0, Y: 2, W: 6, H: 2, Metric: config.MetricNet, Style: config.SlotStyleStatPair, Unit: "bits"},
				{ID: "c4", Type: config.CanvasCardMetric, X: 6, Y: 2, W: 6, H: 2, Metric: config.MetricDisk, Style: config.SlotStyleMetric, Fields: []string{"space", "io"}},
			},
		},
	}
	cfg2.Normalize()
	pages2, _ := BuildFramePages(snap, &histSnap, &cfg2, nil)
	if pages2[0].Widgets[0].Kind != protocol.WidgetKindRing || pages2[0].Widgets[0].Color != "#34D399" {
		t.Fatalf("expected ring CPU widget with custom color, got %+v", pages2[0].Widgets[0])
	}
	if pages2[0].Widgets[0].Badge != "58°C" || pages2[0].Widgets[0].Sub != "1350 RPM" {
		t.Fatalf("expected CPU badge/sub respecting selected fields [temp, fan], got badge=%q sub=%q", pages2[0].Widgets[0].Badge, pages2[0].Widgets[0].Sub)
	}
	if pages2[0].Widgets[1].Value != "50" || pages2[0].Widgets[1].Unit != "%" ||
		!strings.Contains(pages2[0].Widgets[1].Badge, "16.0G Free") ||
		!strings.Contains(pages2[0].Widgets[1].Meta, "16.0/32 GB") {
		t.Fatalf("expected RAM pct primary + meta/badge, got %+v", pages2[0].Widgets[1])
	}
	if !strings.Contains(pages2[0].Widgets[2].AValue, "Mbps") || !strings.Contains(pages2[0].Widgets[2].BValue, "Mbps") {
		t.Fatalf("expected Mbps net unit, got %+v", pages2[0].Widgets[2])
	}
	if !strings.Contains(pages2[0].Widgets[3].Sub, "240/500 GB") || !strings.Contains(pages2[0].Widgets[3].Sub, "R 12.0 MB/s") {
		t.Fatalf("expected unified disk sub with space + io, got %+v", pages2[0].Widgets[3].Sub)
	}

	// Verify Ping, Uptime, Swap, NET+Ping header, and specific disk drive selection.
	pingMs := 18.4
	pingLoss := 0.0
	swUsed := 2.4
	swTot := 8.0
	swPct := 30.0
	upSec := uint64(3*86400 + 5*3600 + 12*60)
	snap.PingMs = &pingMs
	snap.PingLossPct = &pingLoss
	snap.PingTarget = "223.5.5.5"
	snap.SwapUsedGB = &swUsed
	snap.SwapTotalGB = &swTot
	snap.SwapPercent = &swPct
	snap.UptimeSec = &upSec
	snap.DiskVolumes = []platform.DiskVolume{
		{ID: "C:", Label: "C:", UsedGB: 100, TotalGB: 250, Percent: 40},
		{ID: "D:", Label: "D:", UsedGB: 600, TotalGB: 1000, Percent: 60},
	}
	hist.Push(snap)
	histSnap2 := hist.Snapshot()

	cfg3 := config.Default()
	cfg3.Pages = []config.CanvasPage{
		{
			ID:   "extra",
			Cols: config.CanvasGridCols,
			Rows: config.CanvasGridRows,
			Cards: []config.CanvasCard{
				{ID: "n1", Type: config.CanvasCardMetric, X: 0, Y: 0, W: 6, H: 2, Metric: config.MetricNet, Style: config.SlotStyleSparkline, Fields: []string{"ping"}},
				{ID: "n2", Type: config.CanvasCardMetric, X: 6, Y: 0, W: 6, H: 2, Metric: config.MetricNet, Style: config.SlotStyleStatPair, Fields: []string{}},
				{ID: "r1", Type: config.CanvasCardMetric, X: 0, Y: 2, W: 6, H: 2, Metric: config.MetricRAM, Style: config.SlotStyleMetric, Fields: []string{"swap"}},
				{ID: "d1", Type: config.CanvasCardMetric, X: 6, Y: 2, W: 6, H: 2, Metric: config.MetricDisk, Style: config.SlotStyleRing, Fields: []string{"space"}, Target: "D:"},
			},
		},
		{
			ID:   "extra2",
			Cols: config.CanvasGridCols,
			Rows: config.CanvasGridRows,
			Cards: []config.CanvasCard{
				{ID: "u1", Type: config.CanvasCardMetric, X: 0, Y: 0, W: 6, H: 4, Metric: config.MetricUptime, Style: config.SlotStyleMetric},
			},
		},
	}
	cfg3.Normalize()
	pages3, _ := BuildFramePages(snap, &histSnap2, &cfg3, nil)
	if pages3[0].Widgets[0].Sub != "Ping 18ms · Loss 0%" {
		t.Fatalf("expected NET with ping enabled to show Ping 18ms · Loss 0%% sub, got %+v", pages3[0].Widgets[0])
	}
	if pages3[0].Widgets[1].Sub != "" {
		t.Fatalf("expected NET with empty fields [] to hide ping sub, got %+v", pages3[0].Widgets[1])
	}
	if !strings.Contains(pages3[0].Widgets[2].Sub, "Swap 2.4/8G") {
		t.Fatalf("expected Swap in RAM sub, got %q", pages3[0].Widgets[2].Sub)
	}
	if pages3[0].Widgets[3].Label != "DISK D:" || pages3[0].Widgets[3].Value != "60" || !strings.Contains(pages3[0].Widgets[3].Sub, "600/1000 GB") {
		t.Fatalf("expected D: volume disk widget, got %+v", pages3[0].Widgets[3])
	}
	if pages3[1].Widgets[0].Value != "3d 5h" {
		t.Fatalf("unexpected uptime widget: %+v", pages3[1].Widgets[0])
	}
}

func TestBuildFramePagesWithHomeBento(t *testing.T) {
	cfg := config.Default()
	cfg.HostName = "DESK-RIG"
	cfg.UI.Lang = "en"

	gpuPct := 55.0
	upSec := uint64(2*3600 + 15*60)
	batPct := 76.0
	batChg := true
	snap := &platform.Snapshot{
		CPUPercent:      28.0,
		GPUPercent:      &gpuPct,
		RAMUsedGB:       12.0,
		RAMTotalGB:      32.0,
		RAMPercent:      37.5,
		NetRxBytesPS:    5 * 1024 * 1024,
		NetTxBytesPS:    1 * 1024 * 1024,
		UptimeSec:       &upSec,
		BatteryPct:      &batPct,
		BatteryCharging: &batChg,
	}
	audio := &platform.AudioState{Volume: 64, Muted: false, Available: true}

	pages, flat := BuildFramePagesWithAudio(snap, nil, audio, &cfg, nil)
	if len(pages) != 2 {
		t.Fatalf("expected Home + 1 monitor page, got %d", len(pages))
	}
	home := pages[0]
	if home.ID != "home" || home.Template != protocol.TemplateCanvas || home.Cols != config.CanvasGridCols || home.Rows != config.CanvasGridRows {
		t.Fatalf("unexpected home canvas page metadata: %+v", home)
	}
	if len(home.Widgets) != 4 {
		t.Fatalf("expected 4 default home widgets, got %d", len(home.Widgets))
	}
	// Legacy flat widgets should remain purely monitor metrics (4 items).
	if len(flat) != 4 {
		t.Fatalf("expected 4 flat monitor widgets, got %d", len(flat))
	}
	if home.Widgets[0].Kind != protocol.WidgetKindClock || home.Widgets[0].W != 6 || home.Widgets[0].H != 2 {
		t.Fatalf("unexpected clock widget: %+v", home.Widgets[0])
	}
	if home.Widgets[1].Kind != protocol.WidgetKindStatsQuad || len(home.Widgets[1].Stats) != 4 {
		t.Fatalf("unexpected stats_quad widget: %+v", home.Widgets[1])
	}
	if home.Widgets[1].Stats[0].Value != "28%" || home.Widgets[1].Stats[3].Value != "↓5.0M" {
		t.Fatalf("unexpected stats_quad values: %+v", home.Widgets[1].Stats)
	}
	if home.Widgets[2].Kind != protocol.WidgetKindVolume || home.Widgets[2].Value != "64" || home.Widgets[2].Available == nil || !*home.Widgets[2].Available {
		t.Fatalf("unexpected volume widget: %+v", home.Widgets[2])
	}
	if home.Widgets[3].Kind != protocol.WidgetKindActionGrid || home.Widgets[3].Density != config.ActionDensityAuto || len(home.Widgets[3].Items) != 4 || home.Widgets[3].Items[0].Icon != "sys:lock_screen" {
		t.Fatalf("unexpected home actions widget: %+v", home.Widgets[3])
	}

	// Host, metric, and single action_tile cards on custom 12x4 canvas page.
	cfg.Pages[0].Cards = []config.CanvasCard{
		{ID: "h1", Type: config.CanvasCardHost, X: 0, Y: 0, W: 6, H: 2},
		{ID: "m1", Type: config.CanvasCardMetric, X: 6, Y: 0, W: 3, H: 2, Metric: config.MetricCPU, Style: config.SlotStyleRing},
		{ID: "t1", Type: config.CanvasCardActionTile, X: 9, Y: 0, W: 3, H: 2, Title: "Lock Now", ActionID: "sys:lock_screen"},
	}
	pages2, _ := BuildFramePagesWithAudio(snap, nil, audio, &cfg, nil)
	hostW := pages2[0].Widgets[0]
	if hostW.Kind != protocol.WidgetKindHost || hostW.Value != "DESK-RIG" || hostW.AValue != "2h 15m" || hostW.BValue != "76% ⚡" {
		t.Fatalf("unexpected host widget: %+v", hostW)
	}
	metricW := pages2[0].Widgets[1]
	if metricW.Kind != protocol.WidgetKindRing || metricW.X != 6 || metricW.W != 3 {
		t.Fatalf("unexpected metric canvas widget: %+v", metricW)
	}
	tileW := pages2[0].Widgets[2]
	if tileW.Kind != protocol.WidgetKindActionTile || len(tileW.Items) != 1 || tileW.Items[0].Label != "Lock Now" || tileW.Items[0].Icon != "sys:lock_screen" {
		t.Fatalf("unexpected action_tile canvas widget: %+v", tileW)
	}
}

func TestHubZeroPollPerCanvasPageID(t *testing.T) {
	cfg := config.Default()
	cfg.IntervalMS = 250
	cfg.PingTarget = "off"
	cfg.Pages = []config.CanvasPage{
		{
			ID:    "quiet-home",
			Title: "Quiet",
			Cols:  config.CanvasGridCols,
			Rows:  config.CanvasGridRows,
			Cards: []config.CanvasCard{
				{ID: "c1", Type: config.CanvasCardClock, X: 0, Y: 0, W: 6, H: 4},
				{ID: "a1", Type: config.CanvasCardActionTile, X: 6, Y: 0, W: 6, H: 2, ActionID: "sys:lock_screen"},
			},
		},
		config.PagePreset(config.PresetMonitor2x2, "mon-1", "Monitor", nil),
	}

	fc := &fakeCollector{snap: platform.Snapshot{CPUPercent: 10}}
	h := New("host-1", &cfg, fc, nil, nil, nil, nil)
	defer h.Close()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		h.ServeClient(r.Context(), conn, "dev-canvas")
	}))
	defer ts.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http"), nil)
	if err != nil {
		t.Fatalf("Dial ws: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	// Page 0 ("quiet-home") has only clock + action_tile -> zero collector calls!
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"client.state","page":"canvas","page_id":"quiet-home"}`)); err != nil {
		t.Fatalf("write quiet canvas state: %v", err)
	}
	time.Sleep(150 * time.Millisecond)
	pausedCalls := fc.calls.Load()
	_, active := h.Stats()
	if active != 0 {
		t.Fatalf("expected 0 active metrics clients on quiet-home, got %d", active)
	}
	time.Sleep(550 * time.Millisecond)
	if later := fc.calls.Load(); later != pausedCalls {
		t.Fatalf("collector polled on quiet canvas page: before=%d after=%d", pausedCalls, later)
	}

	// Swipe to telemetry canvas page ("mon-1") -> collector MUST start immediately!
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"client.state","page":"canvas","page_id":"mon-1"}`)); err != nil {
		t.Fatalf("write monitor canvas state: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && fc.calls.Load() == pausedCalls {
		time.Sleep(25 * time.Millisecond)
	}
	if fc.calls.Load() == pausedCalls {
		t.Fatal("expected collector to start polling on telemetry canvas page mon-1")
	}
	if _, active = h.Stats(); active != 1 {
		t.Fatalf("expected 1 active metrics client on mon-1, got %d", active)
	}

	// Swipe to trailing unmounted Push page ("push-1") -> collector MUST stop again!
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"client.state","page":"canvas","page_id":"push-1"}`)); err != nil {
		t.Fatalf("write push canvas state: %v", err)
	}
	time.Sleep(150 * time.Millisecond)
	pushCalls := fc.calls.Load()
	if _, active = h.Stats(); active != 0 {
		t.Fatalf("expected 0 active metrics clients on push-1, got %d", active)
	}
	time.Sleep(500 * time.Millisecond)
	if later := fc.calls.Load(); later != pushCalls {
		t.Fatalf("collector polled on trailing push page: before=%d after=%d", pushCalls, later)
	}
}

type fakeWeatherFetcher struct {
	calls atomic.Int64
	info  protocol.WeatherInfo
}

func (f *fakeWeatherFetcher) Fetch(context.Context, float64, float64, string, string) (*protocol.WeatherInfo, error) {
	f.calls.Add(1)
	cp := f.info
	return &cp, nil
}

func TestHubWeatherLifecycleZeroGoroutinesAndStandbyLayout(t *testing.T) {
	waitZeroWeather := func(h *Hub, label string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if h.WeatherGoroutineCount() == 0 {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s: expected 0 weather goroutines, got %d", label, h.WeatherGoroutineCount())
	}

	// 1. Disabled weather MUST spawn 0 goroutines and make 0 fetch calls even with connected clients.
	cfg := config.Default()
	cfg.IntervalMS = 250
	cfg.PingTarget = "off"
	cfg.Weather.Enabled = false
	cfg.Standby.Style = config.StandbyStyleInfo
	cfg.Standby.Night.Enabled = true
	b := 7
	cfg.Standby.Night.Brightness = &b

	fc := &fakeCollector{snap: platform.Snapshot{CPUPercent: 20}}
	wf := &fakeWeatherFetcher{
		info: protocol.WeatherInfo{
			Temp: 21.5, Unit: "c", Code: 0, Icon: "sun", Condition: "Clear",
			Hi: 25, Lo: 16, FeelsLike: 22, City: "Shanghai", FetchedAt: 1735000000,
		},
	}

	h := New("host-w", &cfg, fc, nil, nil, nil, nil)
	h.SetWeatherFetcher(wf)
	defer h.Close()

	if h.WeatherGoroutineCount() != 0 || wf.calls.Load() != 0 {
		t.Fatalf("expected 0 weather goroutines & calls when disabled, got g=%d calls=%d", h.WeatherGoroutineCount(), wf.calls.Load())
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		h.ServeClient(r.Context(), conn, "dev-w")
	}))
	defer ts.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http"), nil)
	if err != nil {
		t.Fatalf("Dial ws: %v", err)
	}

	msgCh := make(chan map[string]any, 16)
	go func() {
		for {
			_, raw, readErr := conn.Read(ctx)
			if readErr != nil {
				return
			}
			var m map[string]any
			if json.Unmarshal(raw, &m) == nil {
				msgCh <- m
			}
		}
	}()

	// Initial layout must carry synced standby settings.
	select {
	case m := <-msgCh:
		if m["type"] != "layout" {
			t.Fatalf("expected layout first, got %v", m)
		}
		st, ok := m["standby"].(map[string]any)
		if !ok || st["style"] != "info" {
			t.Fatalf("expected layout.standby.style=info, got %v", m["standby"])
		}
		night, ok := st["night"].(map[string]any)
		if !ok || night["enabled"] != true || night["brightness"] != float64(7) {
			t.Fatalf("unexpected layout.standby.night: %v", st["night"])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for layout")
	}

	time.Sleep(100 * time.Millisecond)
	if h.WeatherGoroutineCount() != 0 || wf.calls.Load() != 0 {
		t.Fatalf("disabled weather should stay at 0 goroutines/calls with active client, got g=%d calls=%d", h.WeatherGoroutineCount(), wf.calls.Load())
	}

	// 2. Enable weather via hot-reload -> weather goroutine starts and pushes WeatherMessage.
	enCfg := cfg.Clone()
	enCfg.Weather = config.WeatherConfig{Enabled: true, City: "Shanghai", Lat: 31.23, Lon: 121.47, Unit: "c", IntervalMin: 20}
	h.UpdateConfig(&enCfg)

	gotWeather := false
	deadline := time.After(2 * time.Second)
	for !gotWeather {
		select {
		case m := <-msgCh:
			if m["type"] == "weather" {
				wObj, _ := m["weather"].(map[string]any)
				if wObj["icon"] == "sun" && wObj["city"] == "Shanghai" {
					gotWeather = true
				}
			}
		case <-deadline:
			t.Fatal("timed out waiting for WeatherMessage after enabling weather")
		}
	}
	if h.WeatherGoroutineCount() != 1 || wf.calls.Load() != 1 {
		t.Fatalf("expected 1 active weather goroutine and 1 fetch, got g=%d calls=%d", h.WeatherGoroutineCount(), wf.calls.Load())
	}

	// 3. Switch to clock page -> weather goroutine stays active (1), hardware collector stops.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"client.state","page":"clock"}`)); err != nil {
		t.Fatalf("write clock state: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if h.WeatherGoroutineCount() != 1 {
		t.Fatalf("expected weather goroutine active on clock page, got %d", h.WeatherGoroutineCount())
	}

	// 4. Switch to asleep -> weather goroutine MUST exit to 0.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"client.state","page":"asleep"}`)); err != nil {
		t.Fatalf("write asleep state: %v", err)
	}
	waitZeroWeather(h, "after client enters asleep")

	// 5. Switch back to clock then disconnect last client -> weather goroutine MUST return to 0.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"client.state","page":"clock"}`)); err != nil {
		t.Fatalf("write clock state again: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if h.WeatherGoroutineCount() != 1 {
		t.Fatalf("expected weather goroutine restarted on clock, got %d", h.WeatherGoroutineCount())
	}
	_ = conn.Close(websocket.StatusNormalClosure, "")
	waitZeroWeather(h, "after last client disconnects")
}

func TestV060QuadSemanticColorsNetTargetAndUnavailableFallback(t *testing.T) {
	cfg := config.Default()
	cfg.Pages = []config.CanvasPage{
		{
			ID:   "p1",
			Cols: config.CanvasGridCols,
			Rows: config.CanvasGridRows,
			Cards: []config.CanvasCard{
				{ID: "q1", Type: config.CanvasCardStatsQuad, X: 0, Y: 0, W: 6, H: 2, Metrics: []string{config.MetricCPU, config.MetricGPU, config.MetricRAM, config.MetricNet}},
				{ID: "n1", Type: config.CanvasCardMetric, X: 6, Y: 0, W: 6, H: 2, Metric: config.MetricNet, Style: config.SlotStyleStatPair, Target: "en0"},
				{ID: "b1", Type: config.CanvasCardMetric, X: 0, Y: 2, W: 6, H: 2, Metric: config.MetricBattery, Style: config.SlotStyleMetric},
			},
		},
	}
	cfg.Normalize()

	snap := &platform.Snapshot{
		CPUPercent:   22,
		RAMPercent:   50,
		NetRxBytesPS: 10 * 1024 * 1024,
		NetTxBytesPS: 2 * 1024 * 1024,
		NetInterfaces: []platform.NetInterface{
			{ID: "en0", Label: "en0", RxBytesPS: 3 * 1024 * 1024, TxBytesPS: 512 * 1024},
		},
	}
	pages, _ := BuildFramePagesWithContext(&FrameContext{Snap: snap}, &cfg, nil)
	ws := pages[0].Widgets

	// 1. stats_quad carries canonical semantic colors.
	if ws[0].Stats[0].Color != colorCPU || ws[0].Stats[1].Color != colorGPU ||
		ws[0].Stats[2].Color != colorRAM || ws[0].Stats[3].Color != colorNetUp {
		t.Fatalf("unexpected stats_quad semantic colors: %+v", ws[0].Stats)
	}
	// 2. NET target="en0" isolates en0 throughput and labels it cleanly.
	if ws[1].Label != "NET en0" || ws[1].AValue != "512 KB/s" || ws[1].BValue != "3.0 MB/s" {
		t.Fatalf("unexpected targeted NET widget: %+v", ws[1])
	}
	// 3. Unavailable desktop battery reports Available=false gracefully.
	if ws[2].Available == nil || *ws[2].Available || ws[2].Value != "—" {
		t.Fatalf("expected graceful unavailable fallback, got %+v", ws[2])
	}
}

func TestV060FlexGridBorderlessAndCPULoadToggle(t *testing.T) {
	load1 := 1.43
	snap := &platform.Snapshot{
		CPUPercent: 14,
		CPUCores:   10,
		Load1:      &load1,
	}
	cfg := config.Default()
	cfg.Pages = []config.CanvasPage{
		{
			ID:   "flex",
			Cols: 8,
			Rows: 6,
			Cards: []config.CanvasCard{
				{ID: "cpu-default", Type: config.CanvasCardMetric, X: 0, Y: 0, W: 4, H: 1, Metric: config.MetricCPU, Style: config.SlotStyleSparkline, Borderless: true},
				{ID: "cpu-noload", Type: config.CanvasCardMetric, X: 4, Y: 0, W: 4, H: 1, Metric: config.MetricCPU, Style: config.SlotStyleSparkline, Fields: []string{"temp", "clock", "power"}},
				{ID: "ag-custom", Type: config.CanvasCardActionGrid, X: 0, Y: 1, W: 8, H: 2, GridCols: 4, GridRows: 2, Borderless: true},
			},
		},
	}
	cfg.Normalize()
	pages, _ := BuildFramePagesWithContext(&FrameContext{Snap: snap}, &cfg, nil)
	if pages[0].Cols != 8 || pages[0].Rows != 6 {
		t.Fatalf("expected custom 8x6 page frame, got %dx%d", pages[0].Cols, pages[0].Rows)
	}
	ws := pages[0].Widgets
	if !ws[0].Borderless || ws[0].Sub != "Load 1.43" {
		t.Fatalf("expected default CPU card borderless with Load 1.43, got %+v", ws[0])
	}
	if ws[1].Borderless || ws[1].Sub != "" {
		t.Fatalf("expected CPU card without load field to hide Load, got %+v", ws[1])
	}
	if !ws[2].Borderless || ws[2].GridCols != 4 || ws[2].GridRows != 2 {
		t.Fatalf("expected action_grid borderless with 4x2 override, got %+v", ws[2])
	}
}

type fakeBatteryCollector struct {
	mu       sync.Mutex
	pct      float64
	charging bool
	avail    bool
	collects atomic.Int32
	reads    atomic.Int32
}

func (f *fakeBatteryCollector) Collect(context.Context) (platform.Snapshot, error) {
	f.collects.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	snap := platform.Snapshot{CPUPercent: 12, RAMPercent: 40}
	if f.avail {
		p := f.pct
		c := f.charging
		snap.BatteryPct = &p
		snap.BatteryCharging = &c
	}
	return snap, nil
}

func (f *fakeBatteryCollector) Reset() {}

func (f *fakeBatteryCollector) ReadBattery() (pct float64, charging, ok bool) {
	f.reads.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pct, f.charging, f.avail
}

func TestZeroPollPageSamplesAndPreservesHostBattery(t *testing.T) {
	cfg := config.Default()
	cfg.PingTarget = "off"
	cfg.Pages = []config.CanvasPage{
		config.PagePreset(config.PresetWeatherStation, "wx", "Weather", nil),
	}
	cfg.Normalize()

	coll := &fakeBatteryCollector{pct: 78.4, charging: true, avail: true}
	h := New("test-host", &cfg, coll, nil, nil, nil, nil)
	defer h.Close()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		h.ServeClient(r.Context(), conn, "dev-wx")
	}))
	defer ts.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http"), nil)
	if err != nil {
		t.Fatalf("Dial ws: %v", err)
	}

	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"client.state","page":"canvas","page_id":"wx"}`)); err != nil {
		t.Fatalf("write wx client.state: %v", err)
	}

	var gotBat *protocol.BatteryInfo
	for gotBat == nil {
		_, raw, rErr := conn.Read(ctx)
		if rErr != nil {
			t.Fatalf("read ws frame: %v", rErr)
		}
		var env struct {
			Type        string                `json:"type"`
			HostBattery *protocol.BatteryInfo `json:"host_battery"`
		}
		if json.Unmarshal(raw, &env) == nil && env.Type == "frame" && env.HostBattery != nil {
			gotBat = env.HostBattery
		}
	}
	if gotBat.Pct != 78 || !gotBat.Charging {
		t.Fatalf("unexpected host_battery: %+v", gotBat)
	}
	if coll.collects.Load() != 0 {
		t.Fatalf("expected 0 full telemetry collects on zero-poll page, got %d", coll.collects.Load())
	}
	if h.BatteryGoroutineCount() != 1 {
		t.Fatalf("expected 1 active battery goroutine on zero-poll page, got %d", h.BatteryGoroutineCount())
	}

	// Disconnecting last client must stop battery goroutine cleanly (0 idle goroutines).
	_ = conn.Close(websocket.StatusNormalClosure, "")
	waitUntil := time.Now().Add(2 * time.Second)
	for h.BatteryGoroutineCount() != 0 && time.Now().Before(waitUntil) {
		time.Sleep(10 * time.Millisecond)
	}
	if h.BatteryGoroutineCount() != 0 {
		t.Fatalf("expected 0 battery goroutines after client disconnect, got %d", h.BatteryGoroutineCount())
	}
}
