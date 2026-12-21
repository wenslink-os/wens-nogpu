package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunUsage(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run(context.Background(), nil, &out, &errb); code != 2 {
		t.Fatalf("code %d", code)
	}
	if code := run(context.Background(), []string{"nope"}, &out, &errb); code != 2 {
		t.Fatalf("code %d", code)
	}
	out.Reset()
	if code := run(context.Background(), []string{"version"}, &out, &errb); code != 0 || !strings.Contains(out.String(), version) {
		t.Fatalf("version: %d %q", code, out.String())
	}
}

func TestBenchAnalyzeCLI(t *testing.T) {
	dir := t.TempDir()
	csv := filepath.Join(dir, "c.csv")
	if err := os.WriteFile(csv, []byte("Application,MsBetweenPresents\na.exe,10\na.exe,30\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	jsonOut := filepath.Join(dir, "sub", "s.json")
	var out, errb bytes.Buffer
	if code := run(context.Background(), []string{"bench", "analyze", "--out", jsonOut, csv}, &out, &errb); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	b, err := os.ReadFile(jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal(b, &got); err != nil || got[0]["avg_fps"].(float64) != 50 {
		t.Fatalf("summary: %s %v", b, err)
	}
	if code := run(context.Background(), []string{"bench", "analyze"}, &out, &errb); code != 2 {
		t.Fatalf("missing arg code %d", code)
	}
}

func TestProfileOnNonWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("covered by manual run on Windows")
	}
	var out, errb bytes.Buffer
	if code := run(context.Background(), []string{"profile"}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "Windows only") {
		t.Fatalf("code %d: %s", code, errb.String())
	}
}

func TestStorageInfoCLI(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.bin"), make([]byte, 1<<20), 0o644)
	var out, errb bytes.Buffer
	if code := run(context.Background(), []string{"storage", "info", dir}, &out, &errb); code != 0 || !strings.Contains(out.String(), `"files": 1`) {
		t.Fatalf("code %d out %s err %s", code, out.String(), errb.String())
	}
	out.Reset()
	if code := run(context.Background(), []string{"storage", "warm", "--budget-mb", "4", dir}, &out, &errb); code != 0 || !strings.Contains(out.String(), `"files_read": 1`) {
		t.Fatalf("warm code %d out %s err %s", code, out.String(), errb.String())
	}
}

func TestCPURenderCLIErrors(t *testing.T) {
	t.Setenv("WENS_NOGPU_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run(context.Background(), []string{"cpurender", "launch"}, &out, &errb); code != 2 {
		t.Fatalf("code %d", code)
	}
	if code := run(context.Background(), []string{"cpurender", "restore", t.TempDir()}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "no wens-nogpu setup") {
		t.Fatalf("restore code %d: %s", code, errb.String())
	}
}

func TestIGPUCLIUsage(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run(context.Background(), []string{"igpu", "power"}, &out, &errb); code != 2 {
		t.Fatalf("power without mode: %d", code)
	}
	if code := run(context.Background(), []string{"igpu", "power", "--mode", "x", "--restore"}, &out, &errb); code != 2 {
		t.Fatalf("both flags: %d", code)
	}
	if code := run(context.Background(), []string{"upscale", "nope"}, &out, &errb); code != 2 {
		t.Fatalf("bad upscale: %d", code)
	}
	t.Setenv("WENS_NOGPU_HOME", t.TempDir())
	errb.Reset()
	if code := run(context.Background(), []string{"upscale", "run"}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "not installed") {
		t.Fatalf("run without install: %d %s", code, errb.String())
	}
}

func TestRemoteCLI(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run(context.Background(), []string{"remote", "net", "test"}, &out, &errb); code != 2 {
		t.Fatalf("missing host: %d", code)
	}
	if code := run(context.Background(), []string{"remote", "wake", "zz"}, &out, &errb); code != 1 {
		t.Fatalf("bad mac: %d", code)
	}
	t.Setenv("WENS_NOGPU_HOME", t.TempDir())
	out.Reset()
	if code := run(context.Background(), []string{"remote", "host", "status"}, &out, &errb); code != 0 || !strings.Contains(out.String(), `"installed": false`) {
		t.Fatalf("status: %d %s", code, out.String())
	}
}

func TestRunCPUOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh")
	}
	var out, errb bytes.Buffer
	code := run(context.Background(), []string{"run", "--threads", "3", "--", "/bin/sh", "-c", "echo $CUDA_VISIBLE_DEVICES $OMP_NUM_THREADS"}, &out, &errb)
	if code != 0 || strings.TrimSpace(out.String()) != "-1 3" {
		t.Fatalf("code %d out %q err %s", code, out.String(), errb.String())
	}
	if code := run(context.Background(), []string{"run", "--", "/bin/sh", "-c", "exit 4"}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "code 4") {
		t.Fatalf("exit code: %d %s", code, errb.String())
	}
}

func TestAICLI(t *testing.T) {
	t.Setenv("WENS_NOGPU_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run(context.Background(), []string{"ai", "bench"}, &out, &errb); code != 2 {
		t.Fatalf("missing model: %d", code)
	}
	m := filepath.Join(t.TempDir(), "m.gguf")
	os.WriteFile(m, []byte("GGUF"), 0o644)
	errb.Reset()
	if code := run(context.Background(), []string{"ai", "run", "--model", m}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "not installed") {
		t.Fatalf("not installed: %d %s", code, errb.String())
	}
	errb.Reset()
	if code := run(context.Background(), []string{"ai", "run", "--model", filepath.Join(t.TempDir(), "x.bin")}, &out, &errb); code != 1 {
		t.Fatalf("bad model: %d %s", code, errb.String())
	}
}
