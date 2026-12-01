package main

import (
	"context"
	"math"
	"testing"
)

func TestWilsonInterval(t *testing.T) {
	for _, v := range []struct {
		p, n   int
		lo, hi float64
	}{{0, 6, 0, 39.0334}, {5, 6, 43.6497, 96.9947}, {6, 6, 60.9666, 100}} {
		got := passEstimate(v.p, v.n)
		if math.Abs(got.Low-v.lo) > .001 || math.Abs(got.High-v.hi) > .001 {
			t.Fatalf("%d/%d: %+v", v.p, v.n, got)
		}
	}
}
func TestDominanceWithTiesAndUnknownCost(t *testing.T) {
	rows := []observation{{Cost: 4, Passed: 3, CostKnown: true}, {Cost: 2, Passed: 3, CostKnown: true}, {Cost: 2, Passed: 3, CostKnown: true}, {Cost: 2, Passed: 2, CostKnown: true}, {Cost: 6, Passed: 4, CostKnown: true}, {Cost: 0, Passed: 6}}
	markFrontier(rows)
	want := []bool{false, true, true, false, true, false}
	for i, r := range rows {
		if r.Frontier != want[i] {
			t.Errorf("row %d frontier=%t", i, r.Frontier)
		}
	}
}
func TestSampleAnalytics(t *testing.T) {
	ctx := context.Background()
	db, err := openStore(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = seedDemo(ctx, db); err != nil {
		t.Fatal(err)
	}
	runs, err := readRuns(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	v, err := compare(runs[1], runs[0])
	if err != nil {
		t.Fatal(err)
	}
	incomplete := runs[0]
	incomplete.Status = "incomplete"
	other := runs[0]
	other.DatasetHash = "different"
	missing := runs[0]
	missing.ID = 9
	missing.Results = append([]Result(nil), missing.Results...)
	missing.Results[0].Attempts = []Attempt{{UsageSource: "unknown"}}
	a := analyze(v, append(runs, incomplete, other, missing))
	if len(a.History) != 3 || len(a.Frontier.Dots) != 2 || len(a.Regressed) != 1 || a.Regressed[0] != "T03" || math.Abs(a.Delta+100.0/6) > .0001 || a.SavingsPercent == nil || math.Abs(*a.SavingsPercent-53.26087) > .001 {
		t.Fatal(a)
	}
	for _, dot := range a.Frontier.Dots {
		if !dot.Frontier || dot.Link != "/?base=1&candidate=2#tasks" {
			t.Fatal(dot)
		}
	}
	for _, r := range a.History {
		if r.ID == 9 && (r.CostKnown || r.LatencyKnown) {
			t.Fatal(r)
		}
	}
}
