package bench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

// CaptureOptions configures a PresentMon console capture.
type CaptureOptions struct {
	PresentMonPath string // path to PresentMon console executable
	Process        string // target executable name, e.g. game.exe
	Seconds        int
	DelaySeconds   int // wait before recording, so the user can switch to the game
	OutputCSV      string
	Stdout         *os.File
	Stderr         *os.File
}

// Capture runs PresentMon for a fixed duration against one process using the
// documented console flags --process_name, --output_file, --timed,
// --terminate_after_timed, --stop_existing_session and --delay. PresentMon needs administrator rights or
// membership of the "Performance Log Users" group.
func Capture(ctx context.Context, o CaptureOptions) error {
	if runtime.GOOS != "windows" {
		return errors.New("PresentMon capture is only available on Windows")
	}
	if o.Process == "" {
		return errors.New("process name is required")
	}
	if o.Seconds < 5 || o.Seconds > 3600 {
		return errors.New("seconds must be between 5 and 3600")
	}
	if o.DelaySeconds < 0 || o.DelaySeconds > 300 {
		return errors.New("delay must be between 0 and 300 seconds")
	}
	if _, err := os.Stat(o.PresentMonPath); err != nil {
		return fmt.Errorf("PresentMon not found at %q: %w", o.PresentMonPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(o.OutputCSV), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(o.Seconds+o.DelaySeconds+60)*time.Second)
	defer cancel()
	args := []string{
		"--process_name", o.Process,
		"--output_file", o.OutputCSV,
		"--timed", strconv.Itoa(o.Seconds),
		"--terminate_after_timed",
		"--stop_existing_session",
	}
	if o.DelaySeconds > 0 {
		args = append(args, "--delay", strconv.Itoa(o.DelaySeconds))
	}
	cmd := exec.CommandContext(ctx, o.PresentMonPath, args...)
	cmd.Stdout, cmd.Stderr = o.Stdout, o.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("PresentMon failed (run as Administrator or join 'Performance Log Users'): %w", err)
	}
	if st, err := os.Stat(o.OutputCSV); err != nil || st.Size() == 0 {
		return fmt.Errorf("PresentMon produced no data at %s: is %s running, visible on screen and rendering? (browsers pause rendering when their window is covered; use --delay and switch to the app)", o.OutputCSV, o.Process)
	}
	return nil
}
