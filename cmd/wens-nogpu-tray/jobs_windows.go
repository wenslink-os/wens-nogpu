//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

// job is a Windows job object. Every process the tray starts for a feature,
// and every process those start, belongs to the feature's job, so Stop ends
// exactly those processes and nothing the user started elsewhere.
type job struct {
	mu sync.Mutex
	h  uintptr
}

func newJob() (*job, error) {
	h, _, e := procCreateJobObjectW.Call(0, 0)
	if h == 0 {
		return nil, fmt.Errorf("create job object: %v", e)
	}
	return &job{h: h}, nil
}

// start starts cmd and puts it in the job. The child is a Go program that
// spends milliseconds starting its runtime before it starts anything else,
// so its own children are created after it is already in the job.
func (j *job) start(cmd *exec.Cmd) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := cmd.Start(); err != nil {
		return err
	}
	ph, _, e := procOpenProcess.Call(processSetQuota|processTerminate, 0, uintptr(cmd.Process.Pid))
	if ph == 0 {
		cmd.Process.Kill()
		return fmt.Errorf("open process %d: %v", cmd.Process.Pid, e)
	}
	defer syscall.CloseHandle(syscall.Handle(ph))
	if r, _, e := procAssignProcessToJobObject.Call(j.h, ph); r == 0 {
		cmd.Process.Kill()
		return fmt.Errorf("assign process to job: %v", e)
	}
	return nil
}

// active returns the number of running processes in the job.
func (j *job) active() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	var info jobAccounting
	r, _, _ := procQueryInformationJobObject.Call(j.h, jobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
	if r == 0 {
		return 0
	}
	return int(info.ActiveProcesses)
}

// terminate ends every process in the job.
func (j *job) terminate() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if r, _, e := procTerminateJobObject.Call(j.h, 1); r == 0 {
		return fmt.Errorf("terminate job: %v", e)
	}
	return nil
}
