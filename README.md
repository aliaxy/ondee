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

## Performance Budgets

These are hard invariants enforced across every release:

| Component               | Resident Memory | Active CPU          | Idle CPU               |
| :---------------------- | :-------------- | :------------------ | :--------------------- |
| Desktop server (Go)     | `< 15 MB` RSS   | `< 0.5%`            | `0.0%` (no clients)    |
| Android client (Kotlin) | `< 30 MB` PSS   | `< 3%` (Cortex-A35) | `< 0.5%` (clock/sleep) |
| Android release APK     | `< 500 KB`      | —                   | —                      |

## Project Structure

```text
ondee/
├── devenv.yaml / devenv.nix / devenv/   # devenv 2.x environment (default: Go; -P android: SDK)
├── protocol/                            # Wire protocol, pairing, and native primitive spec
├── docs/                                # Product spec, architecture, and device notes (LX04)
├── server/                              # Go server (Windows + macOS, zero-build go:embed web UI)
├── android/                             # Kotlin + Gradle native Android client (pure Views)
└── scripts/                             # Helper scripts (cross-compile, LHM setup, LX04 debloat)
```

## Development Quick Start

### With `devenv` (Nix / direnv)

```bash
# Default lightweight shell (Go, golangci-lint, treefmt, git-hooks)
devenv shell

# Include Android SDK, JDK, and adb when working on android/
devenv --profile android shell

# Build host & Windows binaries
devenv tasks run server:build
devenv tasks run server:build:windows
```

### Without Nix

Standard toolchains work directly:

- **Server**: Go 1.24+ inside `server/` (`go test ./...`, `go build ./cmd/ondee`)
- **Android**: JDK 17 + Android SDK Platform 35 + Gradle inside `android/`

## Documentation

- [docs/SPEC.md](docs/SPEC.md) — Full product & architecture specification
- [protocol/PROTOCOL.md](protocol/PROTOCOL.md) — Wire protocol, pairing flow, and UI primitives
- [docs/LX04.md](docs/LX04.md) — Reference device notes (Xiaomi LX04 / MT8167)
- [docs/HANDOFF.md](docs/HANDOFF.md) — Phase-by-phase conversation handoff workflow

## Status

Pre-implementation scaffold. Specification and development environment are finalized; see
[docs/SPEC.md](docs/SPEC.md) for the implementation roadmap.

## License

[MIT](LICENSE)
