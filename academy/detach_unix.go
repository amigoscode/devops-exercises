//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach lets the background updater outlive the command that started it, and keeps
// it out of the terminal's Ctrl-C.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
