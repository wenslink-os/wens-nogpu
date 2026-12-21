package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkfiles(t *testing.T) string {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "a"), 0o755)
	os.WriteFile(filepath.Join(dir, "a", "1.pak"), make([]byte, 3<<20), 0o644)
	os.WriteFile(filepath.Join(dir, "a", "2.pak"), make([]byte, 2<<20), 0o644)
	os.WriteFile(filepath.Join(dir, "b.bin"), make([]byte, 1<<20), 0o644)
	return dir
}

func TestMeasure(t *testing.T) {
	u, err := Measure(mkfiles(t))
	if err != nil || u.Files != 3 || u.LogicalMB != 6 {
		t.Fatalf("%+v %v", u, err)
	}
}

func TestWarmBudget(t *testing.T) {
	dir := mkfiles(t)
	var last int64
	r, err := Warm(context.Background(), dir, 4<<20, func(done, total int64) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	// path order: a/1.pak (3 MB) fits, a/2.pak (2 MB) does not, b.bin (1 MB) fits
	if r.FilesRead != 2 || r.Skipped != 1 || r.ReadMB != 4 || last != 4<<20 {
		t.Fatalf("%+v last=%d", r, last)
	}
	if _, err := Warm(context.Background(), dir, 0, nil); err == nil {
		t.Fatal("zero budget accepted")
	}
}

func TestWarmCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Warm(ctx, mkfiles(t), 1<<30, nil); err == nil {
		t.Fatal("cancel ignored")
	}
}

func TestSafeDir(t *testing.T) {
	if _, err := SafeDir("/"); err == nil {
		t.Fatal("root accepted")
	}
	f := filepath.Join(t.TempDir(), "f")
	os.WriteFile(f, nil, 0o644)
	if _, err := SafeDir(f); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Fatalf("file accepted: %v", err)
	}
	t.Setenv("SystemRoot", t.TempDir())
	sub := filepath.Join(os.Getenv("SystemRoot"), "System32")
	os.MkdirAll(sub, 0o755)
	if _, err := SafeDir(sub); err == nil {
		t.Fatal("SystemRoot accepted")
	}
	if _, err := SafeDir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultBudget(t *testing.T) {
	b, err := DefaultBudget()
	if err != nil || b <= 0 {
		t.Fatalf("%d %v", b, err)
	}
}
