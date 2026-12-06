#!/usr/bin/env bash
# Builds Shelf for macOS or Linux into ./dist. Mirrors build.ps1 for non-Windows hosts.
set -euo pipefail

cd "$(dirname "$0")/.."
mkdir -p dist

echo "Building shelf CLI..."
go build -ldflags "-s -w" -o dist/shelf ./cmd/shelf

echo "Building shelf tray app..."
go build -ldflags "-s -w" -o dist/shelf-desktop ./cmd/shelf-desktop

if [ "$(uname -s)" = "Darwin" ]; then
  echo "Bundling Shelf.app..."
  app="dist/Shelf.app"
  rm -rf "$app" dist/icon.iconset
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" dist/icon.iconset
  cp dist/shelf-desktop "$app/Contents/MacOS/Shelf"
  for s in 16 32 128 256 512; do
    sips -z "$s" "$s" web/pwa/icon-512.png --out "dist/icon.iconset/icon_${s}x${s}.png" >/dev/null
    d=$((s * 2))
    sips -z "$d" "$d" web/pwa/icon-512.png --out "dist/icon.iconset/icon_${s}x${s}@2x.png" >/dev/null
  done
  iconutil -c icns dist/icon.iconset -o "$app/Contents/Resources/Shelf.icns"
  cat > "$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Shelf</string>
<key>CFBundleIdentifier</key><string>net.shelf.app</string>
<key>CFBundleExecutable</key><string>Shelf</string>
<key>CFBundleIconFile</key><string>Shelf</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>LSMinimumSystemVersion</key><string>11.0</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
  echo "Built dist/Shelf.app"
fi

ls -la dist
