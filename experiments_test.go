package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExperimentWorkflow(t *testing.T) {
	ctx := context.Background()
	db, err := openStore(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = experimentCommand(ctx, db, []string{"-name", "Demo", "-trials", "3"}); err != nil {
		t.Fatal(err)
	}
	h := handler(db)
	for url, want := range map[string][]string{"/experiments": {"Demo", "3 planned pairs"}, "/experiments/1": {"6 unique tasks", "6 completed runs", "3 / 3 completed pairs", "53.3%", "Consistent regression", "T03", "$0.000258", "/api/runs/6"}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		for _, s := range want {
			if !strings.Contains(w.Body.String(), s) {
				t.Fatalf("%s missing %s", url, s)
			}
		}
	}
	runs, err := readRuns(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	runs[0].Results[2].Passed = true
	runs[2].Status = "incomplete"
	v := summarize(experiment{ID: 1}, runs)
	if v.Complete != 2 || v.Finished != 5 || v.Tasks["T03"].CandidatePass != 1 || v.Tasks["T03"].Regressed != 1 || v.Pairs[1].Matched {
		t.Fatalf("incorrect partial or flaky results: %+v", v)
	}
}
