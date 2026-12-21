# ondee — Product & Architecture Specification (V1)

> Finalized through design interview on 2026-12-19. Keep this document in sync with implementation changes.

## 1. Vision & Scope

`ondee` is a general-purpose, ultra-lightweight, open-source desk panel for idle Android 8.0+ devices (phones, tablets,
and smart displays such as the Xiaomi XiaoAI Touch Screen Speaker LX04).

Primary V1 targets:

- **Host OS**: Windows (primary) and macOS (secondary), with clean `//go:build` boundaries ready for Linux later.
- **Client OS**: Android 8.0+ (`minSdk 26`, `targetSdk 35`), responsive across `800×480` 4" displays, phones, and
  tablets (landscape & portrait).
- **Reference low-end hardware**: Xiaomi LX04 (MT8167 quad-core Cortex-A35 @ 1.5 GHz, PowerVR GE8300, 1 GB RAM,
  `800×480` @ 240 dpi = `533×320 dp`, Android 8.1 / API 27).

## 2. Core Principles & Performance Budgets

- **Server (Go)**: `< 15 MB` RSS resident, `< 0.5%` active CPU, `0.0%` idle CPU (no connected clients).
- **Android (Kotlin)**: `< 30 MB` PSS resident, `< 3%` CPU on Cortex-A35, release APK `< 500 KB`, smooth native
  rendering (no WebView, no Compose, no blur/shadow effects).
- **Extensible without bloat**:
  - Server modules are zero-cost when disabled.
  - Third-party / niche integrations (AI quotas, weather, Home Assistant, 3D printers, custom scripts) stay outside the
    core binary and push JSON to `POST /api/push/{id}` on `127.0.0.1`.
  - Android renders a fixed set of optimized native UI primitives (Server-Driven UI), so new cards require no APK update.
- **Zero bundled kernel drivers**: never bundle `WinRing0` or unsigned drivers.
- **Clean uninstall**: Windows/macOS uninstall removes only the binary, config directory, and optional autostart entry.

## 3. V1 Functional Requirements

### 3.1 Composable Home Dashboard (`4×2` Bento)

- **Default landing page (`home.enabled`, default `true`)**: a safe `4×2` Bento grid (`517×258 dp` usable area on LX04,
  ~`125×125 dp` per cell) where users freely add, drag-reposition, and resize non-overlapping cards (`1×1`, `2×1`,
  `1×2`, `2×2`, `4×1`).
- **Composable card pool**:
  - **Clock (`clock`)**: local zero-traffic Android clock with large time (`HH:MM`, optional seconds) and date/weekday.
  - **4-in-1 PC Stats (`stats_quad`)**: compact 2×2 hardware overview (default `CPU / GPU / RAM / NET`) with threshold
    coloring.
  - **System Volume (`volume`)**: live host master volume percentage bar + `−` / `Mute` / `+` touch buttons (no
    horizontal slider gesture to avoid fighting page swipes), backed by in-process CoreAudio.
  - **Host Info (`host`)**: hostname, OS badge, uptime, and battery/status summary.
  - **Quick Actions (`actions`)**: 1–4 touch buttons referencing saved launcher `action_id`s or built-in `sys:<target>`
    system controls.
  - **Hardware Metric (`metric`)**: embeds any `CPU`, `GPU`, `RAM`, `NET`, `DISK`, `BATTERY`, or `UPTIME` card using
    `sparkline`, `ring`, `metric`, or `stat_pair` styling.
- **Default `4×2` preset**: top-left `2×1` Clock, bottom-left `2×1` 4-in-1 PC Stats, top-right `2×1` System Volume,
  bottom-right `2×1` Quick Actions (`Lock`, `Display Off`, `Screenshot`, `Play/Pause`).

### 3.2 Performance Monitor (Multi-Page Templates)

- **Configurable multi-page monitor**: users configure 1–6 monitor pages in the local Web Console, picking a
  pixel-budgeted safe layout template per page (`grid_2x2`, `grid_3x2`, `hero_left_2`, `hero_left_3`, `wide_2x1`) so
  small `533×320 dp` displays never clip or overflow.
- **Unified 6-hardware metric pool** (`CPU`, `GPU`, `RAM`, `NET`, `DISK`, `BATTERY` + blank):
  - Per-card configurable sub-fields (e.g. CPU temp/clock/power/fan, GPU temp/VRAM/power/clock/fan, RAM
    used/free/percent, DISK space/R·W, BATTERY status), visual style (`sparkline` / `ring` / `metric` / `stat_pair`),
    unit preference (`GB` vs `%`, `MB/s` vs `Mbps`), and custom accent color.
  - **Network**: live upload (`↑`, top) / download (`↓`, bottom) speed with auto-scaled units + optional dual sparkline.
- **UX quality bar (exceeding PhoneBox on small screens)**:
  - High-contrast dark theme readable from arm's length.
  - Threshold color states: `ok` → `warn` → `crit`.
  - Zero-allocation Canvas area sparklines, 270° circular ring gauges, and crisp progress bars without frame drops.

### 3.3 App & System Action Launcher

- Grid of large touch-friendly buttons with configurable grid size (`3×2`, `4×2`, `3×3`, `4×3`, `5×2`, synced from the
  Web Console WYSIWYG grid canvas with automatic icon/font scaling and auto-pagination).
- Supports five action kinds configured locally: installed **apps** (automatic `64×64` PNG icon extraction & caching
  with smart focus-or-launch), **URLs** (`http`/`https`), **folders**, detached local **commands**, and built-in
  **system controls** (`kind: "system"`: `lock_screen`, `display_off`, `mute_toggle`, `volume_up`, `volume_down`,
  `media_play_pause`, `screenshot`). LAN panels can only invoke pre-saved `action_id`s or `sys:<target>` items
  explicitly configured on an enabled Home page.
- Instant tactile & visual feedback (press highlight/scale + short haptic vibration if supported) and brief
  success/error toast.

### 3.4 Standby Clock & Power Behavior

- **Online**: keep screen awake (`FLAG_KEEP_SCREEN_ON`).
- **All paired hosts offline**: after ~5 seconds, switch to a dim, minimal full-screen clock + offline indicator.
- **Auto-sleep & always-on clock toggle**: after **10 minutes** of all-hosts-offline inactivity, release wake lock / allow
  system screen sleep unless the user enables the **"Always-on standby clock"** toggle in the host switcher overlay
  (which keeps the dim standby clock on continuously).
- **Auto-wake**: while in auto-sleep, a silent `specialUse` foreground service (`HostWakeService`) probes paired hosts
  every 15 seconds via UDP `9092` + TCP connect; when any paired host returns online, it pulses a bounded 3-second
  WakeLock, wakes the screen, and reconnects automatically.
- **Autostart**: launch panel on `BOOT_COMPLETED` (on LX04, keep `MicoLauncher` and `MiVpmService` untouched so voice
  wake continues working).

### 3.5 Multi-Host Switching

- Top status bar shows current time and a tappable host pill (e.g. `ALIAXY-WIN10 ●`).
- Tapping the pill opens a lightweight overlay listing all paired hosts with live online/offline dots for instant manual
  switching.
- **Auto-failover**: if the active host stays offline for **> 15 seconds** and another paired host is online,
  automatically switch to it.

## 4. Server Architecture (`server/`)

### 4.1 Language, Runtime & UI

- Single-binary **Go** (`module github.com/aliaxy/ondee/server`), cross-compiled from macOS/Linux to Windows `amd64`.
- **System tray, single-instance & runtime logging**:
  - Minimal tray menu: version/status, open local dashboard, bidirectional `Launch at Login` checkbox (event-driven,
    zero polling), quit.
  - On Windows, release/default binaries are built with `-H=windowsgui` (`CGO_ENABLED=0`, `fyne.io/systray` with a
    programmatic `32×32` `.ico` icon) so double-clicking and autostart open no console window; logs rotate inside
    `<config-dir>/ondee.log` (`1 MiB` max + 1 backup) and fatal startup errors show a native `MessageBoxW` dialog.
  - On macOS, default builds remain `CGO_ENABLED=0` headless (keeping `< 15 MB` RAM; native `NSStatusBar` stays
    opt-in via `//go:build darwin && cgo`, which adds ~9–13 MB AppKit footprint) and ship with
    `scripts/macos/ondee-launchagent.sh` for `launchctl` lifecycle management.
  - Per-config-dir OS file lock (`ondee.lock`): interactive re-launches probe the live loopback dashboard, open it in
    the default browser, and exit `0`; background autostart launches (`--background`) exit quietly when already running.
- **Embedded Web Console (`server/web/`, zero-build vanilla HTML/CSS/ES modules via `go:embed`)**:
  - Bound strictly to `127.0.0.1` (default port `9090`, configurable).
  - Decoupled HTTP JSON API (`/api/console/*` with `/api/admin/*` aliases + SSE `/api/console/events` & on-demand
    `/api/console/preview`) so a future native desktop shell can replace the web UI without changing core logic.
  - 6-page sidebar navigation (**Overview**, **Home**, **Monitor**, **Launcher**, **Devices**,
    **Settings & Diagnostics**), bilingual `zh`/`en` toggle, and `dark`/`light`/`system` themes.
  - Features: interactive LX04 `533×320` live preview (WYSIWYG `4×2` Home Bento drag-and-drop & span editor, Monitor
    click-slot inspector & drag-swap, Save & Push + Revert), on-demand telemetry & audio preview SSE (stops polling
    when tab is hidden/closed to preserve `0.0%` idle CPU), scanned apps + custom URL/folder/command/system launcher
    actions with one-click test-run, 6-digit pairing approvals + live device page status, active sensor source
    diagnostics, Windows `lhm_url` config, and bounded `ondee.log` tail viewer.
- **Configuration & runtime state** (`os.UserConfigDir()/ondee`, overrideable via `--config-dir` / `ONDEE_CONFIG_DIR`):
  - `config.yaml`: human-editable configuration with event-driven `fsnotify` hot reload (updates connected clients over
    WebSocket within ~1s).
  - `state.json` (`0600`): machine-managed `host_id` and paired devices (storing SHA-256 hashes of bearer tokens),
    separated from `config.yaml` along with `tls/` and `cache/icons/`.

### 4.2 Performance Optimizations

1. **Zero-poll when idle**: stop all collectors when WebSocket client count drops to 0.
2. **Page-aware polling**: client reports its active page/visibility (`home`, `metrics`, `launcher`, `clock`, `asleep`);
   telemetry collectors run only when a client views `metrics`, preview SSE is open, or a client views `home` with at
   least one telemetry/host card; host audio sampling runs only when a client views `home` with a `volume` card (or
   preview SSE is open). A Home page with only `clock` + `actions` stays at `0.0%` CPU.
3. **Diff-only push**: only emit frames when rounded values or layout change.
4. **No per-tick subprocesses**: stream GPU stats or call `nvml.dll` directly instead of `exec`'ing `nvidia-smi` every second.

### 4.3 Platform Adapters (`//go:build`)

- **Windows (`windows`, pure Go `CGO_ENABLED=0`)**:
  - CPU load / RAM / Network: pure Win32 APIs (`GetSystemTimes`, `GlobalMemoryStatusEx`, IP Helper `GetIfTable2`
    filtering loopback, tunnel, filter miniports, and virtual adapters).
  - GPU load / temp / VRAM / clock / power / fan: priority fallback `nvml.dll` → LibreHardwareMonitor local HTTP (shared
    single fetch per tick) → lazy Windows native `PDH` (`PdhAddEnglishCounterW`) + `D3DKMT` (`gdi32.dll`).
  - CPU temp / clock / power / fan: priority fallback **LibreHardwareMonitor** local HTTP (PawnIO-signed build; optional
    loopback-only `windows.lhm_url` in `config.yaml`, default `http://127.0.0.1:8085/data.json`, exponential backoff when
    absent, helper scripts in `scripts/windows/`) → **MSI Afterburner** shared memory (`MAHMSharedMemory`) → **HWiNFO**
    shared memory (`Global\HWiNFO_SENS_SM2`) → omit (`null`).
  - Disk & Battery: `GetDiskFreeSpaceExW` (30s cached system drive space), lazy PDH `\PhysicalDisk(_Total)` read/write
    rates, and `GetSystemPowerStatus` (omitted on desktops without a battery).
  - Launcher, icons & autostart: scan Start Menu via `KnownFolderPath` (`FOLDERID_CommonPrograms` / `FOLDERID_Programs`)
    with a pure-Go MS-SHLLINK `.lnk` parser, extract icons via `PrivateExtractIconsW` / `ExtractIconExW` /
    `SHGetFileInfoW` scaled to `64×64` PNG in `IconCache`, focus existing window via `EnumWindows` (filtering
    `DWMWA_CLOAKED` virtual-desktop/background windows and prioritizing unowned main windows) +
    `QueryFullProcessImageName` + hardened foreground activation (`AttachThreadInput` + `SetForegroundWindow` +
    `SwitchToThisWindow` fallback) or spawn via `ShellExecuteW`, login autostart via
    `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (`--background`).
  - System volume & controls (`CGO_ENABLED=0`, `-H=windowsgui`, zero console flash): in-process COM CoreAudio WASAPI
    (`IMMDeviceEnumerator` / `IAudioEndpointVolume`) for master volume/mute, `LockWorkStation`, `PostMessageW`
    `SC_MONITORPOWER` display sleep, and `SendInput` (`VK_MEDIA_PLAY_PAUSE`, `Win+Shift+S`).
- **macOS (`darwin`, zero `sudo`, zero `CGO_ENABLED=0` subprocess polling)**:
  - CPU load / RAM / Network: in-process `purego` bindings to Mach `host_statistics` / `host_statistics64` + BSD
    `sysctl` (`hw.memsize`, `NET_RT_IFLIST2` physical NIC counters).
  - GPU load & memory: in-process `purego` IOKit single-key `PerformanceStatistics` lookup on `IOAccelerator` (Apple
    Silicon); temperature omitted (`null`) unless readable without `sudo`.
  - Disk & Battery: `unix.Statfs("/")` (30s cached), `purego` IOKit `IOBlockStorageDriver` `Statistics` (`Bytes (Read)` /
    `Bytes (Write)`), and `AppleSmartBattery` (omitted on desktop Macs).
  - Launcher, icons & autostart: scan `/Applications`, `/System/Applications`, and `~/Applications` (depth 0 and
    1-level subdirectories such as `Utilities`, never descending into `.app` internals); on cache miss only,
    batch uncached `.app` bundles into a single JXA (`osascript -l JavaScript`) invocation using
    `NSWorkspace.sharedWorkspace.iconForFile` to render `64×64` PNGs (handling both `.icns` and `Assets.car`-backed
    system apps such as `Books.app`, with `sips` fallback for standalone icon files) cached by bundle mtime and content
    hash; focus/launch via `/usr/bin/open -a` with `proc_pidpath` running detection; login autostart via
    `~/Library/LaunchAgents/dev.ondee.server.plist` (`--background` + `launchctl enable/disable`, plus
    `scripts/macos/ondee-launchagent.sh`).
  - System volume & controls (`CGO_ENABLED=0`, zero per-tick subprocesses): in-process `purego` CoreAudio
    (`AudioObjectGetPropertyData`/`AudioObjectSetPropertyData` for master volume & mute), `login.framework`
    `SACLockScreenImmediate`, IOKit `IODisplayWrangler` `IORequestIdle` display sleep, IOKit `IOHIDPostEvent`
    `NX_KEYTYPE_PLAY`, and on-demand `/usr/bin/open -b com.apple.screenshot.launcher` for screenshots.
- **Linux (`linux`)**: stubbed for post-V1 using the same interface.

### 4.4 Security & Pairing

- Admin HTTP listener: `127.0.0.1:9090` (loopback only).
- Client TLS listener: `0.0.0.0:9091` (HTTPS + WSS), using auto-generated self-signed ECDSA P-256 certificate persisted
  in the user config dir.
- UDP LAN discovery beacon: periodic/on-demand discovery packet on port `9092` advertising host ID, display name, OS,
  TLS port, and certificate SHA-256 fingerprint.
- **Pairing flow**: see [protocol/PROTOCOL.md](../protocol/PROTOCOL.md).

## 5. Android Client Architecture (`android/`)

- Standard **Gradle + Kotlin** project, `minSdk = 26`, `targetSdk = 35`.
- Pure Android Framework `View`/`Canvas` (no WebView, no Jetpack Compose, minimal dependencies).
- Responsive `dp` breakpoints:
  - Compact landscape (`< 600 dp` width, e.g. LX04 `533×320 dp`): `2×2` metrics, `4×2` launcher.
  - Medium (`600–840 dp`): `2×2` or `3×2` metrics, `5×2` launcher.
  - Large (`> 840 dp` tablets): `4×2` metrics, `6×3` launcher.
  - Portrait: adaptive vertical stacking.
- Native primitive renderer: `metric`, `ring`, `sparkline`, `stat_pair`, `stats_quad`, `host`, `volume`,
  `action_grid`, `text`, `empty`, `clock` (post-v0.3: `media`).
- Persistent local store (`SharedPreferences` / JSON file) for paired hosts (host ID, name, last IPs, port, SHA-256
  fingerprint, bearer token) + cached `64×64` icons on internal storage.

## 6. Implementation Status & Roadmap

1. **Phase 1 — Server Core & macOS Adapter** *(Done)*: config, TLS cert gen, UDP discovery, pairing, WebSocket hub
   (diff + page-aware), Push API, macOS collector & launcher (batched `NSWorkspace` icon extraction), embedded web admin
   UI, tray icon, unit tests.
2. **Phase 2 — Windows Adapter & Scripts** *(Done)*: Win32 CPU/RAM/net, GPU fallback chain, LHM/Afterburner/HWiNFO CPU
   temp, Start Menu scanner, icon extraction, smart window focus, cross-compile verification, LHM (PawnIO) autostart
   script.
3. **Phase 3 — Android Client** *(Done)*: Gradle + Kotlin scaffold, TLS pinning + WSS client, UDP discovery + 6-digit
   pairing UI, multi-host switcher + 15s failover, responsive native primitive renderer, launcher page + icon cache,
   standby clock + sleep/wake (`HostWakeService` + always-on clock toggle), `BOOT_COMPLETED` receiver.
4. **Phase 4 — On-Device Verification & Cleanup** *(Verified on LX04)*: signed Release APK (`79.9 KB`) verified on LX04
   against both Windows and macOS hosts within all RAM/CPU/FPS budgets and XiaoAI voice coexistence; see
   [docs/LX04.md](LX04.md) for measured numbers.
5. **V1.1 — Desktop Experience, Launcher Hardening & CI/Release** *(Done)*: Windows `-H=windowsgui` builds,
   cross-platform single-instance lock & bounded `ondee.log`, bidirectional tray autostart sync, Windows
   `DWMWA_CLOAKED` + foreground activation hardening, macOS 1-level `Utilities` scan & `ondee-launchagent.sh`, GitHub
   Actions CI/Release workflows (desktop artifacts), and local signed APK upload helper (`scripts/release-upload-apk.sh`).
6. **v0.2.0 — Rich Telemetry, Multi-Page Templates & Web Console Redesign** *(Released)*: network `↑`/`↓` ordering fix,
   zero-driver multi-disk volume scanning & I/O, Swap, Uptime, zero-poll TCP Ping (inline on `NET`), laptop battery,
   Windows NVML/LHM/HWiNFO clock/power/fan sensors + diagnostics, custom launcher actions
   (`app`/`url`/`folder`/`command`), 60-sample ring buffer + native Canvas `sparkline` & `ring` gauges, per-card
   sub-fields/units/colors, 5 safe monitor templates, WYSIWYG drag-and-drop frosted-glass launcher grid (`3×2`–`5×2`),
   and redesigned 5-page bilingual/multi-theme Web Console with on-demand LX04 live preview (`87.2 KB` signed Release
   APK).
7. **v0.3.0 — Composable Home Page, System Volume & Quick Controls** *(Released)*: a customizable PhoneBox-style
   **Home** dashboard on a safe `4×2` Bento grid (local zero-traffic **Clock card**, **4-in-1 PC Stats**, **Host Info**,
   lightweight CoreAudio **System Volume** card with `−`/`Mute`/`+` controls, **Quick Actions** & built-in
   `kind: "system"` controls including lock, display off, mute, volume ±, play/pause, and screenshot, plus embedded
   hardware metric cards), all configurable via a dedicated WYSIWYG `Home` editor in the Web Console (`97.6 KB`
   v2-signed Release APK, `versionCode=3`).
8. **v0.4.0 — Monitor Visual Overhaul, Ecosystem Widgets & Multi-Style Standby** *(Planned)*:
   - **Monitor & Visual Density Upgrade**: CPU/GPU hardware model names, right-aligned temp/power pill badges, subtle
     3-line horizontal sparkline gridlines, consistent semantic accent palette (CPU mint, GPU lime, RAM lavender, Disk
     slate, NET amber/sky), a new composite **Storage & Memory (`storage_ram`)** card combining Uptime + RAM bar + VRAM
     bar + split multi-disk bars (`C:`/`D:`), and `Ping + packet loss %` in the `NET` header.
   - **Ecosystem & Home Widget Library**: optional zero-cost-when-disabled built-in **Weather** source (keyless
     Open-Meteo, shared by Home and Standby), borderless **Clock + Weather Hero** card (light typography, dimmed colon,
     superscript seconds, hi/lo & feels-like temp), local zero-traffic **Pomodoro / Timer** card on Android, Home
     **Push slot (`type: "push"`)** binding external `/api/push/{id}` payloads directly onto the `4×2` Bento grid, plus
     a Web Console Push widgets manager and lightweight example scripts (AI quota / Home Assistant).
   - **Standby Clock & Always-On Desk Experience**: 3 native pure-Canvas fullscreen standby styles (Minimal Digital,
     Retro Flip Clock, Info + Weather), one-tap manual standby entry from the panel bottom chrome (reporting
     `page: "clock"` so server polling drops to `0.0%`), and scheduled night-dimming / auto-sleep windows.
9. **v0.5.0 / Backlog**: multi-page Bento canvases, native `media` now-playing card (Windows SMTC / macOS MediaRemote
   - optional `96×96` hashed album art + synced lyrics), `hotkey` macro actions, custom launcher icon uploads,
   unprivileged native ICMP Ping (`IcmpSendEcho` on Windows / `udp4` DGRAM ICMP on macOS), Linux server adapter, and
   extra panel color themes.
