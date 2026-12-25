# ondee Wire Protocol & Pairing Specification (v1 Draft)

## 1. Ports & Listeners

| Purpose                       | Bind        | Default Port | Transport                             |
| :---------------------------- | :---------- | :----------- | :------------------------------------ |
| Admin UI & local Push API     | `127.0.0.1` | `9090`       | HTTP                                  |
| Client API & telemetry stream | `0.0.0.0`   | `9091`       | HTTPS / WSS (self-signed ECDSA P-256) |
| LAN discovery beacon          | `0.0.0.0`   | `9092`       | UDP broadcast / multicast             |

## 2. UDP LAN Discovery (Port `9092`)

The server passively listens on UDP `9092` (zero wakeups when idle). While the client's discovery screen is open, it
periodically broadcasts a discovery probe (e.g. every 3s):

```json
{ "type": "ondee.discover", "v": 1 }
```

Server replies directly to the sender with a compact UDP JSON datagram:

```json
{
  "type": "ondee.announce",
  "v": 1,
  "host_id": "uuid-v4",
  "name": "ALIAXY-WIN10",
  "os": "windows",
  "port": 9091,
  "fp": "sha256-hex-of-der-leaf-cert"
}
```

Clients also support manual `ip:port` entry for cross-subnet or Tailscale connections.

## 3. Pairing Flow (Camera-Free, MITM-Safe)

1. Client connects to `https://<ip>:<port>/api/v1/pair/request` and inspects the peer's TLS leaf certificate SHA-256
   fingerprint (`fp`).
   - If discovered via UDP, client verifies `fp` matches the announced fingerprint.

2. Client sends:

   ```json
   { "device_id": "uuid-v4", "device_name": "Xiaomi LX04", "client_nonce": "base64url-16b" }
   ```

3. Server creates a pending pairing session (TTL: **120 seconds**) with `server_nonce` and returns:

   ```json
   { "request_id": "uuid-v4", "server_nonce": "base64url-16b" }
   ```

4. Both client and server independently derive the **6-digit confirmation code**:

   ```text
   digest = SHA256(fp || "|" || client_nonce || "|" || server_nonce)
   code   = format("%06d", uint32_be(digest[0:4]) % 1000000)
   ```

5. The client displays `code` and polls `GET /api/v1/pair/status?request_id=...`. The user verifies `code` matches the
   prompt on the desktop `127.0.0.1:9090` admin UI and clicks **Approve**.

6. Once approved, `status` returns `"approved"` along with host metadata and a single-use `token` (32 random bytes,
   base64url). Subsequent polls for the same `request_id` do not return the token again.

   ```json
   {
     "status": "pending" | "approved" | "rejected" | "expired",
     "host_id": "uuid-v4",
     "host_name": "ALIAXY-WIN10",
     "os": "windows",
     "token": "base64url-32b"
   }
   ```

   The client stores `(host_id, name, addresses, port, fp, token)` and pins `fp` for all future connections.

## 4. Client Endpoints (TLS, `Authorization: Bearer <token>`)

- `GET /api/v1/ws` — WebSocket stream for snapshots, layout updates, and client state. Clients may pass an optional
  `X-Ondee-Version` request header (e.g. `0.7.0`) so the host can surface Android APK version-lag notices.

- `POST /api/v1/actions/exec` — Execute a configured action (app, URL, folder, command, `hotkey` macro, or built-in
  `system` control; also accepts `sys:<target>` when explicitly configured in any canvas `action_grid` or `action_tile`
  card):

  ```json
  { "action_id": "vscode" }
  ```

  Response: `{ "ok": true, "mode": "focused" | "launched" | "executed" }` or `{ "ok": false, "error": "..." }`.

- `POST /api/v1/system/volume` — Adjust or toggle host master audio volume (allowed when any canvas page has a `volume`
  card or configured volume system action):

  ```json
  { "op": "up" | "down" | "mute_toggle" | "set", "step": 5, "level": 65 }
  ```

  Response: `{ "ok": true, "volume": 65, "muted": false, "available": true }` or `{ "ok": false, "error": "..." }`.

- `GET /api/v1/icons/{hash}.png` — Cached `64×64` PNG icon (immutable; client caches on disk by `hash`). Built-in system
  actions use the `"sys:<target>"` icon token rendered natively on clients without HTTP fetches.

- `POST /api/v1/media/control` — Control active host media playback (allowed when any canvas page has a `media` card):

  ```json
  { "op": "prev" | "play_pause" | "next" }
  ```

  Response: `{ "ok": true }` or `{ "ok": false, "error": "..." }`.

- `GET /api/v1/media/art/{hash}.jpg` — Hash-cached `96×96` JPEG album artwork for the `media` card (immutable; `404` when
  expired or absent).

- `GET /api/v1/media/lyrics/{hash}.json` — Hash-cached synced LRC lyrics payload for the active `media` track
  (`{ "hash": "...", "title": "...", "artist": "...", "synced": true, "lines": [{ "time_ms": 12300, "text": "..." }] }`;
  `404` when unavailable or uncached). Kept out of `frame` messages so telemetry frames remain tiny.

- `GET /api/v1/photos/{hash}.jpg` — Lazily downscaled (`<= 400px` wide, EXIF auto-rotated) JPEG for the `photo` slideshow
  card, served only for hashes belonging to currently configured `photo` directories.

- `POST /api/v1/notifications/read` — Mark a single notification (`{ "id": "..." }`) or all notifications
  (`{ "all": true }`) as read.

- `POST /api/v1/notifications/clear` — Delete a single notification (`{ "id": "..." }`) or clear the entire notification
  history (`{}`).

- `POST /api/v1/notes/toggle` — Toggle a Markdown checklist line (`- [ ]` ↔ `- [x]`) on a `note` canvas card and persist
  the updated body back to host config:

  ```json
  { "widget_id": "p_home_note", "line_index": 1 }
  ```

  Response: `{ "ok": true, "body": "..." }` or `{ "ok": false, "error": "..." }`.

## 5. WebSocket Messages

### Client → Server

- **Visibility / page hint** (enables per-page zero-poll):

  ```json
  { "type": "client.state", "page": "canvas" | "home" | "metrics" | "launcher" | "clock" | "asleep", "page_id": "home", "app_version": "0.7.0" }
  ```

  `page_id` and `app_version` are optional additive fields (`page_id` is sent when `page == "canvas"`). The server
  inspects only the actively viewed canvas page to compute `NeedsTelemetry()`, `NeedsAudio()`, `NeedsMedia()`, and
  `NeedsLyrics()` (maintaining `0.0%` CPU on pure clock, launcher, pomodoro, note, or photo pages); legacy clients
  omitting `page_id` fall back seamlessly.

- **Heartbeat**: `{ "type": "ping" }` → server replies `{ "type": "pong", "ts": 1734567890 }`.

### Server → Client

- **Layout & launcher config** (sent on connect and on `config.yaml` hot reload):

  ```json
  {
    "type": "layout",
    "rev": 3,
    "host": { "id": "...", "name": "ALIAXY-WIN10", "os": "windows" },
    "theme": "lueur",
    "launcher": { "cols": 4, "rows": 2 },
    "actions": [
      { "id": "vscode", "label": "VS Code", "icon": "a1b2c3d4", "color": "#007ACC" }
    ],
    "standby": {
      "style": "minimal",
      "night": {
        "enabled": true,
        "start": "23:00",
        "end": "07:00",
        "mode": "dim",
        "brightness": 5,
        "theme": "serein"
      }
    }
  }
  ```

  `theme` is an optional Liquid Glass preset ID (`lueur`, `aube`, `bruine`, `crepuscule`, `heure_bleue`, `serein`;
  defaults to `lueur`), persisted per `host_id` on clients. `standby` is optional. `style` accepts `"minimal"`,
  `"flip"`, or `"info"` (a client-local style override per `host_id` takes precedence). `night.start` and `night.end`
  are `HH:MM` evaluated in the panel's local timezone (`start != end`); `night.brightness` is an integer `1..100` mapped
  to Android `screenBrightness = brightness / 100f`; `night.theme` optionally overrides `theme` locally during the night
  window (zero server wakeups).

- **Weather snapshot** (sent only when optional `weather.enabled` is true, on connect and on 15–60 min refresh while any
  non-`asleep` client is connected):

  ```json
  {
    "type": "weather",
    "rev": 2,
    "ts": 1734567890,
    "weather": {
      "temp": 24,
      "unit": "C",
      "condition": "Clear",
      "icon": "sun",
      "location": "Shanghai",
      "high": 28,
      "low": 19,
      "feels_like": 25,
      "updated_at": 1734567890
    }
  }
  ```

  `icon` is a canonical server-mapped token (`sun`, `moon`, `partly_cloudy`, `cloud`, `fog`, `rain`, `snow`, `storm`)
  rendered via pure Canvas vectors on clients. Clients cache `weather` per `host_id` strictly from `weather` messages
  and hide cached weather after 3 hours (`10800s`) without a refresh.

- **Telemetry / widget frame** (diff-only; only sent when `rev` changes):

  ```json
  {
    "type": "frame",
    "rev": 12,
    "ts": 1734567890,
    "widgets": [
      {
        "id": "cpu", "kind": "metric", "label": "CPU",
        "value": "34", "unit": "%", "sub": "62°C", "progress": 0.34, "level": "ok"
      },
      {
        "id": "gpu", "kind": "metric", "label": "GPU",
        "value": "58", "unit": "%", "sub": "68°C · 6.2/12 GB", "progress": 0.58, "level": "warn"
      },
      {
        "id": "ram", "kind": "metric", "label": "RAM",
        "value": "14.2", "unit": "GB", "sub": "14.2 / 32 GB", "progress": 0.44, "level": "ok"
      },
      {
        "id": "net", "kind": "stat_pair", "label": "NET",
        "a_label": "↑", "a_value": "1.2 MB/s", "b_label": "↓", "b_value": "12.4 MB/s"
      }
    ],
    "pages": [
      {
        "id": "overview",
        "title": "Overview",
        "template": "grid_2x2",
        "widgets": [
          {
            "id": "p0_0_cpu", "kind": "sparkline", "label": "CPU",
            "value": "34", "unit": "%", "sub": "62°C · 4.8 GHz",
            "progress": 0.34, "level": "ok", "series": [28, 30, 34]
          },
          {
            "id": "p0_3_net", "kind": "sparkline", "label": "NET",
            "a_label": "↑", "a_value": "1.2 MB/s", "b_label": "↓", "b_value": "12.4 MB/s",
            "series": [8, 12, 10], "series_b": [60, 82, 100]
          }
        ]
      }
    ]
  }
  ```

  `pages[]` is an additive field carrying unified canvas pages (`template: "canvas"`, default `cols: 12`, `rows: 4`,
  customizable per page within `cols: 4..16`, `rows: 2..8`), where every widget carries `x`, `y`, `w`, `h` logical cell
  coordinates. `host_battery` (`{"pct": 88, "charging": true}`) is an optional additive top-level field piggybacking on
  existing snapshots (omitted on desktop hosts with no battery) so clients can show a compact host battery pill in the
  top status chrome with zero extra polling.
  coordinates and optional `borderless: true` (hiding the outer 1px card border while keeping the rounded card surface
  and inner button/control borders).
  `frame` also carries an optional `unread_notifications` integer for the top-bar unread indicator when the user is
  viewing another page. Legacy templates (`bento_4x2`, `grid_2x2`, `grid_3x2`, `hero_left_2`, `hero_left_3`, `wide_2x1`)
  remain supported for older clients/servers, and older clients can ignore `pages[]` and fall back to the flat
  `widgets[]` list. External widgets pushed via `/api/push/{id}` can be mounted directly onto any canvas `push` slot
  (deduplicated from trailing `push-N` pages); unmounted pushed widgets are appended as trailing `canvas` (`12×4`,
  `6×2` slots) pages and included in `widgets[]`.

## 6. Native UI Primitives (v1)

On `canvas` (`4..16 × 2..8`, default `12×4`) and legacy `bento_4x2` (`4×2`) pages, every widget carries grid placement
fields `x`, `y`, `w`, `h` (`0..cols-1`, `0..rows-1`) and optional `borderless` (boolean, hides outer 1px card stroke
while preserving the rounded card surface and inner control/button borders).

| `kind`                | Fields                                                                                                                                                                                             | Purpose                                                                                       |
| :-------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------------------- |
| `metric`              | `label`, `meta?`, `value`, `unit`, `badge?`, `sub?`, `progress?` (`0..1`), `level?` (`ok`/`warn`/`crit`), `color?`                                                                                 | Single primary metric with optional model meta, pill badge, bar & subtitle                    |
| `ring`                | `label`, `meta?`, `value`, `unit`, `badge?`, `sub?`, `progress?` (`0..1`), `level?` (`ok`/`warn`/`crit`), `color?`                                                                                 | 270° Canvas circular ring gauge with centered readout                                         |
| `sparkline`           | `label`, `meta?`, `value`/`unit`/`badge?`/`sub?` OR `a_label`/`a_value`/`b_label`/`b_value`, `progress?`, `level?`, `color?`, `color_b?`, `series[]` (`0..100`), `series_b[]?`                     | Single or dual-series real-time Canvas area trend chart with 3-line grid                      |
| `stat_pair`           | `label`, `meta?`, `sub?`, `a_label`, `a_value`, `b_label`, `b_value`, `level?`, `color?`, `color_b?`                                                                                               | Dual compact values (e.g. network `↑`/`↓` + Ping/loss, disk `R`/`W`)                          |
| `storage_ram`         | `label`, `meta?` (summary/swap), `bars[]` (`label`, `tag?`, `value`, `progress`, `level?`, `color?`, `group?`: `mem`/`disk`), `color?`                                                             | Composite RAM bar (+ Free tag) + optional VRAM bar (+ GPU model tag) + up to 3 disk bars      |
| `stats_quad`          | `label?`, `stats[]` (`label`, `value`, `sub?`, `progress?`, `level?`, `color?`), `color?`                                                                                                          | Rounded glass-capsule 2×2 hardware summary (`CPU/GPU/RAM/NET`) with subtle progress bars      |
| `host`                | `label`, `value` (hostname), `sub?` (OS), `a_label`/`a_value`, `b_label`/`b_value` (battery), `kv_items[]?` (`key`, `value`, `color?`), `color?`                                                   | Fastfetch-style PC identity & user-selected system info grid (up to 12 zero-overhead keys)    |
| `volume`              | `label`, `value` (`0..100`), `unit` (`%`), `progress?` (`0..1`), `muted?`, `available?`, `color?`                                                                                                  | Pure-button volume card with clean visual pill bar + Mute/`−`/`+` (never steals swipes)       |
| `action_grid`         | `label?`, `density?` (`auto`/`comfortable`/`compact`), `grid_cols?` (`0..8`), `grid_rows?` (`0..6`), `items[]` (`id`, `label`, `icon?`, `color?`)                                                  | Scroll-free adaptive or explicit N×M touch button grid container                              |
| `action_tile`         | `label?`, `color?`, `items[0]` (`id`, `label`, `icon?`, `color?`)                                                                                                                                  | Single quick-action button tile (compact horizontal 3×1 strip or centered tile)               |
| `weather`             | `label?`, `weather_mode?` (`overview`/`forecast`/`aqi`/`sun_moon`), `weather` (`WeatherInfo` w/ `humidity`, `wind_speed`, `uv_index`, `sunrise`, `sunset`, `aqi`, `hourly[]`, `daily[]`), `color?` | 4-mode weather ecosystem: Current Overview, Hourly/Daily Forecast, Air Quality, Sun & Moon    |
| `text`                | `label`, `body`, `level?`                                                                                                                                                                          | Status line, alert, or pushed note                                                            |
| `empty`               | `id`                                                                                                                                                                                               | Deliberately blank slot preserving legacy template geometry                                   |
| `clock`               | `label?`, `sub?`, `show_seconds?`, `borderless?`, `show_host_bar?`, `weather?` (`WeatherInfo`), `color?` *(time rendered locally on client)*                                                       | Airy left-aligned Clock + Weather hero (centered at `12×4`) & optional bottom host strip      |
| `media`               | `label` (track), `sub?` (artist), `available?`, `media` (`playing`, `position_ms`, `duration_ms`, `updated_at_ms`, `art?`, `can_control`, `show_lyrics?`, `lyrics_hash?`)                          | Ambient-tinted Now Playing with `96×96` art, `mm:ss` progress, controls & optional synced LRC |
| `pomodoro`            | `label?`, `pomodoro` (`focus_min`, `break_min`), `color?` *(countdown runs locally on client)*                                                                                                     | Pure-local zero-traffic Pomodoro timer with tap-to-configure on-device duration picker        |
| `note`                | `label?`, `body`, `align?` (`left`/`center`), `font_size?` (`sm`/`md`/`lg`), `color?`                                                                                                              | Reminder, quote, or interactive `- [ ]`/`- [x]` checklist synced via `/api/v1/notes/toggle`   |
| `photo`               | `label?`, `photo` (`items[]` `{hash, w, h}`, `interval_sec`, `fit`: `cover`/`contain`, `shuffle?`, `error?`)                                                                                       | Local folder photo slideshow (`<= 400px` JPEG, 1 decoded `RGB_565` `Bitmap` at a time)        |
| `notification_center` | `label?`, `unread_count`, `notifications[]` (`id`, `title`, `body?`, `source?`, `level`, `ts`, `read`)                                                                                             | Persistent reverse-chronological notification feed (max 30) with tap-to-read & clear          |

## 7. Local Push & Notification API (`127.0.0.1:9090`, no TLS)

External scripts/integrations can publish custom widgets or push notifications without modifying the core binary (see
`scripts/examples/` for zero-dependency PowerShell and Shell examples):

- `POST /api/push/{id}` — Upsert a widget payload matching any primitive in Section 6 (optional `?ttl=60` seconds).

- `DELETE /api/push/{id}` — Remove a pushed widget.

- `GET /api/console/push` *(alias `/api/admin/push`)* — List active pushed widgets with `updated_at`, `expires_at`,
  `ttl_sec`, and `remaining_ms` metadata for the Web Console.

- `POST /api/notify` — Append a notification to the persistent Notification Center (`<config-dir>/notifications.json`,
  capped at 30 entries):

  ```json
  { "title": "Build Succeeded", "body": "All 5 checks passed", "source": "ci", "level": "ok" }
  ```

  `level` accepts `"info"` (default), `"ok"`, `"warn"`, or `"crit"`. Response: `{ "ok": true, "item": {...}, "unread_count": 1 }`.

- `GET /api/console/notifications` — List stored notifications and `unread_count`.

- `POST /api/console/notifications/read` — Mark one (`{ "id": "..." }`) or all (`{ "all": true }`) notifications read.

- `DELETE /api/console/notifications` — Clear all notifications (or `?id=...` for one entry).

- `POST /api/console/photos/check` — Validate a local photo folder and return `{ "ok": true, "count": N }` for Studio.

- `POST /api/console/media/control` — Trigger media playback controls from the Web Console.
