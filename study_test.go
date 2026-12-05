package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestOfflineStudy(t *testing.T) {
	ctx := context.Background()
	db, err := openStore(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var out bytes.Buffer
	if err := studyCommand(ctx, db, nil, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"fixed-economy-v1 (#1): 3/6 correct", "category-v1 (#2): 5/6 correct, $0.000258", "fixed-v1 (#3): 6/6 correct", "T03 expected=", "T04 expected=", "T05 expected=", "category 5 correct, uniform random mean 4.000 correct"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	out.Reset()
	if err := studyCommand(ctx, db, []string{"-dataset", "fallback-v1"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Allocation replay unavailable") {
		t.Fatal(out.String())
	}
}

func TestFixedEconomyErrorStaysOnEconomy(t *testing.T) {
	e := testEngine(t)
	result := e.scoreTask(context.Background(), e.newRun(Dataset{}, "fixed-economy-v1"), Task{MockEconomyUnavailable: true})
	if len(result.Attempts) != 1 || result.Attempts[0].Tier != "economy" || result.Fallback || result.Attempts[0].Error == "" {
		t.Fatal(result)
	}
}
