//go:build !linux && !windows

package localfs

import (
	"os/exec"
	"strings"
)

// trash on macOS asks Finder, which uses the person's Trash; the path travels as an argument, never inside the script text.
func trash(p string) error {
	out, err := exec.Command("osascript", "-e", "on run argv", "-e", `tell application "Finder" to delete (POSIX file (item 1 of argv))`, "-e", "end run", p).CombinedOutput()
	if err != nil {
		_ = strings.TrimSpace(string(out))
		return ErrNoTrash
	}
	return nil
}
