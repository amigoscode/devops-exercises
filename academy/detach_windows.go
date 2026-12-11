package main

import (
	"os/exec"
	"syscall"
)

// detach lets the background updater outlive the command that started it, without
// a console window of its own.
func detach(cmd *exec.Cmd) {
	const detachedProcess, newProcessGroup = 0x00000008, 0x00000200
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | newProcessGroup, HideWindow: true}
}
