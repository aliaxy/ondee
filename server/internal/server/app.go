// Package server composes the ondee client TLS API, loopback admin & Push API,
// embedded web UI, passive UDP discovery, and hot-reload lifecycle.
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/discovery"
	"github.com/aliaxy/ondee/server/internal/hub"
	"github.com/aliaxy/ondee/server/internal/lyrics"
	"github.com/aliaxy/ondee/server/internal/notify"
	"github.com/aliaxy/ondee/server/internal/pairing"
	"github.com/aliaxy/ondee/server/internal/photo"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/push"
	"github.com/aliaxy/ondee/server/internal/tlsutil"
	"github.com/aliaxy/ondee/server/internal/update"
	"github.com/aliaxy/ondee/server/internal/weather"
)

const (
	httpReadHeaderTimeout = 10 * time.Second
	shutdownTimeout       = 5 * time.Second
	maxJSONBodyBytes      = 1 << 20
)

// Options customizes App initialization (primarily for CLI flags and tests).
type Options struct {
	ConfigDir     string
	Version       string
	Logger        *slog.Logger
	Platform      *platform.Provider // optional override for tests
	WeatherClient *weather.Client    // optional override for tests
	DisableUDP    bool
	ConfigPatch   func(*config.Config) // optional in-memory override before binding (tests)
}

// App is the running ondee desktop server instance.
type App struct {
	configDir     string
	version       string
	startedAt     time.Time
	logger        *slog.Logger
	state         *config.StateStore
	tlsID         *tlsutil.Identity
	plat          *platform.Provider
	pairing       *pairing.Manager
	pushStore     *push.Store
	notifyStore   *notify.Store
	photoMgr      *photo.Manager
	lyricsStore   *lyrics.Store
	updateChecker *update.Checker
	weather       *weather.Client
	hub           *hub.Hub
	watcher       *config.Watcher

	cfgMu sync.RWMutex
	cfg   config.Config

	sseMu   sync.Mutex
	sseSubs map[chan struct{}]struct{}

	adminAddr string
	tlsAddr   string
	udpAddr   string

	adminSrv  *http.Server
	clientSrv *http.Server
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

// New initializes all subsystems (config, state, TLS, platform, pairing, push, hub)
// without starting network listeners yet.
func New(opts Options) (*App, error) {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	cfgDir := opts.ConfigDir
	if cfgDir == "" {
		var err error
		cfgDir, err = config.ResolveDir("")
		if err != nil {
			return nil, err
		}
	}

	cfg, err := config.LoadOrCreate(cfgDir)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if opts.ConfigPatch != nil {
		opts.ConfigPatch(&cfg)
	}

	stateStore, err := config.LoadOrCreateState(cfgDir)
	if err != nil {
		return nil, fmt.Errorf("load state: %w", err)
	}

	tlsID, err := tlsutil.LoadOrGenerate(filepath.Join(cfgDir, "tls"), cfg.HostName)
	if err != nil {
		return nil, fmt.Errorf("load tls identity: %w", err)
	}

	plat := opts.Platform
	if plat == nil {
		plat, err = platform.New(
			filepath.Join(cfgDir, "cache", "icons"),
			logger,
			platform.WithLHMURL(cfg.Windows.LHMURL),
		)
		if err != nil {
			return nil, fmt.Errorf("init platform: %w", err)
		}
	}

	ver := opts.Version
	if ver == "" {
		ver = "dev"
	}

	wClient := opts.WeatherClient
	if wClient == nil {
		wClient = weather.NewClient()
	}

	a := &App{
		configDir: cfgDir,
		version:   ver,
		startedAt: time.Now(),
		logger:    logger,
		state:     stateStore,
		tlsID:     tlsID,
		plat:      plat,
		weather:   wClient,
		cfg:       cfg,
		sseSubs:   make(map[chan struct{}]struct{}),
	}
	a.hydrateActionIcons(&a.cfg, nil)

	a.pairing = pairing.NewManager(
		tlsID.Fingerprint,
		stateStore,
		a.hostName,
		a.notifyAdminEvent,
	)

	a.pushStore = push.NewStore(func() {
		if a.hub != nil {
			a.hub.NotifyPushChanged()
		}
		a.notifyAdminEvent()
	})

	notifyStore, err := notify.LoadOrCreate(cfgDir, func() {
		if a.hub != nil {
			a.hub.NotifyNotificationsChanged()
		}
		a.notifyAdminEvent()
	})
	if err != nil {
		return nil, fmt.Errorf("load notifications: %w", err)
	}
	a.notifyStore = notifyStore

	photoMgr, err := photo.NewManager(filepath.Join(cfgDir, "cache", "photos"))
	if err != nil {
		return nil, fmt.Errorf("init photo manager: %w", err)
	}
	a.photoMgr = photoMgr
	a.lyricsStore = lyrics.NewStore(filepath.Join(cfgDir, "lyrics-cache"))
	a.updateChecker = update.NewChecker(cfgDir, ver)

	a.hub = hub.New(
		stateStore.HostID(),
		&cfg,
		plat.Collector,
		a.pushStore,
		logger,
		a.notifyAdminEvent,
		func(deviceID string) {
			stateStore.TouchLastSeen(deviceID, time.Now())
		},
	)
	a.hub.SetSystemController(plat.System)
	a.hub.SetMediaController(plat.Media)
	a.hub.SetWeatherFetcher(wClient)
	a.hub.SetNotificationProvider(a.notifyStore)
	a.hub.SetPhotoProvider(a.photoMgr)
	a.hub.SetLyricsProvider(a.lyricsStore)

	a.watcher = config.NewWatcher(cfgDir, &cfg, logger, a.applyReloadedConfig)
	return a, nil
}

// Start binds all configured listeners (loopback admin, TLS client, optional UDP discovery)
// and starts background serving goroutines.
func (a *App) Start(ctx context.Context, disableUDP bool) error {
	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel

	cfg := a.getConfig()
	var lc net.ListenConfig

	adminLn, err := lc.Listen(runCtx, "tcp", cfg.AdminAddr)
	if err != nil {
		cancel()
		return fmt.Errorf("listen admin %s: %w", cfg.AdminAddr, err)
	}
	a.adminAddr = adminLn.Addr().String()

	rawTLSLn, err := lc.Listen(runCtx, "tcp", cfg.TLSAddr)
	if err != nil {
		_ = adminLn.Close()
		cancel()
		return fmt.Errorf("listen tls %s: %w", cfg.TLSAddr, err)
	}
	tlsLn := tls.NewListener(rawTLSLn, a.tlsID.TLSConfig)
	a.tlsAddr = rawTLSLn.Addr().String()

	a.adminSrv = &http.Server{
		Handler:           a.adminHandler(),
		ReadHeaderTimeout: httpReadHeaderTimeout,
	}
	a.clientSrv = &http.Server{
		Handler:           a.clientHandler(),
		TLSConfig:         a.tlsID.TLSConfig,
		ReadHeaderTimeout: httpReadHeaderTimeout,
	}

	a.wg.Go(func() {
		if err := a.adminSrv.Serve(adminLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.logger.Error("admin server error", "err", err)
		}
	})
	a.wg.Go(func() {
		if err := a.clientSrv.Serve(tlsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.logger.Error("client tls server error", "err", err)
		}
	})

	if !disableUDP && cfg.UDPPort > 0 {
		_, tlsPortStr, _ := net.SplitHostPort(a.tlsAddr)
		tlsPort, _ := strconv.Atoi(tlsPortStr)
		udpSrv := discovery.NewServer(
			fmt.Sprintf("0.0.0.0:%d", cfg.UDPPort),
			a.state.HostID(),
			a.tlsID.Fingerprint,
			tlsPort,
			a.hostName,
			a.logger,
		)
		pc, udpErr := udpSrv.Listen(runCtx)
		if udpErr != nil {
			a.logger.Warn("udp discovery disabled: bind failed", "port", cfg.UDPPort, "err", udpErr)
		} else {
			a.udpAddr = pc.LocalAddr().String()
			a.wg.Go(func() {
				if err := udpSrv.Serve(runCtx, pc); err != nil {
					a.logger.Warn("udp discovery stopped", "err", err)
				}
			})
		}
	}

	a.wg.Go(func() {
		if err := a.watcher.Run(runCtx); err != nil {
			a.logger.Warn("config watcher stopped", "err", err)
		}
	})

	return nil
}

// Close gracefully shuts down HTTP/TLS servers, UDP discovery, hub, push timers, and watcher.
func (a *App) Close() {
	if a.cancel != nil {
		a.cancel()
	}
	a.hub.Close()
	a.pushStore.Close()

	shutCtx, shutCancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer shutCancel()
	if a.adminSrv != nil {
		_ = a.adminSrv.Shutdown(shutCtx)
	}
	if a.clientSrv != nil {
		_ = a.clientSrv.Shutdown(shutCtx)
	}
	a.wg.Wait()
}

// AdminURL returns the active http:// loopback URL of the embedded Admin UI.
func (a *App) AdminURL() string {
	return "http://" + a.adminAddr
}

// TLSAddr returns the active bound client TLS address.
func (a *App) TLSAddr() string {
	return a.tlsAddr
}

// UDPAddr returns the active bound UDP discovery address (empty if disabled).
func (a *App) UDPAddr() string {
	return a.udpAddr
}

// Fingerprint returns the server's leaf TLS certificate SHA-256 hex fingerprint.
func (a *App) Fingerprint() string {
	return a.tlsID.Fingerprint
}

// Autostart returns the platform login autostart manager.
func (a *App) Autostart() platform.Autostart {
	return a.plat.Autostart
}

// SetAutostart toggles login autostart and notifies connected admin UI and tray listeners.
func (a *App) SetAutostart(enabled bool) error {
	if err := a.plat.Autostart.SetEnabled(enabled); err != nil {
		return err
	}
	a.notifyAdminEvent()
	return nil
}

// SubscribeAdminEvents returns a coalesced event notification channel for admin/tray state sync.
func (a *App) SubscribeAdminEvents() (<-chan struct{}, func()) {
	return a.subscribeAdminEvents()
}

func (a *App) getConfig() config.Config {
	a.cfgMu.RLock()
	defer a.cfgMu.RUnlock()
	return a.cfg.Clone()
}

func (a *App) hostName() string {
	a.cfgMu.RLock()
	defer a.cfgMu.RUnlock()
	return a.cfg.HostName
}

func (a *App) applyReloadedConfig(cfg *config.Config) {
	cur := a.getConfig()
	next := cfg.Clone()
	a.hydrateActionIcons(&next, &cur)

	a.cfgMu.Lock()
	a.cfg = next.Clone()
	a.cfgMu.Unlock()

	a.applyPlatformConfig(&next)
	a.hub.UpdateConfig(&next)
	a.notifyAdminEvent()
	a.logger.Info("reloaded config.yaml", "host_name", next.HostName, "actions", len(next.Actions))
}

func (a *App) applyPlatformConfig(cfg *config.Config) {
	if a.plat == nil || a.plat.Collector == nil {
		return
	}
	if lc, ok := a.plat.Collector.(platform.LHMConfigurable); ok {
		lc.SetLHMURL(cfg.Windows.LHMURL)
	}
}

func (a *App) updateConfigFromAdmin(next *config.Config) (config.Config, error) {
	cur := a.getConfig()
	// Preserve listener addresses and UDP port when omitted by Console UI form.
	if next.AdminAddr == "" {
		next.AdminAddr = cur.AdminAddr
	}
	if next.TLSAddr == "" {
		next.TLSAddr = cur.TLSAddr
	}
	if next.UDPPort == 0 {
		next.UDPPort = cur.UDPPort
	}
	if next.Pages == nil {
		next.Pages = cur.Pages
	}
	next.Normalize()
	if err := next.Validate(); err != nil {
		return config.Config{}, err
	}
	a.hydrateActionIcons(next, &cur)

	if err := config.SaveAtomic(a.configDir, next); err != nil {
		return config.Config{}, err
	}
	saved := next.Clone()
	saved.Home = config.HomeConfig{}
	saved.Monitor = config.MonitorConfig{}
	saved.Launcher = config.LauncherGridConfig{}
	saved.MigratedFromLegacy = false
	a.watcher.SetLast(&saved)

	a.cfgMu.Lock()
	a.cfg = saved.Clone()
	a.cfgMu.Unlock()

	a.applyPlatformConfig(&saved)
	a.hub.UpdateConfig(&saved)
	a.notifyAdminEvent()
	return saved, nil
}

var errNoteCardNotFound = errors.New("note card not found")

// toggleNoteChecklist flips one markdown checklist item (- [ ] / - [x]) on a configured note card,
// persists config.yaml atomically, and pushes an updated frame to all connected clients.
func (a *App) toggleNoteChecklist(cardID string, lineIndex int) (bool, string, error) {
	if cardID == "" || lineIndex < 0 {
		return false, "", errors.New("invalid card_id or line_index")
	}
	a.cfgMu.Lock()
	next := a.cfg.Clone()
	a.cfgMu.Unlock()

	var target *config.CanvasCard
	for pi := range next.Pages {
		for ci := range next.Pages[pi].Cards {
			c := &next.Pages[pi].Cards[ci]
			if c.ID == cardID && c.Type == config.CanvasCardNote {
				target = c
				break
			}
		}
		if target != nil {
			break
		}
	}
	if target == nil {
		return false, "", errNoteCardNotFound
	}

	lines := strings.Split(target.Body, "\n")
	if lineIndex >= len(lines) {
		return false, "", errors.New("line_index out of range")
	}
	updatedLine, checked, ok := flipChecklistLine(lines[lineIndex])
	if !ok {
		return false, "", errors.New("line is not a checklist item")
	}
	lines[lineIndex] = updatedLine
	target.Body = strings.Join(lines, "\n")

	if err := config.SaveAtomic(a.configDir, &next); err != nil {
		return false, "", err
	}
	saved := next.Clone()
	a.watcher.SetLast(&saved)

	a.cfgMu.Lock()
	a.cfg = saved.Clone()
	a.cfgMu.Unlock()

	a.hub.UpdateConfig(&saved)
	a.notifyAdminEvent()
	return checked, target.Body, nil
}

func flipChecklistLine(line string) (updated string, checked, ok bool) {
	trimmed := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(trimmed)]
	if len(trimmed) < 5 {
		return "", false, false
	}
	bullet := trimmed[0]
	if (bullet != '-' && bullet != '*') || trimmed[1] != ' ' || trimmed[2] != '[' || trimmed[4] != ']' {
		return "", false, false
	}
	mark := trimmed[3]
	rest := trimmed[5:]
	switch mark {
	case ' ':
		return indent + string(bullet) + " [x]" + rest, true, true
	case 'x', 'X':
		return indent + string(bullet) + " [ ]" + rest, false, true
	default:
		return "", false, false
	}
}

// hydrateActionIcons extracts and caches icons for manually added or retargeted
// app actions so clients receive crisp icons instead of empty hashes.
func (a *App) hydrateActionIcons(next, prev *config.Config) {
	if a.plat == nil || a.plat.Launcher == nil || next == nil {
		return
	}
	var prevTargets map[string]string
	if prev != nil {
		prevTargets = make(map[string]string, len(prev.Actions))
		for i := range prev.Actions {
			prevTargets[prev.Actions[i].ID] = prev.Actions[i].Target
		}
	}
	for i := range next.Actions {
		act := &next.Actions[i]
		if act.Kind != config.ActionKindApp {
			continue
		}
		targetChanged := prevTargets != nil && prevTargets[act.ID] != "" && prevTargets[act.ID] != act.Target
		if act.Icon != "" && !targetChanged {
			continue
		}
		if targetChanged {
			act.Icon = ""
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		hash, err := a.plat.Launcher.ExtractIcon(ctx, act.Target)
		cancel()
		if err == nil && hash != "" {
			act.Icon = hash
		}
	}
}

func (a *App) subscribeAdminEvents() (ch chan struct{}, unsub func()) {
	ch = make(chan struct{}, 1)
	a.sseMu.Lock()
	a.sseSubs[ch] = struct{}{}
	a.sseMu.Unlock()
	return ch, func() {
		a.sseMu.Lock()
		delete(a.sseSubs, ch)
		a.sseMu.Unlock()
	}
}

func (a *App) notifyAdminEvent() {
	a.sseMu.Lock()
	for ch := range a.sseSubs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	a.sseMu.Unlock()
}
