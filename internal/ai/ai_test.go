package ai

import (
	"reflect"
	"testing"
)

func TestEstimate(t *testing.T) {
	o := Estimate(7, Quants[0], 4096)
	// 7e9 * 4.85 / 8 = 4.24 GB weights; overhead 0.5 + 0.7 = 1.2 GB
	if o.WeightsGB != 4.2 || o.TotalGB != 5.4 {
		t.Fatalf("%+v", o)
	}
}

func TestSuggest16GB(t *testing.T) {
	s := Suggest(16087, []string{"AVX2"})
	if s.BudgetGB != 11.8 {
		t.Fatalf("budget %v", s.BudgetGB)
	}
	if s.Recommended == nil || s.Recommended.ParamsB != 14 || s.Recommended.Quant != "Q4_K_M" {
		t.Fatalf("recommended %+v", s.Recommended)
	}
	if s.BestQuality == nil || s.BestQuality.Quant != "Q8_0" || s.BestQuality.ParamsB != 8 {
		t.Fatalf("best %+v", s.BestQuality)
	}
}

func TestSuggest4GB(t *testing.T) {
	s := Suggest(4000, nil)
	if s.Recommended == nil || s.Recommended.ParamsB > 1.5 {
		t.Fatalf("%+v", s.Recommended)
	}
	if s.ISANote == "" || len(s.Notes) < 2 {
		t.Fatalf("%+v", s)
	}
	tiny := Suggest(1024, nil)
	if tiny.Recommended != nil {
		t.Fatalf("1 GB machine should get no recommendation: %+v", tiny.Recommended)
	}
}

func TestThreadCandidates(t *testing.T) {
	if got := ThreadCandidates(14, 20, true); !reflect.DeepEqual(got, []int{5, 7, 9, 14, 20}) {
		t.Fatalf("hybrid: %v", got)
	}
	if got := ThreadCandidates(8, 16, false); !reflect.DeepEqual(got, []int{4, 7, 8, 16}) {
		t.Fatalf("plain: %v", got)
	}
	if got := ThreadCandidates(2, 4, false); !reflect.DeepEqual(got, []int{1, 2, 4}) {
		t.Fatalf("small: %v", got)
	}
	if DefaultThreads(14, true) != 7 || DefaultThreads(8, false) != 8 || JoinInts([]int{4, 6}) != "4,6" {
		t.Fatal("defaults")
	}
}

func TestParseBench(t *testing.T) {
	out := []byte(`build: x
[
  {"model_type": "llama 1B Q4_K - Medium", "model_size": 800000000, "n_threads": 6, "n_prompt": 128, "n_gen": 0, "avg_ts": 210.5, "stddev_ts": 3},
  {"model_type": "llama 1B Q4_K - Medium", "model_size": 800000000, "n_threads": 6, "n_prompt": 0, "n_gen": 32, "avg_ts": 41.25, "stddev_ts": 1},
  {"model_type": "llama 1B Q4_K - Medium", "model_size": 800000000, "n_threads": 8, "n_prompt": 128, "n_gen": 0, "avg_ts": 250.1, "stddev_ts": 3},
  {"model_type": "llama 1B Q4_K - Medium", "model_size": 800000000, "n_threads": 8, "n_prompt": 0, "n_gen": 32, "avg_ts": 38.9, "stddev_ts": 1}
]`)
	s, err := ParseBench(out)
	if err != nil {
		t.Fatal(err)
	}
	if s.BestThreads != 6 || s.GenTS["6"] != 41.25 || s.PromptTS["8"] != 250.1 || s.Model == "" {
		t.Fatalf("%+v", s)
	}
	if _, err := ParseBench([]byte("error: model not found")); err == nil {
		t.Fatal("expected error")
	}
}

func TestCPUOnlyEnv(t *testing.T) {
	e := CPUOnlyEnv(6)
	if e["CUDA_VISIBLE_DEVICES"] != "-1" || e["OMP_NUM_THREADS"] != "6" {
		t.Fatalf("%v", e)
	}
}
