package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testEngine(t *testing.T) engine {
	t.Helper()
	e, err := loadEngine("")
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func TestComparison(t *testing.T) {
	d, err := loadDataset("sample-v1", "mock")
	if err != nil {
		t.Fatal(err)
	}
	makeRun := func(p string) Run {
		eng := testEngine(t)
		r := eng.newRun(d, p)
		for _, task := range d.Tasks {
			r.Results = append(r.Results, eng.scoreTask(context.Background(), r, task))
		}
		r.Status = "completed"
		return r
	}
	a, b := makeRun("fixed-v1"), makeRun("category-v1")
	v, e := compare(a, b)
	if e != nil || v.A.Passed != 6 || v.B.Passed != 5 || v.Savings <= 0 || !v.Complete {
		t.Fatalf("comparison: %+v, %v", v, e)
	}
	for _, r := range b.Results {
		p := r.Attempts[0]
		want := int64(p.InputTokens+p.OutputTokens) * (*b.Configuration.Tiers[p.Tier].Input) / 1000
		if *p.EstimatedMicroUSD != want {
			t.Fatal("pricing", r.ID)
		}
	}
	b.Results[0].Attempts[0].EstimatedMicroUSD = nil
	v, _ = compare(a, b)
	if v.Complete {
		t.Fatal("missing estimate counted as known")
	}
	b.Results[0].Expected = "changed"
	if _, e := compare(a, b); e == nil {
		t.Fatal("accepted incompatible tasks")
	}
}
func TestStartupPersistenceAndDashboard(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "demo.db")
	db, e := openStore(ctx, path)
	if e != nil {
		t.Fatal(e)
	}
	if e = seedDemo(ctx, db); e != nil {
		t.Fatal(e)
	}
	db.Close()
	db, e = openStore(ctx, path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = seedDemo(ctx, db); e != nil {
		t.Fatal(e)
	}
	if _, e = testEngine(t).evaluateRuns(ctx, db, Dataset{}, 0, "fixed-v1", "bad"); e == nil {
		t.Fatal("invalid policy committed")
	}
	h := handler(db)
	for _, url := range []string{"/", "/api/runs", "/api/runs/2", "/?base=2&candidate=1", "/api/runs/99"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		body := w.Body.String()
		if url == "/api/runs/99" {
			if w.Code != 404 {
				t.Fatal(w.Code)
			}
			continue
		}
		if w.Code != 200 {
			t.Fatal(url, w.Code)
		}
		if url == "/" && (!strings.Contains(body, "53.3% cost savings") || !strings.Contains(body, "Pass → Fail") || !strings.Contains(body, "Candidate JSON") || !strings.Contains(body, "Lookup category selects economy")) {
			t.Fatal("dashboard incomplete", body)
		}
		if url == "/api/runs" {
			var runs []Run
			if e = json.Unmarshal(w.Body.Bytes(), &runs); e != nil || len(runs) != 2 {
				t.Fatal("run history", e, len(runs))
			}
		}
	}
}

func TestInterruptedEvaluation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db, err := openStore(ctx, filepath.Join(t.TempDir(), "progress.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := seedDemo(ctx, db); err != nil {
		t.Fatal(err)
	}
	d, err := loadDataset("support-v1", "mock")
	if err != nil {
		t.Fatal(err)
	}
	stop := &cancelAfterTask{writer: db, cancel: cancel}
	_, err = testEngine(t).evaluateRuns(ctx, stop, d, 0, "category-v1")
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	runs, err := readRuns(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	partial := runs[0]
	if partial.Status != "incomplete" || len(partial.Results) != 1 || partial.Planned != 4 {
		t.Fatal(partial)
	}
	if _, err := compare(partial, partial); err == nil {
		t.Fatal("partial comparison allowed")
	}
	w := httptest.NewRecorder()
	handler(db).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(w.Body.String(), "1 / 4 tasks saved") || strings.Contains(w.Body.String(), `<option value="3"`) {
		t.Fatal(w.Body.String())
	}
}

type cancelAfterTask struct {
	writer
	cancel context.CancelFunc
}

func (w *cancelAfterTask) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	result, err := w.writer.ExecContext(ctx, query, args...)
	if err == nil && strings.HasPrefix(query, "UPDATE") {
		w.cancel()
	}
	return result, err
}
func TestDatasetRevisions(t *testing.T) {
	d, err := loadDataset("datasets/support-v1.json", "mock")
	if err != nil {
		t.Fatal(err)
	}
	builtin, err := loadDataset("support-v1", "mock")
	if err != nil || d.Hash != builtin.Hash {
		t.Fatal("fixture hash mismatch", err)
	}
	path := filepath.Join(t.TempDir(), "modified.json")
	write := func() {
		t.Helper()
		b, e := json.Marshal(d)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	d.Tasks[0].Economy = "changed"
	write()
	changed, err := loadDataset(path, "mock")
	if err != nil || changed.Hash == builtin.Hash {
		t.Fatal("undetected revision", err)
	}
	d.Tasks[1].ID = d.Tasks[0].ID
	write()
	if _, err := loadDataset(path, "mock"); err == nil {
		t.Fatal("accepted duplicate task")
	}
}

func TestProviderDatasetRequirements(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")
	err := os.WriteFile(path, []byte(`{"name":"support","version":1,"tasks":[{"id":"S01","category":"lookup","prompt":"Label duplicate charge","expected":"billing"}]}`), 0600)
	if err != nil {
		t.Fatal(err)
	}
	d, err := loadDataset(path, "openai")
	if err != nil || len(d.Tasks) != 1 || d.Tasks[0].Expected != "billing" {
		t.Fatalf("live dataset: %+v, %v", d, err)
	}
	if _, err := loadDataset(path, "mock"); err == nil || !strings.Contains(err.Error(), "S01") {
		t.Fatalf("missing mock answers: %v", err)
	}
	for _, provider := range []string{"mock", "openai"} {
		d, err := loadDataset("sample-v1", provider)
		if err != nil || d.Hash != "1c09326e28bcf9d82e0c480eaabe20801c856092929d72ebeeafea006337ae24" {
			t.Fatalf("historical revision: %s, %v", d.Hash, err)
		}
	}
}
