//go:build windows

package defaultapp

import (
	"os/exec"
	"syscall"
)

// hide keeps a console window from flashing when the window program runs a helper.
func hide(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
