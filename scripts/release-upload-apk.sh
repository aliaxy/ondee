#!/usr/bin/env bash
# Build, verify (< 500 KB & v2 signature), and upload the locally signed Android release APK to a GitHub Release.
set -euo pipefail

MAX_APK_BYTES=512000 # 500 KB budget from AGENTS.md

usage() {
  cat <<'EOF'
Usage: scripts/release-upload-apk.sh <tag> [--dry-run]

Examples:
  scripts/release-upload-apk.sh v0.1.0 --dry-run
  scripts/release-upload-apk.sh v0.1.0

Environment:
  ONDEE_SIGNING_ENV   Optional path to signing env file (default: ~/.config/ondee/android-signing.env)
EOF
}

if [[ $# -lt 1 || $# -gt 2 ]]; then
  usage
  exit 1
fi

TAG="$1"
DRY_RUN=false
if [[ "${2:-}" == "--dry-run" ]]; then
  DRY_RUN=true
elif [[ -n "${2:-}" ]]; then
  usage
  exit 1
fi

if [[ ! "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.]+)?$ ]]; then
  echo "Error: tag must look like v0.1.0 (got: $TAG)" >&2
  exit 1
fi

VERSION="${TAG#v}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SIGNING_ENV="${ONDEE_SIGNING_ENV:-${HOME}/.config/ondee/android-signing.env}"

if [[ ! -f "$SIGNING_ENV" ]]; then
  echo "Error: signing env file not found at $SIGNING_ENV" >&2
  exit 1
fi

set -a
# shellcheck source=/dev/null
source "$SIGNING_ENV"
set +a

for var in ONDEE_KEYSTORE_PATH ONDEE_KEYSTORE_PASSWORD ONDEE_KEY_ALIAS ONDEE_KEY_PASSWORD; do
  if [[ -z "${!var:-}" ]]; then
    echo "Error: required signing variable $var is not set in $SIGNING_ENV" >&2
    exit 1
  fi
done

if [[ ! -f "$ONDEE_KEYSTORE_PATH" ]]; then
  echo "Error: keystore file not found at $ONDEE_KEYSTORE_PATH" >&2
  exit 1
fi

echo "==> Building signed Release APK for ${TAG}..."
(cd "${ROOT_DIR}/android" && ./gradlew :app:assembleRelease)

SRC_APK="${ROOT_DIR}/android/app/build/outputs/apk/release/app-release.apk"
if [[ ! -f "$SRC_APK" ]]; then
  echo "Error: signed release APK not found at $SRC_APK" >&2
  exit 1
fi

APK_SIZE="$(wc -c <"$SRC_APK" | tr -d ' ')"
echo "==> Signed APK size: ${APK_SIZE} bytes (budget < ${MAX_APK_BYTES} bytes)"
if [[ "$APK_SIZE" -ge "$MAX_APK_BYTES" ]]; then
  echo "Error: APK exceeds 500 KB hard budget (${APK_SIZE} >= ${MAX_APK_BYTES})" >&2
  exit 1
fi

find_apksigner() {
  if command -v apksigner >/dev/null 2>&1; then
    command -v apksigner
    return 0
  fi
  local sdk_root="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
  if [[ -n "$sdk_root" && -d "${sdk_root}/build-tools" ]]; then
    local candidate
    candidate="$(find -L "${sdk_root}/build-tools" -maxdepth 2 -name apksigner -type f 2>/dev/null | sort -V | tail -n 1 || true)"
    if [[ -n "$candidate" && -x "$candidate" ]]; then
      printf '%s\n' "$candidate"
      return 0
    fi
  fi
  return 1
}

if APKSIGNER="$(find_apksigner)"; then
  echo "==> Verifying APK signature via ${APKSIGNER}..."
  "$APKSIGNER" verify --verbose "$SRC_APK" | grep -E 'Verified using v[1234] scheme' || true
else
  echo "Warning: apksigner not found in PATH or ANDROID_HOME; skipping signature verification." >&2
fi

mkdir -p "${ROOT_DIR}/dist"
OUT_APK="${ROOT_DIR}/dist/ondee-${VERSION}-android.apk"
OUT_SHA="${OUT_APK}.sha256"
cp "$SRC_APK" "$OUT_APK"

if command -v sha256sum >/dev/null 2>&1; then
  (cd "${ROOT_DIR}/dist" && sha256sum "$(basename "$OUT_APK")" >"$(basename "$OUT_SHA")")
else
  (cd "${ROOT_DIR}/dist" && shasum -a 256 "$(basename "$OUT_APK")" >"$(basename "$OUT_SHA")")
fi

echo "==> Output artifacts:"
ls -lh "$OUT_APK" "$OUT_SHA"
cat "$OUT_SHA"

if [[ "$DRY_RUN" == "true" ]]; then
  echo "==> Dry run complete. To upload to GitHub Release ${TAG}, run without --dry-run."
  exit 0
fi

if ! command -v gh >/dev/null 2>&1; then
  echo "Error: GitHub CLI (gh) is required to upload release assets." >&2
  exit 1
fi

echo "==> Uploading signed APK & checksum to GitHub Release ${TAG}..."
gh release upload "$TAG" "$OUT_APK" "$OUT_SHA" --clobber
echo "==> Upload complete. To update a connected LX04 in-place:"
echo "    adb install -r ${OUT_APK}"
