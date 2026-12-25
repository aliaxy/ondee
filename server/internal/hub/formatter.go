// Package hub manages authenticated WebSocket clients, page-aware zero-poll
// telemetry scheduling, diff-only frame broadcasting, and layout hot reloads.
package hub

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

const pushedWidgetsPerPage = 4

// BuildFramePages builds template-arranged pages (optional Bento Home + monitor pages + pushed pages)
// and a backward-compatible flat widget list without live audio state.
func BuildFramePages(
	snap *platform.Snapshot,
	hist *HistorySnapshot,
	cfg *config.Config,
	pushed []protocol.Widget,
) ([]protocol.MonitorPageFrame, []protocol.Widget) {
	return BuildFramePagesWithAudio(snap, hist, nil, cfg, pushed)
}

// BuildFramePagesWithAudio builds template-arranged pages (including optional 4x2 Bento Home
// with live audio state) and a backward-compatible flat widget list for older clients.
func BuildFramePagesWithAudio(
	snap *platform.Snapshot,
	hist *HistorySnapshot,
	audio *platform.AudioState,
	cfg *config.Config,
	pushed []protocol.Widget,
) ([]protocol.MonitorPageFrame, []protocol.Widget) {
	return BuildFramePagesFull(snap, hist, audio, nil, cfg, pushed)
}

// FrameContext bundles all optional runtime state rendered into a canvas frame.
type FrameContext struct {
	Snap                *platform.Snapshot
	Hist                *HistorySnapshot
	Audio               *platform.AudioState
	Weather             *protocol.WeatherInfo
	Media               *platform.MediaState
	LyricsHash          string
	Notifications       []protocol.NotificationItem
	UnreadNotifications int
	PhotoManifest       func(dir string) ([]protocol.PhotoItem, string)
}

// BuildFramePagesFull builds unified 12x4 canvas pages (with live audio, cached weather,
// mounted Push slots, and unmounted trailing Push canvas pages) plus a backward-compatible
// flat widget list for older clients.
func BuildFramePagesFull(
	snap *platform.Snapshot,
	hist *HistorySnapshot,
	audio *platform.AudioState,
	weather *protocol.WeatherInfo,
	cfg *config.Config,
	pushed []protocol.Widget,
) ([]protocol.MonitorPageFrame, []protocol.Widget) {
	return BuildFramePagesWithContext(&FrameContext{
		Snap:    snap,
		Hist:    hist,
		Audio:   audio,
		Weather: weather,
	}, cfg, pushed)
}

// BuildFramePagesWithContext builds unified 12x4 canvas pages using the full v0.6.0 FrameContext.
func BuildFramePagesWithContext(
	fc *FrameContext,
	cfg *config.Config,
	pushed []protocol.Widget,
) ([]protocol.MonitorPageFrame, []protocol.Widget) {
	if fc == nil {
		fc = &FrameContext{}
	}
	hist := fc.Hist
	if hist == nil {
		hist = &HistorySnapshot{}
	}
	cfgPages := cfg.Pages
	if len(cfgPages) == 0 {
		cfgPages = config.DefaultCanvasPages()
	}

	pushedByID := make(map[string]protocol.Widget, len(pushed))
	for i := range pushed {
		pushedByID[pushed[i].ID] = pushed[i]
	}

	pages := make([]protocol.MonitorPageFrame, 0, len(cfgPages)+1)
	flat := make([]protocol.Widget, 0, len(cfgPages)*4+len(pushed))

	for pIdx := range cfgPages {
		pageCfg := &cfgPages[pIdx]
		cols := pageCfg.Cols
		if cols == 0 {
			cols = config.CanvasGridCols
		}
		rows := pageCfg.Rows
		if rows == 0 {
			rows = config.CanvasGridRows
		}
		widgets := make([]protocol.Widget, 0, len(pageCfg.Cards))
		for cIdx := range pageCfg.Cards {
			card := &pageCfg.Cards[cIdx]
			w := buildCanvasCardWidget(card, fc, hist, cfg, pushedByID)
			w.X = card.X
			w.Y = card.Y
			w.W = card.W
			w.H = card.H
			w.Borderless = card.Borderless
			widgets = append(widgets, w)
			if card.Type == config.CanvasCardMetric && w.Kind != protocol.WidgetKindEmpty {
				flatW := w
				flatW.X, flatW.Y, flatW.W, flatW.H = 0, 0, 0, 0
				flat = append(flat, flatW)
			}
		}
		pages = append(pages, protocol.MonitorPageFrame{
			ID:       pageCfg.ID,
			Title:    pageCfg.Title,
			Template: protocol.TemplateCanvas,
			Cols:     cols,
			Rows:     rows,
			Widgets:  widgets,
		})
	}

	// Exclude Push IDs already mounted on any canvas page from trailing push-N pages.
	mountedPush := cfg.MountedPushIDs()
	unmounted := make([]protocol.Widget, 0, len(pushed))
	for i := range pushed {
		if _, mounted := mountedPush[pushed[i].ID]; mounted {
			continue
		}
		unmounted = append(unmounted, pushed[i])
	}

	// Auto-append remaining external /api/push/{id} widgets as trailing 12x4 canvas pages (2x2 of 6x2 cards).
	pushSlots := [4][4]int{{0, 0, 6, 2}, {6, 0, 6, 2}, {0, 2, 6, 2}, {6, 2, 6, 2}}
	for i := 0; i < len(unmounted); i += pushedWidgetsPerPage {
		end := min(i+pushedWidgetsPerPage, len(unmounted))
		chunk := make([]protocol.Widget, end-i)
		for k := range chunk {
			w := unmounted[i+k]
			r := pushSlots[k]
			w.X, w.Y, w.W, w.H = r[0], r[1], r[2], r[3]
			chunk[k] = w
		}
		pages = append(pages, protocol.MonitorPageFrame{
			ID:       fmt.Sprintf("push-%d", i/pushedWidgetsPerPage+1),
			Title:    "Push",
			Template: protocol.TemplateCanvas,
			Cols:     config.CanvasGridCols,
			Rows:     config.CanvasGridRows,
			Widgets:  chunk,
		})
		flat = append(flat, unmounted[i:end]...)
	}

	return pages, flat
}

func buildCanvasCardWidget(
	card *config.CanvasCard,
	fc *FrameContext,
	hist *HistorySnapshot,
	cfg *config.Config,
	pushedByID map[string]protocol.Widget,
) protocol.Widget {
	snap := fc.Snap
	audio := fc.Audio
	weather := fc.Weather
	switch card.Type {
	case config.CanvasCardClock:
		w := protocol.Widget{
			ID:          card.ID,
			Kind:        protocol.WidgetKindClock,
			Label:       card.Title,
			Sub:         cfg.HostName,
			Color:       card.Color,
			ShowSeconds: card.ShowSeconds,
			ShowHostBar: card.ShowHostBar,
			Borderless:  card.Borderless,
		}
		if card.ShowWeather && weather != nil {
			cp := *weather
			w.Weather = &cp
		}
		if card.ShowHostBar && snap != nil {
			w.KVItems = buildClockHostBarItems(snap)
		}
		return w
	case config.CanvasCardWeather:
		mode := card.WeatherMode
		if mode == "" {
			mode = config.WeatherModeOverview
		}
		w := protocol.Widget{
			ID:          card.ID,
			Kind:        protocol.WidgetKindWeather,
			Label:       card.Title,
			Color:       card.Color,
			WeatherMode: mode,
		}
		if weather != nil {
			cp := *weather
			w.Weather = &cp
		}
		return w
	case config.CanvasCardPush:
		if pushed, ok := pushedByID[card.PushID]; ok {
			cp := pushed
			cp.ID = card.ID
			if cp.Label == "" && card.Title != "" {
				cp.Label = card.Title
			}
			if cp.Color == "" && card.Color != "" {
				cp.Color = card.Color
			}
			return cp
		}
		return protocol.Widget{
			ID:    card.ID,
			Kind:  protocol.WidgetKindText,
			Label: slotLabel(card.Title, card.PushID),
			Sub:   card.PushID,
			Body:  "—",
			Color: card.Color,
		}
	case config.CanvasCardStatsQuad:
		metrics := card.Metrics
		if len(metrics) == 0 {
			metrics = []string{config.MetricCPU, config.MetricGPU, config.MetricRAM, config.MetricNet}
		}
		tiles := make([]protocol.StatTile, 0, len(metrics))
		for _, m := range metrics {
			tiles = append(tiles, buildQuadStatTile(m, snap, cfg.Thresholds))
		}
		return protocol.Widget{
			ID:    card.ID,
			Kind:  protocol.WidgetKindStatsQuad,
			Label: card.Title,
			Color: card.Color,
			Stats: tiles,
		}
	case config.CanvasCardHost:
		return buildHostCardWidget(card, snap, cfg)
	case config.CanvasCardVolume:
		label := slotLabel(card.Title, "VOLUME")
		if audio == nil || !audio.Available {
			avail := false
			return protocol.Widget{
				ID:        card.ID,
				Kind:      protocol.WidgetKindVolume,
				Label:     label,
				Value:     "—",
				Available: &avail,
				Color:     card.Color,
			}
		}
		avail := true
		vol := min(max(audio.Volume, 0), 100)
		prog := float64(vol) / 100.0
		return protocol.Widget{
			ID:        card.ID,
			Kind:      protocol.WidgetKindVolume,
			Label:     label,
			Value:     strconv.Itoa(vol),
			Unit:      "%",
			Progress:  &prog,
			Muted:     audio.Muted,
			Available: &avail,
			Color:     card.Color,
		}
	case config.CanvasCardActionGrid:
		return protocol.Widget{
			ID:       card.ID,
			Kind:     protocol.WidgetKindActionGrid,
			Label:    card.Title,
			Color:    card.Color,
			Density:  card.Density,
			GridCols: card.GridCols,
			GridRows: card.GridRows,
			Items:    resolveHomeActionItems(card.ActionIDs, cfg.Actions, cfg.UI.Lang),
		}
	case config.CanvasCardActionTile:
		var items []protocol.LayoutAction
		if card.ActionID != "" {
			items = resolveHomeActionItems([]string{card.ActionID}, cfg.Actions, cfg.UI.Lang)
			if len(items) == 1 {
				if card.Title != "" {
					items[0].Label = card.Title
				}
				if card.Color != "" {
					items[0].Color = card.Color
				}
			}
		}
		return protocol.Widget{
			ID:    card.ID,
			Kind:  protocol.WidgetKindActionTile,
			Label: card.Title,
			Color: card.Color,
			Items: items,
		}
	case config.CanvasCardMetric:
		slot := config.MonitorSlot{
			Metric: card.Metric,
			Style:  card.Style,
			Label:  card.Title,
			Fields: card.Fields,
			Unit:   card.Unit,
			Color:  card.Color,
			Target: card.Target,
		}
		return buildSlotWidget(card.ID, &slot, snap, hist, cfg.Thresholds)
	case config.CanvasCardPomodoro:
		focusMin := card.FocusMin
		if focusMin <= 0 {
			focusMin = config.DefaultPomodoroFocusMin
		}
		breakMin := card.BreakMin
		if breakMin <= 0 {
			breakMin = config.DefaultPomodoroBreakMin
		}
		return protocol.Widget{
			ID:    card.ID,
			Kind:  protocol.WidgetKindPomodoro,
			Label: card.Title,
			Color: card.Color,
			Pomodoro: &protocol.PomodoroInfo{
				FocusMin: focusMin,
				BreakMin: breakMin,
			},
		}
	case config.CanvasCardNote:
		align := card.Align
		if align == "" {
			align = config.NoteAlignLeft
		}
		fontSz := card.FontSize
		if fontSz == "" {
			fontSz = config.NoteFontMD
		}
		return protocol.Widget{
			ID:       card.ID,
			Kind:     protocol.WidgetKindNote,
			Label:    card.Title,
			Body:     card.Body,
			Align:    align,
			FontSize: fontSz,
			Color:    card.Color,
		}
	case config.CanvasCardPhoto:
		intervalSec := card.IntervalSec
		if intervalSec <= 0 {
			intervalSec = config.DefaultPhotoIntervalSec
		}
		fit := card.Fit
		if fit == "" {
			fit = config.PhotoFitCover
		}
		items := []protocol.PhotoItem{}
		var errMsg string
		if fc.PhotoManifest != nil {
			items, errMsg = fc.PhotoManifest(card.PhotoDir)
			if items == nil {
				items = []protocol.PhotoItem{}
			}
		}
		return protocol.Widget{
			ID:    card.ID,
			Kind:  protocol.WidgetKindPhoto,
			Label: card.Title,
			Color: card.Color,
			Photo: &protocol.PhotoInfo{
				Items:       items,
				IntervalSec: intervalSec,
				Fit:         fit,
				Shuffle:     card.Shuffle,
				Error:       errMsg,
			},
		}
	case config.CanvasCardNotificationCenter:
		maxItems := card.MaxItems
		if maxItems <= 0 {
			maxItems = config.DefaultNotifyMaxItems
		}
		items := fc.Notifications
		if len(items) > maxItems {
			items = items[:maxItems]
		}
		outItems := make([]protocol.NotificationItem, len(items))
		copy(outItems, items)
		return protocol.Widget{
			ID:            card.ID,
			Kind:          protocol.WidgetKindNotificationCenter,
			Label:         card.Title,
			Color:         card.Color,
			Notifications: outItems,
			UnreadCount:   fc.UnreadNotifications,
		}
	case config.CanvasCardMedia:
		ms := fc.Media
		if ms == nil || !ms.Available {
			avail := false
			canCtrl := true
			if ms != nil {
				canCtrl = ms.CanControl
			}
			return protocol.Widget{
				ID:        card.ID,
				Kind:      protocol.WidgetKindMedia,
				Label:     card.Title,
				Color:     card.Color,
				Available: &avail,
				Media: &protocol.MediaInfo{
					CanControl: canCtrl,
					ShowLyrics: card.ShowLyrics && cfg.Media.LyricsEnabledValue(),
				},
			}
		}
		avail := true
		artHash := ""
		if card.ShowArtEnabled() {
			artHash = ms.ArtHash
		}
		showLyrics := card.ShowLyrics && cfg.Media.LyricsEnabledValue()
		lyricsHash := ""
		if showLyrics {
			lyricsHash = fc.LyricsHash
		}
		return protocol.Widget{
			ID:        card.ID,
			Kind:      protocol.WidgetKindMedia,
			Label:     card.Title,
			Meta:      ms.App,
			Value:     ms.Title,
			Sub:       ms.Artist,
			Color:     card.Color,
			Available: &avail,
			Media: &protocol.MediaInfo{
				Playing:     ms.Playing,
				PositionMS:  ms.PositionMS,
				DurationMS:  ms.DurationMS,
				UpdatedAtMS: ms.UpdatedAtMS,
				Art:         artHash,
				CanControl:  ms.CanControl,
				ShowLyrics:  showLyrics,
				LyricsHash:  lyricsHash,
			},
		}
	default:
		return protocol.Widget{ID: card.ID, Kind: protocol.WidgetKindEmpty}
	}
}

func buildQuadStatTile(metric string, snap *platform.Snapshot, th config.Thresholds) protocol.StatTile {
	switch metric {
	case config.MetricCPU:
		if snap == nil {
			return protocol.StatTile{Label: "CPU", Value: "—", Level: protocol.LevelOK, Color: colorCPU}
		}
		pct := math.Round(clampPercent(snap.CPUPercent))
		p := pct / 100.0
		return protocol.StatTile{Label: "CPU", Value: fmt.Sprintf("%.0f%%", pct), Progress: &p, Level: levelFor(pct, th.CPU), Color: colorCPU}
	case config.MetricGPU:
		if snap == nil || snap.GPUPercent == nil {
			return protocol.StatTile{Label: "GPU", Value: "—", Level: protocol.LevelOK, Color: colorGPU}
		}
		pct := math.Round(clampPercent(*snap.GPUPercent))
		p := pct / 100.0
		return protocol.StatTile{Label: "GPU", Value: fmt.Sprintf("%.0f%%", pct), Progress: &p, Level: levelFor(pct, th.GPU), Color: colorGPU}
	case config.MetricRAM:
		if snap == nil {
			return protocol.StatTile{Label: "RAM", Value: "—", Level: protocol.LevelOK, Color: colorRAM}
		}
		pct := math.Round(clampPercent(snap.RAMPercent))
		p := pct / 100.0
		sub := fmt.Sprintf("%.1f / %.0f GB", math.Round(snap.RAMUsedGB*10)/10, math.Round(snap.RAMTotalGB))
		return protocol.StatTile{Label: "RAM", Value: fmt.Sprintf("%.0f%%", pct), Sub: sub, Progress: &p, Level: levelFor(pct, th.RAM), Color: colorRAM}
	case config.MetricNet:
		if snap == nil {
			return protocol.StatTile{Label: "NET", Value: "—", Level: protocol.LevelOK, Color: colorNetUp}
		}
		return protocol.StatTile{Label: "NET", Value: "↓" + FormatRateCompact(snap.NetRxBytesPS), Level: protocol.LevelOK, Color: colorNetUp}
	case config.MetricDisk:
		if snap == nil || snap.DiskPercent == nil {
			return protocol.StatTile{Label: "DISK", Value: "—", Level: protocol.LevelOK, Color: colorDisk}
		}
		pct := math.Round(clampPercent(*snap.DiskPercent))
		return protocol.StatTile{Label: "DISK", Value: fmt.Sprintf("%.0f%%", pct), Level: levelFor(pct, th.RAM), Color: colorDisk}
	case config.MetricBattery:
		if snap == nil || snap.BatteryPct == nil {
			return protocol.StatTile{Label: "BAT", Value: "—", Level: protocol.LevelOK, Color: colorCPU}
		}
		pct := math.Round(clampPercent(*snap.BatteryPct))
		lvl := protocol.LevelOK
		if snap.BatteryCharging == nil || !*snap.BatteryCharging {
			if pct <= 15 {
				lvl = protocol.LevelCrit
			} else if pct <= 30 {
				lvl = protocol.LevelWarn
			}
		}
		return protocol.StatTile{Label: "BAT", Value: fmt.Sprintf("%.0f%%", pct), Level: lvl, Color: colorCPU}
	case config.MetricUptime:
		if snap == nil || snap.UptimeSec == nil {
			return protocol.StatTile{Label: "UP", Value: "—", Level: protocol.LevelOK, Color: colorDisk}
		}
		return protocol.StatTile{Label: "UP", Value: formatCompactUptime(*snap.UptimeSec), Level: protocol.LevelOK, Color: colorDisk}
	default:
		return protocol.StatTile{Label: strings.ToUpper(metric), Value: "—", Level: protocol.LevelOK}
	}
}

// FormatRateCompact formats bytes/sec concisely for dense Bento mini-tiles.
func FormatRateCompact(bytesPerSec float64) string {
	bytesPerSec = sanitizeNonNegative(bytesPerSec)
	const (
		kb = 1024.0
		mb = kb * 1024.0
		gb = mb * 1024.0
	)
	switch {
	case bytesPerSec >= gb:
		return fmt.Sprintf("%.1fG", bytesPerSec/gb)
	case bytesPerSec >= mb:
		return fmt.Sprintf("%.1fM", bytesPerSec/mb)
	case bytesPerSec >= kb:
		return fmt.Sprintf("%.0fK", math.Round(bytesPerSec/kb))
	default:
		return "0K"
	}
}

func formatCompactUptime(sec uint64) string {
	days := sec / 86400
	hours := (sec % 86400) / 3600
	mins := (sec % 3600) / 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	default:
		return fmt.Sprintf("%dm", max(mins, 1))
	}
}

func resolveHomeActionItems(ids []string, saved []config.Action, lang string) []protocol.LayoutAction {
	if len(ids) == 0 {
		return nil
	}
	byID := make(map[string]config.Action, len(saved))
	for i := range saved {
		byID[saved[i].ID] = saved[i]
	}
	items := make([]protocol.LayoutAction, 0, len(ids))
	for _, id := range ids {
		if a, ok := byID[id]; ok {
			items = append(items, protocol.LayoutAction{
				ID:    a.ID,
				Label: a.Label,
				Icon:  effectiveActionIcon(&a),
				Color: a.Color,
			})
			continue
		}
		if target, ok := config.ParseSystemActionID(id); ok {
			if preset, found := config.LookupSystemActionPreset(target); found {
				lbl := preset.Label
				if lang == "zh" {
					lbl = preset.LabelZH
				}
				items = append(items, protocol.LayoutAction{
					ID:    id,
					Label: lbl,
					Icon:  preset.Icon,
					Color: preset.Color,
				})
			}
		}
	}
	return items
}

func effectiveActionIcon(a *config.Action) string {
	if a == nil {
		return ""
	}
	if a.Icon != "" {
		return a.Icon
	}
	switch a.Kind {
	case config.ActionKindURL:
		return "sys:kind_url"
	case config.ActionKindFolder:
		return "sys:kind_folder"
	case config.ActionKindCommand:
		return "sys:kind_command"
	case config.ActionKindHotkey:
		return "sys:kind_hotkey"
	default:
		return ""
	}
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
	return FrameDigestFull(pages, widgets, 0)
}

// BuildHostBattery converts an optional snapshot battery reading into a top-bar payload.
// Returns nil on desktop hosts without a battery so clients hide the battery pill automatically.
func BuildHostBattery(snap *platform.Snapshot) *protocol.BatteryInfo {
	if snap == nil || snap.BatteryPct == nil {
		return nil
	}
	pct := int(math.Round(*snap.BatteryPct))
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	return &protocol.BatteryInfo{
		Pct:      pct,
		Charging: snap.BatteryCharging != nil && *snap.BatteryCharging,
	}
}

// FrameDigestFull hashes template pages, flat widgets, and top-bar unread notification count.
func FrameDigestFull(
	pages []protocol.MonitorPageFrame,
	widgets []protocol.Widget,
	unreadNotifications int,
) ([32]byte, error) {
	return FrameDigestWithBattery(pages, widgets, unreadNotifications, nil)
}

// FrameDigestWithBattery hashes template pages, flat widgets, unread count, and optional host battery.
func FrameDigestWithBattery(
	pages []protocol.MonitorPageFrame,
	widgets []protocol.Widget,
	unreadNotifications int,
	hostBattery *protocol.BatteryInfo,
) ([32]byte, error) {
	payload := struct {
		Pages   []protocol.MonitorPageFrame `json:"p"`
		Widget  []protocol.Widget           `json:"w"`
		Unread  int                         `json:"u,omitempty"`
		Battery *protocol.BatteryInfo       `json:"b,omitempty"`
	}{
		Pages:   pages,
		Widget:  widgets,
		Unread:  unreadNotifications,
		Battery: hostBattery,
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
	case config.MetricStorageRAM:
		return buildStorageRAMWidget(id, slot, snap, th)
	case config.MetricNet, config.MetricPing:
		return buildNetWidget(id, slot, snap, hist)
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
		Meta:     snap.CPUModel,
		Badge:    formatCPUBadge(snap, slot.Fields),
		Value:    fmt.Sprintf("%.0f", pct),
		Unit:     "%",
		Sub:      formatCPUSub(snap, slot.Fields),
		Progress: &prog,
		Level:    levelFor(pct, th),
		Color:    resolvedColor(slot.Color, colorCPU),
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
		Meta:     snap.GPUModel,
		Badge:    formatGPUBadge(snap, slot.Fields),
		Value:    fmt.Sprintf("%.0f", pct),
		Unit:     "%",
		Sub:      formatGPUSub(snap, slot.Fields),
		Progress: &prog,
		Level:    levelFor(pct, th),
		Color:    resolvedColor(slot.Color, colorGPU),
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
	meta := fmt.Sprintf("%.0f%% · %.0f GB", ramPct, math.Round(totalGB))
	if slot.Unit == "pct" {
		val = fmt.Sprintf("%.0f", ramPct)
		unit = "%"
		meta = fmt.Sprintf("%.1f/%.0f GB", usedGB, math.Round(totalGB))
	}

	var badge string
	if hasField(slot.Fields, "free", []string{"used_total", "free", "swap"}) {
		badge = fmt.Sprintf("%.1fG Free", freeGB)
	}
	var sub string
	if hasField(slot.Fields, "swap", []string{"used_total", "free", "swap"}) && snap.SwapUsedGB != nil && snap.SwapTotalGB != nil && *snap.SwapTotalGB > 0 {
		sub = fmt.Sprintf("Swap %.1f/%.0fG", *snap.SwapUsedGB, math.Round(*snap.SwapTotalGB))
	}

	w := protocol.Widget{
		ID:       id,
		Kind:     singleWidgetKind(slot.Style),
		Label:    label,
		Meta:     meta,
		Badge:    badge,
		Value:    val,
		Unit:     unit,
		Sub:      sub,
		Progress: &prog,
		Level:    levelFor(ramPct, th),
		Color:    resolvedColor(slot.Color, colorRAM),
	}
	if w.Kind == protocol.WidgetKindSparkline {
		w.Series = hist.RAM
	}
	return w
}

const (
	colorCPU       = "#34D399"
	colorGPU       = "#A3E635"
	colorRAM       = "#A78BFA"
	colorDisk      = "#94A3B8"
	colorNetUp     = "#38BDF8"
	colorNetDown   = "#F59E0B"
	maxStorageDisk = 3
)

func buildStorageRAMWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, th config.Thresholds) protocol.Widget {
	label := slotLabel(slot.Label, "RAM & DISK")
	if snap == nil {
		return unavailableWidget(id, label)
	}
	defs := []string{"vram", "disks"}

	ramColor := slot.Color
	if ramColor == "" {
		ramColor = colorRAM
	}

	ramPct := math.Round(clampPercent(snap.RAMPercent))
	usedGB := math.Round(snap.RAMUsedGB*10) / 10
	totalGB := math.Round(snap.RAMTotalGB*10) / 10
	freeGB := math.Round(max(snap.RAMTotalGB-snap.RAMUsedGB, 0)*10) / 10
	disks := selectStorageDisks(snap)

	var meta string
	if snap.SwapUsedGB != nil && snap.SwapTotalGB != nil && *snap.SwapTotalGB > 0 {
		meta = fmt.Sprintf("Swap %.1f/%.0fG", *snap.SwapUsedGB, math.Round(*snap.SwapTotalGB))
	} else if len(disks) > 0 {
		unit := "Disk"
		if len(disks) > 1 {
			unit = "Disks"
		}
		meta = fmt.Sprintf("%.0fG · %d %s", math.Round(totalGB), len(disks), unit)
	}

	bars := make([]protocol.CapacityBar, 0, 2+maxStorageDisk)
	bars = append(bars, protocol.CapacityBar{
		Label:    "RAM",
		Tag:      fmt.Sprintf("%.1fG Free", freeGB),
		Value:    fmt.Sprintf("%.1f/%.0fG · %.0f%%", usedGB, math.Round(totalGB), ramPct),
		Progress: ramPct / 100.0,
		Level:    levelFor(ramPct, th.RAM),
		Color:    ramColor,
		Group:    "mem",
	})

	if hasField(slot.Fields, "vram", defs) {
		switch {
		case snap.VRAMTotalGB != nil && *snap.VRAMTotalGB > 0:
			vramUsed := 0.0
			if snap.VRAMUsedGB != nil {
				vramUsed = max(*snap.VRAMUsedGB, 0)
			}
			vramTotal := *snap.VRAMTotalGB
			vramPct := math.Round(clampPercent(vramUsed * 100.0 / vramTotal))
			bars = append(bars, protocol.CapacityBar{
				Label:    "VRAM",
				Tag:      snap.GPUModel,
				Value:    fmt.Sprintf("%.1f/%.0fG · %.0f%%", math.Round(vramUsed*10)/10, math.Round(vramTotal), vramPct),
				Progress: vramPct / 100.0,
				Level:    levelFor(vramPct, th.GPU),
				Color:    colorGPU,
				Group:    "mem",
			})
		case snap.VRAMUsedGB != nil && *snap.VRAMUsedGB > 0:
			vramUsed := max(*snap.VRAMUsedGB, 0)
			denom := max(snap.RAMTotalGB, 8.0)
			vramPct := math.Round(clampPercent(vramUsed * 100.0 / denom))
			bars = append(bars, protocol.CapacityBar{
				Label:    "VRAM",
				Tag:      snap.GPUModel,
				Value:    fmt.Sprintf("%.1f GB", math.Round(vramUsed*10)/10),
				Progress: vramPct / 100.0,
				Level:    protocol.LevelOK,
				Color:    colorGPU,
				Group:    "mem",
			})
		}
	}

	if hasField(slot.Fields, "disks", defs) {
		for _, v := range disks {
			pct := math.Round(clampPercent(v.Percent))
			val := fmt.Sprintf("%.0f%%", pct)
			if len(disks) == 1 && v.TotalGB > 0 {
				val = fmt.Sprintf("%.0f/%.0fG · %.0f%%", math.Round(v.UsedGB), math.Round(v.TotalGB), pct)
			}
			bars = append(bars, protocol.CapacityBar{
				Label:    compactDiskLabel(&v),
				Value:    val,
				Progress: pct / 100.0,
				Level:    levelFor(pct, th.RAM),
				Color:    colorNetUp,
				Group:    "disk",
			})
		}
	}

	return protocol.Widget{
		ID:    id,
		Kind:  protocol.WidgetKindStorageRAM,
		Label: label,
		Meta:  meta,
		Level: levelFor(ramPct, th.RAM),
		Color: ramColor,
		Bars:  bars,
	}
}

func selectStorageDisks(snap *platform.Snapshot) []platform.DiskVolume {
	if len(snap.DiskVolumes) == 0 {
		if snap.DiskPercent == nil || snap.DiskTotalGB == nil {
			return nil
		}
		used := 0.0
		if snap.DiskUsedGB != nil {
			used = *snap.DiskUsedGB
		}
		return []platform.DiskVolume{{
			ID:      "/",
			Label:   "/",
			UsedGB:  used,
			TotalGB: *snap.DiskTotalGB,
			Percent: *snap.DiskPercent,
		}}
	}
	vols := slices.Clone(snap.DiskVolumes)
	slices.SortStableFunc(vols, func(a, b platform.DiskVolume) int {
		aSys := isSystemDiskVolume(&a)
		bSys := isSystemDiskVolume(&b)
		if aSys != bSys {
			if aSys {
				return -1
			}
			return 1
		}
		if a.TotalGB != b.TotalGB {
			if a.TotalGB > b.TotalGB {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	if len(vols) > maxStorageDisk {
		vols = vols[:maxStorageDisk]
	}
	return vols
}

func isSystemDiskVolume(v *platform.DiskVolume) bool {
	if v.ID == "/" {
		return true
	}
	upperID := strings.ToUpper(strings.TrimSpace(v.ID))
	if strings.HasPrefix(upperID, "C:") {
		return true
	}
	return strings.Contains(strings.ToLower(v.Label), "system")
}

func compactDiskLabel(v *platform.DiskVolume) string {
	id := strings.TrimSpace(v.ID)
	if id == "/" {
		return "/"
	}
	if len(id) >= 2 && id[1] == ':' {
		return strings.ToUpper(id[:2])
	}
	lbl := strings.TrimSpace(v.Label)
	if lbl != "" {
		return lbl
	}
	if id != "" {
		return id
	}
	return "DISK"
}

func buildNetWidget(id string, slot *config.MonitorSlot, snap *platform.Snapshot, hist *HistorySnapshot) protocol.Widget {
	defLabel := "NET"
	if snap == nil {
		return unavailableWidget(id, slotLabel(slot.Label, defLabel))
	}
	txPS := snap.NetTxBytesPS
	rxPS := snap.NetRxBytesPS
	if target := strings.TrimSpace(slot.Target); target != "" {
		found := false
		for i := range snap.NetInterfaces {
			nic := &snap.NetInterfaces[i]
			if strings.EqualFold(nic.ID, target) || strings.EqualFold(nic.Label, target) {
				txPS = nic.TxBytesPS
				rxPS = nic.RxBytesPS
				defLabel = "NET " + nic.Label
				found = true
				break
			}
		}
		if !found {
			return unavailableWidget(id, slotLabel(slot.Label, "NET "+target))
		}
	}
	label := slotLabel(slot.Label, defLabel)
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
		if snap.PingLossPct != nil {
			sub = fmt.Sprintf("Ping %.0fms · Loss %.0f%%", math.Round(*snap.PingMs), math.Round(*snap.PingLossPct))
		} else {
			sub = fmt.Sprintf("Ping %.0fms", math.Round(*snap.PingMs))
		}
	}
	// Upload (↑) on top (Sky / custom primary), Download (↓) on bottom (fixed Amber).
	w := protocol.Widget{
		ID:     id,
		Kind:   kind,
		Label:  label,
		Sub:    sub,
		Color:  resolvedColor(slot.Color, colorNetUp),
		ColorB: colorNetDown,
		ALabel: "↑",
		AValue: fmtFn(txPS),
		BLabel: "↓",
		BValue: fmtFn(rxPS),
	}
	if kind == protocol.WidgetKindSparkline {
		w.Series = hist.NetTx
		w.SeriesB = hist.NetRx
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
		Color:    resolvedColor(slot.Color, colorDisk),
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
		Color:  resolvedColor(slot.Color, colorDisk),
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
	if fields == nil {
		return slices.Contains(defaults, target)
	}
	return slices.Contains(fields, target)
}

func formatCPUBadge(snap *platform.Snapshot, fields []string) string {
	defs := []string{"temp", "clock", "power"}
	var parts []string
	if hasField(fields, "temp", defs) && snap.CPUTempC != nil {
		parts = append(parts, fmt.Sprintf("%.0f°C", math.Round(*snap.CPUTempC)))
	}
	if hasField(fields, "power", defs) && snap.CPUPowerW != nil && *snap.CPUPowerW > 0 {
		parts = append(parts, fmt.Sprintf("%.0fW", math.Round(*snap.CPUPowerW)))
	}
	if len(parts) == 0 && snap.CPUCores > 0 {
		return fmt.Sprintf("%d Cores", snap.CPUCores)
	}
	return strings.Join(parts, " · ")
}

func formatCPUSub(snap *platform.Snapshot, fields []string) string {
	defs := []string{"temp", "clock", "power", "load"}
	var parts []string
	if hasField(fields, "clock", defs) && snap.CPUClockMHz != nil && *snap.CPUClockMHz > 0 {
		parts = append(parts, formatClock(*snap.CPUClockMHz))
	}
	if hasField(fields, "fan", defs) && snap.FanRPM != nil && *snap.FanRPM > 0 {
		parts = append(parts, fmt.Sprintf("%.0f RPM", math.Round(*snap.FanRPM)))
	}
	if len(parts) == 0 && hasField(fields, "load", defs) && snap.Load1 != nil {
		return fmt.Sprintf("Load %.2f", *snap.Load1)
	}
	return strings.Join(parts, " · ")
}

func formatGPUBadge(snap *platform.Snapshot, fields []string) string {
	defs := []string{"temp", "vram", "power"}
	if hasField(fields, "vram", defs) {
		switch {
		case snap.VRAMUsedGB != nil && snap.VRAMTotalGB != nil && *snap.VRAMTotalGB > 0:
			return fmt.Sprintf("%.1f/%.0f GB", *snap.VRAMUsedGB, math.Round(*snap.VRAMTotalGB))
		case snap.VRAMUsedGB != nil && *snap.VRAMUsedGB > 0:
			return fmt.Sprintf("%.1f GB VRAM", *snap.VRAMUsedGB)
		}
	}
	var parts []string
	if hasField(fields, "temp", defs) && snap.GPUTempC != nil {
		parts = append(parts, fmt.Sprintf("%.0f°C", math.Round(*snap.GPUTempC)))
	}
	if hasField(fields, "power", defs) && snap.GPUPowerW != nil && *snap.GPUPowerW > 0 {
		parts = append(parts, fmt.Sprintf("%.0fW", math.Round(*snap.GPUPowerW)))
	}
	return strings.Join(parts, " · ")
}

func formatGPUSub(snap *platform.Snapshot, fields []string) string {
	defs := []string{"temp", "vram", "power"}
	var parts []string
	hasVRAMInBadge := hasField(fields, "vram", defs) && snap.VRAMUsedGB != nil && *snap.VRAMUsedGB > 0
	if hasVRAMInBadge {
		if hasField(fields, "temp", defs) && snap.GPUTempC != nil {
			parts = append(parts, fmt.Sprintf("%.0f°C", math.Round(*snap.GPUTempC)))
		}
		if hasField(fields, "power", defs) && snap.GPUPowerW != nil && *snap.GPUPowerW > 0 {
			parts = append(parts, fmt.Sprintf("%.0fW", math.Round(*snap.GPUPowerW)))
		}
	}
	if hasField(fields, "clock", defs) && snap.GPUClockMHz != nil && *snap.GPUClockMHz > 0 {
		parts = append(parts, formatClock(*snap.GPUClockMHz))
	}
	if hasField(fields, "fan", defs) && snap.GPUFanPct != nil {
		parts = append(parts, fmt.Sprintf("Fan %.0f%%", math.Round(*snap.GPUFanPct)))
	}
	return strings.Join(parts, " · ")
}

func buildClockHostBarItems(snap *platform.Snapshot) []protocol.KVItem {
	items := make([]protocol.KVItem, 0, 4)
	if snap.UptimeSec != nil {
		items = append(items, protocol.KVItem{Key: "UP", Value: formatCompactUptime(*snap.UptimeSec)})
	}
	if snap.BatteryPct != nil {
		pct := math.Round(clampPercent(*snap.BatteryPct))
		val := fmt.Sprintf("%.0f%%", pct)
		if snap.BatteryCharging != nil && *snap.BatteryCharging {
			val += "⚡"
		}
		items = append(items, protocol.KVItem{Key: "BAT", Value: val, Color: colorCPU})
	}
	items = append(items,
		protocol.KVItem{Key: "CPU", Value: fmt.Sprintf("%.0f%%", math.Round(clampPercent(snap.CPUPercent))), Color: colorCPU},
		protocol.KVItem{Key: "RAM", Value: fmt.Sprintf("%.0f%%", math.Round(clampPercent(snap.RAMPercent))), Color: colorRAM},
	)
	return items
}

func buildHostCardWidget(card *config.CanvasCard, snap *platform.Snapshot, cfg *config.Config) protocol.Widget {
	aVal := "—"
	if snap != nil && snap.UptimeSec != nil {
		aVal = formatCompactUptime(*snap.UptimeSec)
	}
	bLabel := "RAM"
	bVal := "—"
	var batBadge string
	if snap != nil {
		if snap.BatteryPct != nil {
			bLabel = "BAT"
			pct := math.Round(clampPercent(*snap.BatteryPct))
			if snap.BatteryCharging != nil && *snap.BatteryCharging {
				bVal = fmt.Sprintf("%.0f%% ⚡", pct)
				batBadge = fmt.Sprintf("⚡ %.0f%%", pct)
			} else {
				bVal = fmt.Sprintf("%.0f%%", pct)
				batBadge = fmt.Sprintf("%.0f%%", pct)
			}
		} else {
			bVal = fmt.Sprintf("%.0f%%", math.Round(clampPercent(snap.RAMPercent)))
		}
	}
	osSub := strings.ToUpper(runtime.GOOS) + " · " + runtime.GOARCH
	if snap != nil && snap.OSVersion != "" {
		osSub = snap.OSVersion
	}

	fields := card.HostFields
	if len(fields) == 0 {
		fields = config.DefaultHostFields()
	}
	kvItems := make([]protocol.KVItem, 0, len(fields))
	for _, f := range fields {
		if item, ok := formatHostField(f, snap); ok {
			kvItems = append(kvItems, item)
		}
	}
	return protocol.Widget{
		ID:      card.ID,
		Kind:    protocol.WidgetKindHost,
		Label:   slotLabel(card.Title, "HOST"),
		Value:   cfg.HostName,
		Sub:     osSub,
		Badge:   batBadge,
		ALabel:  "UP",
		AValue:  aVal,
		BLabel:  bLabel,
		BValue:  bVal,
		KVItems: kvItems,
		Color:   card.Color,
	}
}

func formatHostField(key string, snap *platform.Snapshot) (protocol.KVItem, bool) {
	if snap == nil {
		return protocol.KVItem{Key: strings.ToUpper(key), Value: "—"}, true
	}
	switch key {
	case "os":
		v := snap.OSVersion
		if v == "" {
			v = runtime.GOOS + " · " + runtime.GOARCH
		}
		return protocol.KVItem{Key: "OS", Value: v, Color: colorNetUp}, true
	case "kernel":
		if snap.KernelVersion == "" {
			return protocol.KVItem{}, false
		}
		return protocol.KVItem{Key: "KERN", Value: snap.KernelVersion, Color: colorNetUp}, true
	case "cpu":
		v := snap.CPUModel
		if v == "" {
			v = fmt.Sprintf("%.0f%%", math.Round(clampPercent(snap.CPUPercent)))
		} else if snap.CPUCores > 0 {
			v = fmt.Sprintf("%s (%dC)", v, snap.CPUCores)
		}
		return protocol.KVItem{Key: "CPU", Value: v, Color: colorCPU}, true
	case "gpu":
		if snap.GPUModel == "" {
			return protocol.KVItem{}, false
		}
		return protocol.KVItem{Key: "GPU", Value: snap.GPUModel, Color: colorGPU}, true
	case "mem":
		v := fmt.Sprintf("%.1f / %.0f GB", math.Round(snap.RAMUsedGB*10)/10, math.Round(snap.RAMTotalGB))
		return protocol.KVItem{Key: "MEM", Value: v, Color: colorRAM}, true
	case "disk":
		if snap.DiskTotalGB == nil || *snap.DiskTotalGB <= 0 {
			return protocol.KVItem{}, false
		}
		used := 0.0
		if snap.DiskUsedGB != nil {
			used = *snap.DiskUsedGB
		}
		v := fmt.Sprintf("%.0f / %.0f GB", math.Round(used), math.Round(*snap.DiskTotalGB))
		return protocol.KVItem{Key: "DISK", Value: v, Color: colorDisk}, true
	case "swap":
		if snap.SwapTotalGB == nil || *snap.SwapTotalGB <= 0 {
			return protocol.KVItem{}, false
		}
		used := 0.0
		if snap.SwapUsedGB != nil {
			used = *snap.SwapUsedGB
		}
		v := fmt.Sprintf("%.1f / %.0f GB", math.Round(used*10)/10, math.Round(*snap.SwapTotalGB))
		return protocol.KVItem{Key: "SWAP", Value: v, Color: colorNetDown}, true
	case "ip":
		if snap.LocalIP == "" {
			return protocol.KVItem{}, false
		}
		return protocol.KVItem{Key: "IP", Value: snap.LocalIP, Color: colorNetUp}, true
	case "uptime":
		if snap.UptimeSec == nil {
			return protocol.KVItem{}, false
		}
		return protocol.KVItem{Key: "UP", Value: formatCompactUptime(*snap.UptimeSec), Color: colorNetUp}, true
	case "battery":
		if snap.BatteryPct == nil {
			return protocol.KVItem{}, false
		}
		pct := math.Round(clampPercent(*snap.BatteryPct))
		v := fmt.Sprintf("%.0f%%", pct)
		if snap.BatteryCharging != nil && *snap.BatteryCharging {
			v += " ⚡"
		}
		return protocol.KVItem{Key: "BAT", Value: v, Color: colorCPU}, true
	case "load":
		if snap.Load1 != nil {
			return protocol.KVItem{Key: "LOAD", Value: fmt.Sprintf("%.2f", *snap.Load1), Color: colorCPU}, true
		}
		return protocol.KVItem{Key: "CPU", Value: fmt.Sprintf("%.0f%%", math.Round(clampPercent(snap.CPUPercent))), Color: colorCPU}, true
	case "resolution":
		if snap.Resolution == "" {
			return protocol.KVItem{}, false
		}
		return protocol.KVItem{Key: "RES", Value: snap.Resolution, Color: colorNetUp}, true
	default:
		return protocol.KVItem{}, false
	}
}

func resolvedColor(custom, fallback string) string {
	if trimmed := strings.TrimSpace(custom); trimmed != "" {
		return trimmed
	}
	return fallback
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

func unavailableWidget(id, label string) protocol.Widget {
	avail := false
	return protocol.Widget{
		ID:        id,
		Kind:      protocol.WidgetKindMetric,
		Label:     label,
		Value:     "—",
		Sub:       "N/A",
		Level:     protocol.LevelOK,
		Available: &avail,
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
