//go:build !windows

package platform

import "github.com/gen2brain/beeep"

// Notify raises a desktop notification through the system's notification service, and with sound on it beeps as it does.
func Notify(title, body string, sound bool) error {
	if sound {
		return beeep.Alert(title, body, "")
	}
	return beeep.Notify(title, body, "")
}
