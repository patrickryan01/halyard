#!/bin/bash
# vendor-office.sh HEARTH_CHECKOUT: copies the editor bundles, styles and converters Halyard's offline Documents, Sheets and Slides run on from a Hearth
# checkout, pinned to its HEAD, into internal/office. Run it on a clean Hearth checkout of a release tag. The licenses that ship with the bundles come along.
set -euo pipefail
H=${1:?path to a Hearth checkout}; D=$(cd "$(dirname "$0")/.." && pwd)/internal/office; S=$H/internal/web/static
[ -z "$(git -C "$H" status --porcelain internal/web/static ui/src/styles internal/docexport)" ] || { echo "Hearth checkout has local changes in the vendored paths" >&2; exit 1; }
mkdir -p "$D/static"
for f in ui.js editor.js live.js collab.js chrome.js richdoc.js math.js hearth.css favicon.svg favicon.ico inputtools.js sheets.js sheetsui.js deck.js slidesui.js spell.js \
  editor-licenses.txt richdoc-licenses.txt math-licenses.txt spell-licenses.txt emoji-licenses.txt; do [ -e "$S/$f" ] && cp "$S/$f" "$D/static/$f"; done
rm -rf "$D/static/katex" "$D/static/spell" "$D/static/fonts"; cp -r "$S/katex" "$S/spell" "$S/fonts" "$D/static/"
C=$H/ui/src/styles
T=$C/tokens.css; [ -e "$T" ] || T=$H/ui/src/vendor/ember-ui/tokens.css # Hearth moved its tokens into the shared ui library in 2.56.57
cat "$T" "$C/app.css" "$C/house.css" "$C/system.css" "$C/finish.css" "$C/fill.css" $( [ -e "$C/editors.css" ] && echo "$C/editors.css" ) "$C/controls.css" > "$D/static/shell.css"

mkdir -p "$D/docexport"; for f in "$H"/internal/docexport/*.go; do case $f in *_test.go) ;; *) cp "$f" "$D/docexport/";; esac; done
printf 'Hearth %s (%s)\nrefresh with tools/vendor-office.sh\n' "$(git -C "$H" rev-parse HEAD)" "$(git -C "$H" log -1 --format=%cs)" > "$D/static/VENDOR.txt"
echo vendored from $(git -C "$H" rev-parse --short HEAD)

# Sheets and Slides: the file converters and the formula engine are Hearth's Go packages, copied with their tests and their one import path changed.
# moves.go carries comments pinned to cells, which a file on this computer does not have, so it stays behind.
M=github.com/patrickryan01/halyard/internal/office
for p in sheets slides; do
  rm -rf "$D/$p"; mkdir -p "$D/$p"
  for f in "$H"/internal/$p/*.go; do [ "$(basename "$f")" = moves.go ] || cp "$f" "$D/$p/"; done
  [ -d "$H/internal/$p/testdata" ] && cp -r "$H/internal/$p/testdata" "$D/$p/"
  sed -i "s#github.com/Embernet-ai/hearth/internal/#$M/#g" "$D"/$p/*.go
done
# the shared test vectors the two packages' tests read (the page's own rebase code is tested against the same files)
mkdir -p "$D/collab/testdata"; cp "$H"/internal/collab/testdata/sheet-vectors.json "$H"/internal/collab/testdata/deck-vectors.json "$D/collab/testdata/"
# the formula engine for the page, built from the copy above, with the Go toolchain's own wasm_exec.js (they must match)
R=$(cd "$D/.." && cd .. && pwd)
mkdir -p "$R/cmd/sheetswasm"; sed "s#github.com/Embernet-ai/hearth/internal/sheets#$M/sheets#" "$H/cmd/sheetswasm/main.go" > "$R/cmd/sheetswasm/main.go"
( cd "$R" && GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$D/static/sheets.wasm" ./cmd/sheetswasm )
install -m 0644 "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$D/static/wasm_exec.js"
echo wasm $(stat -c %s "$D/static/sheets.wasm") bytes
