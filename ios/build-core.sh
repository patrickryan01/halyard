#!/bin/sh
# Builds the Halyard core for iPhone and iPad as an xcframework with gomobile. Run on the Mac mini from the repository root.
set -eu
cd "$(dirname "$0")/.."
mkdir -p ios/Core
go install golang.org/x/mobile/cmd/gomobile@"$(go list -m -f '{{.Version}}' golang.org/x/mobile)" golang.org/x/mobile/cmd/gobind@"$(go list -m -f '{{.Version}}' golang.org/x/mobile)"
LDF=$(HALYARD_VERSION="${HALYARD_VERSION:-dev}" sh packaging/common/build-flags.sh)
"$(go env GOPATH)/bin/gomobile" bind -target=ios,iossimulator -ldflags "$LDF" -prefix Halyard -o ios/Core/Halyardcore.xcframework github.com/patrickryan01/halyard/mobile
