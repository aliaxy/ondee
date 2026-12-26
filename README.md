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

1. **Desktop Server** (download the installer or portable archive for your OS from GitHub Releases):
   - **Windows (`amd64`)**: run `ondee-<version>-windows-amd64-setup.exe` (modern per-user installer, no UAC prompt) or
     unzip portable `ondee-<version>-windows-amd64.zip` and double-click `ondee.exe`. It runs silently in the system
     tray with no console window; double-clicking again opens `http://127.0.0.1:9090`. Toggle **Launch at Login** from
     Settings, and optionally run `scripts/windows/install-lhm-autostart.ps1` for CPU temperature readings.

   - **macOS (`arm64` / `amd64`)**: open `ondee-<version>-darwin-<arch>.dmg` and drag `ondee.app` to `Applications`
     (`LSUIElement=true` background app, zero-CGO `< 15 MB` RAM; if Gatekeeper prompts on first launch, run
     `xattr -dr com.apple.quarantine /Applications/ondee.app`). Or extract `.tar.gz` and manage via `LaunchAgent`:

     ```bash
     ./ondee-launchagent.sh install ./ondee.app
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

**`v0.7.0` ready (`versionCode=7` v2-signed Release APK `180.6 KB` / `184,926 B` < `500 KB` budget; `WebViews: 0`, `0` Detekt & `golangci-lint` issues).**

- **"Ondée · Liquid Glass" Dual-Platform Theme & Optical Card System**: 6 French sky-and-rain presets (**Lueur**,
  **Aube**, **Bruine**, **Crépuscule**, **Heure Bleue**, **Serein**) featuring Apple-style floating Liquid Glass on the
  Web Console (glass selects, full-width Apple Shortcuts Bento Gallery with tactile OS-aware keycaps, and 1:1 SF Pro
  Studio live preview), plus zero-blur vector optical glass across all 12 Android/LX04 card families—including the
  4-card Apple Weather suite, left status-bar host battery pill (with 60s zero-poll refresh), light-theme contrast
  adaptation, subtly tinted pure-black standby clock numerals, and local Night Schedule theme switching.
- **Hotkey Macros, Synced Lyrics & Portable Bundles**: native 1–5 step `hotkey` macros (Win32 `SendInput` + macOS
  `CGO_ENABLED=0` CoreGraphics with interactive Web recorder and Accessibility diagnostics), keyless LRCLIB synced
  lyrics inside `media` cards (bounded disk cache + discrete Android line sync), sanitized single-page & full-backup
  JSON import/export with cross-OS warnings and automatic `.bak` backups, plus on-demand GitHub Releases / APK version
  checks and double-click macOS `ondee.app` packaging.
- **Rich Native Card Ecosystem & Per-Page Zero-Poll**: flexible `4..16 × 2..8` multi-page canvas, 15 scene presets,
  ambient-tinted `media`, pure-local `pomodoro`, interactive checklist `note`, `RGB_565` `photo`, 4-mode `weather`,
  12-field Fastfetch `host`, persistent `notification_center` (`POST /api/notify`), exact 1% Windows volume, 3
  pure-Canvas standby styles, and strict `0.0%` idle CPU.

See [docs/SPEC.md](docs/SPEC.md), [protocol/PROTOCOL.md](protocol/PROTOCOL.md), and [docs/LX04.md](docs/LX04.md) for
architecture details and benchmark results.

## License

[MIT](LICENSE)
