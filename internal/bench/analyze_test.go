package bench

import (
	"os"
	"strings"
	"testing"
)

func TestAnalyzeV2(t *testing.T) {
	f, err := os.Open("testdata/v2_sample.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := Analyze(f, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Application != "game.exe" {
		t.Fatalf("apps: %+v", got)
	}
	s := got[0]
	// total = 990*16 + 10*50 = 16340 ms -> 1000 frames / 16.34 s
	if s.Frames != 1000 || s.DurationSec != 16.34 || s.AvgFPS != 61.2 {
		t.Fatalf("basic: %+v", s)
	}
	// slowest 1% = 10 frames of 50 ms -> 20 FPS
	if s.OnePercentLow != 20 || s.PointOneLow != 20 {
		t.Fatalf("lows: %+v", s)
	}
	if s.FrameTimeP50Ms != 16 || s.FrameTimeP99Ms != 16 || s.FrameTimeMaxMs != 50 || s.Stutters != 10 {
		t.Fatalf("percentiles: %+v", s)
	}
	if s.AvgCPUBusyMs == nil || *s.AvgCPUBusyMs != 8.17 || s.AvgGPUBusyMs == nil || *s.AvgGPUBusyMs != 13.07 {
		t.Fatalf("busy: cpu=%v gpu=%v", s.AvgCPUBusyMs, s.AvgGPUBusyMs)
	}
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], "1 rows skipped") {
		t.Fatalf("warnings: %v", s.Warnings)
	}
}

func TestAnalyzeFilterAndV1(t *testing.T) {
	csv := "Application,ProcessID,MsBetweenPresents\nGame.EXE,1,10\ngame.exe,1,30\nother.exe,2,5\n"
	got, err := Analyze(strings.NewReader(csv), "game.exe")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Frames != 2 || got[0].AvgFPS != 50 || got[0].Application != "Game.EXE" {
		t.Fatalf("got %+v", got)
	}
	got, err = Analyze(strings.NewReader("Application,MsBetweenPresents\na.exe,20\na.exe,20\n"), "")
	if err != nil || got[0].AvgFPS != 50 || got[0].AvgCPUBusyMs != nil {
		t.Fatalf("v1: %+v %v", got, err)
	}
}

func TestAnalyzeErrors(t *testing.T) {
	if _, err := Analyze(strings.NewReader("a,b\n1,2\n"), ""); err == nil {
		t.Fatal("expected column error")
	}
	if _, err := Analyze(strings.NewReader("Application,MsBetweenPresents\nx.exe,NA\n"), ""); err != ErrNoFrames {
		t.Fatalf("expected ErrNoFrames, got %v", err)
	}
	if _, err := Analyze(strings.NewReader(""), ""); err == nil {
		t.Fatal("expected header error")
	}
}
