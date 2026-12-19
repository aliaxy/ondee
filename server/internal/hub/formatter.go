// Package hub manages authenticated WebSocket clients, page-aware zero-poll
// telemetry scheduling, diff-only frame broadcasting, and layout hot reloads.
package hub

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

// BuildWidgets converts a telemetry Snapshot, configured thresholds, and custom
// pushed widgets into the canonical v1 Server-Driven UI widget slice.
func BuildWidgets(snap *platform.Snapshot, th config.Thresholds, pushed []protocol.Widget) []protocol.Widget {
	widgets := make([]protocol.Widget, 0, 4+len(pushed))

	if snap != nil {
		cpuRounded := math.Round(clamp(snap.CPUPercent, 0, 100))
		cpuProg := cpuRounded / 100.0
		var cpuSub string
		if snap.CPUTempC != nil {
			cpuSub = fmt.Sprintf("%.0f°C", math.Round(*snap.CPUTempC))
		}
		widgets = append(widgets, protocol.Widget{
			ID:       "cpu",
			Kind:     protocol.WidgetKindMetric,
			Label:    "CPU",
			Value:    fmt.Sprintf("%.0f", cpuRounded),
			Unit:     "%",
			Sub:      cpuSub,
			Progress: &cpuProg,
			Level:    levelFor(cpuRounded, th.CPU),
		})

		if snap.GPUPercent != nil {
			gpuRounded := math.Round(clamp(*snap.GPUPercent, 0, 100))
			gpuProg := gpuRounded / 100.0
			widgets = append(widgets, protocol.Widget{
				ID:       "gpu",
				Kind:     protocol.WidgetKindMetric,
				Label:    "GPU",
				Value:    fmt.Sprintf("%.0f", gpuRounded),
				Unit:     "%",
				Sub:      formatGPUSub(snap),
				Progress: &gpuProg,
				Level:    levelFor(gpuRounded, th.GPU),
			})
		}

		ramPct := math.Round(clamp(snap.RAMPercent, 0, 100))
		ramProg := ramPct / 100.0
		usedGB := math.Round(snap.RAMUsedGB*10) / 10
		totalGB := math.Round(snap.RAMTotalGB*10) / 10
		widgets = append(widgets,
			protocol.Widget{
				ID:       "ram",
				Kind:     protocol.WidgetKindMetric,
				Label:    "RAM",
				Value:    fmt.Sprintf("%.1f", usedGB),
				Unit:     "GB",
				Sub:      fmt.Sprintf("%.1f / %.0f GB", usedGB, math.Round(totalGB)),
				Progress: &ramProg,
				Level:    levelFor(ramPct, th.RAM),
			},
			protocol.Widget{
				ID:     "net",
				Kind:   protocol.WidgetKindStatPair,
				Label:  "NET",
				ALabel: "↓",
				AValue: FormatRate(snap.NetRxBytesPS),
				BLabel: "↑",
				BValue: FormatRate(snap.NetTxBytesPS),
			},
		)
	}

	widgets = append(widgets, pushed...)
	return widgets
}

// FormatRate formats bytes/second into compact, human-readable auto-scaled units.
func FormatRate(bytesPerSec float64) string {
	if bytesPerSec < 0 || math.IsNaN(bytesPerSec) || math.IsInf(bytesPerSec, 0) {
		bytesPerSec = 0
	}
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

// WidgetsDigest hashes the canonical JSON serialization of widgets for diff-only checks.
func WidgetsDigest(widgets []protocol.Widget) ([32]byte, error) {
	b, err := json.Marshal(widgets)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(b), nil
}

func formatGPUSub(snap *platform.Snapshot) string {
	var parts []string
	if snap.GPUTempC != nil {
		parts = append(parts, fmt.Sprintf("%.0f°C", math.Round(*snap.GPUTempC)))
	}
	switch {
	case snap.VRAMUsedGB != nil && snap.VRAMTotalGB != nil && *snap.VRAMTotalGB > 0:
		parts = append(parts, fmt.Sprintf("%.1f/%.0f GB", *snap.VRAMUsedGB, math.Round(*snap.VRAMTotalGB)))
	case snap.VRAMUsedGB != nil && *snap.VRAMUsedGB > 0:
		parts = append(parts, fmt.Sprintf("%.1f GB", *snap.VRAMUsedGB))
	}
	return strings.Join(parts, " · ")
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

func clamp(v, lo, hi float64) float64 {
	return min(max(v, lo), hi)
}
