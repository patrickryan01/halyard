#!/bin/sh
# Writes the Windows resources (the program icon and the version information with its FileDescription) into each command's folder as
# rsrc_windows_amd64.syso, so go build links them into the .exe. Windows reads the name in Default apps and Open with from the
# FileDescription, and the icon from the first icon in the program, so without these the list shows the file name "halyard" and a blank icon.
# The icon group is numbered 3 on purpose: the window library (Wails) loads the window's icon by that number, and a group with a name
# ("APP") is a different resource, so the title bar, Alt-Tab and the taskbar had no icon even though Explorer showed one on the file.
#   sh packaging/windows/winres.sh VERSION      (run from the repository root, with network access for go-winres)
set -eu
V=${1:?version}
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
GOBIN=${GOBIN:-$(go env GOPATH)/bin}
export GOBIN
[ -x "$GOBIN/go-winres" ] || go install github.com/tc-hib/go-winres@v0.3.3
mk() { # dir exe description
  d="$ROOT/cmd/$1"; w=$(mktemp -d)
  cp "$HERE/halyard.ico" "$w/icon.ico"
  cat > "$w/winres.json" <<J
{
  "RT_GROUP_ICON": { "#3": { "0000": "icon.ico" } },
  "RT_VERSION": {
    "#1": {
      "0000": {
        "fixed": { "file_version": "$V.0", "product_version": "$V.0" },
        "info": {
          "0409": {
            "CompanyName": "Fireball Industries",
            "FileDescription": "$3",
            "FileVersion": "$V",
            "InternalName": "$2",
            "LegalCopyright": "Copyright Fireball Industries",
            "OriginalFilename": "$2.exe",
            "ProductName": "Halyard",
            "ProductVersion": "$V"
          }
        }
      }
    }
  }
}
J
  (cd "$w" && "$GOBIN/go-winres" make --in winres.json --arch amd64 --out "$d/rsrc")
  rm -rf "$w"
}
mk halyard halyard "Halyard"
mk halyardd halyardd "Halyard background service"
mk halyardctl halyardctl "Halyard command line"
