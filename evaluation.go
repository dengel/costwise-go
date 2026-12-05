package main

import (
	"context"
	"strings"
	"time"
)

// Estimated costs are rounded to whole micro-USD per request. A nil estimate means unknown.
type Attempt struct {
	Model                      string
	Tier, ReportedModel, Error string `json:",omitempty"`
	CachedTokens               int    `json:",omitempty"`
	InputTokens, OutputTokens  int
	EstimatedMicroUSD          *int64
	UsageSource                string
	LocalExecutionNS           *int64 `json:",omitempty"`
}
type Result struct {
	ID, Category, Prompt, Expected, Output, Reason string
	SelectedTier, Complexity                       string `json:",omitempty"`
	Fallback                                       bool   `json:",omitempty"`
	Passed                                         bool
	Attempts                                       []Attempt
	MetricScores                                   map[string]int `json:",omitempty"`
}
type Run struct {
	Trial                                  *trialRef `json:",omitempty"`
	ID                                     int64
	Dataset, Scorer, Policy, Mode, Created string
	DatasetHash, Status                    string
	Planned                                int
	Prices                                 map[string]int64 `json:",omitempty"` // Phase 1/2 snapshots.
	Configuration                          *Config          `json:",omitempty"`
	Results                                []Result
}

func (e engine) newRun(d Dataset, policy string) Run {
	mode := "simulated"
	if e.config.Provider != "mock" {
		mode = "live"
	}
	return Run{Dataset: d.label(), DatasetHash: d.Hash, Planned: len(d.Tasks), Status: "incomplete", Scorer: "exact-match-v1", Policy: policy, Mode: mode, Configuration: &e.config, Results: []Result{}}
}
func (e engine) scoreTask(ctx context.Context, r Run, t Task) Result {
	v := Result{ID: t.ID, Category: t.Category, Prompt: t.Prompt, Expected: t.Expected, SelectedTier: "premium", Reason: "Fixed policy selects premium for every task.", Complexity: "low"}
	if t.Category == "reasoning" || len(strings.Fields(t.Prompt)) > 40 {
		v.Complexity = "high"
	}
	if r.Policy == "fixed-economy-v1" {
		v.SelectedTier = "economy"
		v.Reason = "Fixed economy policy selects economy for every task."
	}
	if r.Policy == "category-v1" {
		if t.Category == "lookup" {
			v.SelectedTier = "economy"
			v.Reason = "Lookup category selects economy."
		} else {
			v.Reason = "Reasoning category selects premium."
		}
	}
	if r.Policy == "complexity-v1" {
		if v.Complexity == "high" {
			v.Reason = "Reasoning category or more than 40 words selects premium."
		} else {
			v.SelectedTier = "economy"
			v.Reason = "Lookup with at most 40 words selects economy."
		}
	}
	tier := v.SelectedTier
	for {
		spec := e.config.Tiers[tier]
		start := time.Now()
		response := e.call.invoke(ctx, tier, spec.Model, t)
		elapsed := time.Since(start).Nanoseconds()
		attempt := Attempt{Model: spec.Model, Tier: tier, ReportedModel: response.model, Error: response.problem, LocalExecutionNS: &elapsed, UsageSource: "unknown"}
		if u := response.usage; u != nil {
			attempt.InputTokens = u.in
			attempt.CachedTokens = u.cached
			attempt.OutputTokens = u.out
			cost := u.cost(spec)
			attempt.EstimatedMicroUSD = &cost
			attempt.UsageSource = "provider"
			if r.Mode == "simulated" {
				attempt.UsageSource = "simulated"
			}
		}
		v.Attempts = append(v.Attempts, attempt)
		if response.problem == "" {
			v.Output = response.output
			v.Passed = v.Output == t.Expected
			break
		}
		if r.Policy == "fixed-economy-v1" || tier != "economy" || !response.retry || ctx.Err() != nil || spec.Model == e.config.Tiers["premium"].Model {
			break
		}
		tier = "premium"
		v.Fallback = true
	}
	score := 0
	if v.Passed {
		score = 1
	}
	v.MetricScores = map[string]int{r.Scorer: score}
	return v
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
