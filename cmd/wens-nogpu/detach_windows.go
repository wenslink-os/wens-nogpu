//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// createNewConsole gives the child its own console window, so it keeps
// running (and shows its log) independently of the terminal that started it.
const createNewConsole = 0x00000010

func detachAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
}
