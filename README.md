# ondee

English | [简体中文](README.zh-CN.md)

*An ultra-lightweight, native desk panel for idle Android 8.0+ phones, tablets, and smart displays.*

> **ondée** *(French)* — a brief, passing shower of clear rain that leaves the sky bright.

Turn any spare Android device (from a 4-inch, 1 GB RAM smart speaker to an old phone or tablet) into a crisp,
zero-WebView performance monitor and app launcher for your Windows and macOS computers — without sacrificing
responsiveness or host resources.

## Why ondee?

Most desk-panel tools run a heavy WebView frontend on the Android device and bundle dozens of always-on integrations
into a large desktop runtime. On constrained hardware (e.g. ARMv7 Cortex-A35 with 1 GB RAM), that causes 4–6 FPS frame
drops and 200+ MB memory usage.

`ondee` takes a different approach:

- **Zero WebView on Android**: pure Android Framework `View`/`Canvas` in Kotlin (`minSdk 26`, no Jetpack Compose, no
  heavy dependencies).
- **Extensible without bloat**: Android ships a tiny fixed set of optimized **native UI primitives** (Server-Driven UI).
  Adding new integrations (weather, AI quotas, Home Assistant, 3D printers) requires no APK update — just push JSON to
  the local Push API.
- **Zero-cost when idle**: the Go server stops polling completely when no client is connected, pauses metrics when
  you're viewing the launcher page, and pushes diffs only.
- **Camera-free, secure pairing**: self-signed ECDSA TLS with SHA-256 certificate pinning, per-device tokens, and UDP
  LAN discovery + 6-digit fingerprint-derived confirmation code (no camera, no QR scanning, no ADB needed).
- **Multi-host ready**: pair both Windows and macOS; tap the top bar pill to switch instantly, with optional
  auto-failover when one machine sleeps.

## Performance Budgets & Measured Results

These are hard invariants enforced across every release (measured on Xiaomi LX04 ARMv7 Cortex-A35 + macOS `CGO_ENABLED=0`
server):

| Component               | Budget                                             | Measured (Release v0.1.0)                                                                                |
| :---------------------- | :------------------------------------------------- | :------------------------------------------------------------------------------------------------------- |
| Desktop server (Go)     | `< 15 MB` RSS, `< 0.5%` active, `0.0%` idle        | `7.2 MB` idle / `9.5 MB` active (`phys_footprint`), `0.1%` active, `0.0%` idle & launcher-page           |
| Android client (Kotlin) | `< 30 MB` PSS, `< 3%` active, `< 0.5%` standby     | `28.3–29.1 MB` PSS, `1.27%` 1-core (`0.32%` total) active, `0.13%` standby, `7–11 ms` p50 / `13 ms` p90  |
| Android release APK     | `< 500 KB`                                         | `79.9 KB` (`81,774 B`, v2-signed, `0` WebViews)                                                          |

## Project Structure

```text
ondee/
├── devenv.yaml / devenv.nix / devenv/   # devenv 2.x environment (default: Go; -P android: SDK)
├── protocol/                            # Wire protocol, pairing, and native primitive spec
├── docs/                                # Product spec, architecture, and device notes (LX04)
├── server/                              # Go server (Windows + macOS, zero-build go:embed web UI)
├── android/                             # Kotlin + Gradle native Android client (pure Views)
└── scripts/                             # Helper scripts (LHM setup, LaunchAgent, LX04 debloat, Push API examples)
```

## Installation & Daily Usage

1. **Desktop Server** (download the archive for your OS from GitHub Releases):
   - **Windows (`amd64`)**: unzip `ondee-<version>-windows-amd64.zip` and double-click `ondee.exe`. It runs in the
     system tray with no console window; double-clicking again opens `http://127.0.0.1:9090` directly. Toggle
     **Launch at Login** from the tray or dashboard, and optionally run `scripts/windows/install-lhm-autostart.ps1`
     for CPU temperature readings.

   - **macOS (`arm64` / `amd64`)**: extract `ondee-<version>-darwin-*.tar.gz` (zero-CGO headless binary under `< 15 MB`
     RAM). Run `./ondee --open` for interactive use, or install the background `LaunchAgent`:

     ```bash
     ./ondee-launchagent.sh install ./ondee
     ./ondee-launchagent.sh status
     ```

2. **Android Client**: install `ondee-<version>-android.apk` on your Android 8.0+ device (or run `adb install -r` to
   upgrade in-place while preserving paired hosts and tokens).
3. **Pair**: open the app on Android to auto-discover hosts over UDP `9092` (or enter `<host-ip>:9091` manually), then
   verify the 6-digit code and click **Approve** on `http://127.0.0.1:9090`.

## Development Quick Start

### With `devenv` (Nix / direnv)

```bash
# Default lightweight shell (Go, golangci-lint, treefmt, git-hooks)
devenv shell

# Include Android SDK, JDK, and adb when working on android/
devenv --profile android shell

# Build host & Windows (no-console GUI) binaries
devenv tasks run server:build
devenv tasks run server:build:windows
```

### Without Nix

Standard toolchains work directly:

- **Server**: Go 1.26+ inside `server/` (`go test ./...`, `go build ./cmd/ondee`)
- **Android**: JDK 17 + Android SDK Platform 35 + Gradle inside `android/`

## Documentation

- [docs/SPEC.md](docs/SPEC.md) — Full product & architecture specification
- [protocol/PROTOCOL.md](protocol/PROTOCOL.md) — Wire protocol, pairing flow, and UI primitives
- [docs/LX04.md](docs/LX04.md) — Reference device notes (Xiaomi LX04 / MT8167)
- [docs/HANDOFF.md](docs/HANDOFF.md) — Phase-by-phase conversation handoff workflow

## Status

**`v0.6.0` ready (`versionCode=6` v2-signed Release APK `153.8 KB` / `157,498 B`; LX04 real-device PSS `~24.8 MB`, `WebViews: 0`).**

- **Card Ecosystem, 4-Card Weather & Visual Catalog**: reorganized 4-category Web Studio card catalog with miniature
  visual thumbnails and dynamic size badges; adds ambient-tinted **Now Playing (`media`)** (Windows WinRT SMTC + macOS
  `CGO_ENABLED=0` adapter with `96×96` art and per-page zero-poll), pure-local **Pomodoro (`pomodoro`)** with on-device
  duration picker, interactive Markdown checklist **Quick Note (`note`)** (`POST /api/v1/notes/toggle`), memory-safe
  **Photo Slideshow (`photo`)** (`<= 400px` JPEG, max 1 decoded `RGB_565` `Bitmap`), 4-mode **Weather** (Overview /
  Forecast / keyless AQI / pure-Canvas Sun & Moon), Fastfetch 12-field **Host**, and persistent **Notification Center
  (`notification_center`)** with `POST /api/notify` + top-bar unread pill.
- **Flexible Multi-Page Canvas, 15 Presets & 5-Page Web Console (`127.0.0.1:9090`)**: per-page custom canvas grids
  (`4..16 × 2..8`), explicit `action_grid` cols/rows, universal per-card & page-wide borderless surface mode, `h=1`
  single-row strips, tall/hero adaptive card typography, 15 categorized scene presets with semantic color-coded
  thumbnails, exact 1% Windows master volume (`DispCallFunc`), expanded Windows `Program Files`/Registry app scanning
  with automatic `.exe` icon extraction & monogram fallback.
- **Per-Page Zero-Poll, Multi-Style Standby & Night Schedule**: per-page `client.state` (`page_id`) keeps server CPU at
  `0.0%` on idle/non-metric pages; on-demand active-page materialization keeps LX04 strictly under `< 30 MB` PSS; plus
  3 pure-Canvas standby styles (`minimal`, `flip`, `info`), one-tap manual standby, and synced night `dim`/`sleep`
  schedules with `HostWakeService` auto-wake.

See [docs/SPEC.md](docs/SPEC.md), [protocol/PROTOCOL.md](protocol/PROTOCOL.md), and [docs/LX04.md](docs/LX04.md) for
architecture details and benchmark results.

## License

[MIT](LICENSE)
