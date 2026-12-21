// Package ai implements the AI/heavy-compute lane (Master Plan v3.0, Lane D):
// model-size advice, CPU thread tuning and llama.cpp benchmarking.
package ai

import (
	"fmt"
	"math"
)

// Quant is a GGUF quantisation with its approximate bits per weight.
type Quant struct {
	Name string
	BPW  float64
}

// Approximate bits-per-weight of common llama.cpp quantisations.
var Quants = []Quant{
	{"Q4_K_M", 4.85},
	{"Q5_K_M", 5.69},
	{"Q8_0", 8.5},
}

// Common open model sizes, in billions of parameters.
var ModelSizesB = []float64{0.5, 1, 1.5, 3, 4, 7, 8, 12, 14, 24, 32, 70}

// Option is one model size / quantisation that fits in memory.
type Option struct {
	ParamsB      float64 `json:"params_billion"`
	Quant        string  `json:"quant"`
	WeightsGB    float64 `json:"weights_gb"`
	TotalGB      float64 `json:"estimated_total_gb"`
	ContextToken int     `json:"context_tokens"`
}

// Suggestion is the advice for one machine.
type Suggestion struct {
	TotalRAMGB  float64  `json:"total_ram_gb"`
	BudgetGB    float64  `json:"budget_gb"`
	Recommended *Option  `json:"recommended"`
	BestQuality *Option  `json:"best_quality_that_fits"`
	AllThatFit  []Option `json:"all_that_fit"`
	ISANote     string   `json:"isa_note"`
	Notes       []string `json:"notes"`
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// Estimate returns weights and total memory for params (billions) at a
// quantisation and context length. KV-cache and runtime overhead are
// approximated as 0.1 GB per billion parameters per 4k context plus 0.5 GB.
func Estimate(paramsB float64, q Quant, ctx int) Option {
	weights := paramsB * 1e9 * q.BPW / 8 / 1e9
	overhead := 0.5 + 0.1*paramsB*float64(ctx)/4096
	return Option{ParamsB: paramsB, Quant: q.Name, WeightsGB: round1(weights), TotalGB: round1(weights + overhead), ContextToken: ctx}
}

// Suggest picks model sizes for a machine. reserveGB is kept for Windows and
// other apps (default 4 GB on 16 GB machines, scaled down on smaller ones).
func Suggest(totalRAMMB int64, isa []string) Suggestion {
	total := float64(totalRAMMB) / 1024
	reserve := math.Min(4, math.Max(1.5, total*0.25))
	s := Suggestion{TotalRAMGB: round1(total), BudgetGB: round1(total - reserve), Notes: []string{}}
	const ctx = 4096
	for _, p := range ModelSizesB {
		for _, q := range Quants {
			o := Estimate(p, q, ctx)
			if o.TotalGB <= s.BudgetGB {
				s.AllThatFit = append(s.AllThatFit, o)
			}
		}
	}
	// Recommended: the largest model that fits at Q4_K_M, the usual best
	// quality-per-GB trade-off on CPU.
	for i := len(s.AllThatFit) - 1; i >= 0; i-- {
		if s.AllThatFit[i].Quant == "Q4_K_M" {
			o := s.AllThatFit[i]
			s.Recommended = &o
			break
		}
	}
	// Best quality: the largest model that still fits at Q8_0, else Q5_K_M.
	for _, want := range []string{"Q8_0", "Q5_K_M"} {
		for i := len(s.AllThatFit) - 1; i >= 0; i-- {
			if s.AllThatFit[i].Quant == want {
				o := s.AllThatFit[i]
				s.BestQuality = &o
				break
			}
		}
		if s.BestQuality != nil {
			break
		}
	}
	has := map[string]bool{}
	for _, f := range isa {
		has[f] = true
	}
	switch {
	case has["AVX512F"]:
		s.ISANote = "AVX-512 available: llama.cpp selects its fastest CPU kernels"
	case has["AVX2"]:
		s.ISANote = "AVX2 available: good llama.cpp CPU performance"
	default:
		s.ISANote = "no AVX2: llama.cpp will be slow; prefer models of 1-3B parameters"
	}
	if s.Recommended == nil {
		s.Notes = append(s.Notes, fmt.Sprintf("only %.1f GB usable: close other apps or use a 0.5-1B model", s.BudgetGB))
	}
	s.Notes = append(s.Notes,
		"generation speed on CPU is limited by memory bandwidth: smaller models answer faster; measure with 'wens-nogpu ai bench'",
		"download GGUF files yourself (e.g. from Hugging Face) and check each model's licence")
	return s
}
