// Command wens-nogpu profiles a PC's compute hardware and benchmarks frame
// pacing (Phase 1), runs games on CPU renderers and boosts HDD loading
// (Phase 2) as described in the wens-nogpu Master Plan v3.0.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/bench"
	"github.com/wenslink-os/wens-nogpu/internal/profile"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "0.5.0-dev"

const usage = `wens-nogpu %s - hardware profiler and frame-time benchmark

Usage:
  wens-nogpu profile [--out FILE] [--compact]
  wens-nogpu bench analyze [--app NAME] [--out FILE] CAPTURE.csv
  wens-nogpu bench capture --presentmon PATH --process NAME [--seconds N] [--delay N] [--csv FILE] [--out FILE]
  wens-nogpu cpurender install [--only llvmpipe|lavapipe|dxvk]
  wens-nogpu cpurender detect GAME.exe
  wens-nogpu cpurender plan   [--api auto|gl|vk|d3d8|d3d9|d3d10|d3d11] [--threads N] GAME.exe
  wens-nogpu cpurender launch [--api ...] [--threads N] GAME.exe [game args...]
  wens-nogpu cpurender restore GAME_FOLDER
  wens-nogpu storage info    FOLDER
  wens-nogpu storage warm    [--budget-mb N] FOLDER
  wens-nogpu storage compact [--undo] FOLDER
  wens-nogpu igpu status
  wens-nogpu igpu power  --mode performance|balanced | --restore
  wens-nogpu igpu prefer [--gpu power|high|auto|default] GAME.exe
  wens-nogpu upscale install | run
  wens-nogpu remote host   install | run | status
  wens-nogpu remote client install | run
  wens-nogpu remote net    serve [--port N] | test [--port N] [--pings N] [--seconds N] HOST_IP
  wens-nogpu remote wake   [--broadcast ADDR] MAC
  wens-nogpu ai install
  wens-nogpu ai suggest
  wens-nogpu ai bench --model FILE.gguf [--threads N]
  wens-nogpu ai run   --model FILE.gguf [--threads N] [--ctx N] [--port N]
  wens-nogpu run [--threads N] -- PROGRAM [ARGS...]
  wens-nogpu version
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintf(stderr, usage, version)
		return 2
	}
	var err error
	switch args[0] {
	case "profile":
		err = cmdProfile(ctx, args[1:], stdout)
	case "bench":
		err = cmdBench(ctx, args[1:], stdout, stderr)
	case "cpurender":
		err = cmdCPURender(ctx, args[1:], stdout, stderr)
	case "storage":
		err = cmdStorage(ctx, args[1:], stdout, stderr)
	case "igpu":
		err = cmdIGPU(ctx, args[1:], stdout, stderr)
	case "upscale":
		err = cmdUpscale(ctx, args[1:], stdout, stderr)
	case "remote":
		err = cmdRemote(ctx, args[1:], stdout, stderr)
	case "ai":
		err = cmdAI(ctx, args[1:], stdout, stderr)
	case "run":
		err = cmdRun(ctx, args[1:], stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, "wens-nogpu", version)
	case "help", "--help", "-h":
		fmt.Fprintf(stdout, usage, version)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n"+usage, args[0], version)
		return 2
	}
	if err != nil {
		var ue usageError
		if errors.As(err, &ue) {
			fmt.Fprintf(stderr, "error: %v\n\n"+usage, err, version)
			return 2
		}
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

type usageError struct{ msg string }

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func (u usageError) Error() string { return u.msg }

func writeJSON(v any, outPath string, compact bool, stdout io.Writer) error {
	var b []byte
	var err error
	if compact {
		b, err = json.Marshal(v)
	} else {
		b, err = json.MarshalIndent(v, "", "  ")
	}
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if outPath == "" {
		_, err = stdout.Write(b)
		return err
	}
	if dir := filepath.Dir(outPath); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := outPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, outPath); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "written:", outPath)
	return nil
}

func cmdProfile(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("profile", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "", "write JSON to FILE instead of stdout")
	compact := fs.Bool("compact", false, "single-line JSON")
	if err := fs.Parse(args); err != nil {
		return usageError{err.Error()}
	}
	if fs.NArg() != 0 {
		return usageError{"profile takes no positional arguments"}
	}
	p, err := profile.Collect(ctx, "wens-nogpu "+version)
	if err != nil {
		return err
	}
	return writeJSON(p, *out, *compact, stdout)
}

func cmdBench(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError{"bench needs a subcommand: analyze or capture"}
	}
	switch args[0] {
	case "analyze":
		fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		app := fs.String("app", "", "only this executable name")
		out := fs.String("out", "", "write JSON to FILE")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		if fs.NArg() != 1 {
			return usageError{"bench analyze needs exactly one CSV file"}
		}
		return analyzeFile(fs.Arg(0), *app, *out, stdout)
	case "capture":
		fs := flag.NewFlagSet("capture", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		pm := fs.String("presentmon", "", "path to PresentMon console executable")
		proc := fs.String("process", "", "target executable name, e.g. game.exe")
		secs := fs.Int("seconds", 60, "capture duration (5-3600)")
		delay := fs.Int("delay", 10, "seconds to wait before recording, to switch to the app (0-300)")
		csvPath := fs.String("csv", "", "raw CSV path (default: captures/<process>-<time>.csv)")
		out := fs.String("out", "", "write summary JSON to FILE")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		if *pm == "" || *proc == "" {
			return usageError{"--presentmon and --process are required"}
		}
		if *csvPath == "" {
			*csvPath = filepath.Join("captures", fmt.Sprintf("%s-%s.csv", *proc, time.Now().Format("20060102-150405")))
		}
		if *delay > 0 {
			fmt.Fprintf(stderr, "[%s] switch to %s now: recording starts in %ds\n", time.Now().Format("15:04:05"), *proc, *delay)
		}
		fmt.Fprintf(stderr, "[%s] capturing %s for %ds -> %s\n", time.Now().Format("15:04:05"), *proc, *secs, *csvPath)
		err := bench.Capture(ctx, bench.CaptureOptions{
			PresentMonPath: *pm, Process: *proc, Seconds: *secs, DelaySeconds: *delay, OutputCSV: *csvPath,
			Stdout: os.Stderr, Stderr: os.Stderr,
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(stderr, "[%s] capture finished, analysing\n", time.Now().Format("15:04:05"))
		return analyzeFile(*csvPath, *proc, *out, stdout)
	default:
		return usageError{fmt.Sprintf("unknown bench subcommand %q", args[0])}
	}
}

func analyzeFile(path, app, out string, stdout io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	s, err := bench.Analyze(f, app)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return writeJSON(s, out, false, stdout)
}
