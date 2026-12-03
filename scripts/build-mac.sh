#!/bin/sh
# Builds "Fourfold.app", a double-clickable macOS app, in ./build.
# The app is universal: it runs natively on both Apple silicon and Intel Macs.
# Requires Go and the Xcode command-line tools (for clang, lipo and iconutil).
set -eu

cd "$(dirname "$0")/.."
APP="build/Fourfold.app"
VERSION="1.0"

rm -rf "$APP" build/AppIcon.iconset
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

echo "Compiling for Apple silicon and Intel…"
for arch in arm64 amd64; do
	GOOS=darwin GOARCH=$arch CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o "build/fourfold-$arch" ./cmd/fourfold
done
lipo -create -output "$APP/Contents/MacOS/fourfold" build/fourfold-arm64 build/fourfold-amd64
rm build/fourfold-arm64 build/fourfold-amd64

echo "Making the icon…"
# Absolute path: inside an .app bundle the windowing layer switches the working folder to Resources.
"$APP/Contents/MacOS/fourfold" -write-iconset "$PWD/build/AppIcon.iconset"
iconutil -c icns build/AppIcon.iconset -o "$APP/Contents/Resources/AppIcon.icns"
rm -rf build/AppIcon.iconset

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Fourfold</string>
	<key>CFBundleDisplayName</key><string>Fourfold</string>
	<key>CFBundleIdentifier</key><string>local.fourfold</string>
	<key>CFBundleExecutable</key><string>fourfold</string>
	<key>CFBundleIconFile</key><string>AppIcon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>${VERSION}</string>
	<key>CFBundleVersion</key><string>${VERSION}</string>
	<key>LSMinimumSystemVersion</key><string>11.0</string>
	<key>NSHighResolutionCapable</key><true/>
	<key>LSApplicationCategoryType</key><string>public.app-category.education</string>
</dict>
</plist>
PLIST

# Sign ad hoc so macOS will open it. (Sharing it with other Macs needs an Apple Developer ID.)
codesign --force --deep --sign - "$APP" >/dev/null 2>&1 || true

echo "Built $APP"
echo "Open it with:  open \"$APP\"   (or drag it into Applications)"
