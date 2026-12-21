package ai

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ThreadCandidates returns thread counts worth benchmarking. On hybrid CPUs
// (Intel P+E cores) the fastest setting is usually near the number of
// performance cores, which Windows does not report directly, so a spread
// around half the physical cores is tested.
func ThreadCandidates(physical, logical int, hybrid bool) []int {
	if physical < 1 {
		physical = 1
	}
	if logical < physical {
		logical = physical
	}
	set := map[int]bool{physical: true}
	if hybrid {
		half := (physical + 1) / 2
		for _, v := range []int{half - 2, half, half + 2} {
			if v >= 1 {
				set[v] = true
			}
		}
	} else {
		if physical > 2 {
			set[physical-1] = true
		}
		if physical/2 >= 1 {
			set[physical/2] = true
		}
	}
	if logical > physical {
		set[logical] = true
	}
	var out []int
	for v := range set {
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}

// DefaultThreads is used before any benchmark exists.
func DefaultThreads(physical int, hybrid bool) int {
	if physical < 1 {
		return 1
	}
	if hybrid {
		return (physical + 1) / 2
	}
	return physical
}

// JoinInts formats thread counts for llama-bench's -t "a,b,c".
func JoinInts(v []int) string {
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = strconv.Itoa(x)
	}
	return strings.Join(s, ",")
}

// BenchRow is one llama-bench result (JSON output, -o json).
type BenchRow struct {
	ModelType string  `json:"model_type"`
	ModelSize int64   `json:"model_size"`
	Threads   int     `json:"n_threads"`
	NPrompt   int     `json:"n_prompt"`
	NGen      int     `json:"n_gen"`
	AvgTS     float64 `json:"avg_ts"`
	StddevTS  float64 `json:"stddev_ts"`
}

// BenchSummary is the per-thread-count result.
type BenchSummary struct {
	Model       string             `json:"model"`
	Rows        []BenchRow         `json:"rows"`
	BestThreads int                `json:"best_threads_for_generation"`
	GenTS       map[string]float64 `json:"generation_tokens_per_sec_by_threads"`
	PromptTS    map[string]float64 `json:"prompt_tokens_per_sec_by_threads"`
}

// ParseBench reads llama-bench -o json output and picks the thread count with
// the highest generation speed (the speed users feel while the model writes).
func ParseBench(out []byte) (BenchSummary, error) {
	s := BenchSummary{GenTS: map[string]float64{}, PromptTS: map[string]float64{}}
	start := strings.IndexByte(string(out), '[')
	if start < 0 {
		return s, fmt.Errorf("llama-bench produced no JSON")
	}
	if err := json.Unmarshal(out[start:], &s.Rows); err != nil {
		return s, fmt.Errorf("parse llama-bench JSON: %w", err)
	}
	best := -1.0
	for _, r := range s.Rows {
		s.Model = r.ModelType
		k := strconv.Itoa(r.Threads)
		v := float64(int(r.AvgTS*100)) / 100
		if r.NGen > 0 && r.NPrompt == 0 {
			s.GenTS[k] = v
			if r.AvgTS > best {
				best, s.BestThreads = r.AvgTS, r.Threads
			}
		} else if r.NPrompt > 0 && r.NGen == 0 {
			s.PromptTS[k] = v
		}
	}
	if s.BestThreads == 0 {
		return s, fmt.Errorf("llama-bench output has no generation test")
	}
	return s, nil
}
