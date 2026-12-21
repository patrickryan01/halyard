#!/bin/bash
# vendor-office.sh HEARTH_CHECKOUT: copies the editor bundles, styles and converters Halyard's offline Documents, Sheets and Slides run on from a Hearth
# checkout, pinned to its HEAD, into internal/office. Run it on a clean Hearth checkout of a release tag. The licenses that ship with the bundles come along.
set -euo pipefail
H=${1:?path to a Hearth checkout}; D=$(cd "$(dirname "$0")/.." && pwd)/internal/office; S=$H/internal/web/static
[ -z "$(git -C "$H" status --porcelain internal/web/static ui/src/styles internal/docexport)" ] || { echo "Hearth checkout has local changes in the vendored paths" >&2; exit 1; }
mkdir -p "$D/static"
# Sheets and Slides add sheets.js sheetsui.js sheets.wasm and deck.js slidesui.js here as their offline editors land (phases C2 and C3)
for f in ui.js editor.js live.js collab.js chrome.js richdoc.js math.js hearth.css favicon.svg favicon.ico \
  editor-licenses.txt richdoc-licenses.txt math-licenses.txt spell-licenses.txt emoji-licenses.txt; do [ -e "$S/$f" ] && cp "$S/$f" "$D/static/$f"; done
rm -rf "$D/static/katex" "$D/static/spell"; cp -r "$S/katex" "$S/spell" "$D/static/"
C=$H/ui/src/styles
cat "$C/tokens.css" "$C/app.css" "$C/house.css" "$C/system.css" "$C/finish.css" "$C/fill.css" "$C/controls.css" > "$D/static/shell.css"

mkdir -p "$D/docexport"; for f in "$H"/internal/docexport/*.go; do case $f in *_test.go) ;; *) cp "$f" "$D/docexport/";; esac; done
printf 'Hearth %s (%s)\nrefresh with tools/vendor-office.sh\n' "$(git -C "$H" rev-parse HEAD)" "$(git -C "$H" log -1 --format=%cs)" > "$D/static/VENDOR.txt"
echo vendored from $(git -C "$H" rev-parse --short HEAD)
