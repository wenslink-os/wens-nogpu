package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/ai"
	"github.com/wenslink-os/wens-nogpu/internal/cpuinfo"
	"github.com/wenslink-os/wens-nogpu/internal/cpurender"
	"github.com/wenslink-os/wens-nogpu/internal/profile"
	"github.com/wenslink-os/wens-nogpu/internal/runtimes"
)

type aiState struct {
	BestThreads int    `json:"best_threads"`
	Model       string `json:"benchmarked_model"`
	MeasuredAt  string `json:"measured_at"`
}

func aiStatePath() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ai.json"), nil
}

func loadAIState() (aiState, bool) {
	var st aiState
	p, err := aiStatePath()
	if err != nil {
		return st, false
	}
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, &st) != nil || st.BestThreads < 1 {
		return st, false
	}
	return st, true
}

// cpuTopology returns physical cores, logical threads and hybrid flag, from
// the Windows profile when available, otherwise from CPUID and the Go runtime.
func cpuTopology(ctx context.Context) (int, int, bool, int64) {
	if p, err := profile.Collect(ctx, "wens-nogpu "+version); err == nil && p.CPU.CoresPhysical > 0 {
		return p.CPU.CoresPhysical, p.CPU.Threads, p.CPU.Hybrid, p.Memory.TotalMB
	}
	info := cpuinfo.Detect()
	n := numCPU()
	var memMB int64
	return n, n, info.Hybrid, memMB
}

func llamaExe(name string) (string, error) {
	root, err := runtimes.DefaultRoot()
	if err != nil {
		return "", err
	}
	a, _ := runtimes.Find("llamacpp")
	if !runtimes.Installed(root, a) {
		return "", fmt.Errorf("llama.cpp is not installed: run 'wens-nogpu ai install'")
	}
	return filepath.Join(runtimes.Dir(root, a), name), nil
}

func requireModel(path string) (string, error) {
	if path == "" {
		return "", usageError{"--model FILE.gguf is required"}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if st.IsDir() || filepath.Ext(abs) != ".gguf" {
		return "", fmt.Errorf("%s is not a .gguf model file", abs)
	}
	return abs, nil
}

func cmdAI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError{"ai needs a subcommand: install, suggest, bench or run"}
	}
	log := logf(stderr)
	fs := newFlags(args[0])
	model := fs.String("model", "", "path to a .gguf model")
	threads := fs.Int("threads", 0, "CPU threads (0 = benchmarked best, else automatic)")
	ctxSize := fs.Int("ctx", 4096, "context length in tokens (run)")
	port := fs.Int("port", 8080, "HTTP port for the chat server (run)")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError{err.Error()}
	}
	switch args[0] {
	case "install":
		root, err := runtimes.DefaultRoot()
		if err != nil {
			return err
		}
		a, _ := runtimes.Find("llamacpp")
		return runtimes.Install(ctx, &http.Client{Timeout: 15 * time.Minute}, root, a, log)

	case "suggest":
		_, _, _, memMB := cpuTopology(ctx)
		if memMB <= 0 {
			return fmt.Errorf("total RAM unknown on this OS")
		}
		return writeJSON(ai.Suggest(memMB, cpuinfo.Detect().ISA), "", false, stdout)

	case "bench":
		m, err := requireModel(*model)
		if err != nil {
			return err
		}
		exe, err := llamaExe("llama-bench.exe")
		if err != nil {
			return err
		}
		phys, logical, hybrid, _ := cpuTopology(ctx)
		cands := ai.ThreadCandidates(phys, logical, hybrid)
		if *threads > 0 {
			cands = []int{*threads}
		}
		log("benchmarking %s with threads %v (prompt 128 + generate 32 tokens, 3 repetitions each); this takes a few minutes", filepath.Base(m), cands)
		cmd := exec.CommandContext(ctx, exe, "-m", m, "-t", ai.JoinInts(cands), "-p", "128", "-n", "32", "-r", "3", "-o", "json")
		cmd.Dir = filepath.Dir(exe)
		cmd.Stderr = stderr
		out, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("llama-bench failed: %w", err)
		}
		sum, err := ai.ParseBench(out)
		if err != nil {
			return err
		}
		if p, err := aiStatePath(); err == nil {
			os.MkdirAll(filepath.Dir(p), 0o755)
			b, _ := json.MarshalIndent(aiState{sum.BestThreads, m, time.Now().UTC().Format(time.RFC3339)}, "", "  ")
			if err := os.WriteFile(p, b, 0o644); err == nil {
				log("best generation speed with %d threads; 'ai run' will use it", sum.BestThreads)
			}
		}
		return writeJSON(sum, "", false, stdout)

	case "run":
		m, err := requireModel(*model)
		if err != nil {
			return err
		}
		exe, err := llamaExe("llama-server.exe")
		if err != nil {
			return err
		}
		t := *threads
		src := "--threads"
		if t <= 0 {
			if st, ok := loadAIState(); ok {
				t, src = st.BestThreads, "benchmark"
			} else {
				phys, _, hybrid, _ := cpuTopology(ctx)
				t, src = ai.DefaultThreads(phys, hybrid), "automatic (run 'ai bench' to tune)"
			}
		}
		log("starting llama-server: %s, %d threads (%s), context %d", filepath.Base(m), t, src, *ctxSize)
		log("open http://127.0.0.1:%d in a browser; stop with Ctrl+C", *port)
		cmd := exec.CommandContext(ctx, exe, "-m", m, "-t", strconv.Itoa(t), "-c", strconv.Itoa(*ctxSize),
			"--host", "127.0.0.1", "--port", strconv.Itoa(*port))
		cmd.Dir = filepath.Dir(exe)
		cmd.Stdout, cmd.Stderr = stdout, stderr
		if err := cmd.Run(); err != nil && ctx.Err() == nil {
			return fmt.Errorf("llama-server exited: %w", err)
		}
		return nil
	}
	return usageError{fmt.Sprintf("unknown ai subcommand %q", args[0])}
}

// cmdRun runs any program with GPUs hidden and CPU thread pools sized.
func cmdRun(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("run")
	threads := fs.Int("threads", 0, "threads for OpenMP/MKL/OpenBLAS (0 = physical cores)")
	if err := fs.Parse(args); err != nil {
		return usageError{err.Error()}
	}
	if fs.NArg() < 1 {
		return usageError{"usage: wens-nogpu run [--threads N] -- PROGRAM [ARGS...]"}
	}
	t := *threads
	if t <= 0 {
		phys, _, _, _ := cpuTopology(ctx)
		t = phys
	}
	env := ai.CPUOnlyEnv(t)
	log := logf(stderr)
	log("running %s on CPU only (GPUs hidden, %d threads)", fs.Arg(0), t)
	cmd := exec.CommandContext(ctx, fs.Arg(0), fs.Args()[1:]...)
	cmd.Env = cpurender.MergeEnv(os.Environ(), env)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return fmt.Errorf("%s exited with code %d", fs.Arg(0), ee.ExitCode())
	}
	return err
}
