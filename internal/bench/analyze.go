// Package bench captures and analyses frame-time data recorded by Intel
// PresentMon (https://github.com/GameTechDev/PresentMon).
package bench

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Summary is the frame-pacing result for one application in a capture.
type Summary struct {
	Application     string   `json:"application"`
	Frames          int      `json:"frames"`
	DurationSec     float64  `json:"duration_sec"`
	AvgFPS          float64  `json:"avg_fps"`
	OnePercentLow   float64  `json:"one_percent_low_fps"`
	PointOneLow     float64  `json:"point_one_percent_low_fps"`
	FrameTimeP50Ms  float64  `json:"frame_time_p50_ms"`
	FrameTimeP95Ms  float64  `json:"frame_time_p95_ms"`
	FrameTimeP99Ms  float64  `json:"frame_time_p99_ms"`
	FrameTimeMaxMs  float64  `json:"frame_time_max_ms"`
	Stutters        int      `json:"stutters"`
	AvgCPUBusyMs    *float64 `json:"avg_cpu_busy_ms,omitempty"`
	AvgGPUBusyMs    *float64 `json:"avg_gpu_busy_ms,omitempty"`
	FrameTimeColumn string   `json:"frame_time_column"`
	Warnings        []string `json:"warnings"`
}

// Definitions used by Analyze:
//   - Avg FPS          = frames / total frame time.
//   - 1% / 0.1% low    = 1000 / mean of the slowest 1% / 0.1% frame times
//     (at least one frame).
//   - Pxx frame time   = nearest-rank percentile.
//   - Stutter          = frame time > 2 x median.
const stutterFactor = 2.0

var ErrNoFrames = errors.New("no valid frames found in capture")

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func percentile(sorted []float64, q float64) float64 {
	idx := int(math.Ceil(q*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func lowFPS(desc []float64, fraction float64) float64 {
	n := int(math.Ceil(fraction * float64(len(desc))))
	if n < 1 {
		n = 1
	}
	var sum float64
	for _, v := range desc[:n] {
		sum += v
	}
	return 1000 / (sum / float64(n))
}

func parseMs(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "NA") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, false
	}
	return v, true
}

// Analyze reads a PresentMon CSV (v1 or v2 metrics) and summarises every
// application in it. If app is non-empty only that executable is kept
// (case-insensitive match on the Application column).
func Analyze(r io.Reader, app string) ([]Summary, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = false
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	appIdx, ok := col["Application"]
	if !ok {
		return nil, errors.New("not a PresentMon CSV: missing Application column")
	}
	ftName := "MsBetweenPresents"
	ftIdx, ok := col[ftName]
	if !ok {
		return nil, errors.New("not a PresentMon CSV: missing MsBetweenPresents column")
	}
	cpuIdx, hasCPU := col["MsCPUBusy"]
	gpuIdx, hasGPU := col["MsGPUBusy"]

	type acc struct {
		ft             []float64
		cpuSum, gpuSum float64
		cpuN, gpuN     int
		skipped        int
		name           string
	}
	apps := map[string]*acc{}
	order := []string{}
	field := func(rec []string, i int) string {
		if i < len(rec) {
			return rec[i]
		}
		return ""
	}
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read row: %w", err)
		}
		name := strings.TrimSpace(field(rec, appIdx))
		if name == "" || (app != "" && !strings.EqualFold(name, app)) {
			continue
		}
		key := strings.ToLower(name)
		a := apps[key]
		if a == nil {
			a = &acc{name: name}
			apps[key] = a
			order = append(order, key)
		}
		v, ok := parseMs(field(rec, ftIdx))
		if !ok {
			a.skipped++
			continue
		}
		a.ft = append(a.ft, v)
		if hasCPU {
			if c, ok := parseMs(field(rec, cpuIdx)); ok {
				a.cpuSum += c
				a.cpuN++
			}
		}
		if hasGPU {
			if g, ok := parseMs(field(rec, gpuIdx)); ok {
				a.gpuSum += g
				a.gpuN++
			}
		}
	}

	var out []Summary
	for _, key := range order {
		a := apps[key]
		if len(a.ft) == 0 {
			continue
		}
		asc := append([]float64(nil), a.ft...)
		sort.Float64s(asc)
		desc := make([]float64, len(asc))
		for i, v := range asc {
			desc[len(asc)-1-i] = v
		}
		var total float64
		for _, v := range a.ft {
			total += v
		}
		median := percentile(asc, 0.5)
		stutters := 0
		for _, v := range a.ft {
			if v > stutterFactor*median {
				stutters++
			}
		}
		s := Summary{
			Application:     a.name,
			Frames:          len(a.ft),
			DurationSec:     round2(total / 1000),
			AvgFPS:          round2(float64(len(a.ft)) / (total / 1000)),
			OnePercentLow:   round2(lowFPS(desc, 0.01)),
			PointOneLow:     round2(lowFPS(desc, 0.001)),
			FrameTimeP50Ms:  round2(median),
			FrameTimeP95Ms:  round2(percentile(asc, 0.95)),
			FrameTimeP99Ms:  round2(percentile(asc, 0.99)),
			FrameTimeMaxMs:  round2(asc[len(asc)-1]),
			Stutters:        stutters,
			FrameTimeColumn: ftName,
			Warnings:        []string{},
		}
		if a.cpuN > 0 {
			v := round2(a.cpuSum / float64(a.cpuN))
			s.AvgCPUBusyMs = &v
		}
		if a.gpuN > 0 {
			v := round2(a.gpuSum / float64(a.gpuN))
			s.AvgGPUBusyMs = &v
		}
		if len(a.ft) < 1000 {
			s.Warnings = append(s.Warnings, fmt.Sprintf("only %d frames: 0.1%% low is not statistically meaningful", len(a.ft)))
		}
		if a.skipped > 0 {
			s.Warnings = append(s.Warnings, fmt.Sprintf("%d rows skipped (NA or invalid frame time)", a.skipped))
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, ErrNoFrames
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Frames > out[j].Frames })
	return out, nil
}
