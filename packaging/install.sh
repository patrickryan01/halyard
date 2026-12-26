#!/bin/sh
# Halyard installer for Linux. One line from the release page:
#
#   curl -fsSL https://github.com/patrickryan01/halyard/releases/latest/download/install.sh | sh
#
# It finds out whether this is an Arch, an rpm (Fedora, openSUSE, EmberRTOS Desktop) or a Debian (Ubuntu, Mint) system, downloads the matching
# package from the same release, checks it against the release's SHA256SUMS, and installs it with your package manager.
# Each release carries its own copy of this script with its own version written in, so the address of a release's install.sh installs that release.
#   HALYARD_VERSION=<version>   install that version instead (when you run the script from another release)
#   --dry-run               say what it would download and run, and change nothing
set -eu
VERSION=${HALYARD_VERSION:-@VERSION@}
REPO=${HALYARD_REPO:-patrickryan01/halyard}
BASE=${HALYARD_BASE_URL:-https://github.com/$REPO/releases/download/v$VERSION}
DRY=no
for a in "$@"; do [ "$a" = "--dry-run" ] && DRY=yes; done

say() { printf '%s\n' "$*"; }
die() { printf 'halyard install: %s\n' "$*" >&2; exit 1; }
case "$VERSION" in @*|"") die "this copy of the script has no version in it; fetch it from a release page, or set HALYARD_VERSION" ;; esac
[ "$(uname -s)" = Linux ] || die "this installer is for Linux; on Windows run the setup.exe from the release page"
case "$(uname -m)" in x86_64|amd64) ;; *) die "the packages are for 64 bit x86 (this is $(uname -m))" ;; esac

# which family is this?
ID=""; LIKE=""
if [ -r /etc/os-release ]; then ID=$(. /etc/os-release; printf '%s' "${ID:-}"); LIKE=$(. /etc/os-release; printf '%s' "${ID_LIKE:-}"); fi
FAMILY=""
for w in $ID $LIKE; do
  case "$w" in
    arch|archarm|manjaro|endeavouros|cachyos|emberarch) FAMILY=arch; break ;;
    fedora|rhel|centos|rocky|almalinux|opensuse*|suse|sles|sled|emberrtos*) FAMILY=rpm; break ;;
    debian|ubuntu|linuxmint|pop|raspbian|elementary|zorin) FAMILY=deb; break ;;
  esac
done
if [ -z "$FAMILY" ]; then
  if command -v pacman >/dev/null 2>&1; then FAMILY=arch
  elif command -v dnf >/dev/null 2>&1 || command -v zypper >/dev/null 2>&1; then FAMILY=rpm
  elif command -v apt-get >/dev/null 2>&1; then FAMILY=deb
  else die "could not tell which kind of system this is; download a package from https://github.com/$REPO/releases/tag/v$VERSION"; fi
fi
case $FAMILY in
  arch) PKG="halyard-$VERSION-1-x86_64.pkg.tar.zst" ;;
  rpm)  PKG="halyard-$VERSION-0.x86_64.rpm" ;;
  deb)  PKG="halyard_${VERSION}_amd64.deb" ;;
esac

if [ "$(id -u)" -eq 0 ]; then SUDO=""; elif command -v sudo >/dev/null 2>&1; then SUDO=sudo; else die "run this as root, or install sudo"; fi
case $FAMILY in
  arch) INSTALL="$SUDO pacman -U --noconfirm --needed" ;;
  deb)  INSTALL="$SUDO apt-get install -y" ;;
  rpm)
    if command -v transactional-update >/dev/null 2>&1; then INSTALL="$SUDO transactional-update -n pkg install"; NOTE="Restart to start using Halyard (this system installs by snapshot)."
    elif command -v zypper >/dev/null 2>&1; then INSTALL="$SUDO zypper --non-interactive --no-gpg-checks install"
    else INSTALL="$SUDO dnf install -y"; fi ;;
esac

say "Halyard $VERSION for $FAMILY: $PKG"
if [ $DRY = yes ]; then
  say "would download $BASE/$PKG"
  say "would download $BASE/SHA256SUMS and check the package against it"
  say "would run: $INSTALL <the checked package>"
  say "would turn on background updates (halyard-update.timer runs halyardctl self-update every six hours)"
  exit 0
fi

T=$(mktemp -d "${TMPDIR:-/var/tmp}/halyard.XXXXXX"); chmod 755 "$T"; trap 'rm -rf "$T"' EXIT
fetch() { if command -v curl >/dev/null 2>&1; then curl -fsSL -o "$2" "$1"; elif command -v wget >/dev/null 2>&1; then wget -q -O "$2" "$1"; else die "need curl or wget"; fi; }
fetch "$BASE/$PKG" "$T/$PKG" || die "could not download $BASE/$PKG"
fetch "$BASE/SHA256SUMS" "$T/SHA256SUMS" || die "could not download the checksums at $BASE/SHA256SUMS"
WANT=$(grep "  $PKG\$" "$T/SHA256SUMS" | cut -d' ' -f1)
[ -n "$WANT" ] || die "$PKG is not in the release's SHA256SUMS"
GOT=$(sha256sum "$T/$PKG" | cut -d' ' -f1)
[ "$WANT" = "$GOT" ] || die "the checksum of $PKG does not match the release (wanted $WANT, got $GOT); nothing was installed"
say "checksum ok"
chmod 644 "$T/$PKG"
# the package manager runs as another user in places, so it gets a path it can always read
$INSTALL "$T/$PKG"
# Updates: this box got Halyard from this script, so Halyard keeps itself current. A systemd timer runs "halyardctl self-update" as root every six
# hours. It downloads the newest release, checks it against the release's SHA256SUMS and installs it, and the next launch is the new version. The marker
# says which package family this was; a box with no marker got a distro package and its package manager does the updates.
$SUDO mkdir -p /usr/share/halyard
printf '%s\n' "$FAMILY" | $SUDO tee /usr/share/halyard/installer >/dev/null
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  $SUDO tee /etc/systemd/system/halyard-update.service >/dev/null <<'UNIT'
[Unit]
Description=Install the newest Halyard release
After=network-online.target
Wants=network-online.target
[Service]
Type=oneshot
ExecStart=/usr/bin/halyardctl self-update
UNIT
  $SUDO tee /etc/systemd/system/halyard-update.timer >/dev/null <<'UNIT'
[Unit]
Description=Check for a newer Halyard every six hours
[Timer]
OnBootSec=10min
OnUnitActiveSec=6h
RandomizedDelaySec=30min
Persistent=true
[Install]
WantedBy=timers.target
UNIT
  $SUDO systemctl daemon-reload
  $SUDO systemctl enable --now halyard-update.timer >/dev/null 2>&1 || say "Could not start the update timer; run: systemctl enable --now halyard-update.timer"
fi
say "Halyard $VERSION is installed. Open it from your application menu, or run: halyard"
[ -z "${NOTE:-}" ] || say "$NOTE"
