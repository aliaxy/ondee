# Push API Example Scripts

Zero-dependency native scripts for publishing custom widgets to `ondee`'s loopback Push API (`http://127.0.0.1:9090/api/push/{id}?ttl=<sec>`).

Pushed widgets can be:

- **Mounted onto the Home `4×2` Bento grid**: open the Web Console (`http://127.0.0.1:9090/#/home`), add a **Push** card, and set its `push_id` to match `{id}` (mounted IDs are automatically deduplicated from trailing Push pages).
- **Displayed automatically**: any active pushed widget not mounted on Home appears on trailing Push pages and can be inspected/deleted live in `#/push`.

## Scripts

| Use Case                         | Windows (PowerShell)     | macOS / Linux (Shell)   |
| :------------------------------- | :----------------------- | :---------------------- |
| AI Quota / Usage (`ring`)        | `push-ai-quota.ps1`      | `push-ai-quota.sh`      |
| Home Assistant Sensor (`metric`) | `push-homeassistant.ps1` | `push-homeassistant.sh` |

### Windows (PowerShell — zero dependencies)

```powershell
# 1. Push an AI quota ring card (expires in 5 minutes)
.\scripts\examples\push-ai-quota.ps1 -Used 68 -Limit 100 -Sub "Resets in 4h"

# 2. Poll a Home Assistant sensor every 30s
$env:HA_URL = "http://homeassistant.local:8123"
$env:HA_TOKEN = "<your-long-lived-access-token>"
.\scripts\examples\push-homeassistant.ps1 -EntityId "sensor.office_temperature" -PushId "office_temp" -IntervalSec 30
```

### macOS / Linux (Shell — built-in `curl`)

```bash
# 1. Push an AI quota ring card
./scripts/examples/push-ai-quota.sh --used 68 --limit 100 --sub "Resets in 4h"

# 2. Poll a Home Assistant sensor every 30s (uses jq if present, or built-in macOS osascript)
HA_URL="http://homeassistant.local:8123" HA_TOKEN="<your-long-lived-access-token>" \
  ./scripts/examples/push-homeassistant.sh --entity sensor.office_temperature --id office_temp --interval 30
```

## Quick One-Liners

### macOS / Linux (`curl`)

```bash
# Metric card
curl -X POST 'http://127.0.0.1:9090/api/push/ci_status?ttl=300' \
  -H 'Content-Type: application/json' \
  -d '{"kind":"metric","label":"CI BUILD","value":"PASS","sub":"main · 42s","level":"ok","color":"#34D399"}'

# Stat pair card
curl -X POST 'http://127.0.0.1:9090/api/push/nas_io?ttl=120' \
  -H 'Content-Type: application/json' \
  -d '{"kind":"stat_pair","label":"NAS","a_label":"READ","a_value":"112 MB/s","b_label":"WRITE","b_value":"64 MB/s"}'

# Text / note card
curl -X POST 'http://127.0.0.1:9090/api/push/focus?ttl=600' \
  -H 'Content-Type: application/json' \
  -d '{"kind":"text","label":"NOW","body":"Deep work until 17:00"}'

# Delete a pushed widget
curl -X DELETE 'http://127.0.0.1:9090/api/push/ci_status'
```

### Windows (`curl.exe`)

```powershell
curl.exe -X POST "http://127.0.0.1:9090/api/push/ci_status?ttl=300" `
  -H "Content-Type: application/json" `
  -d '{\"kind\":\"metric\",\"label\":\"CI BUILD\",\"value\":\"PASS\",\"sub\":\"main · 42s\",\"level\":\"ok\",\"color\":\"#34D399\"}'
```
