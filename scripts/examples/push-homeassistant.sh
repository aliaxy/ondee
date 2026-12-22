#!/usr/bin/env bash
# Zero-dependency macOS/Linux example: poll a Home Assistant entity and push it to ondee.
# JSON parsing uses jq if installed, falling back to macOS built-in osascript (JXA).
set -euo pipefail

ENTITY_ID="${ENTITY_ID:-}"
PUSH_ID="${PUSH_ID:-ha_sensor}"
LABEL="${LABEL:-}"
TTL="${TTL:-180}"
INTERVAL_SEC="${INTERVAL_SEC:-0}"
COLOR="${COLOR:-#38BDF8}"
HA_URL="${HA_URL:-}"
HA_TOKEN="${HA_TOKEN:-}"
ONDEE_URL="${ONDEE_URL:-http://127.0.0.1:9090}"

usage() {
  cat <<'EOF'
Usage: HA_URL=http://ha.local:8123 HA_TOKEN=... push-homeassistant.sh --entity sensor.office_temp [options]

Options:
  --entity ID       Home Assistant entity_id (required)
  --id PUSH_ID      ondee push widget ID (default: ha_sensor)
  --label TEXT      Card header label (default: entity friendly_name)
  --ttl SEC         Widget TTL in seconds (default: 180)
  --interval SEC    Poll interval in seconds; 0 = run once (default: 0)
  --color HEX       Card accent color (default: #38BDF8)
  --url URL         ondee loopback URL (default: http://127.0.0.1:9090)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --entity) ENTITY_ID="$2"; shift 2 ;;
    --id) PUSH_ID="$2"; shift 2 ;;
    --label) LABEL="$2"; shift 2 ;;
    --ttl) TTL="$2"; shift 2 ;;
    --interval) INTERVAL_SEC="$2"; shift 2 ;;
    --color) COLOR="$2"; shift 2 ;;
    --url) ONDEE_URL="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
  esac
done

if [[ -z "$ENTITY_ID" || -z "$HA_URL" || -z "$HA_TOKEN" ]]; then
  echo "Error: HA_URL, HA_TOKEN, and --entity are required." >&2
  usage >&2
  exit 1
fi

json_escape() {
  local s="$1"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/\\n}"
  s="${s//$'\r'/}"
  printf '%s' "$s"
}

parse_ha_state() {
  local raw="$1"
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$raw" | jq -r '[(.state // "--"), (.attributes.unit_of_measurement // ""), (.attributes.friendly_name // .entity_id // "")] | @tsv'
  elif command -v osascript >/dev/null 2>&1; then
    HA_RAW_JSON="$raw" osascript -l JavaScript -e '
      ObjC.import("stdlib");
      var raw = ObjC.unwrap($.getenv("HA_RAW_JSON"));
      var d = JSON.parse(raw);
      var a = d.attributes || {};
      [d.state || "--", a.unit_of_measurement || "", a.friendly_name || d.entity_id || ""].join("\t");
    '
  else
    echo "Error: install jq (or run on macOS with built-in osascript) to parse Home Assistant JSON." >&2
    return 1
  fi
}

push_once() {
  local ha_endpoint="${HA_URL%/}/api/states/${ENTITY_ID}"
  local raw val unit friendly card_label payload ondee_endpoint
  raw="$(curl -fsS -H "Authorization: Bearer ${HA_TOKEN}" -H "Accept: application/json" "$ha_endpoint")"

  IFS=$'\t' read -r val unit friendly < <(parse_ha_state "$raw")
  val="${val:---}"
  friendly="${friendly:-$ENTITY_ID}"
  if [[ -n "$LABEL" ]]; then
    card_label="$LABEL"
  else
    card_label="$(printf '%s' "$friendly" | tr '[:lower:]' '[:upper:]')"
  fi

  payload=$(printf '{"kind":"metric","label":"%s","value":"%s","unit":"%s","sub":"%s","level":"ok","color":"%s"}' \
    "$(json_escape "$card_label")" \
    "$(json_escape "$val")" \
    "$(json_escape "$unit")" \
    "$(json_escape "$friendly")" \
    "$(json_escape "$COLOR")")

  ondee_endpoint="${ONDEE_URL%/}/api/push/${PUSH_ID}?ttl=${TTL}"
  curl -fsS -X POST "$ondee_endpoint" \
    -H "Content-Type: application/json" \
    -d "$payload" >/dev/null

  echo "Pushed [${PUSH_ID}] ${val}${unit} <- ${ENTITY_ID}"
}

if [[ "$INTERVAL_SEC" -le 0 ]]; then
  push_once
  exit 0
fi

echo "Polling ${ENTITY_ID} every ${INTERVAL_SEC}s (Ctrl+C to stop)..."
while true; do
  push_once || echo "Warning: push failed for ${ENTITY_ID}" >&2
  sleep "$INTERVAL_SEC"
done
