//go:build !windows

package defaultapp

import "os/exec"

func hide(*exec.Cmd) {}
