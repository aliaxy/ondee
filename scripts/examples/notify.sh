#!/usr/bin/env bash
# Zero-dependency POSIX/bash example: send a notification to ondee Notification Center.
set -euo pipefail

TITLE="${TITLE:-Build Finished}"
BODY="${BODY:-All checks passed cleanly.}"
SOURCE="${SOURCE:-CLI}"
LEVEL="${LEVEL:-info}"
ONDEE_URL="${ONDEE_URL:-http://127.0.0.1:9090}"

usage() {
  cat <<'EOF'
Usage: notify.sh [--title TEXT] [--body TEXT] [--source TEXT] [--level info|warn|crit] [--url URL]

Example:
  ./notify.sh --title "Deploy Done" --body "v0.6.0 live on LX04" --source "CI" --level info
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --title) TITLE="$2"; shift 2 ;;
    --body) BODY="$2"; shift 2 ;;
    --source) SOURCE="$2"; shift 2 ;;
    --level) LEVEL="$2"; shift 2 ;;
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

PAYLOAD=$(printf '{"title":"%s","body":"%s","source":"%s","level":"%s"}' \
  "$(json_escape "$TITLE")" \
  "$(json_escape "$BODY")" \
  "$(json_escape "$SOURCE")" \
  "$(json_escape "$LEVEL")")

curl -fsS -X POST "${ONDEE_URL%/}/api/notify" \
  -H 'Content-Type: application/json' \
  -d "$PAYLOAD"
printf '\n'
