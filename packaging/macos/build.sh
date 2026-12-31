#!/bin/sh
# Builds Halyard for macOS, on a Mac with Xcode's command line tools and Go. One universal app (Apple silicon and Intel) in a zip and a disk image.
#   packaging/macos/build.sh VERSION OUTDIR
# Run from anywhere inside the repo. The program is signed ad hoc so it runs on Apple silicon; a Developer ID signature and notarization are a
# separate step that waits on the Apple Developer enrollment, and until then the build is for testing, not for a release.
set -eu
V=${1:?version}; OUT=${2:?outdir}
cd "$(dirname "$0")/../.."
MINV=12.0
LDF=$(HALYARD_VERSION=$V sh packaging/common/build-flags.sh)
W=$OUT/work; APP=$OUT/Halyard.app
rm -rf "$W" "$APP"; mkdir -p "$W" "$APP/Contents/MacOS" "$APP/Contents/Resources"

# cgo is the window (Cocoa and WebKit), so each architecture is built with its own clang target; the command line pieces need no cgo
for A in arm64 amd64; do
  CA=$A; [ "$A" = amd64 ] && CA=x86_64
  GOOS=darwin GOARCH=$A CGO_ENABLED=1 CC="clang -arch $CA" CGO_CFLAGS="-mmacosx-version-min=$MINV" CGO_LDFLAGS="-mmacosx-version-min=$MINV -framework UniformTypeIdentifiers" \
    go build -trimpath -tags "desktop,production" -ldflags "$LDF" -o "$W/halyard-$A" ./cmd/halyard
  GOOS=darwin GOARCH=$A CGO_ENABLED=0 go build -trimpath -ldflags "$LDF" -o "$W/halyardd-$A" ./cmd/halyardd
  GOOS=darwin GOARCH=$A CGO_ENABLED=0 go build -trimpath -ldflags "$LDF" -o "$W/halyardctl-$A" ./cmd/halyardctl
done
for N in halyard halyardd halyardctl; do lipo -create -output "$APP/Contents/MacOS/$N" "$W/$N-arm64" "$W/$N-amd64"; done

# the icon, from the same art every other package uses
IS=$W/halyard.iconset; mkdir -p "$IS"
for S in 16 32 64 128 256 512; do sips -z $S $S packaging/common/halyard-512.png --out "$IS/s$S.png" >/dev/null; done
cp "$IS/s16.png" "$IS/icon_16x16.png"; cp "$IS/s32.png" "$IS/icon_16x16@2x.png"; cp "$IS/s32.png" "$IS/icon_32x32.png"; cp "$IS/s64.png" "$IS/icon_32x32@2x.png"
cp "$IS/s128.png" "$IS/icon_128x128.png"; cp "$IS/s256.png" "$IS/icon_128x128@2x.png"; cp "$IS/s256.png" "$IS/icon_256x256.png"; cp "$IS/s512.png" "$IS/icon_256x256@2x.png"; cp "$IS/s512.png" "$IS/icon_512x512.png"
rm -f "$IS"/s*.png; iconutil -c icns "$IS" -o "$APP/Contents/Resources/halyard.icns"
sed "s/@VERSION@/$V/g" packaging/macos/Info.plist.in > "$APP/Contents/Info.plist"
plutil -lint "$APP/Contents/Info.plist" >/dev/null

codesign --force --sign - "$APP/Contents/MacOS/halyardd" "$APP/Contents/MacOS/halyardctl"
codesign --force --sign - --deep "$APP"
codesign --verify --deep --strict "$APP"
ditto -c -k --keepParent "$APP" "$OUT/halyard-$V-macos.zip"
mkdir -p "$W/dmg" && cp -R "$APP" "$W/dmg/" && ln -s /Applications "$W/dmg/Applications"
hdiutil create -quiet -volname Halyard -srcfolder "$W/dmg" -ov -format UDZO "$OUT/halyard-$V-macos.dmg"
( cd "$OUT" && shasum -a 256 "halyard-$V-macos.zip" "halyard-$V-macos.dmg" > "halyard-$V-macos.sha256" )
lipo -archs "$APP/Contents/MacOS/halyard"
ls -la "$OUT"
