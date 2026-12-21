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

- `GET /api/v1/ws` — WebSocket stream for snapshots, layout updates, and client state.

- `POST /api/v1/actions/exec` — Execute a configured action (e.g. launch/focus app):

  ```json
  { "action_id": "vscode" }
  ```

  Response: `{ "ok": true, "mode": "focused" | "launched" }` or `{ "ok": false, "error": "..." }`.

- `GET /api/v1/icons/{hash}.png` — Cached `64×64` PNG icon (immutable; client caches on disk by `hash`).

## 5. WebSocket Messages

### Client → Server

- **Visibility / page hint** (enables page-aware polling):

  ```json
  { "type": "client.state", "page": "metrics" | "launcher" | "clock" | "asleep" }
  ```

- **Heartbeat**: `{ "type": "ping" }` → server replies `{ "type": "pong", "ts": 1734567890 }`.

### Server → Client

- **Layout & launcher config** (sent on connect and on `config.yaml` hot reload):

  ```json
  {
    "type": "layout",
    "rev": 3,
    "host": { "id": "...", "name": "ALIAXY-WIN10", "os": "windows" },
    "launcher": { "cols": 4, "rows": 2 },
    "actions": [
      { "id": "vscode", "label": "VS Code", "icon": "a1b2c3d4", "color": "#007ACC" }
    ]
  }
  ```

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

  `pages[]` is an additive field carrying template-aware monitor pages (`grid_2x2`, `grid_3x2`, `hero_left_2`,
  `hero_left_3`, `wide_2x1`). Older clients can ignore `pages[]` and fall back to the flat `widgets[]` list. External
  widgets pushed via `/api/push/{id}` are appended as trailing `grid_2x2` pages and also included in `widgets[]`.

## 6. Native UI Primitives (v1)

| `kind`        | Fields                                                                                                                                           | Purpose                                                         |
| :------------ | :----------------------------------------------------------------------------------------------------------------------------------------------- | :-------------------------------------------------------------- |
| `metric`      | `label`, `value`, `unit`, `sub?`, `progress?` (`0..1`), `level?` (`ok`/`warn`/`crit`), `color?`                                                  | Single primary metric with optional bar & subtitle              |
| `ring`        | `label`, `value`, `unit`, `sub?`, `progress?` (`0..1`), `level?` (`ok`/`warn`/`crit`), `color?`                                                  | 270° Canvas circular ring gauge with centered readout           |
| `sparkline`   | `label`, `value`/`unit`/`sub?` OR `a_label`/`a_value`/`b_label`/`b_value`, `progress?`, `level?`, `color?`, `series[]` (`0..100`), `series_b[]?` | Single or dual-series real-time Canvas area trend chart         |
| `stat_pair`   | `label`, `a_label`, `a_value`, `b_label`, `b_value`, `level?`                                                                                    | Dual compact values (e.g. network `↑`/`↓`, disk `R`/`W`, temps) |
| `action_grid` | `items[]` (`id`, `label`, `icon?`, `color?`)                                                                                                     | Touch button grid (paginated on client)                         |
| `text`        | `label`, `body`, `level?`                                                                                                                        | Status line, alert, or pushed note                              |
| `empty`       | `id`                                                                                                                                             | Deliberately blank slot preserving template geometry            |
| `clock`       | *(rendered locally on client)*                                                                                                                   | Offline/standby clock (zero network traffic)                    |

## 7. Local Push API (`127.0.0.1:9090`, no TLS)

External scripts/integrations can publish or remove custom widgets without modifying the core binary:

- `POST /api/push/{id}` — Upsert a widget payload matching any primitive in Section 6 (optional `?ttl=60` seconds).
- `DELETE /api/push/{id}` — Remove a pushed widget.
