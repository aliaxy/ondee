#!/usr/bin/env bash
# Reversible debloat script for Xiaomi XiaoAI Touch Screen Speaker (LX04, SP5.5).
# Disables non-core packages via `pm disable-user` without modifying /system.
#
# Usage:
#   ./scripts/lx04-debloat.sh           # disable safe non-core packages
#   ./scripts/lx04-debloat.sh --restore # re-enable all listed packages
set -euo pipefail

ADB="${ADB:-adb}"
MODE="${1:-disable}"

# IMPORTANT: Never disable com.gkid.gkidshow (SP5.5 hooks it as the 3rd-party app launcher),
# com.xiaomi.micolauncher, MiVpmService, or com.xiaomi.mico.mqtt.service.application.
PACKAGES=(
  tv.danmaku.bili
  com.qiyi.video.speaker
  com.xiaomi.mico.gallery
  com.mediatek.mtklogger
  com.mediatek.mtklogger.proxy
  com.mediatek.engineermode
  com.mediatek.bluetooth.dtt
  com.mediatek.duraspeed
)

if ! command -v "$ADB" >/dev/null 2>&1; then
  echo "error: adb not found (set ADB=/path/to/adb or enter 'devenv --profile android shell')" >&2
  exit 1
fi

"$ADB" get-state >/dev/null

case "$MODE" in
  disable)
    for pkg in "${PACKAGES[@]}"; do
      printf 'disabling %-40s -> ' "$pkg"
      "$ADB" shell pm disable-user --user 0 "$pkg" || true
    done
    ;;
  --restore | restore)
    for pkg in "${PACKAGES[@]}"; do
      printf 'enabling  %-40s -> ' "$pkg"
      "$ADB" shell pm enable "$pkg" || true
    done
    ;;
  *)
    echo "usage: $0 [--restore]" >&2
    exit 2
    ;;
esac

echo "--- currently disabled packages ---"
"$ADB" shell pm list packages -d
