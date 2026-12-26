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
  - **Clock (`clock`)**: local zero-traffic Android clock with light large time (`HH:MM`, dimmed colon, optional
    superscript seconds), date/weekday, optional `borderless` Hero mode, and optional shared weather summary (`h == 1`
    compact icon + temp, `h >= 2` full summary with hi/lo & feels-like).
  - **Weather (`weather`)**: standalone current weather card (`1×1` compact or `2×1` detailed) backed by optional
    zero-cost-when-disabled Open-Meteo weather (keyless; city search or manual coordinates; 0 goroutines when disabled).
  - **Push Slot (`push`)**: binds a specific `/api/push/{id}` widget directly onto the `4×2` Home grid (deduplicated
    from trailing Push pages; displays a quiet waiting placeholder when idle).
  - **4-in-1 PC Stats (`stats_quad`)**: compact 2×2 hardware overview (default `CPU / GPU / RAM / NET`) with threshold
    coloring.
  - **System Volume (`volume`)**: live host master volume percentage bar + `−` / `Mute` / `+` touch buttons (no
    horizontal slider gesture to avoid fighting page swipes), backed by in-process CoreAudio.
  - **Host Info (`host`)**: hostname, OS badge, uptime, and battery/status summary.
  - **Quick Actions (`actions`)**: 1–4 touch buttons referencing saved launcher `action_id`s or built-in `sys:<target>`
    system controls.
  - **Hardware Metric (`metric`)**: embeds any `CPU`, `GPU`, `RAM`, `STORAGE_RAM`, `NET`, `DISK`, `BATTERY`, or
    `UPTIME` card using `sparkline`, `ring`, `metric`, `stat_pair`, or composite `storage_ram` styling.
- **Default `4×2` preset**: top-left `2×1` Clock, bottom-left `2×1` 4-in-1 PC Stats, top-right `2×1` System Volume,
  bottom-right `2×1` Quick Actions (`Lock`, `Display Off`, `Screenshot`, `Play/Pause`).

### 3.2 Performance Monitor (Multi-Page Templates)

- **Configurable multi-page monitor**: users configure 1–6 monitor pages in the local Web Console, picking a
  pixel-budgeted safe layout template per page (`grid_2x2`, `grid_3x2`, `hero_left_2`, `hero_left_3`, `wide_2x1`) so
  small `533×320 dp` displays never clip or overflow.
- **Unified hardware metric pool** (`CPU`, `GPU`, `RAM`, `STORAGE_RAM`, `NET`, `DISK`, `BATTERY` + blank):
  - **Visual density upgrade**: CPU/GPU cards display cached hardware model names (`meta`) top-right and temp/power
    pill badges (`badge`, e.g. `69°C · 14W`); all sparklines draw 3 subtle horizontal reference gridlines (`25% / 50% /
    75%`); semantic default accents distinguish metrics (CPU mint `#34D399`, GPU lime `#A3E635`, RAM/`storage_ram`
    lavender `#A78BFA`, Disk slate `#94A3B8`, NET `↑` sky `#38BDF8` + `↓` amber `#F59E0B`), with `warn`/`crit` threshold
    coloring applied strictly to the primary value and progress bar.
  - **Composite Storage & Memory (`storage_ram`)**: combines uptime (top-right) + RAM bar (`#A78BFA`) + conditional
    VRAM bar (`#A3E635`) + up to 3 side-by-side disk bars (`#94A3B8`, system drive first then total capacity descending);
    used as the default Monitor slot 2 for new installs while preserving existing user configs.
  - Per-card configurable sub-fields (e.g. CPU temp/clock/power/fan, GPU temp/VRAM/power/clock/fan, RAM
    used/free/percent, DISK space/R·W, BATTERY status), visual style (`sparkline` / `ring` / `metric` / `stat_pair`),
    unit preference (`GB` vs `%`, `MB/s` vs `Mbps`), and custom accent color.
  - **Network**: live upload (`↑`, `#38BDF8`) / download (`↓`, `#F59E0B`) speed with auto-scaled units, `Ping XXms · X%`
    rolling packet loss in header, and optional dual sparkline.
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

### 3.4 Standby Clock, Manual Standby & Night Schedule

- **3 pure-Canvas fullscreen standby styles**:
  - `minimal` (large light digital time + date),
  - `flip` (retro split-flap tiles with hinge line, redrawing only on digit change — zero continuous animation),
  - `info` (time + date + per-`host_id` cached weather via pure-Canvas `WeatherIconDrawable`, hidden automatically when
    older than 3 hours + optional status).
  - Long-pressing standby (or tapping the subtle style pill) cycles styles and saves a per-`host_id` local override that
    takes precedence over `layout.standby.style`.
- **Online one-tap manual standby**: a subtle icon in the panel bottom chrome enters standby immediately even while a
  host is online, reporting `client.state: "clock"` so server telemetry polling drops to `0.0%` CPU; tapping the screen
  returns to the active panel.
- **Night schedule (`dim` / `sleep`)**: synced per `host_id` via `layout.standby.night` (`HH:MM` evaluated in the panel's
  local timezone, `start != end`, brightness integer `1–100`):
  - Priority order: `night sleep` (unless 3-minute tap-to-wake override is active) > `night dim` (keeps current screen,
    sets `screenBrightness = brightness / 100f`) > `manualStandby` > offline 5s standby / 10m auto-sleep.
  - During `night sleep`, `keepClockAlwaysOn` yields and `HostWakeService` suppresses host wakeups; at night-window end,
    `HostWakeService`'s existing 15-second loop wakes the screen automatically (within ~15s, no `AlarmManager`) if any
    host is online or `keepClockAlwaysOn` is enabled.
- **Auto-sleep & auto-wake**: outside night windows, when all paired hosts stay offline for **10 minutes**, release
  wake lock unless **"Always-on standby clock"** is enabled; `HostWakeService` probes paired hosts every 15 seconds via
  UDP `9092` + TCP connect and pulses a bounded 3-second WakeLock on recovery.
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
  - 5-page sidebar navigation (**Overview**, **Panel Canvas**, **Actions & Push** with top tabs, **Devices**,
    **Settings & Diagnostics**), bilingual `zh`/`en` toggle, and `dark`/`light`/`system` themes.
  - Features: unified `12×4` multi-page WYSIWYG canvas editor with categorized card catalog, one-click page presets
    (Blank, Home Dashboard, `2×2`/`3×2` Monitor, App Launcher, Minimal Clock), simulated device-size switcher
    (LX04 4" / Phone / Portrait / Tablet), drag-move & hard-clamped edge/corner drag-resize with max-expandable
    footprint highlight, inline **"+ Scan / New App"** modal inside the card inspector, `action_grid` density selector
    (`auto`/`comfortable`/`compact`) + one-click overflow split to next canvas page, live SSE Push widgets manager,
    optional Weather & Standby/Night Schedule settings, on-demand preview SSE (stops polling when hidden/closed),
    6-digit pairing approvals + live device active page display, active sensor diagnostics, and bounded `ondee.log`
    tail viewer.
- **Configuration & runtime state** (`os.UserConfigDir()/ondee`, overrideable via `--config-dir` / `ONDEE_CONFIG_DIR`):
  - `config.yaml`: human-editable configuration with event-driven `fsnotify` hot reload (updates connected clients over
    WebSocket within ~1s).
  - `state.json` (`0600`): machine-managed `host_id` and paired devices (storing SHA-256 hashes of bearer tokens),
    separated from `config.yaml` along with `tls/` and `cache/icons/`.

### 4.2 Performance Optimizations

1. **Zero-poll when idle**: stop all collectors when WebSocket client count drops to 0.
2. **Per-page zero-poll**: client reports its active page and canvas `page_id` (`canvas` + `page_id`, or legacy `home`,
   `metrics`, `launcher`, `clock`, `asleep`); telemetry collectors and host audio sampling run only when preview SSE is
   open or a client is actively viewing a page that contains hardware telemetry (`metric`, `stats_quad`, `host`) or
   `volume` cards. Viewing a pure clock, launcher, or trailing Push canvas page stays at `0.0%` CPU.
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
- Native primitive renderer: `metric`, `ring`, `sparkline`, `stat_pair`, `storage_ram`, `stats_quad`, `host`, `volume`,
  `action_grid`, `action_tile`, `weather`, `text`, `empty`, `clock` (post-v0.5: `pomodoro`, `media`).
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
8. **v0.4.0 — Monitor Visual Overhaul, Ecosystem Widgets & Multi-Style Standby** *(Released)*:
   - **Monitor & Visual Density Upgrade**: cached CPU/GPU hardware model names (`meta`), temp/power pill badges
     (`badge`), subtle 3-line horizontal sparkline gridlines, semantic default accent palette (CPU mint `#34D399`, GPU
     lime `#A3E635`, RAM/`storage_ram` lavender `#A78BFA`, Disk slate `#94A3B8`, NET `↑` sky `#38BDF8` / `↓` amber
     `#F59E0B`), composite **Storage & Memory (`storage_ram`)** card combining Uptime + RAM bar + optional VRAM bar +
     up to 3 side-by-side disk bars (filtering macOS `nobrowse` system volumes), and `Ping + Loss %` in the `NET` header.
   - **Ecosystem & Home Widget Library**: optional zero-cost-when-disabled built-in **Weather** source (keyless
     Open-Meteo with city geocoding search, `0` goroutines when disabled/idle/asleep, pure-Canvas vector icons and
     per-`host_id` 3h cache on Android), borderless **Clock + Weather Hero** card (light typography, dimmed colon,
     superscript seconds, locale-aware short date, prominent `h == 1` / `h >= 2` weather), standalone `weather` Home
     card, Home **Push slot (`type: "push"`)** with trailing-page deduplication, 7th Web Console `#/push` manager page,
     and zero-dependency native PowerShell/Shell example scripts (`scripts/examples/`).
   - **Standby Clock & Night Schedule**: 3 pure-Canvas fullscreen standby styles (`minimal`, `flip` redrawing only on
     digit change, `info` with cached weather), one-tap online manual standby button (reporting `page: "clock"` ->
     `0.0%` server CPU), and per-`host_id` synced night schedule (`dim` brightness `1–100%` or `sleep` overriding
     always-on clock, 3-minute tap-to-wake override, automatic wake at window end via `HostWakeService`). Shipped as
     `113.8 KB` v2-signed Release APK (`versionCode=4`, `24.1 MB` PSS on LX04).
9. **v0.5.0 — Unified `12×4` Multi-Page Canvas, Card Catalog & Resizable Editor** *(Released)*:
   - **Unified Page & Card Architecture**: replaced separate fixed Home / Monitor / Launcher page silos with a single
     multi-page **`12×4` logical grid canvas** (`pages[]`) and a categorized **Card Catalog** (Hardware, Time & Weather,
     Controls & Launcher, Push), plus one-click **Page Presets** (Blank, Home Dashboard, `2×2`/`3×2` Monitor, App
     Launcher laying out independent wrapper-free `3×2` `action_tile` cards, Minimal Clock) that all share identical
     editable page semantics.
   - **Multi-Device Responsive Scaling, Unified Top Chrome & Live Canvas Studio**: renders the `12×4` logical grid
     proportionally across landscape screens (LX04 4", phones, tablets) with per-card `minW`/`minH` guardrails
     (`action_tile` `min 2×1`) and reading-order (`y`, `x`) 1-up/2-up portrait reflow; consolidates Android panel chrome
     into a single `28 dp` top bar (host pill · page dots · standby pill) clear of LX04's `20 dp` SystemUI gesture
     strips; Web Studio renders 1:1 `dp`-scaled previews with pointer-based live magnetic grid-snap/swap dragging and
     SE corner drag-resize with max-expandable footprint highlight.
   - **Streamlined 5-Page Web Console & Modern Modal Flows**: consolidated sidebar navigation to 5 pages (**Overview**,
     **Panel Canvas** 3-column Studio with vertical wireframe page rail, **Actions & Push** with top tabs, **Devices**,
     **Settings & Diagnostics**); all pickers/presets/thresholds open in centered floating modals; supports both
     independent `action_tile` cards and optional `action_grid` containers (with `auto`/`comfortable`/`compact` density,
     one-click **"Unpack to Tiles"**, and overflow split to next page), while card accent colors live strictly in the
     Canvas inspector.
   - **Lossless Migration, Additive Protocol, Per-Page Zero-Poll & Memory Budget**: auto-migrates legacy
     `home`/`monitor`/`launcher` configs into equivalent `12×4` `pages[]` in memory on startup (flattening launcher
     actions to independent `3×2` tiles and backing up verbatim to `config.yaml.bak` on first save); keeps wire protocol
     additive (`frame.pages[]` with `template: "canvas"`, `cols: 12`, `rows: 4`; `client.state` with optional `page_id`
     for per-page `0.0%` idle CPU); upgraded Android `BentoPageView` to generic `CanvasPageView` with on-demand
     active-page materialization (`versionCode=5`, `118.0 KB` v2-signed Release APK, `24.8 MB` multi-page PSS on LX04,
     `WebViews: 0`).
10. **v0.6.0 — Card Ecosystem Enrichment, Notification Center, Visual Polish & Bugfixes** *(Released)*:
    - **Card Catalog Reorganization & Visual Previews**: reorganized the Web Studio catalog into **All** + 4 usage
      categories (**Hardware Monitor**, **Desk & Productivity**, **Media & Controls**, **Feeds & Push**), each card
      displaying a miniature visual preview thumbnail plus default & minimum size badges.
    - **New & Expanded Canvas Cards**:
      - **Now Playing (`media`)**: ambient dominant-color tint sampled from `96×96` hash-cached JPEG album art (zero
        blur), track title, artist, source/state badge, `mm:ss` client-interpolated playback progress bar, and elevated
        `prev`/`play_pause`/`next` controls (Windows pure-Go WinRT SMTC + macOS layered `CGO_ENABLED=0` Apple Music /
        Spotify / `media-control` adapter; strict per-page zero-poll via `NeedsMedia()`; lyrics deferred).
      - **Pomodoro / Timer (`pomodoro`)**: pure-local zero-traffic Android focus/break timer with cross-page state
        persistence (`PomodoroStateStore`), tap countdown to open an on-device duration picker persisted in
        `SharedPreferences`, plus play/pause, reset, and phase switch.
      - **Quick Note (`note`)**: reminder / daily quote / interactive Markdown `- [ ]` & `- [x]` checklist tappable on
        the panel and synced back to host config via `POST /api/v1/notes/toggle`, with `left`/`center` alignment and
        `sm`/`md`/`lg` font sizing.
      - **Photo Carousel (`photo`)**: local host folder slideshow (`<= 400px` wide JPEG with EXIF auto-rotation and
        bounded lazy cache); Android decodes `RGB_565` holding at most **1 `Bitmap`** in memory, default `centerCrop`
        (switchable to `fitCenter`), tap to advance.
      - **4-Card Weather Ecosystem (`weather` with `weather_mode`)**: split into **Overview**, **Forecast** (hourly
        strip + 4-day min/max bars), **Air Quality** (keyless Open-Meteo AQI + PM2.5/PM10 gauge), and **Sun & Moon**
        (pure-Canvas solar horizon arc + pure-local zero-network lunar phase).
      - **Notification Center (`notification_center`) + `POST /api/notify`**: persisted to
        `<config-dir>/notifications.json` (max 30 entries, isolated from `state.json`), reverse-chronological feed with
        tap-to-read, long-press delete, Clear button, top-bar unread pill jumping straight to the notification page when
        off-page, and a Notifications tab in the Web Console.
    - **Existing Card Redesign, UX Polish & Windows Bugfixes**:
      - Redesigned all core cards across Android and 1:1 Web Studio live previews: semantic tinted chip capsules &
        2-line secondary metrics on CPU/GPU (with toggleable `load` field on macOS), 3-zone RAM card (90%/95% warn/crit
        thresholds), RAM/DISK Free & GPU-model VRAM tags (removing uptime clutter), Fastfetch-style `host` card with 12
        user-selectable zero-overhead fields, airy left-aligned Clock + Weather hero with optional `show_host_bar`
        strip, rounded glass-capsule `stats_quad` with bottom progress bars (reflowing into a 1×4 horizontal strip at
        `h=1`), and clean pure-button `volume` card (no duplicate `%`, zero swipe conflict).
      - **Flexible Canvas Grids, 15 Presets, Universal Borderless & Adaptive Sizing**: unlocked per-page custom canvas
        grids (`4..16 × 2..8`, presets `12×4` / `12×6` / `8×4` / `6×3` / `16×6` with proportional card rescaling &
        dynamic minimum sizes), explicit `grid_cols`/`grid_rows` overrides on `action_grid`, universal per-card
        `borderless` toggle + one-click page-wide switch (hiding outer 1px stroke while preserving rounded card surface
        and inner button borders), `h=1` single-row strip layouts, tall/hero adaptive typography (including full
        12-field Host without dead space and smart narrow-card text compacting), and 15 categorized scene presets with
        semantic color-coded thumbnails in the Web Studio preset gallery.
      - Filtered already-paired `host_id`s from Android UDP discovery, fixed Web Studio preview topbar standby pill
        alignment, removed dark backdrop boxes behind Web Actions Library icons, and clarified `push` as Live Push Slot.
      - Fixed Windows app discovery missing software under `Program Files` (added registry `Uninstall` + `App Paths`
        scanning alongside Start Menu `.lnk`), stripped surrounding quotes on manual `.exe` paths, automatically
        extracted icons on save/reload, fixed Windows master volume 2%-quantized `+6/-4` rounding via `oleaut32`
        `DispCallFunc` (`SetMasterVolumeLevelScalar`), added clean monogram/kind-icon fallback on Android
        (`CanvasActionTileCardView` / `CanvasActionGridCardView`), and added "On Canvas / Not Placed" status + one-click
        "Place on Canvas" in the Web Actions Library. Released at `85943d6` with all 5 CI checks green and `versionCode=6`
        v2-signed Release APK at `153.8 KB` (`157,498 B` < `500 KB` budget), verified on macOS, Windows, and LX04.
11. **v0.7.0 — "Ondée · Liquid Glass" Visual System, Hotkey Macros, Synced Lyrics & Ecosystem Polish** *(Implemented)*:
    - **"Ondée · Liquid Glass" Dual-Platform Theme System**: unified visual language anchored in `ondée`'s quiet,
      restrained imagery of rain-kissed window glass and passing sky light—implemented with zero-build CSS Liquid Glass
      (`backdrop-filter`, atmospheric sky-and-rain gradients, 1px top specular highlight strokes, floating pill theme
      switcher, and 3×2 miniature glass swatch gallery) on the Web Console, and **zero-blur vector specular glass**
      (static sky gradient canvas backdrop, translucent glass card gradients, and `LayerDrawable` top-lit 1px refractive
      borders with `0` real-time blur and `0` extra bitmap heap) on Android / LX04. Ships 6 French meteorological &
      light presets (**Lueur** default dark, **Aube** bright morning mist, **Bruine** pale after-rain cyan,
      **Crépuscule** warm twilight charcoal, **Heure Bleue** indigo dusk, **Serein** AMOLED pure black), synced via
      `LayoutMessage.theme` (with an option to decouple Web & panel), 1:1 mirrored in Web Studio Live Preview,
      automatically deepening semantic & overly bright custom accents on light themes (`>= 4.5:1`), softly tinting
      pure-black standby clock numerals, and switching locally during `standby.night` windows (`night.theme`,
      default-recommended `serein`, zero server wakeups).
    - **Hotkey Macro Actions (`kind: "hotkey"`)**: structured 1–5 step key macros (`steps[]` with canonical
      `ctrl`/`alt`/`shift`/`meta` + primary key chords, `80ms` default inter-step delay, bare-modifier and
      `ctrl+alt+delete` guardrails, serialized mutex + 5s cap); Web Console provides interactive key-chord recording
      with OS-aware keycap formatting plus manual step editing; executes natively with zero external runtime
      dependencies via Win32 `user32.dll` `SendInput` on Windows and `CGO_ENABLED=0` `purego` CoreGraphics
      (`CGEventPost` + `AXIsProcessTrusted` diagnostics) on macOS.
    - **Synced `media` Lyrics**: keyless online LRC lookup (LRCLIB, 3.5s single async fetch, 24h negative cache for
      misses/`plainLyrics`-only/instrumental tracks) backed by a bounded 200-file disk cache
      (`<config-dir>/lyrics-cache/`), fetched only on track change when an active client or preview views a
      lyrics-enabled `media` card (`NeedsLyrics()`, zero background polling, global & per-card toggles). Delivered via
      short `lyrics_hash` + `GET /api/v1/media/lyrics/{hash}.json` so frames stay lean; Android renders a discrete
      binary-search `MediaLyricsView` (3-line medium / 5-line wide split, redrawing strictly on line change, gracefully
      falling back to standard cover/progress layout when unavailable).
    - **Canvas & Layout Import/Export**: single-page template export/import (`mode=page`) and full-canvas backup
      export/import (`mode=full`) as sanitized JSON (strictly excluding tokens, certificates, keys, device IDs, and
      host bind addresses); cross-OS imports surface non-blocking warnings for missing local app/folder paths and
      cross-OS `meta` hotkeys, display soft amber "Missing on OS" badges in the Actions Library, and automatically back
      up `config.yaml` to `config.yaml.bak` before full overwrites.
    - **On-Demand Update Checks & Desktop Packaging Polish**: checks GitHub Releases strictly when the Web Console opens
      or on manual refresh (cached 8h in `update-cache.json`, zero background polling), showing a lightweight Liquid
      Glass update banner plus Android APK version-lag notices (via `X-Ondee-Version` / `client.state.app_version`);
      adds allowlisted "Open Config / Logs Folder" shortcuts in Settings; wraps macOS releases into a standard
      double-click `ondee.app` bundle (`LSUIElement=true`, pure-Go `.icns` generator in `server/cmd/gen-icns`,
      `scripts/macos/build-app.sh`, and `ondee.app`-aware `ondee-launchagent.sh`).
    - **Dual-Platform Optical Glass Cards, Host Battery Chrome & Apple Shortcuts Bento Gallery**: upgraded all 12
      Android/LX04 card families and their 1:1 Web Studio previews to unified zero-blur optical glass primitives,
      redesigned the 4-card Weather Station (`overview` / `forecast` with 8 consecutive hourly slots / `aqi` / `sun_moon`
      with localized labels and crisp canvas graphics), added optional `host_battery` telemetry rendered as a compact
      left status-bar pill with 60s zero-poll refresh (`0` goroutines when idle), refined Web console glass selects and
      sidebar IA, and redesigned the Shortcuts page as a full-width Apple Shortcuts Liquid Glass Bento Gallery with
      tactile OS-aware keycaps and on-demand Spotlight app-picker / editor modals. Verified at `versionCode=7`
      (`180.6 KB` / `184,926 B` v2-signed Release APK < `500 KB` budget, `21.7 MB` PSS on LX04, `0` Detekt issues,
      `0` host/Windows `golangci-lint` issues).
12. **v0.8.0 / Backlog**: custom launcher icon uploads (`64×64` cached PNG), unprivileged native ICMP Ping
    (`IcmpSendEcho` on Windows / `udp4` DGRAM ICMP on macOS), and Linux server adapter.
