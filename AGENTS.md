# Repository Guidelines (`ondee`)

This file is the operating guide for coding agents working in `ondee`. Always read [docs/SPEC.md](docs/SPEC.md) and
[protocol/PROTOCOL.md](protocol/PROTOCOL.md) before making architectural changes.

## Hard Performance Invariants

Do **not** merge changes that violate these budgets without explicit user approval:

1. **Server (`server/`)**: `< 15 MB` RSS resident, `< 0.5%` active CPU, `0.0%` CPU when zero clients are connected.
   - Zero-poll when idle: stop all telemetry collectors when the last WebSocket client disconnects.
   - Page-aware polling: pause or slow down metric polling when connected clients are on non-metric pages (e.g.
     launcher) or asleep.
   - Diff-only push: never broadcast unchanged snapshots.
   - No per-tick subprocess spawning: do not call `exec.Command("nvidia-smi", ...)` every second; use a persistent
     stream or `nvml.dll`.
   - Zero bundled kernel drivers: never ship `WinRing0` or unsigned kernel drivers.
   - Zero-cost when disabled: unconfigured modules must not spawn goroutines or allocate resources.
   - Cache extracted app icons (`64x64` PNG) with content hashes; never re-extract or re-send unchanged icons.
2. **Admin UI (`server/web/`)**:
   - Strictly bound to `127.0.0.1` loopback (never exposed to LAN).
   - Decoupled from core server API so a future native desktop shell can replace/wrap it without touching core logic.
   - Zero-build vanilla HTML/CSS/JS embedded via `go:embed` (no `node_modules` / bundler).
3. **Android client (`android/`)**: `< 30 MB` PSS, `< 3%` CPU on ARMv7 Cortex-A35, release APK `< 500 KB`.
   - `minSdk = 26` (Android 8.0), `targetSdk = 35`.
   - Pure Android Framework `View`/`Canvas` in Kotlin. **Do not introduce WebView, Jetpack Compose, or heavy AndroidX
     libraries** without explicit approval.
   - No blur, drop-shadow, or expensive continuous animations.
   - Server-Driven UI over fixed native primitives defined in [protocol/PROTOCOL.md](protocol/PROTOCOL.md).

## Security Invariants

- Client traffic uses self-signed ECDSA P-256 TLS (HTTPS/WSS) with SHA-256 certificate pinning and per-device bearer tokens.
- Pairing uses UDP LAN discovery + a 6-digit confirmation code derived from the TLS certificate fingerprint, explicitly
  approved on the `127.0.0.1` admin UI (or manual IP entry for cross-subnet/Tailscale).
- Never commit generated certs, keys, tokens, or personal `config.yaml` files.

## Environment & Commands

- Default shell (Go only, fast): `devenv shell` (or `direnv` via `.envrc`).
- Android shell (JDK + Android SDK + `adb`): `devenv --profile android shell`.
- Stage new files with `git add -N` so `devenv` / `git-hooks` see them.
- Keep `server/` and `android/` buildable with standard `go` and `./gradlew` for non-Nix contributors.
- After completing each cohesive logical part, immediately run its targeted tests/checks and create a clean atomic
  commit (passing git-hooks).
- Never `git push` or create/push release tags unless explicitly requested by the user.

## Reference Device (LX04)

See [docs/LX04.md](docs/LX04.md). Never disable `com.gkid.gkidshow` on SP5.5 (it is the 3rd-party app launcher entry
point), `com.xiaomi.micolauncher`, or `MiVpmService`.
