#!/bin/bash
# Build DeepMac.app and a distributable .dmg.
#
# Signing: this script applies an ad-hoc signature (`codesign --sign -`).
# That is enough to run locally on the build machine, but the bundle is NOT
# notarized. To distribute with Gatekeeper acceptance, replace the identity
# below with a Developer ID Application certificate and notarize:
#   codesign --force --deep --options runtime --sign "Developer ID Application: <TEAM>"
#   xcrun notarytool submit dist/DeepMac-0.1.0-arm64.dmg --keychain-profile <profile> --wait
#   xcrun stapler staple dist/DeepMac-0.1.0-arm64.dmg
set -euo pipefail
cd "$(dirname "$0")/.."

if [ "${1:-}" = "--release" ]; then
  shift
  exec ./scripts/release.sh "$@"
fi

VERSION="0.6.82"
APP_VERSION="$(sed -n 's/^const Version = "\([^"]*\)"/\1/p' internal/appui/app.go | head -1)"
PLIST_VERSION="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' resources/Info.plist 2>/dev/null || true)"
if [ "$APP_VERSION" != "$VERSION" ] || [ "$PLIST_VERSION" != "$VERSION" ]; then
  echo "version mismatch: package.sh=$VERSION app.go=$APP_VERSION Info.plist=$PLIST_VERSION" >&2
  exit 1
fi
ARCH="$(uname -m)"
APP="dist/DeepMac.app"
DMG="dist/DeepMac-${VERSION}-${ARCH}.dmg"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "==> building binary"
mkdir -p bin dist
go build -trimpath -ldflags "-s -w" -o bin/deepmac .

echo "==> generating icon"
mkdir -p "$TMP/AppIcon.iconset"
if [ -f internal/appui/renderassets/appicon.png ]; then
  cp internal/appui/renderassets/appicon.png "$TMP/icon-1024.png"
else
  go run ./cmd/icongen "$TMP/icon-1024.png"
fi
for size in 16 32 128 256 512; do
  sips -z $size $size "$TMP/icon-1024.png" --out "$TMP/AppIcon.iconset/icon_${size}x${size}.png" >/dev/null
  dbl=$((size * 2))
  sips -z $dbl $dbl "$TMP/icon-1024.png" --out "$TMP/AppIcon.iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$TMP/AppIcon.iconset" -o "$TMP/AppIcon.icns"

echo "==> assembling bundle"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp bin/deepmac "$APP/Contents/MacOS/deepmac"
cp resources/Info.plist "$APP/Contents/Info.plist"
cp "$TMP/AppIcon.icns" "$APP/Contents/Resources/AppIcon.icns"
codesign --force --deep --sign - "$APP" >/dev/null
codesign --verify --deep --strict "$APP"
echo "    signed (ad-hoc): $APP"

echo "==> packaging dmg"
rm -f "$DMG"
STAGE="$TMP/dmg"
mkdir -p "$STAGE"
cp -R "$APP" "$STAGE/"
ln -s /Applications "$STAGE/Applications"
hdiutil create -volname "DeepMac ${VERSION}" -srcfolder "$STAGE" -ov -format UDZO "$DMG" >/dev/null
echo "    wrote $DMG"
ls -lh "$DMG"
