package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/storage"
)

func cmdStorage(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError{"storage needs a subcommand: info, warm or compact"}
	}
	log := logf(stderr)
	fs := newFlags(args[0])
	budgetMB := fs.Int64("budget-mb", 0, "warm: maximum MB to read (0 = half of free RAM)")
	undo := fs.Bool("undo", false, "compact: remove compression instead of applying it")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError{err.Error()}
	}
	if fs.NArg() != 1 {
		return usageError{"storage " + args[0] + " needs one folder"}
	}
	dir := fs.Arg(0)
	switch args[0] {
	case "info":
		u, err := storage.Measure(dir)
		if err != nil {
			return err
		}
		return writeJSON(u, "", false, stdout)
	case "warm":
		budget := *budgetMB << 20
		if budget <= 0 {
			b, err := storage.DefaultBudget()
			if err != nil {
				return err
			}
			budget = b
		}
		log("warming %s (budget %d MB)", dir, budget>>20)
		lastPct := -1
		res, err := storage.Warm(ctx, dir, budget, func(done, total int64) {
			if total == 0 {
				return
			}
			if pct := int(done * 100 / total); pct/10 != lastPct/10 {
				lastPct = pct
				log("%d%% (%d / %d MB)", pct, done>>20, total>>20)
			}
		})
		if err != nil {
			return err
		}
		return writeJSON(res, "", false, stdout)
	case "compact":
		abs, err := storage.SafeDir(dir)
		if err != nil {
			return err
		}
		before, err := storage.Measure(abs)
		if err != nil {
			return err
		}
		action := "compressing (LZX)"
		if *undo {
			action = "decompressing"
		}
		log("%s %d files in %s; this can take several minutes", action, before.Files, abs)
		start := time.Now()
		if err := storage.Compact(ctx, abs, *undo); err != nil {
			return err
		}
		after, err := storage.Measure(abs)
		if err != nil {
			return err
		}
		log("done in %s", time.Since(start).Round(time.Second))
		return writeJSON(map[string]any{"before": before, "after": after}, "", false, stdout)
	}
	return usageError{fmt.Sprintf("unknown storage subcommand %q", args[0])}
}
