// Package brand is the one place the product name lives, so a rename is one
// edit here plus the packaging variables.
package brand

import (
	"runtime"
	"runtime/debug"
)

const (
	Name = "Halyard"
	Slug = "halyard"
	ID   = "io.github.patrickryan01.halyard"
)

// Version is set at build time with -ldflags "-X .../internal/brand.Version=1.0.0".
var Version = "dev"

// Website is the official page for the app.
const Website = "https://github.com/patrickryan01/halyard"

// Owner holds the copyright on the app.
const Owner = "Fireball Industries LLC"

// Build describes the build itself: the source revision when the build carries one, the Go version, the system and the architecture.
func Build() string {
	b := runtime.Version() + " " + runtime.GOOS + "/" + runtime.GOARCH
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return s.Value[:7] + ", " + b
			}
		}
	}
	return b
}
