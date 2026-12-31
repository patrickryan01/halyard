//go:build darwin

package api

import (
	"os/exec"
	"strings"
)

// platformLocale is the region macOS is set to (en_US), which an app started from the Dock does not get in its environment.
func platformLocale() string {
	out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
