#!/usr/bin/env bash
# Manage the ondee macOS LaunchAgent (headless background daemon).
set -euo pipefail

LABEL="dev.ondee.server"
PLIST_DIR="${HOME}/Library/LaunchAgents"
PLIST_PATH="${PLIST_DIR}/${LABEL}.plist"
DOMAIN="gui/$(id -u)"
SERVICE="${DOMAIN}/${LABEL}"

usage() {
  cat <<'EOF'
Usage: ondee-launchagent.sh <command> [binary-path]

Commands:
  install [binary-path]   Write LaunchAgent plist and start ondee in the background
  start                   Load and start the installed LaunchAgent
  stop                    Unload and stop the running LaunchAgent
  restart                 Stop and start the LaunchAgent
  status                  Show LaunchAgent load status and PID
  uninstall               Stop LaunchAgent and remove the plist file
EOF
}

xml_escape() {
  local s="$1"
  s="${s//&/&amp;}"
  s="${s//</&lt;}"
  s="${s//>/&gt;}"
  s="${s//\"/&quot;}"
  s="${s//\'/&apos;}"
  printf '%s' "$s"
}

resolve_binary() {
  local candidate="${1:-}"
  if [[ -n "$candidate" && -d "$candidate" && -x "${candidate}/Contents/MacOS/ondee" ]]; then
    candidate="${candidate}/Contents/MacOS/ondee"
  fi
  if [[ -z "$candidate" ]]; then
    local script_dir
    script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    if [[ -x "${script_dir}/ondee.app/Contents/MacOS/ondee" ]]; then
      candidate="${script_dir}/ondee.app/Contents/MacOS/ondee"
    elif [[ -x "${script_dir}/ondee" ]]; then
      candidate="${script_dir}/ondee"
    elif command -v ondee >/dev/null 2>&1; then
      candidate="$(command -v ondee)"
    else
      echo "Error: ondee binary not found. Pass the path explicitly: $0 install /path/to/ondee.app" >&2
      exit 1
    fi
  fi

  if [[ ! -f "$candidate" || ! -x "$candidate" ]]; then
    echo "Error: executable not found or not executable: $candidate" >&2
    exit 1
  fi

  local dir base
  dir="$(cd "$(dirname "$candidate")" && pwd -P)"
  base="$(basename "$candidate")"
  printf '%s/%s' "$dir" "$base"
}

stop_agent() {
  launchctl bootout "$SERVICE" >/dev/null 2>&1 || true
}

start_agent() {
  if [[ ! -f "$PLIST_PATH" ]]; then
    echo "Error: $PLIST_PATH does not exist. Run '$0 install [binary-path]' first." >&2
    exit 1
  fi
  launchctl enable "$SERVICE" >/dev/null 2>&1 || true
  stop_agent
  launchctl bootstrap "$DOMAIN" "$PLIST_PATH"
  echo "Started ${LABEL} (${SERVICE})."
}

install_agent() {
  local bin_path escaped_bin
  bin_path="$(resolve_binary "${1:-}")"
  escaped_bin="$(xml_escape "$bin_path")"

  mkdir -p "$PLIST_DIR"
  umask 077
  cat >"$PLIST_PATH" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>${LABEL}</string>
  <key>ProgramArguments</key>
  <array>
    <string>${escaped_bin}</string>
    <string>--background</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <false/>
</dict>
</plist>
EOF
  chmod 600 "$PLIST_PATH"
  echo "Installed ${PLIST_PATH} -> ${bin_path}"
  start_agent
}

cmd="${1:-}"
case "$cmd" in
  install)
    install_agent "${2:-}"
    ;;
  start)
    start_agent
    ;;
  stop)
    stop_agent
    echo "Stopped ${LABEL}."
    ;;
  restart)
    start_agent
    ;;
  status)
    if launchctl print "$SERVICE" >/dev/null 2>&1; then
      launchctl print "$SERVICE" | grep -E 'state =|pid =|program =' || true
    else
      echo "${LABEL} is not loaded."
      exit 1
    fi
    ;;
  uninstall)
    stop_agent
    launchctl disable "$SERVICE" >/dev/null 2>&1 || true
    rm -f "$PLIST_PATH"
    echo "Uninstalled ${LABEL}."
    ;;
  *)
    usage
    exit 1
    ;;
esac
