package hub

import (
	"context"
	"encoding/json"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
	"github.com/aliaxy/ondee/server/internal/push"
)

const (
	clientSendQueueSize  = 16
	previewSendQueueSize = 4
	clientWriteTimeout   = 5 * time.Second
	clientReadLimit      = 4096
	warmupDeltaDelay     = 250 * time.Millisecond
)

// PreviewPayload is streamed over loopback SSE to the Web Console live preview
// only while an overview/monitor tab is actively open.
type PreviewPayload struct {
	TS       int64                 `json:"ts"`
	Snapshot *platform.Snapshot    `json:"snapshot"`
	History  HistorySnapshot       `json:"history"`
	Frame    protocol.FrameMessage `json:"frame"`
}

type clientConn struct {
	deviceID string
	page     string
	send     chan []byte
	cancel   context.CancelFunc
}

// Hub coordinates connected WebSocket clients, page-aware telemetry polling,
// diff-only frame broadcasts, and config hot-reload layout updates.
type Hub struct {
	baseCtx          context.Context
	baseCancel       context.CancelFunc
	hostID           string
	collector        platform.Collector
	pushStore        *push.Store
	logger           *slog.Logger
	onClientsChanged func()
	onDeviceSeen     func(deviceID string)

	mu              sync.Mutex
	cfg             config.Config
	clients         map[*clientConn]struct{}
	previewSubs     map[chan []byte]struct{}
	history         *MetricHistory
	ping            *pingProber
	layoutRev       uint64
	frameRev        uint64
	lastSnap        *platform.Snapshot
	lastDigest      [32]byte
	hasLastDigest   bool
	lastFrameJSON   []byte
	lastPreviewJSON []byte

	collectorCancel context.CancelFunc
	collectorDone   chan struct{}
	intervalChanged chan struct{}
	closed          bool
}

// New creates a Hub wired to collector, pushStore, and the initial configuration.
func New(
	hostID string,
	initialCfg *config.Config,
	collector platform.Collector,
	pushStore *push.Store,
	logger *slog.Logger,
	onClientsChanged func(),
	onDeviceSeen func(deviceID string),
) *Hub {
	if logger == nil {
		logger = slog.Default()
	}
	baseCtx, baseCancel := context.WithCancel(context.Background())
	return &Hub{
		baseCtx:          baseCtx,
		baseCancel:       baseCancel,
		hostID:           hostID,
		cfg:              initialCfg.Clone(),
		collector:        collector,
		pushStore:        pushStore,
		logger:           logger,
		onClientsChanged: onClientsChanged,
		onDeviceSeen:     onDeviceSeen,
		clients:          make(map[*clientConn]struct{}),
		previewSubs:      make(map[chan []byte]struct{}),
		history:          NewMetricHistory(),
		ping:             newPingProber(initialCfg.PingTarget),
		layoutRev:        1,
		intervalChanged:  make(chan struct{}, 1),
	}
}

// Stats returns the total connected client count and the count actively viewing metrics.
func (h *Hub) Stats() (total, activeMetrics int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	total = len(h.clients)
	for c := range h.clients {
		if c.page == protocol.PageMetrics {
			activeMetrics++
		}
	}
	return total, activeMetrics
}

// ClientStates returns a map of currently connected deviceID -> active page.
func (h *Hub) ClientStates() map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]string, len(h.clients))
	for c := range h.clients {
		out[c.deviceID] = c.page
	}
	return out
}

// SubscribePreview registers an on-demand Web Console live preview subscriber.
// Telemetry polling starts automatically when needed and stops immediately once
// all preview subscribers and Android metrics clients disconnect.
func (h *Hub) SubscribePreview() (ch <-chan []byte, unsub func()) {
	sub := make(chan []byte, previewSendQueueSize)

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		close(sub)
		return sub, func() {}
	}
	h.previewSubs[sub] = struct{}{}
	if len(h.lastPreviewJSON) > 0 {
		sub <- h.lastPreviewJSON
	}
	h.recomputeCollectorLocked()
	h.mu.Unlock()

	var once sync.Once
	return sub, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.previewSubs, sub)
			h.recomputeCollectorLocked()
			h.mu.Unlock()
		})
	}
}

// UpdateConfig applies a new configuration, broadcasts an updated layout to all
// connected clients, and updates the active telemetry interval/thresholds.
func (h *Hub) UpdateConfig(cfg *config.Config) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	oldInterval := h.cfg.IntervalMS
	h.cfg = cfg.Clone()
	h.ping.SetTarget(h.cfg.PingTarget)
	h.layoutRev++
	layoutBytes, err := h.marshalLayoutLocked()
	if err == nil {
		for c := range h.clients {
			h.enqueueLocked(c, layoutBytes)
		}
	}
	if oldInterval != h.cfg.IntervalMS {
		select {
		case h.intervalChanged <- struct{}{}:
		default:
		}
	}
	hasMetrics := h.metricsClientCountLocked() > 0
	snap := h.lastSnap
	h.mu.Unlock()

	if hasMetrics && snap != nil {
		h.emitFrame(snap)
	}
}

// NotifyPushChanged recomputes and broadcasts a diff frame when local Push API widgets change.
func (h *Hub) NotifyPushChanged() {
	h.mu.Lock()
	if h.closed || h.metricsClientCountLocked() == 0 {
		h.mu.Unlock()
		return
	}
	snap := h.lastSnap
	h.mu.Unlock()

	h.emitFrame(snap)
}

// DisconnectDevice immediately closes all active WebSocket connections for deviceID.
func (h *Hub) DisconnectDevice(deviceID string) {
	h.mu.Lock()
	var cancels []context.CancelFunc
	for c := range h.clients {
		if c.deviceID == deviceID {
			cancels = append(cancels, c.cancel)
		}
	}
	h.mu.Unlock()

	for _, fn := range cancels {
		fn()
	}
}

// Close shuts down the collector loop and disconnects all active clients.
func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	h.baseCancel()
	cancels := make([]context.CancelFunc, 0, len(h.clients))
	for c := range h.clients {
		cancels = append(cancels, c.cancel)
	}
	collCancel := h.collectorCancel
	collDone := h.collectorDone
	h.collectorCancel = nil
	h.collectorDone = nil
	h.mu.Unlock()

	for _, fn := range cancels {
		fn()
	}
	if collCancel != nil {
		collCancel()
	}
	if collDone != nil {
		<-collDone
	}
}

// ServeClient registers conn, runs its reader and writer pumps until closed, and
// guarantees collector teardown when the last metrics client disconnects.
func (h *Hub) ServeClient(ctx context.Context, conn *websocket.Conn, deviceID string) {
	conn.SetReadLimit(clientReadLimit)
	clientCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	c := &clientConn{
		deviceID: deviceID,
		page:     protocol.PageMetrics,
		send:     make(chan []byte, clientSendQueueSize),
		cancel:   cancel,
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = conn.Close(websocket.StatusGoingAway, "server closing")
		return
	}
	h.clients[c] = struct{}{}
	if layoutBytes, err := h.marshalLayoutLocked(); err == nil {
		h.enqueueLocked(c, layoutBytes)
	}
	if len(h.lastFrameJSON) > 0 {
		h.enqueueLocked(c, h.lastFrameJSON)
	}
	//nolint:contextcheck // collector lifetime is scoped to Hub, not a single client request
	h.recomputeCollectorLocked()
	h.mu.Unlock()

	if h.onDeviceSeen != nil {
		h.onDeviceSeen(deviceID)
	}
	h.notifyClientsChanged()

	//nolint:contextcheck // collector lifetime is scoped to Hub, not a single client request
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.recomputeCollectorLocked()
		h.mu.Unlock()

		_ = conn.Close(websocket.StatusNormalClosure, "")
		h.notifyClientsChanged()
	}()

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		h.writeLoop(clientCtx, conn, c)
	}()

	h.readLoop(clientCtx, conn, c)
	cancel()
	<-writeDone
}

func (h *Hub) readLoop(ctx context.Context, conn *websocket.Conn, c *clientConn) {
	for {
		msgType, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if msgType != websocket.MessageText {
			continue
		}
		var msg protocol.ClientMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}

		switch msg.Type {
		case "ping":
			if h.onDeviceSeen != nil {
				h.onDeviceSeen(c.deviceID)
			}
			pong, err := json.Marshal(protocol.PongMessage{
				Type: "pong",
				TS:   time.Now().Unix(),
			})
			if err == nil {
				h.mu.Lock()
				h.enqueueLocked(c, pong)
				h.mu.Unlock()
			}
		case "client.state":
			if !protocol.ValidPage(msg.Page) {
				continue
			}
			h.mu.Lock()
			changed := c.page != msg.Page
			if changed {
				c.page = msg.Page
				if c.page == protocol.PageMetrics && len(h.lastFrameJSON) > 0 {
					h.enqueueLocked(c, h.lastFrameJSON)
				}
				//nolint:contextcheck // collector lifetime is scoped to Hub, not a single client request
				h.recomputeCollectorLocked()
			}
			h.mu.Unlock()
			if changed {
				h.notifyClientsChanged()
			}
		}
	}
}

func (h *Hub) writeLoop(ctx context.Context, conn *websocket.Conn, c *clientConn) {
	for {
		select {
		case <-ctx.Done():
			return
		case payload := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, clientWriteTimeout)
			err := conn.Write(wctx, websocket.MessageText, payload)
			cancel()
			if err != nil {
				c.cancel()
				return
			}
		}
	}
}

func (h *Hub) recomputeCollectorLocked() {
	need := !h.closed && h.metricsClientCountLocked() > 0
	if need && h.collectorCancel == nil {
		ctx, cancel := context.WithCancel(h.baseCtx)
		done := make(chan struct{})
		h.collectorCancel = cancel
		h.collectorDone = done
		go h.runCollector(ctx, done)
		return
	}
	if !need && h.collectorCancel != nil {
		h.collectorCancel()
		h.collectorCancel = nil
		h.collectorDone = nil
		h.lastSnap = nil
		h.lastFrameJSON = nil
		h.lastPreviewJSON = nil
		h.hasLastDigest = false
		h.history.Reset()
		h.ping.Reset()
	}
}

func (h *Hub) runCollector(ctx context.Context, done chan struct{}) {
	defer close(done)

	h.collector.Reset()
	h.sampleAndEmit(ctx)

	// Take a fast follow-up sample so delta-based metrics (CPU/net) populate right away.
	warmup := time.NewTimer(warmupDeltaDelay)
	select {
	case <-ctx.Done():
		warmup.Stop()
		return
	case <-warmup.C:
		h.sampleAndEmit(ctx)
	}

	ticker := time.NewTicker(h.currentInterval())
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-h.intervalChanged:
			ticker.Reset(h.currentInterval())
		case <-ticker.C:
			h.sampleAndEmit(ctx)
		}
	}
}

func (h *Hub) sampleAndEmit(ctx context.Context) {
	snap, err := h.collector.Collect(ctx)
	if err != nil {
		if ctx.Err() == nil {
			h.logger.Debug("telemetry collect error", "err", err)
		}
		return
	}
	if pr := h.ping.Sample(ctx); !pr.Disabled {
		snap.PingMs = pr.Ms
		snap.PingLossPct = pr.LossPct
		snap.PingTarget = pr.Target
	}
	h.emitFrame(&snap)
}

func (h *Hub) emitFrame(snap *platform.Snapshot) {
	var pushed []protocol.Widget
	if h.pushStore != nil {
		pushed = h.pushStore.Snapshot()
	}

	h.mu.Lock()
	if h.closed || h.metricsClientCountLocked() == 0 {
		h.mu.Unlock()
		return
	}
	if snap != nil {
		cp := *snap
		h.lastSnap = &cp
		h.history.Push(&cp)
	}
	histSnap := h.history.Snapshot()
	pages, widgets := BuildFramePages(h.lastSnap, &histSnap, &h.cfg, pushed)
	nowUnix := time.Now().Unix()

	if len(h.previewSubs) > 0 {
		previewBytes, pErr := json.Marshal(PreviewPayload{
			TS:       nowUnix,
			Snapshot: h.lastSnap,
			History:  histSnap,
			Frame: protocol.FrameMessage{
				Type:    "frame",
				Rev:     h.frameRev,
				TS:      nowUnix,
				Widgets: widgets,
				Pages:   pages,
			},
		})
		if pErr == nil {
			h.lastPreviewJSON = previewBytes
			for sub := range h.previewSubs {
				enqueueChan(sub, previewBytes)
			}
		}
	}

	digest, err := FrameDigest(pages, widgets)
	if err != nil {
		h.mu.Unlock()
		return
	}
	if h.hasLastDigest && digest == h.lastDigest {
		h.mu.Unlock()
		return
	}
	h.frameRev++
	frameBytes, err := json.Marshal(protocol.FrameMessage{
		Type:    "frame",
		Rev:     h.frameRev,
		TS:      nowUnix,
		Widgets: widgets,
		Pages:   pages,
	})
	if err != nil {
		h.mu.Unlock()
		return
	}
	h.lastDigest = digest
	h.hasLastDigest = true
	h.lastFrameJSON = frameBytes

	for c := range h.clients {
		if c.page == protocol.PageMetrics {
			h.enqueueLocked(c, frameBytes)
		}
	}
	h.mu.Unlock()
}

func (h *Hub) currentInterval() time.Duration {
	h.mu.Lock()
	ms := h.cfg.IntervalMS
	h.mu.Unlock()
	if ms < 250 {
		ms = config.DefaultIntervalMS
	}
	return time.Duration(ms) * time.Millisecond
}

func (h *Hub) metricsClientCountLocked() int {
	n := len(h.previewSubs)
	for c := range h.clients {
		if c.page == protocol.PageMetrics {
			n++
		}
	}
	return n
}

func (h *Hub) marshalLayoutLocked() ([]byte, error) {
	actions := make([]protocol.LayoutAction, len(h.cfg.Actions))
	for i := range h.cfg.Actions {
		a := &h.cfg.Actions[i]
		actions[i] = protocol.LayoutAction{
			ID:    a.ID,
			Label: a.Label,
			Icon:  a.Icon,
			Color: a.Color,
		}
	}
	return json.Marshal(protocol.LayoutMessage{
		Type: "layout",
		Rev:  h.layoutRev,
		Host: protocol.HostInfo{
			ID:   h.hostID,
			Name: h.cfg.HostName,
			OS:   runtime.GOOS,
		},
		Launcher: &protocol.LauncherGrid{
			Cols: h.cfg.Launcher.Cols,
			Rows: h.cfg.Launcher.Rows,
		},
		Actions: actions,
	})
}

func (h *Hub) enqueueLocked(c *clientConn, payload []byte) {
	enqueueChan(c.send, payload)
}

func enqueueChan(ch chan []byte, payload []byte) {
	select {
	case ch <- payload:
	default:
		// Drop oldest stale frame so slow clients never block broadcast.
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- payload:
		default:
		}
	}
}

func (h *Hub) notifyClientsChanged() {
	if h.onClientsChanged != nil {
		h.onClientsChanged()
	}
}
