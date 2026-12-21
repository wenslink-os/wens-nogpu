//go:build windows

package profile

import (
	"context"
	"encoding/base64"
	"fmt"
	"os/exec"
	"syscall"
	"time"
	"unicode/utf16"

	"github.com/wenslink-os/wens-nogpu/internal/cpuinfo"
)

func encodePS(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, 2*len(u))
	for i, r := range u {
		b[2*i] = byte(r)
		b[2*i+1] = byte(r >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// Collect runs the read-only PowerShell inventory script and builds a Profile.
func Collect(ctx context.Context, tool string) (*Profile, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", encodePS(collectorScript))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("powershell inventory failed: %v: %s", err, ee.Stderr)
		}
		return nil, fmt.Errorf("powershell inventory failed: %w", err)
	}
	return Build(out, cpuinfo.Detect(), time.Now(), tool)
}
