//go:build windows

package igpu

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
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

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	// stdout and stderr are kept apart: powershell -EncodedCommand writes
	// progress records to stderr as "#< CLIXML", which must not reach parsers.
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stdout.String() + " " + stderr.String())
		return stdout.String(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, detail)
	}
	return stdout.String(), nil
}

// Schemes lists power schemes.
func Schemes(ctx context.Context) ([]Scheme, error) {
	out, err := run(ctx, "powercfg.exe", "/list")
	if err != nil {
		return nil, err
	}
	s := ParseSchemes(out)
	if len(s) == 0 {
		return nil, fmt.Errorf("could not parse powercfg /list output")
	}
	return s, nil
}

// Activate makes guid the active power scheme.
func Activate(ctx context.Context, guid string) error {
	_, err := run(ctx, "powercfg.exe", "/setactive", guid)
	return err
}

// GetPref reads the stored preference string for exe ("" if none).
func GetPref(ctx context.Context, exe string) (string, error) {
	out, err := run(ctx, "reg.exe", "query", UserGpuPrefsKey, "/v", exe)
	if err != nil {
		if strings.Contains(err.Error(), "exit status 1") {
			return "", nil // key or value does not exist
		}
		return "", err
	}
	v, _ := ParseRegQuery(out, exe)
	return v, nil
}

// SetPref writes (or deletes, for an empty string) the preference for exe.
func SetPref(ctx context.Context, exe, data string) error {
	if data == "" {
		_, err := run(ctx, "reg.exe", "delete", UserGpuPrefsKey, "/v", exe, "/f")
		if err != nil && strings.Contains(err.Error(), "exit status 1") {
			return nil
		}
		return err
	}
	_, err := run(ctx, "reg.exe", "add", UserGpuPrefsKey, "/v", exe, "/t", "REG_SZ", "/d", data, "/f")
	return err
}

const driverScript = `
$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
@(Get-CimInstance Win32_VideoController | Select-Object Name,
  @{n='Date';e={ if ($_.DriverDate) { $_.DriverDate.ToString('yyyy-MM-dd') } else { '' } }},
  @{n='Resolution';e={ if ($_.CurrentHorizontalResolution) { '{0}x{1}' -f $_.CurrentHorizontalResolution, $_.CurrentVerticalResolution } else { '' } }}) | ConvertTo-Json -Compress
`

// DriverDates returns adapter name -> {date, resolution}.
func DriverDates(ctx context.Context) (map[string][2]string, error) {
	out, err := run(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePS(driverScript))
	if err != nil {
		return nil, err
	}
	rows, err := ParseDriverJSON(out)
	if err != nil {
		return nil, err
	}
	res := map[string][2]string{}
	for _, r := range rows {
		res[r.Name] = [2]string{r.Date, r.Resolution}
	}
	return res, nil
}
