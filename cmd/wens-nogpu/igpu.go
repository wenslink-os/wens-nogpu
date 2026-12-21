package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/igpu"
	"github.com/wenslink-os/wens-nogpu/internal/profile"
	"github.com/wenslink-os/wens-nogpu/internal/runtimes"
)

func stateDir() (string, error) {
	root, err := runtimes.DefaultRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(root), "state"), nil
}

type powerState struct {
	PreviousGUID string `json:"previous_guid"`
	PreviousName string `json:"previous_name"`
	ChangedAt    string `json:"changed_at"`
}

func cmdIGPU(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError{"igpu needs a subcommand: status, power or prefer"}
	}
	log := logf(stderr)
	switch args[0] {
	case "status":
		p, err := profile.Collect(ctx, "wens-nogpu "+version)
		if err != nil {
			return err
		}
		dates, err := igpu.DriverDates(ctx)
		if err != nil {
			return err
		}
		var drivers []igpu.DriverInfo
		for _, g := range p.GPUs {
			d := igpu.DriverInfo{Name: g.Name, Type: g.Type, Version: g.Driver, Status: g.Status}
			if v, ok := dates[g.Name]; ok {
				d.Date, d.Resolution = v[0], v[1]
			}
			drivers = append(drivers, igpu.Assess(d, time.Now()))
		}
		schemes, err := igpu.Schemes(ctx)
		if err != nil {
			return err
		}
		var active igpu.Scheme
		for _, s := range schemes {
			if s.Active {
				active = s
			}
		}
		_, perfErr := igpu.PickPerformance(schemes)
		return writeJSON(map[string]any{
			"drivers":                    drivers,
			"active_power_plan":          active,
			"power_plans":                schemes,
			"high_performance_available": perfErr == nil,
			"summary":                    p.Summary,
			"classes":                    p.Classes,
		}, "", false, stdout)

	case "power":
		fs := newFlags("power")
		mode := fs.String("mode", "", "performance or balanced")
		restore := fs.Bool("restore", false, "return to the plan active before wens-nogpu changed it")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		if (*mode == "") == !*restore {
			return usageError{"use either --mode performance|balanced or --restore"}
		}
		dir, err := stateDir()
		if err != nil {
			return err
		}
		statePath := filepath.Join(dir, "power.json")
		schemes, err := igpu.Schemes(ctx)
		if err != nil {
			return err
		}
		if *restore {
			b, err := os.ReadFile(statePath)
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("nothing to restore: wens-nogpu has not changed the power plan")
			}
			if err != nil {
				return err
			}
			var st powerState
			if err := json.Unmarshal(b, &st); err != nil {
				return err
			}
			if err := igpu.Activate(ctx, st.PreviousGUID); err != nil {
				return err
			}
			os.Remove(statePath)
			log("power plan restored to %s (%s)", st.PreviousName, st.PreviousGUID)
			return nil
		}
		var target igpu.Scheme
		switch *mode {
		case "performance":
			if target, err = igpu.PickPerformance(schemes); err != nil {
				return err
			}
		case "balanced":
			var ok bool
			if target, ok = igpu.FindScheme(schemes, igpu.SchemeBalanced); !ok {
				return fmt.Errorf("Balanced power plan not found")
			}
		default:
			return usageError{"--mode must be performance or balanced"}
		}
		var current igpu.Scheme
		for _, s := range schemes {
			if s.Active {
				current = s
			}
		}
		if current.GUID == target.GUID {
			log("%s is already active", target.Name)
			return nil
		}
		if _, err := os.Stat(statePath); errors.Is(err, os.ErrNotExist) && current.GUID != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			b, _ := json.MarshalIndent(powerState{current.GUID, current.Name, time.Now().UTC().Format(time.RFC3339)}, "", "  ")
			if err := os.WriteFile(statePath, b, 0o644); err != nil {
				return err
			}
		}
		if err := igpu.Activate(ctx, target.GUID); err != nil {
			return err
		}
		log("power plan: %s -> %s; undo with: wens-nogpu igpu power --restore", current.Name, target.Name)
		return nil

	case "prefer":
		fs := newFlags("prefer")
		gpu := fs.String("gpu", "", "power (integrated), high (discrete), auto, or default (remove setting)")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		if fs.NArg() != 1 {
			return usageError{"igpu prefer needs one .exe path"}
		}
		exe, err := filepath.Abs(fs.Arg(0))
		if err != nil {
			return err
		}
		if _, err := os.Stat(exe); err != nil {
			return err
		}
		current, err := igpu.GetPref(ctx, exe)
		if err != nil {
			return err
		}
		if *gpu == "" {
			return writeJSON(map[string]string{"exe": exe, "gpu_preference": igpu.PrefName(current), "raw": current}, "", false, stdout)
		}
		pref, err := igpu.ParsePref(*gpu)
		if err != nil {
			return usageError{err.Error()}
		}
		next := igpu.MergePref(current, pref)
		if err := igpu.SetPref(ctx, exe, next); err != nil {
			return err
		}
		log("%s: GPU preference %s -> %s (applies the next time the app starts)", filepath.Base(exe), igpu.PrefName(current), igpu.PrefName(next))
		return nil
	}
	return usageError{fmt.Sprintf("unknown igpu subcommand %q", args[0])}
}

func cmdUpscale(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError{"upscale needs a subcommand: install or run"}
	}
	log := logf(stderr)
	root, err := runtimes.DefaultRoot()
	if err != nil {
		return err
	}
	a, _ := runtimes.Find("magpie")
	switch args[0] {
	case "install":
		return runtimes.Install(ctx, &http.Client{Timeout: 15 * time.Minute}, root, a, log)
	case "run":
		if !runtimes.Installed(root, a) {
			return fmt.Errorf("Magpie is not installed: run 'wens-nogpu upscale install'")
		}
		exe := filepath.Join(runtimes.Dir(root, a), "Magpie.exe")
		pid, err := startDetached(exe)
		if err != nil {
			return fmt.Errorf("start Magpie: %w", err)
		}
		log("Magpie %s started (pid %d)", a.Version, pid)
		fmt.Fprintln(stdout, `How to upscale a game with Magpie:
  1. In the game, choose a LOW resolution (e.g. 1280x720 or 960x540) and windowed or borderless mode.
  2. In Magpie, pick the "FSR" scaling mode (or another mode you prefer).
  3. Click the game window, then press Alt+Shift+A (Magpie's default "scale" shortcut).
  4. Press Alt+Shift+A again to stop scaling.
The game renders fewer pixels (faster on an iGPU); Magpie enlarges the picture to full screen.`)
		return nil
	}
	return usageError{fmt.Sprintf("unknown upscale subcommand %q", args[0])}
}
