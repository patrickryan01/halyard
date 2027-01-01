#!/bin/sh
# Builds halyard_<version>_amd64.deb. Run it in a Debian container that has Go and the GTK and WebKit headers (see packaging/build.sh deb),
# from the root of the source tree, with HALYARD_VERSION set. The deb lands in the directory given as the first argument.
set -eu
V=${HALYARD_VERSION:?HALYARD_VERSION}; OUT=${1:?output directory}
export CGO_ENABLED=1
LDF=$(sh packaging/common/build-flags.sh)
R=$(mktemp -d); trap 'rm -rf "$R"' EXIT
mkdir -p "$R/usr/bin" "$R/usr/share/applications" "$R/usr/share/icons/hicolor/scalable/apps" "$R/usr/share/icons/hicolor/512x512/apps" "$R/usr/share/icons/hicolor/256x256/apps" "$R/usr/share/icons/hicolor/16x16/apps" "$R/usr/share/icons/hicolor/32x32/apps" "$R/usr/share/icons/hicolor/48x48/apps" "$R/usr/share/icons/hicolor/64x64/apps" "$R/usr/share/icons/hicolor/128x128/apps" "$R/usr/share/doc/halyard" "$R/DEBIAN"
go build -trimpath -tags "desktop,production,webkit2_41" -ldflags "$LDF" -o "$R/usr/bin/halyard" ./cmd/halyard
CGO_ENABLED=0 go build -trimpath -ldflags "$LDF" -o "$R/usr/bin/halyardd" ./cmd/halyardd
CGO_ENABLED=0 go build -trimpath -ldflags "$LDF" -o "$R/usr/bin/halyardctl" ./cmd/halyardctl
install -m644 packaging/common/halyard.desktop "$R/usr/share/applications/halyard.desktop"
install -m644 packaging/common/halyard.svg "$R/usr/share/icons/hicolor/scalable/apps/halyard.svg"
install -m644 packaging/common/halyard-512.png "$R/usr/share/icons/hicolor/512x512/apps/halyard.png"
install -m644 packaging/common/halyard-256.png "$R/usr/share/icons/hicolor/256x256/apps/halyard.png"
install -m644 packaging/common/halyard-16.png "$R/usr/share/icons/hicolor/16x16/apps/halyard.png"
install -m644 packaging/common/halyard-32.png "$R/usr/share/icons/hicolor/32x32/apps/halyard.png"
install -m644 packaging/common/halyard-48.png "$R/usr/share/icons/hicolor/48x48/apps/halyard.png"
install -m644 packaging/common/halyard-64.png "$R/usr/share/icons/hicolor/64x64/apps/halyard.png"
install -m644 packaging/common/halyard-128.png "$R/usr/share/icons/hicolor/128x128/apps/halyard.png"
install -m644 LICENSE "$R/usr/share/doc/halyard/copyright"
SIZE=$(du -sk "$R/usr" | cut -f1)
cat > "$R/DEBIAN/control" <<CTL
Package: halyard
Version: $V
Architecture: amd64
Maintainer: Fireball Industries <patrick@fireballz.ai>
Installed-Size: $SIZE
Depends: libgtk-3-0, libwebkit2gtk-4.1-0, libsecret-1-0, xdg-utils, fonts-dejavu-core
Section: mail
Priority: optional
Homepage: https://github.com/patrickryan01/halyard
Description: Halyard, a modular mail client for Google, Microsoft 365 and self-hosted mail
 Halyard is a mail client written in Go with a web interface in a native window. Google, Microsoft 365
 and self-hosted (IMAP, SMTP and JMAP) accounts sit behind one plugin interface, with threads, full text
 search, snooze, undo send, an offline cache, PDF tools and a read and write MCP server on this computer.
CTL
# The one line installer (packaging/install.sh) adds a systemd timer and a marker beside the package. Removing the package takes them too, so a
# removed Halyard leaves no timer calling a program that is gone. An upgrade keeps them.
cat > "$R/DEBIAN/postrm" <<'PR'
#!/bin/sh
set -e
case "$1" in
remove|purge)
  if [ -d /run/systemd/system ]; then systemctl disable --now halyard-update.timer >/dev/null 2>&1 || true; fi
  rm -f /etc/systemd/system/halyard-update.timer /etc/systemd/system/halyard-update.service
  rm -rf /usr/share/halyard
  if [ -d /run/systemd/system ]; then systemctl daemon-reload >/dev/null 2>&1 || true; fi ;;
esac
exit 0
PR
chmod 755 "$R/DEBIAN/postrm"
mkdir -p "$OUT"
dpkg-deb --root-owner-group -Zxz --build "$R" "$OUT/halyard_${V}_amd64.deb" >/dev/null
echo "$OUT/halyard_${V}_amd64.deb"
