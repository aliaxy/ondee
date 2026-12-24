#!/usr/bin/env bash
# Package a built macOS ondee binary into a double-click-ready LSUIElement menu-bar ondee.app bundle.
set -euo pipefail

if [[ $# -lt 3 ]]; then
  echo "Usage: $0 <binary-path> <version> <output-app-dir>" >&2
  exit 1
fi

BIN_PATH="$1"
VERSION="$2"
APP_DIR="$3"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

if [[ ! -f "$BIN_PATH" ]]; then
  echo "Error: binary not found: $BIN_PATH" >&2
  exit 1
fi

rm -rf "$APP_DIR"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"

cp "$BIN_PATH" "${APP_DIR}/Contents/MacOS/ondee"
chmod 755 "${APP_DIR}/Contents/MacOS/ondee"

(cd "${ROOT_DIR}/server" && go run ./cmd/gen-icns -o "${APP_DIR}/Contents/Resources/ondee.icns")

cat >"${APP_DIR}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
  <key>CFBundleDisplayName</key>
  <string>ondee</string>
  <key>CFBundleExecutable</key>
  <string>ondee</string>
  <key>CFBundleIconFile</key>
  <string>ondee</string>
  <key>CFBundleIdentifier</key>
  <string>dev.ondee.server</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>ondee</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleVersion</key>
  <string>${VERSION}</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>LSUIElement</key>
  <true/>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

echo "Built ${APP_DIR} (v${VERSION}, LSUIElement=true)"
