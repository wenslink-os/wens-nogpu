//go:build windows

package storage

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	kernel32                   = syscall.NewLazyDLL("kernel32.dll")
	procGetCompressedFileSizeW = kernel32.NewProc("GetCompressedFileSizeW")
	procGlobalMemoryStatusEx   = kernel32.NewProc("GlobalMemoryStatusEx")
)

func sizeOnDisk(path string, _ os.FileInfo) (int64, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var high uint32
	low, _, callErr := procGetCompressedFileSizeW.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&high)))
	if uint32(low) == 0xFFFFFFFF {
		if errno, ok := callErr.(syscall.Errno); ok && errno != 0 {
			return 0, errno
		}
	}
	return int64(high)<<32 | int64(uint32(low)), nil
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func availableMemory() (int64, error) {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return 0, fmt.Errorf("GlobalMemoryStatusEx: %v", err)
	}
	return int64(m.AvailPhys), nil
}

// Compact applies (undo=false) or removes (undo=true) Windows WOF LZX
// compression on every file under dir using the built-in compact.exe.
func Compact(ctx context.Context, dir string, undo bool) error {
	abs, err := checkSafeDir(dir)
	if err != nil {
		return err
	}
	args := []string{"/c", "/s", "/a", "/i", "/q", "/exe:lzx", "*"}
	if undo {
		args = []string{"/u", "/s", "/a", "/i", "/q", "/exe", "*"}
	}
	cmd := exec.CommandContext(ctx, "compact.exe", args...)
	cmd.Dir = abs
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("compact.exe failed: %w", err)
	}
	return nil
}
