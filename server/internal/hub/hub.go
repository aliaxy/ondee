package hub

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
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
	batteryPollInterval  = 60 * time.Second
)

// WeatherFetcher abstracts Open-Meteo weather fetching for Hub lifecycle & testing.
type WeatherFetcher interface {
	Fetch(ctx context.Context, lat, lon float64, unit, city string) (*protocol.WeatherInfo, error)
}

// NotificationProvider supplies persisted Notification Center entries for frame building.
type NotificationProvider interface {
	Snapshot(limit int) ([]protocol.NotificationItem, int)
}

// PhotoManifestProvider lazily resolves local photo directories into hashed photo manifests.
type PhotoManifestProvider interface {
	Manifest(dir string) ([]protocol.PhotoItem, string)
}

// LyricsProvider looks up synced LRC lyrics on demand for the active media track.
type LyricsProvider interface {
	TrackHash(title, artist string) string
	Lookup(ctx context.Context, title, artist string, durationMS int64) (*protocol.LyricsPayload, bool)
}

type weatherQueryKey struct {
	lat  float64
	lon  float64
	unit string
	city string
}

// PreviewPayload is streamed over loopback SSE to the Web Console live preview
// only while an overview/home/monitor tab is actively open.
type PreviewPayload struct {
	TS       int64                 `json:"ts"`
	Snapshot *platform.Snapshot    `json:"snapshot"`
	Audio    *platform.AudioState  `json:"audio,omitempty"`
	Weather  *protocol.WeatherInfo `json:"weather,omitempty"`
	Media    *platform.MediaState  `json:"media,omitempty"`
	History  HistorySnapshot       `json:"history"`
	Frame    protocol.FrameMessage `json:"frame"`
}

// ClientPageState summarizes what a connected client is currently viewing and its reported app version.
type ClientPageState struct {
	Page       string
	PageID     string
	AppVersion string
}

type clientConn struct {
	deviceID   string
	appVersion string
	page       string
	pageID     string
	send       chan []byte
	cancel     context.CancelFunc
}

// Hub coordinates connected WebSocket clients, page-aware telemetry polling,
// diff-only frame broadcasts, and config hot-reload layout updates.
type Hub struct {
	baseCtx          context.Context
	baseCancel       context.CancelFunc
	hostID           string
	collector        platform.Collector
	system           platform.SystemController
	media            platform.MediaController
	weatherFetcher   WeatherFetcher
	notifyProvider   NotificationProvider
	photoProvider    PhotoManifestProvider
	lyricsProvider   LyricsProvider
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
	lastBattery     *protocol.BatteryInfo
	lastAudio       *platform.AudioState
	lastMedia       *platform.MediaState
	lastLyricsTrack string
	lastLyricsHash  string
	lyricsInFlight  string
	lastWeather     *protocol.WeatherInfo
	lastWeatherKey  weatherQueryKey
	lastWeatherAt   time.Time
	lastDigest      [32]byte
	hasLastDigest   bool
	lastFrameJSON   []byte
	lastPreviewJSON []byte

	collectorCancel context.CancelFunc
	collectorDone   chan struct{}
	intervalChanged chan struct{}
	batteryCancel   context.CancelFunc
	batteryDone     chan struct{}
	batteryActive   atomic.Int32
	mediaCancel     context.CancelFunc
	mediaDone       chan struct{}
	mediaRefresh    chan struct{}
	mediaActive     atomic.Int32
	weatherCancel   context.CancelFunc
	weatherDone     chan struct{}
	weatherChanged  chan struct{}
	weatherActive   atomic.Int32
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
		mediaRefresh:     make(chan struct{}, 1),
		weatherChanged:   make(chan struct{}, 1),
	}
}

// SetWeatherFetcher attaches an optional weather client for on-demand background polling.
func (h *Hub) SetWeatherFetcher(wf WeatherFetcher) {
	h.mu.Lock()
	h.weatherFetcher = wf
	h.recomputeWeatherLocked()
	h.mu.Unlock()
}

// WeatherGoroutineCount returns the live number of Hub weather polling goroutines (0 or 1).
func (h *Hub) WeatherGoroutineCount() int {
	return int(h.weatherActive.Load())
}

// NotifyWeather updates the cached weather snapshot, broadcasts a WeatherMessage to active
// clients, and refreshes Home/preview frames immediately.
func (h *Hub) NotifyWeather(info *protocol.WeatherInfo) {
	if info == nil {
		return
	}
	cp := *info
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.lastWeather = &cp
	h.lastWeatherKey = weatherKeyFor(&h.cfg.Weather)
	h.lastWeatherAt = time.Now()
	if msgBytes, err := json.Marshal(protocol.WeatherMessage{Type: "weather", Weather: &cp}); err == nil {
		for c := range h.clients {
			if c.page != protocol.PageAsleep {
				h.enqueueLocked(c, msgBytes)
			}
		}
	}
	hasViewers := h.frameViewerCountLocked() > 0
	snap := h.lastSnap
	audio := h.lastAudio
	h.mu.Unlock()

	if hasViewers {
		h.emitFrame(snap, audio)
	}
}

// SetSystemController attaches a platform SystemController for on-demand host audio state.
func (h *Hub) SetSystemController(sys platform.SystemController) {
	h.mu.Lock()
	h.system = sys
	h.mu.Unlock()
}

// SetMediaController attaches a platform MediaController for per-page zero-poll Now Playing state.
func (h *Hub) SetMediaController(mc platform.MediaController) {
	h.mu.Lock()
	h.media = mc
	h.recomputeMediaLocked()
	h.mu.Unlock()
}

// MediaGoroutineCount returns the live number of Hub media polling goroutines (0 or 1).
func (h *Hub) MediaGoroutineCount() int {
	return int(h.mediaActive.Load())
}

// TriggerMediaRefresh wakes an active media loop (e.g. right after a play/pause/skip button press).
func (h *Hub) TriggerMediaRefresh() {
	select {
	case h.mediaRefresh <- struct{}{}:
	default:
	}
}

// SetNotificationProvider attaches a persistent Notification Center store for frame rendering.
func (h *Hub) SetNotificationProvider(np NotificationProvider) {
	h.mu.Lock()
	h.notifyProvider = np
	h.mu.Unlock()
}

// SetPhotoProvider attaches a lazy local photo directory manifest provider.
func (h *Hub) SetPhotoProvider(pp PhotoManifestProvider) {
	h.mu.Lock()
	h.photoProvider = pp
	h.mu.Unlock()
}

// SetLyricsProvider attaches an on-demand synced LRC lyrics provider.
func (h *Hub) SetLyricsProvider(lp LyricsProvider) {
	h.mu.Lock()
	h.lyricsProvider = lp
	h.mu.Unlock()
}

// NotifyNotificationsChanged broadcasts a diff frame when notifications are added, read, or cleared.
func (h *Hub) NotifyNotificationsChanged() {
	h.mu.Lock()
	if h.closed || h.frameViewerCountLocked() == 0 {
		h.mu.Unlock()
		return
	}
	snap := h.lastSnap
	audio := h.lastAudio
	h.mu.Unlock()

	h.emitFrame(snap, audio)
}

// NotifyAudioState updates the cached host audio state and broadcasts a diff frame immediately.
func (h *Hub) NotifyAudioState(st platform.AudioState) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	cp := st
	h.lastAudio = &cp
	hasViewers := h.frameViewerCountLocked() > 0
	snap := h.lastSnap
	h.mu.Unlock()

	if hasViewers {
		h.emitFrame(snap, &cp)
	}
}

// Stats returns the total connected client count and the count actively viewing telemetry or live audio.
func (h *Hub) Stats() (total, activeMetrics int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	total = len(h.clients)
	for c := range h.clients {
		if h.clientNeedsTelemetryLocked(c) || (h.system != nil && h.clientNeedsAudioLocked(c)) {
			activeMetrics++
		}
	}
	return total, activeMetrics
}

// ClientStates returns a map of currently connected deviceID -> active page state.
func (h *Hub) ClientStates() map[string]ClientPageState {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]ClientPageState, len(h.clients))
	for c := range h.clients {
		out[c.deviceID] = ClientPageState{
			Page:       c.page,
			PageID:     c.pageID,
			AppVersion: c.appVersion,
		}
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
	h.recomputeWeatherLocked()
	h.mu.Unlock()

	var once sync.Once
	return sub, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.previewSubs, sub)
			h.recomputeCollectorLocked()
			h.recomputeWeatherLocked()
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
	oldWeather := h.cfg.Weather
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
	if weatherKeyFor(&oldWeather) != weatherKeyFor(&h.cfg.Weather) {
		h.lastWeather = nil
		h.lastWeatherAt = time.Time{}
	}
	if oldWeather != h.cfg.Weather {
		select {
		case h.weatherChanged <- struct{}{}:
		default:
		}
	}
	h.recomputeCollectorLocked()
	h.recomputeWeatherLocked()
	hasViewers := h.frameViewerCountLocked() > 0
	snap := h.lastSnap
	audio := h.lastAudio
	h.mu.Unlock()

	if hasViewers {
		h.emitFrame(snap, audio)
	}
}

// NotifyPushChanged recomputes and broadcasts a diff frame when local Push API widgets change.
func (h *Hub) NotifyPushChanged() {
	h.mu.Lock()
	if h.closed || h.frameViewerCountLocked() == 0 {
		h.mu.Unlock()
		return
	}
	snap := h.lastSnap
	audio := h.lastAudio
	h.mu.Unlock()

	h.emitFrame(snap, audio)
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
	bCancel := h.batteryCancel
	bDone := h.batteryDone
	h.batteryCancel = nil
	h.batteryDone = nil
	wCancel := h.weatherCancel
	wDone := h.weatherDone
	h.weatherCancel = nil
	h.weatherDone = nil
	mCancel := h.mediaCancel
	mDone := h.mediaDone
	h.mediaCancel = nil
	h.mediaDone = nil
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
	if bCancel != nil {
		bCancel()
	}
	if bDone != nil {
		<-bDone
	}
	if mCancel != nil {
		mCancel()
	}
	if mDone != nil {
		<-mDone
	}
	if wCancel != nil {
		wCancel()
	}
	if wDone != nil {
		<-wDone
	}
}

// ServeClient registers conn, runs its reader and writer pumps until closed, and
// guarantees collector teardown when the last metrics client disconnects.
func (h *Hub) ServeClient(ctx context.Context, conn *websocket.Conn, deviceID string) {
	h.ServeClientWithMeta(ctx, conn, deviceID, "")
}

// ServeClientWithMeta registers conn along with the optional client app version header.
func (h *Hub) ServeClientWithMeta(ctx context.Context, conn *websocket.Conn, deviceID, appVersion string) {
	conn.SetReadLimit(clientReadLimit)
	clientCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	c := &clientConn{
		deviceID:   deviceID,
		appVersion: strings.TrimSpace(appVersion),
		page:       protocol.PageCanvas,
		send:       make(chan []byte, clientSendQueueSize),
		cancel:     cancel,
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = conn.Close(websocket.StatusGoingAway, "server closing")
		return
	}
	if len(h.cfg.Pages) > 0 {
		c.pageID = h.cfg.Pages[0].ID
	} else {
		c.page = protocol.PageMetrics
	}
	h.clients[c] = struct{}{}
	if layoutBytes, err := h.marshalLayoutLocked(); err == nil {
		h.enqueueLocked(c, layoutBytes)
	}
	if h.cfg.Weather.Enabled && h.lastWeather != nil {
		cp := *h.lastWeather
		if wBytes, err := json.Marshal(protocol.WeatherMessage{Type: "weather", Weather: &cp}); err == nil {
			h.enqueueLocked(c, wBytes)
		}
	}
	if len(h.lastFrameJSON) > 0 {
		h.enqueueLocked(c, h.lastFrameJSON)
	}
	needStatic := len(h.lastFrameJSON) == 0 && !h.needCollectorLoopLocked()
	//nolint:contextcheck // collector lifetime is scoped to Hub, not a single client request
	h.recomputeCollectorLocked()
	//nolint:contextcheck // weather loop lifetime is scoped to Hub, not a single client request
	h.recomputeWeatherLocked()
	h.mu.Unlock()

	if needStatic {
		h.emitFrame(nil, nil)
	}

	if h.onDeviceSeen != nil {
		h.onDeviceSeen(deviceID)
	}
	h.notifyClientsChanged()

	//nolint:contextcheck // collector lifetime is scoped to Hub, not a single client request
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.recomputeCollectorLocked()
		h.recomputeWeatherLocked()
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
			pageID := strings.TrimSpace(msg.PageID)
			appVer := strings.TrimSpace(msg.AppVersion)
			h.mu.Lock()
			changed := c.page != msg.Page || c.pageID != pageID || (appVer != "" && c.appVersion != appVer)
			needStatic := false
			if appVer != "" {
				c.appVersion = appVer
			}
			if changed {
				prevPage := c.page
				c.page = msg.Page
				c.pageID = pageID
				//nolint:contextcheck // collector lifetime is scoped to Hub, not a single client request
				h.recomputeCollectorLocked()
				//nolint:contextcheck // weather loop lifetime is scoped to Hub, not a single client request
				h.recomputeWeatherLocked()
				if h.pageReceivesFramesLocked(c.page) {
					if len(h.lastFrameJSON) > 0 {
						h.enqueueLocked(c, h.lastFrameJSON)
					} else if !h.needCollectorLoopLocked() {
						needStatic = true
					}
				}
				if prevPage == protocol.PageAsleep && c.page != protocol.PageAsleep && h.cfg.Weather.Enabled && h.lastWeather != nil {
					cp := *h.lastWeather
					if wBytes, wErr := json.Marshal(protocol.WeatherMessage{Type: "weather", Weather: &cp}); wErr == nil {
						h.enqueueLocked(c, wBytes)
					}
				}
			}
			h.mu.Unlock()
			if needStatic {
				h.emitFrame(nil, nil)
			}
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
	h.recomputeMediaLocked()
	h.recomputeBatteryLocked()
	need := !h.closed && h.needCollectorLoopLocked()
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
		h.lastAudio = nil
		h.lastFrameJSON = nil
		h.lastPreviewJSON = nil
		h.hasLastDigest = false
		h.history.Reset()
		h.ping.Reset()
	}
}

// BatteryGoroutineCount returns the live number of zero-poll battery refresh goroutines (0 or 1).
func (h *Hub) BatteryGoroutineCount() int {
	return int(h.batteryActive.Load())
}

func (h *Hub) recomputeBatteryLocked() {
	viewers := h.frameViewerCountLocked()
	if viewers == 0 {
		h.lastBattery = nil
	}
	need := !h.closed && viewers > 0 && !h.needTelemetryLocked()
	if need && h.batteryCancel == nil {
		if _, ok := h.collector.(platform.BatterySampler); !ok {
			return
		}
		ctx, cancel := context.WithCancel(h.baseCtx)
		done := make(chan struct{})
		h.batteryCancel = cancel
		h.batteryDone = done
		go h.runBatteryLoop(ctx, done)
		return
	}
	if !need && h.batteryCancel != nil {
		h.batteryCancel()
		h.batteryCancel = nil
		h.batteryDone = nil
	}
}

func (h *Hub) runBatteryLoop(ctx context.Context, done chan struct{}) {
	h.batteryActive.Add(1)
	defer func() {
		h.batteryActive.Add(-1)
		close(done)
	}()

	h.sampleBatteryAndEmit()

	ticker := time.NewTicker(batteryPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.sampleBatteryAndEmit()
		}
	}
}

func (h *Hub) sampleBatteryAndEmit() {
	bs, ok := h.collector.(platform.BatterySampler)
	if !ok {
		return
	}
	pct, charging, avail := bs.ReadBattery()
	if !avail {
		return
	}
	rounded := max(0, min(100, int(math.Round(pct))))
	bat := &protocol.BatteryInfo{Pct: rounded, Charging: charging}

	h.mu.Lock()
	if h.closed || h.frameViewerCountLocked() == 0 {
		h.mu.Unlock()
		return
	}
	h.lastBattery = bat
	h.mu.Unlock()

	h.emitFrame(nil, nil)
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
	h.mu.Lock()
	wantTel := h.needTelemetryLocked()
	wantAud := h.needAudioLocked()
	sysCtrl := h.system
	h.mu.Unlock()

	var snapPtr *platform.Snapshot
	if wantTel {
		snap, err := h.collector.Collect(ctx)
		if err != nil {
			if ctx.Err() == nil {
				h.logger.Debug("telemetry collect error", "err", err)
			}
		} else {
			if pr := h.ping.Sample(ctx); !pr.Disabled {
				snap.PingMs = pr.Ms
				snap.PingLossPct = pr.LossPct
				snap.PingTarget = pr.Target
			}
			snapPtr = &snap
		}
	}

	var audioPtr *platform.AudioState
	if wantAud && sysCtrl != nil {
		if st, err := sysCtrl.GetAudioState(ctx); err == nil {
			audioPtr = &st
		}
	}

	if snapPtr == nil && audioPtr == nil {
		return
	}
	h.emitFrame(snapPtr, audioPtr)
}

func (h *Hub) emitFrame(snap *platform.Snapshot, audio *platform.AudioState) {
	var pushed []protocol.Widget
	if h.pushStore != nil {
		pushed = h.pushStore.Snapshot()
	}

	h.mu.Lock()
	if h.closed || h.frameViewerCountLocked() == 0 {
		h.mu.Unlock()
		return
	}
	np := h.notifyProvider
	pp := h.photoProvider
	if snap != nil {
		cp := *snap
		h.lastSnap = &cp
		h.history.Push(&cp)
		if b := BuildHostBattery(&cp); b != nil {
			h.lastBattery = b
		}
	}
	if audio != nil {
		cp := *audio
		h.lastAudio = &cp
	}
	histSnap := h.history.Snapshot()
	var weatherSnap *protocol.WeatherInfo
	if h.cfg.Weather.Enabled && h.lastWeather != nil {
		cp := *h.lastWeather
		weatherSnap = &cp
	}
	var (
		notifs []protocol.NotificationItem
		unread int
	)
	if np != nil {
		notifs, unread = np.Snapshot(config.MaxNotifyMaxItems)
	}
	var photoFn func(string) ([]protocol.PhotoItem, string)
	if pp != nil {
		photoFn = pp.Manifest
	}
	pages, widgets := BuildFramePagesWithContext(&FrameContext{
		Snap:                h.lastSnap,
		Hist:                &histSnap,
		Audio:               h.lastAudio,
		Weather:             weatherSnap,
		Media:               h.lastMedia,
		LyricsHash:          h.lastLyricsHash,
		Notifications:       notifs,
		UnreadNotifications: unread,
		PhotoManifest:       photoFn,
	}, &h.cfg, pushed)
	nowUnix := time.Now().Unix()
	hostBat := h.lastBattery
	if hostBat == nil {
		hostBat = BuildHostBattery(h.lastSnap)
	}

	if len(h.previewSubs) > 0 {
		previewBytes, pErr := json.Marshal(PreviewPayload{
			TS:       nowUnix,
			Snapshot: h.lastSnap,
			Audio:    h.lastAudio,
			Weather:  weatherSnap,
			Media:    h.lastMedia,
			History:  histSnap,
			Frame: protocol.FrameMessage{
				Type:                "frame",
				Rev:                 h.frameRev,
				TS:                  nowUnix,
				UnreadNotifications: unread,
				HostBattery:         hostBat,
				Widgets:             widgets,
				Pages:               pages,
			},
		})
		if pErr == nil {
			h.lastPreviewJSON = previewBytes
			for sub := range h.previewSubs {
				enqueueChan(sub, previewBytes)
			}
		}
	}

	digest, err := FrameDigestWithBattery(pages, widgets, unread, hostBat)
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
		Type:                "frame",
		Rev:                 h.frameRev,
		TS:                  nowUnix,
		UnreadNotifications: unread,
		HostBattery:         hostBat,
		Widgets:             widgets,
		Pages:               pages,
	})
	if err != nil {
		h.mu.Unlock()
		return
	}
	h.lastDigest = digest
	h.hasLastDigest = true
	h.lastFrameJSON = frameBytes

	for c := range h.clients {
		if h.pageReceivesFramesLocked(c.page) {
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

func (h *Hub) pageReceivesFramesLocked(page string) bool {
	return page == protocol.PageCanvas || page == protocol.PageMetrics || page == protocol.PageHome
}

func (h *Hub) frameViewerCountLocked() int {
	n := len(h.previewSubs)
	for c := range h.clients {
		if h.pageReceivesFramesLocked(c.page) {
			n++
		}
	}
	return n
}

func (h *Hub) clientNeedsTelemetryLocked(c *clientConn) bool {
	switch c.page {
	case protocol.PageCanvas:
		if c.pageID != "" {
			if p := h.cfg.PageByID(c.pageID); p != nil {
				return p.NeedsTelemetry()
			}
			if strings.HasPrefix(c.pageID, "push-") {
				return false
			}
		}
		return h.cfg.AnyPageNeedsTelemetry()
	case protocol.PageMetrics:
		return true
	case protocol.PageHome:
		if len(h.cfg.Pages) > 0 {
			return h.cfg.Pages[0].NeedsTelemetry()
		}
		return false
	default:
		return false
	}
}

func (h *Hub) clientNeedsAudioLocked(c *clientConn) bool {
	switch c.page {
	case protocol.PageCanvas:
		if c.pageID != "" {
			if p := h.cfg.PageByID(c.pageID); p != nil {
				return p.NeedsAudio()
			}
			if strings.HasPrefix(c.pageID, "push-") {
				return false
			}
		}
		return h.cfg.AnyPageNeedsAudio()
	case protocol.PageHome:
		if len(h.cfg.Pages) > 0 {
			return h.cfg.Pages[0].NeedsAudio()
		}
		return false
	default:
		return false
	}
}

func (h *Hub) needTelemetryLocked() bool {
	if len(h.previewSubs) > 0 {
		return true
	}
	for c := range h.clients {
		if h.clientNeedsTelemetryLocked(c) {
			return true
		}
	}
	return false
}

func (h *Hub) needAudioLocked() bool {
	if h.system == nil {
		return false
	}
	if len(h.previewSubs) > 0 {
		return true
	}
	for c := range h.clients {
		if h.clientNeedsAudioLocked(c) {
			return true
		}
	}
	return false
}

func (h *Hub) needCollectorLoopLocked() bool {
	return h.needTelemetryLocked() || h.needAudioLocked()
}

func (h *Hub) clientNeedsMediaLocked(c *clientConn) bool {
	switch c.page {
	case protocol.PageCanvas:
		if c.pageID != "" {
			if p := h.cfg.PageByID(c.pageID); p != nil {
				return p.NeedsMedia()
			}
			if strings.HasPrefix(c.pageID, "push-") {
				return false
			}
		}
		return h.cfg.AnyPageNeedsMedia()
	case protocol.PageHome:
		if len(h.cfg.Pages) > 0 {
			return h.cfg.Pages[0].NeedsMedia()
		}
		return false
	default:
		return false
	}
}

func (h *Hub) clientNeedsLyricsLocked(c *clientConn) bool {
	if !h.cfg.Media.LyricsEnabledValue() {
		return false
	}
	switch c.page {
	case protocol.PageCanvas:
		if c.pageID != "" {
			if p := h.cfg.PageByID(c.pageID); p != nil {
				return p.NeedsLyrics()
			}
			if strings.HasPrefix(c.pageID, "push-") {
				return false
			}
		}
		return h.cfg.AnyPageNeedsLyrics()
	case protocol.PageHome:
		if len(h.cfg.Pages) > 0 {
			return h.cfg.Pages[0].NeedsLyrics()
		}
		return false
	default:
		return false
	}
}

// NeedsLyrics reports whether any active client or preview subscriber is viewing a lyrics-enabled media card.
func (h *Hub) NeedsLyrics() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.needLyricsLocked()
}

func (h *Hub) needLyricsLocked() bool {
	if h.closed || !h.cfg.Media.LyricsEnabledValue() {
		return false
	}
	if len(h.previewSubs) > 0 && h.cfg.AnyPageNeedsLyrics() {
		return true
	}
	for c := range h.clients {
		if h.clientNeedsLyricsLocked(c) {
			return true
		}
	}
	return false
}

func (h *Hub) needMediaLocked() bool {
	if h.closed || h.media == nil {
		return false
	}
	if len(h.previewSubs) > 0 && h.cfg.AnyPageNeedsMedia() {
		return true
	}
	for c := range h.clients {
		if h.clientNeedsMediaLocked(c) {
			return true
		}
	}
	return false
}

func (h *Hub) recomputeMediaLocked() {
	need := h.needMediaLocked()
	if need && h.mediaCancel == nil {
		ctx, cancel := context.WithCancel(h.baseCtx)
		done := make(chan struct{})
		h.mediaCancel = cancel
		h.mediaDone = done
		go h.runMedia(ctx, done)
		return
	}
	if !need && h.mediaCancel != nil {
		h.mediaCancel()
		h.mediaCancel = nil
		h.mediaDone = nil
		h.lastMedia = nil
	}
}

func (h *Hub) runMedia(ctx context.Context, done chan struct{}) {
	h.mediaActive.Add(1)
	defer func() {
		h.mediaActive.Add(-1)
		close(done)
	}()

	interval := 3 * time.Second
	if runtime.GOOS == "windows" {
		interval = 2 * time.Second
	}

	h.sampleAndEmitMedia(ctx)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-h.mediaRefresh:
			select {
			case <-ctx.Done():
				return
			case <-time.After(250 * time.Millisecond):
			}
			h.sampleAndEmitMedia(ctx)
			ticker.Reset(interval)
		case <-ticker.C:
			h.sampleAndEmitMedia(ctx)
		}
	}
}

func (h *Hub) sampleAndEmitMedia(ctx context.Context) {
	h.mu.Lock()
	mc := h.media
	h.mu.Unlock()
	if mc == nil {
		return
	}
	st, err := mc.GetMediaState(ctx)
	if err != nil {
		return
	}

	h.mu.Lock()
	if h.closed || h.frameViewerCountLocked() == 0 {
		h.mu.Unlock()
		return
	}
	// Preserve UpdatedAtMS when paused or unchanged so diff-only frames emit 0 redundant updates.
	if h.lastMedia != nil &&
		!st.Playing && !h.lastMedia.Playing &&
		st.Available == h.lastMedia.Available &&
		st.Title == h.lastMedia.Title &&
		st.Artist == h.lastMedia.Artist &&
		st.App == h.lastMedia.App &&
		st.PositionMS == h.lastMedia.PositionMS &&
		st.DurationMS == h.lastMedia.DurationMS &&
		st.ArtHash == h.lastMedia.ArtHash {
		st.UpdatedAtMS = h.lastMedia.UpdatedAtMS
	}
	cp := st
	h.lastMedia = &cp
	trackKey := ""
	if st.Available && strings.TrimSpace(st.Title) != "" {
		trackKey = strings.ToLower(strings.TrimSpace(st.Artist)) + "\x00" + strings.ToLower(strings.TrimSpace(st.Title))
	}
	if trackKey != h.lastLyricsTrack {
		h.lastLyricsTrack = trackKey
		h.lastLyricsHash = ""
	}
	lp := h.lyricsProvider
	shouldFetchLyrics := lp != nil && trackKey != "" && h.lastLyricsHash == "" &&
		h.lyricsInFlight != trackKey && h.needLyricsLocked()
	if shouldFetchLyrics {
		h.lyricsInFlight = trackKey
	}
	snap := h.lastSnap
	audio := h.lastAudio
	h.mu.Unlock()

	if shouldFetchLyrics {
		go h.fetchLyricsAsync(lp, trackKey, cp.Title, cp.Artist, cp.DurationMS)
	}

	h.emitFrame(snap, audio)
}

func (h *Hub) fetchLyricsAsync(lp LyricsProvider, trackKey, title, artist string, durationMS int64) {
	payload, ok := lp.Lookup(h.baseCtx, title, artist, durationMS)

	h.mu.Lock()
	if h.lyricsInFlight == trackKey {
		h.lyricsInFlight = ""
	}
	if h.closed || h.lastLyricsTrack != trackKey {
		h.mu.Unlock()
		return
	}
	var changed bool
	if ok && payload != nil && payload.Synced && payload.Hash != "" {
		if h.lastLyricsHash != payload.Hash {
			h.lastLyricsHash = payload.Hash
			changed = true
		}
	}
	hasViewers := h.frameViewerCountLocked() > 0
	snap := h.lastSnap
	audio := h.lastAudio
	h.mu.Unlock()

	if changed && hasViewers {
		h.emitFrame(snap, audio)
	}
}

func (h *Hub) needWeatherLocked() bool {
	if h.closed || h.weatherFetcher == nil || !h.cfg.Weather.Enabled {
		return false
	}
	if len(h.previewSubs) > 0 {
		return true
	}
	for c := range h.clients {
		if c.page != protocol.PageAsleep {
			return true
		}
	}
	return false
}

func (h *Hub) recomputeWeatherLocked() {
	need := h.needWeatherLocked()
	if need && h.weatherCancel == nil {
		ctx, cancel := context.WithCancel(h.baseCtx)
		done := make(chan struct{})
		h.weatherCancel = cancel
		h.weatherDone = done
		go h.runWeather(ctx, done)
		return
	}
	if !need && h.weatherCancel != nil {
		h.weatherCancel()
		h.weatherCancel = nil
	}
}

func (h *Hub) runWeather(ctx context.Context, done chan struct{}) {
	h.weatherActive.Add(1)
	defer func() {
		h.weatherActive.Add(-1)
		close(done)
	}()

	interval := h.currentWeatherInterval()
	if h.shouldFetchWeatherNow(interval) {
		h.fetchAndBroadcastWeather(ctx)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-h.weatherChanged:
			interval = h.currentWeatherInterval()
			ticker.Reset(interval)
			if h.shouldFetchWeatherNow(interval) {
				h.fetchAndBroadcastWeather(ctx)
			}
		case <-ticker.C:
			h.fetchAndBroadcastWeather(ctx)
		}
	}
}

func (h *Hub) currentWeatherInterval() time.Duration {
	h.mu.Lock()
	mins := h.cfg.Weather.IntervalMin
	h.mu.Unlock()
	if mins < 15 {
		mins = config.DefaultWeatherIntervalMin
	}
	return time.Duration(mins) * time.Minute
}

func (h *Hub) shouldFetchWeatherNow(interval time.Duration) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.cfg.Weather.Enabled {
		return false
	}
	if h.lastWeather == nil {
		return true
	}
	if h.lastWeatherKey != weatherKeyFor(&h.cfg.Weather) {
		return true
	}
	return time.Since(h.lastWeatherAt) >= interval
}

func (h *Hub) fetchAndBroadcastWeather(ctx context.Context) {
	h.mu.Lock()
	if h.closed || !h.cfg.Weather.Enabled || h.weatherFetcher == nil {
		h.mu.Unlock()
		return
	}
	wcfg := h.cfg.Weather
	wf := h.weatherFetcher
	h.mu.Unlock()

	info, err := wf.Fetch(ctx, wcfg.Lat, wcfg.Lon, wcfg.Unit, wcfg.City)
	if err != nil {
		if ctx.Err() == nil {
			h.logger.Debug("weather fetch error", "err", err)
		}
		return
	}
	h.NotifyWeather(info)
}

func weatherKeyFor(w *config.WeatherConfig) weatherQueryKey {
	return weatherQueryKey{
		lat:  w.Lat,
		lon:  w.Lon,
		unit: w.Unit,
		city: w.City,
	}
}

func buildStandbySettings(s *config.StandbyConfig) *protocol.StandbySettings {
	return &protocol.StandbySettings{
		Style: s.Style,
		Night: protocol.NightSchedule{
			Enabled:    s.Night.Enabled,
			Start:      s.Night.Start,
			End:        s.Night.End,
			Mode:       s.Night.Mode,
			Brightness: s.Night.BrightnessValue(),
			Theme:      s.Night.Theme,
		},
	}
}

func (h *Hub) marshalLayoutLocked() ([]byte, error) {
	actions := make([]protocol.LayoutAction, len(h.cfg.Actions))
	for i := range h.cfg.Actions {
		a := &h.cfg.Actions[i]
		actions[i] = protocol.LayoutAction{
			ID:    a.ID,
			Label: a.Label,
			Icon:  effectiveActionIcon(a),
			Color: a.Color,
		}
	}
	var launcherGrid *protocol.LauncherGrid
	if h.cfg.Launcher.Cols > 0 && h.cfg.Launcher.Rows > 0 {
		launcherGrid = &protocol.LauncherGrid{
			Cols: h.cfg.Launcher.Cols,
			Rows: h.cfg.Launcher.Rows,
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
		Theme:    h.cfg.UI.EffectivePanelTheme(),
		Launcher: launcherGrid,
		Standby:  buildStandbySettings(&h.cfg.Standby),
		Actions:  actions,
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
