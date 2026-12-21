// Package storage implements the HDD booster (Master Plan v3.0, Lane E):
// folder size/media report, cache warm-up and reversible NTFS LZX compression.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Usage is the logical vs on-disk size of a folder tree.
type Usage struct {
	Dir          string  `json:"dir"`
	Files        int     `json:"files"`
	LogicalMB    float64 `json:"logical_mb"`
	OnDiskMB     float64 `json:"on_disk_mb"`
	SavedPercent float64 `json:"saved_percent"`
	Unreadable   int     `json:"unreadable"`
}

func mb(b int64) float64 { return float64(b*10/(1<<20)) / 10 }

// Measure walks dir and sums logical and allocated (compressed) sizes.
func Measure(dir string) (Usage, error) {
	u := Usage{Dir: dir}
	var logical, onDisk int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			u.Unreadable++
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			u.Unreadable++
			return nil
		}
		logical += info.Size()
		sz, err := sizeOnDisk(p, info)
		if err != nil {
			sz = info.Size()
		}
		onDisk += sz
		u.Files++
		return nil
	})
	if err != nil {
		return u, err
	}
	u.LogicalMB, u.OnDiskMB = mb(logical), mb(onDisk)
	if logical > 0 && onDisk < logical {
		u.SavedPercent = float64((logical-onDisk)*1000/logical) / 10
	}
	return u, nil
}

// WarmResult reports a cache warm-up pass.
type WarmResult struct {
	Dir         string  `json:"dir"`
	BudgetMB    float64 `json:"budget_mb"`
	FilesRead   int     `json:"files_read"`
	ReadMB      float64 `json:"read_mb"`
	Skipped     int     `json:"files_skipped_over_budget"`
	Seconds     float64 `json:"seconds"`
	MBPerSecond float64 `json:"mb_per_second"`
	Note        string  `json:"note"`
}

// Warm reads files under dir sequentially, in path order, until budgetBytes is
// reached, so Windows keeps them in its standby (file) cache. Reading in path
// order mostly follows on-disk order for files installed together, which keeps
// HDD seeks low. Cached data is evicted by Windows under memory pressure.
func Warm(ctx context.Context, dir string, budgetBytes int64, progress func(done, total int64)) (WarmResult, error) {
	res := WarmResult{Dir: dir, BudgetMB: mb(budgetBytes)}
	if budgetBytes <= 0 {
		return res, errors.New("budget must be positive")
	}
	type item struct {
		path string
		size int64
	}
	var items []item
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				items = append(items, item{p, info.Size()})
			}
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	sort.Slice(items, func(i, j int) bool { return items[i].path < items[j].path })
	var planned int64
	var todo []item
	for _, it := range items {
		if planned+it.size > budgetBytes {
			res.Skipped++
			continue
		}
		planned += it.size
		todo = append(todo, it)
	}
	buf := make([]byte, 4<<20)
	start := time.Now()
	var done int64
	for _, it := range todo {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		f, err := os.Open(it.path)
		if err != nil {
			continue
		}
		n, _ := io.CopyBuffer(io.Discard, f, buf)
		f.Close()
		done += n
		res.FilesRead++
		if progress != nil {
			progress(done, planned)
		}
	}
	res.Seconds = float64(time.Since(start).Milliseconds()) / 1000
	res.ReadMB = mb(done)
	if res.Seconds > 0 {
		res.MBPerSecond = float64(int64(res.ReadMB/res.Seconds*10)) / 10
	}
	res.Note = "files are now in the Windows file cache until memory pressure evicts them; start the game soon"
	if res.Skipped > 0 {
		res.Note += fmt.Sprintf("; %d files did not fit the budget", res.Skipped)
	}
	return res, nil
}

// DefaultBudget is half of the currently available physical memory.
func DefaultBudget() (int64, error) {
	avail, err := availableMemory()
	if err != nil {
		return 0, err
	}
	return avail / 2, nil
}

// checkSafeDir refuses system folders and drive roots.
func checkSafeDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fmt.Errorf("%s is not a folder", abs)
	}
	if filepath.Dir(abs) == abs || strings.TrimRight(abs, `\/`) == strings.TrimRight(filepath.VolumeName(abs), `\/`) {
		return "", fmt.Errorf("refusing to operate on a drive root (%s)", abs)
	}
	for _, env := range []string{"SystemRoot", "ProgramData"} {
		if v := os.Getenv(env); v != "" {
			if rel, err := filepath.Rel(v, abs); err == nil && !strings.HasPrefix(rel, "..") {
				return "", fmt.Errorf("refusing to operate inside %s (%s)", env, v)
			}
		}
	}
	return abs, nil
}

// SafeDir validates a user-supplied folder for compress operations.
func SafeDir(dir string) (string, error) { return checkSafeDir(dir) }
