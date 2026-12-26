#!/usr/bin/env bash
# Package an existing macOS ondee.app bundle into a compressed UDZO .dmg with an Applications drag target.
set -euo pipefail

if [[ $# -lt 3 ]]; then
  echo "Usage: $0 <ondee.app-path> <version> <output-dmg-path>" >&2
  exit 1
fi

APP_PATH="$1"
VERSION="$2"
OUT_DMG="$3"

if [[ ! -d "$APP_PATH" || ! -x "${APP_PATH}/Contents/MacOS/ondee" ]]; then
  echo "Error: valid ondee.app bundle not found at ${APP_PATH}" >&2
  exit 1
fi

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

cp -R "$APP_PATH" "${STAGE}/ondee.app"
ln -s /Applications "${STAGE}/Applications"

mkdir -p "$(dirname "$OUT_DMG")"
rm -f "$OUT_DMG"

hdiutil create \
  -volname "ondee ${VERSION}" \
  -srcfolder "$STAGE" \
  -ov \
  -format UDZO \
  "$OUT_DMG"

echo "Built ${OUT_DMG} (v${VERSION})"
