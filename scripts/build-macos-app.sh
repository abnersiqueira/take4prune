#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
DIST_DIR="$ROOT_DIR/dist"
APP_BUNDLE="$DIST_DIR/Take4Prune.app"
CONTENTS="$APP_BUNDLE/Contents"
VERSION="$(sed -n 's/^const Version = "\(.*\)"$/\1/p' "$ROOT_DIR/core/internal/config/config.go")"
[ -n "$VERSION" ] || { echo "Version not found in config.go" >&2; exit 1; }

echo "==> Building Take4Prune Go core engine (macOS)..."
mkdir -p "$ROOT_DIR/build" "$DIST_DIR"
(
  cd "$ROOT_DIR/core"
  GOCACHE="${GOCACHE:-/tmp/take4prune-go-build}" CGO_ENABLED=0 go build -ldflags="-s -w" -o "$ROOT_DIR/build/take4prune-core" ./cmd/take4prune
)

echo "==> Building Take4Prune SwiftUI macOS app..."
SDK_PATH=""
if [ -d "/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk" ]; then
  SDK_PATH="/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk"
else
  SDK_PATH="$(xcrun --show-sdk-path)"
fi

ARCH="$(uname -m)"
TARGET="${ARCH}-apple-macosx14.0"
SWIFT_BIN="$ROOT_DIR/build/Take4Prune-ui"

swiftc -O -parse-as-library \
  -target "$TARGET" \
  -sdk "$SDK_PATH" \
  "$ROOT_DIR"/apps/macos/Sources/Take4Prune/*.swift \
  "$ROOT_DIR"/apps/macos/Sources/Take4Prune/Views/*.swift \
  -o "$SWIFT_BIN"

echo "==> Packaging $APP_BUNDLE..."
rm -rf "$APP_BUNDLE"
mkdir -p "$CONTENTS/MacOS" "$CONTENTS/Helpers" "$CONTENTS/Resources"

cp "$SWIFT_BIN" "$CONTENTS/MacOS/Take4Prune"
cp "$ROOT_DIR/build/take4prune-core" "$CONTENTS/Helpers/take4prune"
chmod +x "$CONTENTS/MacOS/Take4Prune" "$CONTENTS/Helpers/take4prune"

if [ -f "$ROOT_DIR/apps/macos/Resources/AppIcon.icns" ]; then
  cp "$ROOT_DIR/apps/macos/Resources/AppIcon.icns" "$CONTENTS/Resources/AppIcon.icns"
fi

cat > "$CONTENTS/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleDevelopmentRegion</key>
    <string>en</string>
    <key>CFBundleDisplayName</key>
    <string>Take4Prune</string>
    <key>CFBundleExecutable</key>
    <string>Take4Prune</string>
    <key>CFBundleIconFile</key>
    <string>AppIcon</string>
    <key>CFBundleIdentifier</key>
    <string>com.take4.prune</string>
    <key>CFBundleInfoDictionaryVersion</key>
    <string>6.0</string>
    <key>CFBundleName</key>
    <string>Take4Prune</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleShortVersionString</key>
    <string>$VERSION</string>
    <key>CFBundleVersion</key>
    <string>3</string>
    <key>LSApplicationCategoryType</key>
    <string>public.app-category.developer-tools</string>
    <key>LSMinimumSystemVersion</key>
    <string>14.0</string>
    <key>LSUIElement</key>
    <true/>
    <key>NSAppleEventsUsageDescription</key>
    <string>Take4Prune uses Finder to move the items you choose to the Trash. / O Take4Prune usa o Finder para mover para a Lixeira os itens que você escolher.</string>
    <key>NSHighResolutionCapable</key>
    <true/>
</dict>
</plist>
PLIST

echo "==> Ad-hoc code signing $APP_BUNDLE..."
codesign --force --deep --sign - "$APP_BUNDLE"

echo "==> Done! Bundle size:"
du -sh "$APP_BUNDLE"
echo "    Launch with: open \"$APP_BUNDLE\""
