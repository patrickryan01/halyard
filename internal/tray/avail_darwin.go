//go:build darwin

package tray

// Available is false on a Mac: the window already lives in the Dock with its menu bar, and a second menu bar item would need the main thread
// the window's own event loop holds.
func Available() bool { return false }
