//go:build tools

package mobile

// gomobile bind needs golang.org/x/mobile in the module graph.
import _ "golang.org/x/mobile/bind"
