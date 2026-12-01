package main

import "time"

// All prices are simulated micro-USD per token. A nil estimate means unknown.
type Attempt struct {
	Model                     string
	InputTokens, OutputTokens int
	EstimatedMicroUSD         *int64
	UsageSource               string
	LocalExecutionNS          *int64 `json:",omitempty"`
}
type Result struct {
	ID, Category, Prompt, Expected, Output, Reason string
	Passed                                         bool
	Attempts                                       []Attempt
	MetricScores                                   map[string]int `json:",omitempty"`
}
type Run struct {
	ID                                     int64
	Dataset, Scorer, Policy, Mode, Created string
	DatasetHash, Status                    string
	Planned                                int
	Prices                                 map[string]int64
	Results                                []Result
}

func newRun(d Dataset, policy string) Run {
	return Run{Dataset: d.label(), DatasetHash: d.Hash, Planned: len(d.Tasks), Status: "incomplete", Scorer: "exact-match-v1", Policy: policy, Mode: "simulated", Prices: map[string]int64{"premium": 8, "economy": 1}, Results: []Result{}}
}
func scoreTask(r Run, t Task) Result {
	start := time.Now()
	policy := r.Policy
	model, reason, output := "premium", "Fixed policy selects premium for every task.", t.Premium
	if policy == "category-v1" {
		if t.Category == "lookup" {
			model, reason, output = "economy", "Lookup category selects economy.", t.Economy
		} else {
			reason = "Reasoning category selects premium."
		}
	}
	in, out := (len(t.Prompt)+3)/4, (len(output)+3)/4
	cost := int64(in+out) * r.Prices[model]
	passed := output == t.Expected
	score := 0
	if passed {
		score = 1
	}
	elapsed := time.Since(start).Nanoseconds()
	return Result{ID: t.ID, Category: t.Category, Prompt: t.Prompt, Expected: t.Expected, Output: output, Reason: reason, Passed: passed, MetricScores: map[string]int{r.Scorer: score}, Attempts: []Attempt{{Model: model, InputTokens: in, OutputTokens: out, EstimatedMicroUSD: &cost, UsageSource: "simulated", LocalExecutionNS: &elapsed}}}
}

type Totals struct {
	Passed, Tasks, Known, Attempts int
	Cost                           int64
}

func totals(r Run) (s Totals) {
	for _, t := range r.Results {
		s.Tasks++
		if t.Passed {
			s.Passed++
		}
		for _, a := range t.Attempts {
			s.Attempts++
			if a.EstimatedMicroUSD != nil {
				s.Known++
				s.Cost += *a.EstimatedMicroUSD
			}
		}
	}
	return
}
