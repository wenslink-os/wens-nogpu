//go:build !windows

package main

import "os/exec"

func detachAttrs(cmd *exec.Cmd) {}
