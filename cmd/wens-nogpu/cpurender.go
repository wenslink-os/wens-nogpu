package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/cpurender"
	"github.com/wenslink-os/wens-nogpu/internal/runtimes"
)

func logf(w io.Writer) func(string, ...any) {
	return func(format string, a ...any) {
		fmt.Fprintf(w, "[%s] "+format+"\n", append([]any{time.Now().Format("15:04:05")}, a...)...)
	}
}

func cmdCPURender(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError{"cpurender needs a subcommand: install, detect, plan, launch or restore"}
	}
	log := logf(stderr)
	root, err := runtimes.DefaultRoot()
	if err != nil {
		return err
	}
	switch args[0] {
	case "install":
		fs := newFlags("install")
		only := fs.String("only", "", "install one runtime: llvmpipe, lavapipe or dxvk")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		if *only != "" {
			if a, ok := runtimes.Find(*only); !ok || a.Group != "cpurender" {
				return usageError{fmt.Sprintf("unknown runtime %q", *only)}
			}
		}
		client := &http.Client{Timeout: 15 * time.Minute}
		for _, a := range runtimes.GroupOf("cpurender") {
			if *only != "" && a.Name != *only {
				continue
			}
			if err := runtimes.Install(ctx, client, root, a, log); err != nil {
				return err
			}
		}
		log("runtimes ready in %s", root)
		return nil

	case "detect":
		fs := newFlags("detect")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		if fs.NArg() != 1 {
			return usageError{"cpurender detect needs one .exe path"}
		}
		exe, err := cpurender.Inspect(fs.Arg(0))
		if err != nil {
			return err
		}
		return writeJSON(exe, "", false, stdout)

	case "plan", "launch":
		fs := newFlags(args[0])
		apiFlag := fs.String("api", "auto", "gl, vk, d3d8, d3d9, d3d10, d3d11 or auto")
		threads := fs.Int("threads", 0, "CPU threads for the renderer (0 = all)")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		if fs.NArg() < 1 {
			return usageError{"cpurender " + args[0] + " needs an .exe path"}
		}
		exePath, err := filepath.Abs(fs.Arg(0))
		if err != nil {
			return err
		}
		gameArgs := fs.Args()[1:]
		exe, err := cpurender.Inspect(exePath)
		if err != nil {
			return err
		}
		api := exe.Detected
		if *apiFlag != "auto" {
			if api, err = cpurender.ParseAPI(*apiFlag); err != nil {
				return usageError{err.Error()}
			}
		}
		if hit, err := cpurender.FindAntiCheat(filepath.Dir(exePath)); err != nil {
			return err
		} else if hit != "" {
			return fmt.Errorf("anti-cheat detected (%s): wens-nogpu will not replace graphics DLLs for this game, because it can lead to an account ban", hit)
		}
		plan, err := cpurender.BuildPlan(root, exe, api, *threads)
		if err != nil {
			return err
		}
		if args[0] == "plan" {
			return writeJSON(plan, "", false, stdout)
		}
		if len(plan.Files) > 0 {
			m, err := cpurender.Place(plan.GameDir, plan.API, plan.Files, "wens-nogpu "+version)
			if err != nil {
				return err
			}
			for _, f := range m.Files {
				note := ""
				if f.Backup != "" {
					note = " (original saved as " + f.Backup + ")"
				}
				log("placed %s%s", f.Name, note)
			}
		}
		for k, v := range plan.Env {
			log("env %s=%s", k, v)
		}
		log("launching %s on %v (api %s); expect low FPS: this is CPU rendering", filepath.Base(exePath), plan.Backends, plan.API)
		start := time.Now()
		runErr := cpurender.Launch(ctx, plan, exePath, gameArgs)
		log("%s exited after %s", filepath.Base(exePath), time.Since(start).Round(time.Second))
		if len(plan.Files) > 0 {
			log("DLLs stay in place for the next launch; undo with: wens-nogpu cpurender restore \"%s\"", plan.GameDir)
		}
		if runErr != nil {
			return fmt.Errorf("game exited with error: %w", runErr)
		}
		return nil

	case "restore":
		fs := newFlags("restore")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		if fs.NArg() != 1 {
			return usageError{"cpurender restore needs the game folder or .exe path"}
		}
		dir := fs.Arg(0)
		if st, err := os.Stat(dir); err == nil && !st.IsDir() {
			dir = filepath.Dir(dir)
		}
		m, err := cpurender.Restore(dir)
		if err != nil {
			return err
		}
		log("restored %d file(s) in %s (%s setup removed)", len(m.Files), dir, m.API)
		return nil
	}
	return usageError{fmt.Sprintf("unknown cpurender subcommand %q", args[0])}
}
