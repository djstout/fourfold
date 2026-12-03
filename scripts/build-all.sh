#!/bin/sh
# Builds Fourfold for every supported platform into ./dist:
#
#   fourfold-macos-arm64        macOS, Apple silicon
#   fourfold-macos-amd64        macOS, Intel
#   Fourfold-macOS.zip          the universal macOS app (both of the above in one .app)
#   fourfold-windows-amd64.exe  Windows, x86-64
#   fourfold-linux-amd64        Linux, x86-64
#
# Run on a Mac with Go and the Xcode command-line tools. The Linux build needs
# Docker, because Ebitengine links against the Linux OpenGL and X11 libraries.
set -eu

cd "$(dirname "$0")/.."
OUT=dist
LDFLAGS="-s -w"
rm -rf "$OUT"
mkdir -p "$OUT"

echo "macOS, Apple silicon…"
GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -trimpath -ldflags "$LDFLAGS" -o "$OUT/fourfold-macos-arm64" ./cmd/fourfold

echo "macOS, Intel…"
GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 go build -trimpath -ldflags "$LDFLAGS" -o "$OUT/fourfold-macos-amd64" ./cmd/fourfold

echo "Windows, x86-64…"
# -H=windowsgui: open without a console window behind the app.
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$LDFLAGS -H=windowsgui" -o "$OUT/fourfold-windows-amd64.exe" ./cmd/fourfold

if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
	echo "Linux, x86-64 (in Docker)…"
	# A native arm64 container cross-compiles to x86-64; running the Go compiler
	# itself under x86-64 emulation crashes.
	docker run --rm --platform "linux/$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')" \
		-v "$PWD":/src -v "$(go env GOMODCACHE)":/go/pkg/mod -w /src golang:1.27.4-bookworm sh -c '
		set -e
		dpkg --add-architecture amd64
		apt-get update -qq >/dev/null
		apt-get install -y -qq --no-install-recommends crossbuild-essential-amd64 pkg-config \
			libgl1-mesa-dev:amd64 libxcursor-dev:amd64 libxi-dev:amd64 libxinerama-dev:amd64 \
			libxrandr-dev:amd64 libxxf86vm-dev:amd64 >/dev/null 2>&1
		CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC=x86_64-linux-gnu-gcc \
			PKG_CONFIG_PATH=/usr/lib/x86_64-linux-gnu/pkgconfig \
			go build -buildvcs=false -trimpath -ldflags "-s -w" -o dist/fourfold-linux-amd64 ./cmd/fourfold'
else
	echo "Skipping Linux: Docker is not running."
fi

echo "macOS app (universal)…"
scripts/build-mac.sh >/dev/null
ditto -c -k --keepParent build/Fourfold.app "$OUT/Fourfold-macOS.zip"

echo
echo "Built:"
ls -lh "$OUT" | tail -n +2
