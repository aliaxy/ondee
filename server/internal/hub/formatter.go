// Package hub manages authenticated WebSocket clients, page-aware zero-poll
// telemetry scheduling, diff-only frame broadcasting, and layout hot reloads.
package hub

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

const pushedWidgetsPerPage = 4

// BuildFramePages builds template-arranged monitor pages and a backward-compatible
// flat widget list from a telemetry snapshot, ring-buffer history, config, and
// external pushed widgets.
func BuildFramePages(
	snap *platform.Snapshot,
	hist *HistorySnapshot,
	cfg *config.Config,
	pushed []protocol.Widget,
) ([]protocol.MonitorPageFrame, []protocol.Widget) {
	if hist == nil {
		hist = &HistorySnapshot{}
	}
	cfgPages := cfg.Monitor.Pages
	if len(cfgPages) == 0 {
		cfgPages = config.DefaultMonitorConfig().Pages
	}

	pages := make([]protocol.MonitorPageFrame, 0, len(cfgPages)+1)
	flat := make([]protocol.Widget, 0, len(cfgPages)*4+len(pushed))

	for pIdx := range cfgPages {
		pageCfg := &cfgPages[pIdx]
		pageWidgets := make([]protocol.Widget, 0, len(pageCfg.Slots))
		for sIdx := range pageCfg.Slots {
			slot := &pageCfg.Slots[sIdx]
			id := fmt.Sprintf("p%d_%d_%s", pIdx, sIdx, slotIDToken(slot.Metric))
			w := buildSlotWidget(id, slot, snap, hist, cfg.Thresholds)
			pageWidgets = append(pageWidgets, w)
			if w.Kind != protocol.WidgetKindEmpty {
				flat = append(flat, w)
			}
		}
		pages = append(pages, protocol.MonitorPageFrame{
			ID:       pageCfg.ID,
			Title:    pageCfg.Title,
			Template: pageCfg.Template,
			Widgets:  pageWidgets,
		})
	}

	// Auto-append external /api/push/{id} widgets as trailing grid_2x2 pages.
	for i := 0; i < len(pushed); i += pushedWidgetsPerPage {
		end := min(i+pushedWidgetsPerPage, len(pushed))
		chunk := make([]protocol.Widget, end-i)
		copy(chunk, pushed[i:end])
		pages = append(pages, protocol.MonitorPageFrame{
			ID:       fmt.Sprintf("push-%d", i/pushedWidgetsPerPage+1),
			Title:    "Push",
			Template: protocol.TemplateGrid2x2,
			Widgets:  chunk,
		})
		flat = append(flat, chunk...)
	}

	return pages, flat
}

// BuildWidgets converts a telemetry Snapshot, configured thresholds, and custom
// pushed widgets into the default flat widget slice.
func BuildWidgets(snap *platform.Snapshot, th config.Thresholds, pushed []protocol.Widget) []protocol.Widget {
	cfg := config.Default()
	cfg.Thresholds = th
	_, flat := BuildFramePages(snap, nil, &cfg, pushed)
	return flat
}

// FormatRate formats bytes/second into compact, human-readable auto-scaled units.
func FormatRate(bytesPerSec float64) string {
	bytesPerSec = sanitizeNonNegative(bytesPerSec)
	const (
		kb = 1024.0
		mb = kb * 1024.0
		gb = mb * 1024.0
	)
	switch {
	case bytesPerSec >= gb:
		return fmt.Sprintf("%.1f GB/s", bytesPerSec/gb)
	case bytesPerSec >= mb:
		return fmt.Sprintf("%.1f MB/s", bytesPerSec/mb)
	case bytesPerSec >= kb:
		return fmt.Sprintf("%.0f KB/s", math.Round(bytesPerSec/kb))
	default:
		return "0 KB/s"
	}
}

// FormatRateBits formats bytes/second as bits/second (Kbps, Mbps, Gbps).
func FormatRateBits(bytesPerSec float64) string {
	bitsPerSec := sanitizeNonNegative(bytesPerSec) * 8.0
	const (
		k = 1000.0
		m = k * 1000.0
		g = m * 1000.0
	)
	switch {
	case bitsPerSec >= g:
		return fmt.Sprintf("%.1f Gbps", bitsPerSec/g)
	case bitsPerSec >= m:
		return fmt.Sprintf("%.1f Mbps", bitsPerSec/m)
	case bitsPerSec >= k:
		return fmt.Sprintf("%.0f Kbps", math.Round(bitsPerSec/k))
	default:
		return "0 Kbps"
	}
}

// WidgetsDigest hashes the canonical JSON serialization of widgets for diff-only checks.
func WidgetsDigest(widgets []protocol.Widget) ([32]byte, error) {
	b, err := json.Marshal(widgets)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(b), nil
}

// FrameDigest hashes both template pages and flat widgets for diff-only frame suppression.
func FrameDigest(pages []protocol.MonitorPageFrame, widgets []protocol.Widget) ([32]byte, error) {
	payload := struct {
		Pages   []protocol.MonitorPageFrame `json:"p"`
		Widgets []protocol.Widget           `json:"w"`
	}{
		Pages:   pages,
		Widgets: widgets,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(b), nil
}

func buildSlotWidget(
	id string,
	slot *config.MonitorSlot,
	snap *platform.Snapshot,
	hist *HistorySnapshot,
	th config.Thresholds,
) protocol.Widget {
	if slot.Metric == config.MetricEmpty {
		return protocol.Widget{ID: id, Kind: protocol.WidgetKindEmpty}
	}

	switch slot.Metric {
	case config.MetricCPU:
		return buildCPUWidget(id, slot, snap, hist, th.CPU)
	case config.MetricGPU:
		return buildGPUWidget(id, slot, snap, hist, th.GPU)
	case config.MetricRAM:
		return buildRAMWidget(id, slot, snap, hist, th.RAM)
	case config.MetricNet:
		return buildNetWidget(id, slot, snap, hist)
	case config.MetricPing:
		return buildPingWidget(id, slot, snap, hist)
	case config.MetricDisk:
		return buildDiskWidget(id, slot, snap, hist, th.RAM)
	case config.MetricDiskIO:
		return buildDiskIOWidget(id, slot, snap, hist)
	case config.MetricDiskSpace:
		return buildDiskSpaceWidget(id, slot, snap, hist, th.RAM)
	case config.MetricBattery:
		return buildBatteryWidget(id, slot, snap, hist)
	case config.MetricUptime:
		return buildUptimeWidget(id, slot, snap)
	case config.MetricPowerFan:
		return buildPowerFanWidget(id, slot, snap)
	case config.MetricTemps:
		return buildTempsWidget(id, slot, snap)
	default:
		return protocol.Widget{ID: id, Kind: protocol.WidgetKindEmpty}
	}
}

func buildCPUWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot, th config.Threshold) protocol.Widget {
	label := slotLabel(slot.Label, "CPU")
	if snap == nil {
		return unavailableWidget(id, label)
	}
	pct := math.Round(clampPercent(snap.CPUPercent))
	prog := pct / 100.0
	w := protocol.Widget{
		ID:       id,
		Kind:     singleWidgetKind(slot.Style),
		Label:    label,
		Value:    fmt.Sprintf("%.0f", pct),
		Unit:     "%",
		Sub:      formatCPUSub(snap, slot.Fields),
		Progress: &prog,
		Level:    levelFor(pct, th),
		Color:    slot.Color,
	}
	if w.Kind == protocol.WidgetKindSparkline {
		w.Series = hist.CPU
	}
	return w
}

func buildGPUWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot, th config.Threshold) protocol.Widget {
	label := slotLabel(slot.Label, "GPU")
	if snap == nil || snap.GPUPercent == nil {
		return unavailableWidget(id, label)
	}
	pct := math.Round(clampPercent(*snap.GPUPercent))
	prog := pct / 100.0
	w := protocol.Widget{
		ID:       id,
		Kind:     singleWidgetKind(slot.Style),
		Label:    label,
		Value:    fmt.Sprintf("%.0f", pct),
		Unit:     "%",
		Sub:      formatGPUSub(snap, slot.Fields),
		Progress: &prog,
		Level:    levelFor(pct, th),
		Color:    slot.Color,
	}
	if w.Kind == protocol.WidgetKindSparkline {
		w.Series = hist.GPU
	}
	return w
}

func buildRAMWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot, th config.Threshold) protocol.Widget {
	label := slotLabel(slot.Label, "RAM")
	if snap == nil {
		return unavailableWidget(id, label)
	}
	ramPct := math.Round(clampPercent(snap.RAMPercent))
	prog := ramPct / 100.0
	usedGB := math.Round(snap.RAMUsedGB*10) / 10
	totalGB := math.Round(snap.RAMTotalGB*10) / 10
	freeGB := math.Round(max(snap.RAMTotalGB-snap.RAMUsedGB, 0)*10) / 10

	val := fmt.Sprintf("%.1f", usedGB)
	unit := "GB"
	if slot.Unit == "pct" {
		val = fmt.Sprintf("%.0f", ramPct)
		unit = "%"
	}

	var parts []string
	if hasField(slot.Fields, "used_total", []string{"used_total"}) {
		parts = append(parts, fmt.Sprintf("%.1f/%.0f GB", usedGB, math.Round(totalGB)))
	}
	if hasField(slot.Fields, "free", []string{"used_total"}) {
		parts = append(parts, fmt.Sprintf("%.1fG free", freeGB))
	}
	if hasField(slot.Fields, "pct", []string{"used_total"}) && slot.Unit != "pct" {
		parts = append(parts, fmt.Sprintf("%.0f%%", ramPct))
	}
	if hasField(slot.Fields, "swap", []string{"used_total"}) && snap.SwapUsedGB != nil && snap.SwapTotalGB != nil && *snap.SwapTotalGB > 0 {
		parts = append(parts, fmt.Sprintf("Swap %.1f/%.0fG", *snap.SwapUsedGB, math.Round(*snap.SwapTotalGB)))
	}

	w := protocol.Widget{
		ID:       id,
		Kind:     singleWidgetKind(slot.Style),
		Label:    label,
		Value:    val,
		Unit:     unit,
		Sub:      strings.Join(parts, " · "),
		Progress: &prog,
		Level:    levelFor(ramPct, th),
		Color:    slot.Color,
	}
	if w.Kind == protocol.WidgetKindSparkline {
		w.Series = hist.RAM
	}
	return w
}

func buildNetWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot) protocol.Widget {
	label := slotLabel(slot.Label, "NET")
	if snap == nil {
		return unavailableWidget(id, label)
	}
	kind := protocol.WidgetKindSparkline
	if slot.Style == config.SlotStyleStatPair {
		kind = protocol.WidgetKindStatPair
	}
	fmtFn := FormatRate
	if slot.Unit == "bits" {
		fmtFn = FormatRateBits
	}
	var sub string
	if hasField(slot.Fields, "ping", []string{"ping"}) && snap.PingMs != nil {
		sub = fmt.Sprintf("%.0f ms", math.Round(*snap.PingMs))
	}
	// Upload (↑) on top, Download (↓) on bottom.
	w := protocol.Widget{
		ID:     id,
		Kind:   kind,
		Label:  label,
		Sub:    sub,
		Color:  slot.Color,
		ALabel: "↑",
		AValue: fmtFn(snap.NetTxBytesPS),
		BLabel: "↓",
		BValue: fmtFn(snap.NetRxBytesPS),
	}
	if kind == protocol.WidgetKindSparkline {
		w.Series = hist.NetTx
		w.SeriesB = hist.NetRx
	}
	return w
}

func buildPingWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot) protocol.Widget {
	label := slotLabel(slot.Label, "PING")
	if snap == nil || snap.PingMs == nil {
		return unavailableWidget(id, label)
	}
	ms := *snap.PingMs
	prog := clampPercent(ms/200.0*100.0) / 100.0
	level := protocol.LevelOK
	if ms >= 140 || (snap.PingLossPct != nil && *snap.PingLossPct >= 10) {
		level = protocol.LevelCrit
	} else if ms >= 60 || (snap.PingLossPct != nil && *snap.PingLossPct > 0) {
		level = protocol.LevelWarn
	}

	defs := []string{"loss", "target"}
	var parts []string
	if hasField(slot.Fields, "loss", defs) && snap.PingLossPct != nil {
		parts = append(parts, fmt.Sprintf("%.0f%% loss", math.Round(*snap.PingLossPct)))
	}
	if hasField(slot.Fields, "target", defs) && snap.PingTarget != "" {
		parts = append(parts, snap.PingTarget)
	}

	w := protocol.Widget{
		ID:       id,
		Kind:     singleWidgetKind(slot.Style),
		Label:    label,
		Value:    fmt.Sprintf("%.0f", math.Round(ms)),
		Unit:     "ms",
		Sub:      strings.Join(parts, " · "),
		Progress: &prog,
		Level:    level,
		Color:    slot.Color,
	}
	if w.Kind == protocol.WidgetKindSparkline {
		w.Series = hist.Ping
	}
	return w
}

func buildUptimeWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot) protocol.Widget {
	label := slotLabel(slot.Label, "UPTIME")
	if snap == nil || snap.UptimeSec == nil {
		return unavailableWidget(id, label)
	}
	sec := *snap.UptimeSec
	days := sec / 86400
	hours := (sec % 86400) / 3600
	mins := (sec % 3600) / 60

	var val, unit, sub string
	switch {
	case days > 0:
		val = fmt.Sprintf("%dd %dh", days, hours)
		sub = fmt.Sprintf("%dm", mins)
	case hours > 0:
		val = fmt.Sprintf("%dh %dm", hours, mins)
	default:
		val = fmt.Sprintf("%d", max(mins, 1))
		unit = "min"
	}

	return protocol.Widget{
		ID:    id,
		Kind:  protocol.WidgetKindMetric,
		Label: label,
		Value: val,
		Unit:  unit,
		Sub:   sub,
		Level: protocol.LevelOK,
		Color: slot.Color,
	}
}

func buildDiskWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot, th config.Threshold) protocol.Widget {
	fields := slot.Fields
	if len(fields) == 0 {
		fields = []string{"space", "io"}
	}
	wantSpace := slices.Contains(fields, "space")
	wantIO := slices.Contains(fields, "io")

	if !wantSpace && wantIO {
		return buildDiskIOWidget(id, slot, snap, hist)
	}

	var (
		usedGB  float64
		totalGB float64
		pct     float64
		hasData bool
		defLbl  = "DISK"
	)
	if snap != nil && slot.Target != "" {
		for i := range snap.DiskVolumes {
			v := &snap.DiskVolumes[i]
			if strings.EqualFold(v.ID, slot.Target) {
				usedGB = v.UsedGB
				totalGB = v.TotalGB
				pct = math.Round(clampPercent(v.Percent))
				defLbl = "DISK " + v.Label
				hasData = true
				break
			}
		}
	}
	if !hasData && snap != nil && snap.DiskPercent != nil && snap.DiskTotalGB != nil {
		if snap.DiskUsedGB != nil {
			usedGB = *snap.DiskUsedGB
		}
		totalGB = *snap.DiskTotalGB
		pct = math.Round(clampPercent(*snap.DiskPercent))
		hasData = true
	}

	label := slotLabel(slot.Label, defLbl)
	if !hasData {
		if wantIO && snap != nil && (snap.DiskReadBytesPS != nil || snap.DiskWriteBytesPS != nil) {
			return buildDiskIOWidget(id, slot, snap, hist)
		}
		return unavailableWidget(id, label)
	}

	prog := pct / 100.0
	var parts []string
	parts = append(parts, fmt.Sprintf("%.0f/%.0f GB", math.Round(usedGB), math.Round(totalGB)))
	if wantIO && (snap.DiskReadBytesPS != nil || snap.DiskWriteBytesPS != nil) {
		var r, wr float64
		if snap.DiskReadBytesPS != nil {
			r = *snap.DiskReadBytesPS
		}
		if snap.DiskWriteBytesPS != nil {
			wr = *snap.DiskWriteBytesPS
		}
		parts = append(parts, fmt.Sprintf("R %s · W %s", FormatRate(r), FormatRate(wr)))
	}

	kind := singleWidgetKind(slot.Style)
	w := protocol.Widget{
		ID:       id,
		Kind:     kind,
		Label:    label,
		Value:    fmt.Sprintf("%.0f", pct),
		Unit:     "%",
		Sub:      strings.Join(parts, " · "),
		Progress: &prog,
		Level:    levelFor(pct, th),
		Color:    slot.Color,
	}
	if kind == protocol.WidgetKindSparkline {
		if wantIO && len(hist.DiskRead) > 0 {
			w.Series = hist.DiskRead
			w.SeriesB = hist.DiskWrite
		} else {
			w.Series = hist.DiskSpace
		}
	}
	return w
}

func buildDiskIOWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot) protocol.Widget {
	label := slotLabel(slot.Label, "DISK")
	if snap == nil || (snap.DiskReadBytesPS == nil && snap.DiskWriteBytesPS == nil) {
		return unavailableWidget(id, label)
	}
	var readPS, writePS float64
	if snap.DiskReadBytesPS != nil {
		readPS = *snap.DiskReadBytesPS
	}
	if snap.DiskWriteBytesPS != nil {
		writePS = *snap.DiskWriteBytesPS
	}
	kind := protocol.WidgetKindSparkline
	if slot.Style == config.SlotStyleStatPair {
		kind = protocol.WidgetKindStatPair
	}
	w := protocol.Widget{
		ID:     id,
		Kind:   kind,
		Label:  label,
		Color:  slot.Color,
		ALabel: "R",
		AValue: FormatRate(readPS),
		BLabel: "W",
		BValue: FormatRate(writePS),
	}
	if kind == protocol.WidgetKindSparkline {
		w.Series = hist.DiskRead
		w.SeriesB = hist.DiskWrite
	}
	return w
}

func buildDiskSpaceWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot, th config.Threshold) protocol.Widget {
	cp := *slot
	cp.Fields = []string{"space"}
	return buildDiskWidget(id, &cp, snap, hist, th)
}

func buildBatteryWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot) protocol.Widget {
	label := slotLabel(slot.Label, "BATTERY")
	if snap == nil || snap.BatteryPct == nil {
		return unavailableWidget(id, label)
	}
	pct := math.Round(clampPercent(*snap.BatteryPct))
	prog := pct / 100.0
	level := protocol.LevelOK
	if pct <= 15 {
		level = protocol.LevelCrit
	} else if pct <= 30 {
		level = protocol.LevelWarn
	}
	sub := ""
	if hasField(slot.Fields, "status", []string{"status"}) {
		sub = "Battery"
		if snap.BatteryCharging != nil && *snap.BatteryCharging {
			if pct >= 100 {
				sub = "Charged"
			} else {
				sub = "Charging"
			}
		}
	}
	if snap.BatteryCharging != nil && *snap.BatteryCharging {
		level = protocol.LevelOK
	}
	w := protocol.Widget{
		ID:       id,
		Kind:     singleWidgetKind(slot.Style),
		Label:    label,
		Value:    fmt.Sprintf("%.0f", pct),
		Unit:     "%",
		Sub:      sub,
		Progress: &prog,
		Level:    level,
		Color:    slot.Color,
	}
	if w.Kind == protocol.WidgetKindSparkline {
		w.Series = hist.Battery
	}
	return w
}

func buildPowerFanWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot) protocol.Widget {
	label := slotLabel(slot.Label, "PWR / FAN")
	if snap == nil || (snap.CPUPowerW == nil && snap.GPUPowerW == nil && snap.FanRPM == nil && snap.GPUFanPct == nil) {
		return unavailableWidget(id, label)
	}
	powerVal := "—"
	switch {
	case snap.CPUPowerW != nil && snap.GPUPowerW != nil:
		powerVal = fmt.Sprintf("%.0fW · %.0fW", math.Round(*snap.CPUPowerW), math.Round(*snap.GPUPowerW))
	case snap.GPUPowerW != nil:
		powerVal = fmt.Sprintf("GPU %.0fW", math.Round(*snap.GPUPowerW))
	case snap.CPUPowerW != nil:
		powerVal = fmt.Sprintf("CPU %.0fW", math.Round(*snap.CPUPowerW))
	}
	fanVal := "—"
	switch {
	case snap.FanRPM != nil:
		fanVal = fmt.Sprintf("%.0f RPM", math.Round(*snap.FanRPM))
	case snap.GPUFanPct != nil:
		fanVal = fmt.Sprintf("GPU %.0f%%", math.Round(*snap.GPUFanPct))
	}
	return protocol.Widget{
		ID:     id,
		Kind:   protocol.WidgetKindStatPair,
		Label:  label,
		ALabel: "⚡",
		AValue: powerVal,
		BLabel: "◎",
		BValue: fanVal,
	}
}

func buildTempsWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot) protocol.Widget {
	label := slotLabel(slot.Label, "TEMPS")
	if snap == nil || (snap.CPUTempC == nil && snap.GPUTempC == nil) {
		return unavailableWidget(id, label)
	}
	cpuVal := "—"
	if snap.CPUTempC != nil {
		cpuVal = fmt.Sprintf("%.0f°C", math.Round(*snap.CPUTempC))
	}
	gpuVal := "—"
	if snap.GPUTempC != nil {
		gpuVal = fmt.Sprintf("%.0f°C", math.Round(*snap.GPUTempC))
	}
	return protocol.Widget{
		ID:     id,
		Kind:   protocol.WidgetKindStatPair,
		Label:  label,
		ALabel: "C",
		AValue: cpuVal,
		BLabel: "G",
		BValue: gpuVal,
	}
}

func hasField(fields []string, target string, defaults []string) bool {
	if len(fields) == 0 {
		return slices.Contains(defaults, target)
	}
	return slices.Contains(fields, target)
}

func formatCPUSub(snap *platform.Snapshot, fields []string) string {
	defs := []string{"temp", "clock", "power"}
	var parts []string
	if hasField(fields, "temp", defs) && snap.CPUTempC != nil {
		parts = append(parts, fmt.Sprintf("%.0f°C", math.Round(*snap.CPUTempC)))
	}
	if hasField(fields, "clock", defs) && snap.CPUClockMHz != nil && *snap.CPUClockMHz > 0 {
		parts = append(parts, formatClock(*snap.CPUClockMHz))
	}
	if hasField(fields, "power", defs) && snap.CPUPowerW != nil && *snap.CPUPowerW > 0 {
		parts = append(parts, fmt.Sprintf("%.0fW", math.Round(*snap.CPUPowerW)))
	}
	if hasField(fields, "fan", defs) && snap.FanRPM != nil && *snap.FanRPM > 0 {
		parts = append(parts, fmt.Sprintf("%.0f RPM", math.Round(*snap.FanRPM)))
	}
	return strings.Join(parts, " · ")
}

func formatGPUSub(snap *platform.Snapshot, fields []string) string {
	defs := []string{"temp", "vram", "power"}
	var parts []string
	if hasField(fields, "temp", defs) && snap.GPUTempC != nil {
		parts = append(parts, fmt.Sprintf("%.0f°C", math.Round(*snap.GPUTempC)))
	}
	if hasField(fields, "vram", defs) {
		switch {
		case snap.VRAMUsedGB != nil && snap.VRAMTotalGB != nil && *snap.VRAMTotalGB > 0:
			parts = append(parts, fmt.Sprintf("%.1f/%.0f GB", *snap.VRAMUsedGB, math.Round(*snap.VRAMTotalGB)))
		case snap.VRAMUsedGB != nil && *snap.VRAMUsedGB > 0:
			parts = append(parts, fmt.Sprintf("%.1f GB", *snap.VRAMUsedGB))
		}
	}
	if hasField(fields, "power", defs) && snap.GPUPowerW != nil && *snap.GPUPowerW > 0 {
		parts = append(parts, fmt.Sprintf("%.0fW", math.Round(*snap.GPUPowerW)))
	}
	if hasField(fields, "clock", defs) && snap.GPUClockMHz != nil && *snap.GPUClockMHz > 0 {
		parts = append(parts, formatClock(*snap.GPUClockMHz))
	}
	if hasField(fields, "fan", defs) && snap.GPUFanPct != nil {
		parts = append(parts, fmt.Sprintf("Fan %.0f%%", math.Round(*snap.GPUFanPct)))
	}
	return strings.Join(parts, " · ")
}

func formatClock(mhz float64) string {
	if mhz >= 1000 {
		return fmt.Sprintf("%.1fGHz", mhz/1000.0)
	}
	return fmt.Sprintf("%.0fMHz", math.Round(mhz))
}

func singleWidgetKind(style string) string {
	switch style {
	case config.SlotStyleMetric:
		return protocol.WidgetKindMetric
	case config.SlotStyleRing:
		return protocol.WidgetKindRing
	default:
		return protocol.WidgetKindSparkline
	}
}

func slotLabel(custom, fallback string) string {
	if trimmed := strings.TrimSpace(custom); trimmed != "" {
		return trimmed
	}
	return fallback
}

func slotIDToken(metric string) string {
	if metric == "" {
		return "empty"
	}
	return metric
}

func unavailableWidget(id, label string) protocol.Widget {
	return protocol.Widget{
		ID:    id,
		Kind:  protocol.WidgetKindMetric,
		Label: label,
		Value: "—",
		Sub:   "N/A",
		Level: protocol.LevelOK,
	}
}

func levelFor(pct float64, t config.Threshold) string {
	switch {
	case pct >= t.Crit:
		return protocol.LevelCrit
	case pct >= t.Warn:
		return protocol.LevelWarn
	default:
		return protocol.LevelOK
	}
}

func clampPercent(v float64) float64 {
	return min(max(v, 0), 100)
}
