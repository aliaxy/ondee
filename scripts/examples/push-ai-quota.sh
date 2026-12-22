#!/usr/bin/env bash
# Zero-dependency POSIX/bash example: push an AI quota / usage ring widget to ondee.
# Uses only built-in curl and awk (no Python or jq required).
set -euo pipefail

USED="${USED:-68}"
LIMIT="${LIMIT:-100}"
LABEL="${LABEL:-AI QUOTA}"
PUSH_ID="${PUSH_ID:-ai_quota}"
SUB="${SUB:-}"
TTL="${TTL:-300}"
ONDEE_URL="${ONDEE_URL:-http://127.0.0.1:9090}"

usage() {
  cat <<'EOF'
Usage: push-ai-quota.sh [--used N] [--limit N] [--label TEXT] [--id PUSH_ID] [--sub TEXT] [--ttl SEC] [--url URL]

Example:
  ./push-ai-quota.sh --used 68 --limit 100 --sub "Resets in 4h"
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --used) USED="$2"; shift 2 ;;
    --limit) LIMIT="$2"; shift 2 ;;
    --label) LABEL="$2"; shift 2 ;;
    --id) PUSH_ID="$2"; shift 2 ;;
    --sub) SUB="$2"; shift 2 ;;
    --ttl) TTL="$2"; shift 2 ;;
    --url) ONDEE_URL="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
  esac
done

json_escape() {
  local s="$1"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/\\n}"
  s="${s//$'\r'/}"
  printf '%s' "$s"
}

read -r RATIO PCT LEVEL < <(awk -v u="$USED" -v l="$LIMIT" 'BEGIN {
  if (l <= 0) { exit 2 }
  r = u / l
  if (r < 0) r = 0
  if (r > 1) r = 1
  pct = int(r * 100 + 0.5)
  lvl = (r >= 0.90) ? "crit" : ((r >= 0.75) ? "warn" : "ok")
  printf "%.4f %d %s\n", r, pct, lvl
}')

if [[ -z "$SUB" ]]; then
  SUB="${USED} / ${LIMIT}"
fi

PAYLOAD=$(printf '{"kind":"ring","label":"%s","value":"%s","unit":"%%","sub":"%s","progress":%s,"level":"%s","color":"#A78BFA"}' \
  "$(json_escape "$LABEL")" \
  "$PCT" \
  "$(json_escape "$SUB")" \
  "$RATIO" \
  "$LEVEL")

ENDPOINT="${ONDEE_URL%/}/api/push/${PUSH_ID}?ttl=${TTL}"
curl -fsS -X POST "$ENDPOINT" \
  -H "Content-Type: application/json" \
  -d "$PAYLOAD" >/dev/null

echo "Pushed [${PUSH_ID}] ${PCT}% (${LEVEL}) -> ${ENDPOINT}"
