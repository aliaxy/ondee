// Command ondee runs the ondee desk-panel desktop server.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"

	"github.com/aliaxy/ondee/server/internal/server"
	"github.com/aliaxy/ondee/server/internal/tray"
)

var version = "0.1.0-dev"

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
		showVersion bool
	)
	flag.StringVar(&configDir, "config-dir", "", "override configuration directory (defaults to OS user config dir)")
	flag.BoolVar(&noTray, "no-tray", false, "run in headless CLI mode without a system tray icon")
	flag.BoolVar(&openBrowser, "open", false, "open the loopback Admin UI in the default browser on startup")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.Parse()

	if showVersion {
		fmt.Printf("ondee %s (%s/%s, tray=%v)\n", version, runtime.GOOS, runtime.GOARCH, tray.Supported())
		return nil
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	app, err := server.New(server.Options{
		ConfigDir: configDir,
		Logger:    logger,
	})
	if err != nil {
		logger.Error("failed to initialize ondee", "err", err)
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	auto := app.Autostart()
	var hooks *tray.Hooks
	hooks = &tray.Hooks{
		OpenAdmin: func() {
			if err := openURL(ctx, app.AdminURL()); err != nil {
				logger.Warn("failed to open admin browser", "err", err)
			}
		},
		AutostartSupported: auto.Supported(),
		AutostartEnabled: func() bool {
			enabled, err := auto.Enabled()
			return err == nil && enabled
		},
		ToggleAutostart: auto.SetEnabled,
		OnStart: func() error {
			if err := app.Start(ctx, false); err != nil {
				return err
			}
			hooksURL := app.AdminURL()
			hooks.AdminURL = hooksURL
			logger.Info("ondee server started",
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
			logger.Info("shutting down ondee server")
			app.Close()
		},
	}

	if err := tray.Run(ctx, noTray, hooks); err != nil {
		logger.Error("ondee exited with error", "err", err)
		return err
	}
	return nil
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
