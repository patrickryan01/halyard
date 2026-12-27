#!/bin/bash
# vendor-office.sh HEARTH_CHECKOUT: copies the editor bundles, styles and converters Halyard's offline Documents, Sheets and Slides run on from a Hearth
# checkout, pinned to its HEAD, into internal/office. Run it on a clean Hearth checkout of a release tag. The licenses that ship with the bundles come along.
set -euo pipefail
H=${1:?path to a Hearth checkout}; D=$(cd "$(dirname "$0")/.." && pwd)/internal/office; S=$H/internal/web/static
[ -z "$(git -C "$H" status --porcelain internal/web/static ui/src/styles internal/docexport internal/opc)" ] || { echo "Hearth checkout has local changes in the vendored paths" >&2; exit 1; }
mkdir -p "$D/static"
for f in ui.js editor.js live.js collab.js chrome.js richdoc.js math.js hearth.css favicon.svg favicon.ico inputtools.js sheets.js sheetsui.js deck.js slidesui.js spell.js scripting.js \
  editor-licenses.txt richdoc-licenses.txt math-licenses.txt spell-licenses.txt emoji-licenses.txt; do [ -e "$S/$f" ] && cp "$S/$f" "$D/static/$f"; done
rm -rf "$D/static/katex" "$D/static/spell" "$D/static/fonts"; cp -r "$S/katex" "$S/spell" "$S/fonts" "$D/static/"
C=$H/ui/src/styles
T=$C/tokens.css; [ -e "$T" ] || T=$H/ui/src/vendor/ember-ui/tokens.css # Hearth moved its tokens into the shared ui library in 2.56.57
cat "$T" "$C/app.css" "$C/house.css" "$C/system.css" "$C/finish.css" "$C/fill.css" $( [ -e "$C/editors.css" ] && echo "$C/editors.css" ) "$C/controls.css" > "$D/static/shell.css"

# A file on this computer has no Hearth records, so the editor's permission lists and its reference leave them out. The lines are matched whole, and the run stops if Hearth
# has changed them, so a new Hearth cannot slip a records permission into Halyard.
J="$D/static/scripting.js"
grep -q '^  var SCOPE_ORDER = \["doc.read", "doc.write", "records.read", "records.write", "fetch", "ui"\];$' "$J" || { echo "scripting.js: the scope list changed in Hearth, read it before vendoring" >&2; exit 1; }
grep -q '^    \["Hearth", "Hearth.tasks.list' "$J" || { echo "scripting.js: the reference row for Hearth records moved, read it before vendoring" >&2; exit 1; }
sed -i 's#^  var SCOPE_ORDER = .*#  var SCOPE_ORDER = ["doc.read", "doc.write", "fetch", "ui"];#; /^    \["Hearth", "Hearth.tasks.list/d' "$J"

mkdir -p "$D/docexport"; for f in "$H"/internal/docexport/*.go; do case $f in *_test.go) ;; *) cp "$f" "$D/docexport/";; esac; done
# the Office package helper the three converters write a changed file with (carry every untouched part through byte for byte), and the documents' test files that read it
rm -rf "$D/opc"; mkdir -p "$D/opc"; cp "$H"/internal/opc/*.go "$D/opc/"
[ -d "$H/internal/docexport/testdata" ] && { rm -rf "$D/docexport/testdata"; cp -r "$H/internal/docexport/testdata" "$D/docexport/"; }
for f in "$H"/internal/docexport/docxonto_test.go "$H"/internal/docexport/docxcarry_test.go "$H"/internal/docexport/docxgaps_test.go "$H"/internal/docexport/docxcover_test.go; do [ -e "$f" ] && cp "$f" "$D/docexport/"; done
sed -i "s#github.com/Embernet-ai/hearth/internal/#github.com/patrickryan01/halyard/internal/office/#g" "$D"/docexport/*.go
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
# The script runtime (QuickJS on wazero) is Hearth's package, the parts with no database in them: the sandbox, its limits, the scopes and the Utilities calls. The
# document side (the host over the open file, the sidecar store, the pages' routes) is Halyard's own, in internal/office/scripts*.go.
mkdir -p "$D/scripting"
for f in runtime.go runtime_test.go prelude.js prelude_doc.js scopes.go util.go; do cp "$H/internal/scripting/$f" "$D/scripting/$f"; done
sed -i "s#github.com/Embernet-ai/hearth/internal/#$M/#g" "$D"/scripting/*.go
# the shared test vectors the two packages' tests read (the page's own rebase code is tested against the same files)
mkdir -p "$D/collab/testdata"; cp "$H"/internal/collab/testdata/sheet-vectors.json "$H"/internal/collab/testdata/deck-vectors.json "$D/collab/testdata/"
# the formula engine for the page, built from the copy above, with the Go toolchain's own wasm_exec.js (they must match)
R=$(cd "$D/.." && cd .. && pwd)
mkdir -p "$R/cmd/sheetswasm"; sed "s#github.com/Embernet-ai/hearth/internal/sheets#$M/sheets#" "$H/cmd/sheetswasm/main.go" > "$R/cmd/sheetswasm/main.go"
# SKIP_WASM=1 leaves the formula engine's wasm as it is, for a pin where only the file converters changed and the formula engine's code did not
[ -n "${SKIP_WASM:-}" ] || ( cd "$R" && GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$D/static/sheets.wasm" ./cmd/sheetswasm )
[ -n "${SKIP_WASM:-}" ] || install -m 0644 "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$D/static/wasm_exec.js"
[ -n "${SKIP_WASM:-}" ] || echo wasm $(stat -c %s "$D/static/sheets.wasm") bytes
