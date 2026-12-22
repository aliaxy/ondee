// Command ondee runs the ondee desk-panel desktop server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/instance"
	"github.com/aliaxy/ondee/server/internal/server"
	"github.com/aliaxy/ondee/server/internal/tray"
)

var version = "0.6.0-dev"

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	configureRuntimeMemory()

	var (
		configDir   string
		noTray      bool
		openBrowser bool
		background  bool
		showVersion bool
	)
	flag.StringVar(&configDir, "config-dir", "", "override configuration directory (defaults to OS user config dir)")
	flag.BoolVar(&noTray, "no-tray", false, "run in headless CLI mode without a system tray icon")
	flag.BoolVar(&openBrowser, "open", false, "open the loopback dashboard in the default browser on startup")
	flag.BoolVar(&background, "background", false, "run in background autostart mode (log to config dir; exit quietly if already running)")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.Parse()

	if showVersion {
		fmt.Printf("ondee %s (%s/%s, tray=%v)\n", version, runtime.GOOS, runtime.GOARCH, tray.Supported())
		return nil
	}

	cfgDir, err := config.ResolveDir(configDir)
	if err != nil {
		showFatalError(err, "")
		return err
	}

	logger, logPath, closeLog := setupLogger(cfgDir, background)
	defer closeLog()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	instLock, err := instance.Acquire(cfgDir)
	if err != nil {
		if errors.Is(err, instance.ErrAlreadyRunning) {
			return handleAlreadyRunning(ctx, cfgDir, background, logger, logPath)
		}
		logger.Error("failed to acquire instance lock", "err", err)
		showFatalError(err, logPath)
		return err
	}
	defer func() {
		_ = instLock.Close()
	}()

	app, err := server.New(server.Options{
		ConfigDir: cfgDir,
		Version:   version,
		Logger:    logger,
	})
	if err != nil {
		logger.Error("failed to initialize ondee", "err", err)
		showFatalError(err, logPath)
		return err
	}

	auto := app.Autostart()
	var (
		eventsCh    <-chan struct{}
		unsubEvents func()
	)
	if !noTray && tray.Supported() {
		eventsCh, unsubEvents = app.SubscribeAdminEvents()
	}

	started := false
	var hooks *tray.Hooks
	hooks = &tray.Hooks{
		Version: version,
		OpenAdmin: func() {
			if err := openURL(ctx, app.AdminURL()); err != nil {
				logger.Warn("failed to open dashboard browser", "err", err)
			}
		},
		AutostartSupported: auto.Supported(),
		AutostartEnabled: func() bool {
			enabled, enabledErr := auto.Enabled()
			return enabledErr == nil && enabled
		},
		ToggleAutostart: app.SetAutostart,
		Events:          eventsCh,
		OnStart: func() error {
			if startErr := app.Start(ctx, false); startErr != nil {
				return startErr
			}
			started = true
			hooksURL := app.AdminURL()
			hooks.AdminURL = hooksURL
			if metaErr := instLock.WriteMetadata(hooksURL); metaErr != nil {
				logger.Warn("failed to update instance lock metadata", "err", metaErr)
			}
			logger.Info("ondee server started",
				"version", version,
				"admin_url", hooksURL,
				"tls_addr", app.TLSAddr(),
				"udp_addr", app.UDPAddr(),
				"fingerprint", app.Fingerprint(),
				"tray", !noTray && tray.Supported(),
			)
			if openBrowser {
				_ = openURL(ctx, hooksURL)
			}
			return nil
		},
		OnStop: func() {
			if unsubEvents != nil {
				unsubEvents()
			}
			logger.Info("shutting down ondee server")
			app.Close()
		},
	}

	if err := tray.Run(ctx, noTray, hooks); err != nil {
		logger.Error("ondee exited with error", "err", err)
		if !started {
			showFatalError(err, logPath)
		}
		return err
	}
	return nil
}

func setupLogger(cfgDir string, background bool) (logger *slog.Logger, logPath string, closeFn func()) {
	closeFn = func() {}
	var out io.Writer = os.Stderr

	rw, err := instance.NewRotatingFileWriter(cfgDir, instance.DefaultLogFileName, instance.DefaultMaxLogBytes)
	if err == nil {
		logPath = rw.Path()
		closeFn = func() { _ = rw.Close() }
		if background || !hasConsole() {
			out = rw
		} else {
			out = io.MultiWriter(os.Stderr, rw)
		}
	}

	logger = slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	return logger, logPath, closeFn
}

func handleAlreadyRunning(ctx context.Context, cfgDir string, background bool, logger *slog.Logger, logPath string) error {
	if background {
		logger.Info("ondee is already running; skipping duplicate background launch")
		return nil
	}

	adminURL := resolveExistingAdminURL(cfgDir)
	ready := instance.ProbeRunning(ctx, adminURL)
	if !ready {
		// Brief retry in case the primary instance is mid-startup.
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(250 * time.Millisecond):
		}
		adminURL = resolveExistingAdminURL(cfgDir)
		ready = instance.ProbeRunning(ctx, adminURL)
	}

	if ready {
		logger.Info("ondee is already running; opening existing dashboard", "url", adminURL)
		if err := openURL(ctx, adminURL); err != nil {
			logger.Warn("failed to open existing dashboard", "url", adminURL, "err", err)
		}
		return nil
	}

	err := fmt.Errorf("%w (lock held in %s, but %s is not responding)", instance.ErrAlreadyRunning, cfgDir, adminURL)
	logger.Error("duplicate instance check failed", "err", err)
	showFatalError(err, logPath)
	return err
}

func resolveExistingAdminURL(cfgDir string) string {
	if meta, err := instance.ReadMetadata(cfgDir); err == nil && strings.TrimSpace(meta.AdminURL) != "" {
		return meta.AdminURL
	}
	if cfg, err := config.Load(cfgDir); err == nil && strings.TrimSpace(cfg.AdminAddr) != "" {
		return "http://" + cfg.AdminAddr
	}
	return "http://" + config.DefaultAdminAddr
}

func configureRuntimeMemory() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(12 << 20)
	}
}

func openURL(ctx context.Context, url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.CommandContext(ctx, "/usr/bin/open", url).Start()
	case "windows":
		return exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return exec.CommandContext(ctx, "xdg-open", url).Start()
	}
}
