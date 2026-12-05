package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

//go:embed dashboard.html
var dashboard string

//go:embed analytics.html
var analyticsTemplate string

var page = template.Must(template.New("dashboard").Funcs(template.FuncMap{"usd": func(n int64) string { return fmt.Sprintf("$%.6f", float64(n)/1e6) }}).Parse(dashboard + analyticsTemplate))

type pair struct{ A, B Result }
type comparison struct {
	Analytics       analytics
	Runs, Partial   []Run
	Base, Candidate Run
	A, B            Totals
	Savings         int64
	Complete        bool
	Rows            []pair
}

func compare(a, b Run) (comparison, error) {
	v := comparison{Base: a, Candidate: b, A: totals(a), B: totals(b)}
	if a.Status != "completed" || b.Status != "completed" {
		return v, errors.New("only completed runs can be compared")
	}
	if a.DatasetHash != b.DatasetHash {
		return v, errors.New("dataset revisions differ")
	}
	if a.Dataset != b.Dataset || a.Scorer != b.Scorer || a.Mode != b.Mode || len(a.Results) != len(b.Results) {
		return v, errors.New("runs require matching datasets, scoring rules, modes and task sets")
	}
	byID := map[string]Result{}
	for _, r := range b.Results {
		byID[r.ID] = r
	}
	for _, r := range a.Results {
		other, ok := byID[r.ID]
		if !ok || r.Prompt != other.Prompt || r.Expected != other.Expected {
			return v, errors.New("task sets differ")
		}
		delete(byID, r.ID)
		v.Rows = append(v.Rows, pair{r, other})
	}
	v.Complete = v.A.Known == v.A.Attempts && v.B.Known == v.B.Attempts
	v.Savings = v.A.Cost - v.B.Cost
	return v, nil
}
func selectRun(runs []Run, id, policy string) (Run, bool) {
	for _, r := range runs {
		if id == strconv.FormatInt(r.ID, 10) || (id == "" && r.Policy == policy) {
			return r, true
		}
	}
	return Run{}, false
}
func handler(db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	registerExperiments(mux, db)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		runs, e := readRuns(r.Context(), db)
		if e != nil {
			http.Error(w, "cannot load runs", 500)
			return
		}
		var finished, partial []Run
		for _, run := range runs {
			if run.Status == "completed" {
				finished = append(finished, run)
			} else {
				partial = append(partial, run)
			}
		}
		a, ok := selectRun(finished, r.FormValue("base"), "fixed-v1")
		b, ok2 := selectRun(finished, r.FormValue("candidate"), "category-v1")
		if r.FormValue("candidate") == "" && ok {
			// Prefer the latest compatible pair, even after a single-policy invocation.
			for _, base := range finished {
				if r.FormValue("base") != "" && base.ID != a.ID || r.FormValue("base") == "" && base.Policy != "fixed-v1" {
					continue
				}
				found := false
				for _, candidate := range finished {
					if candidate.Policy == "category-v1" {
						if _, err := compare(base, candidate); err == nil {
							a, b, ok2, found = base, candidate, true, true
							break
						}
					}
				}
				if found {
					break
				}
			}
		}
		if !ok || !ok2 {
			http.Error(w, "unknown run", 404)
			return
		}
		v, e := compare(a, b)
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		v.Runs = finished
		v.Partial = partial
		v.Analytics = analyze(v, finished)
		if e := page.Execute(w, v); e != nil {
			slog.Error("render dashboard", "error", e)
		}
	})
	mux.HandleFunc("GET /api/runs", func(w http.ResponseWriter, r *http.Request) {
		runs, e := readRuns(r.Context(), db)
		if e != nil {
			http.Error(w, "cannot load runs", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(runs)
	})
	mux.HandleFunc("GET /api/runs/{id}", func(w http.ResponseWriter, r *http.Request) {
		runs, e := readRuns(r.Context(), db)
		if e != nil {
			http.Error(w, "cannot load run", 500)
			return
		}
		v, ok := selectRun(runs, r.PathValue("id"), "")
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	})
	return mux
}
func env(name, fallback string) string {
	if s := os.Getenv(name); s != "" {
		return s
	}
	return fallback
}
func execute(ctx context.Context, args []string) error {
	db, e := openStore(ctx, env("COSTWISE_DB", "costwise.db"))
	if e != nil {
		return e
	}
	defer db.Close()
	if len(args) > 0 && args[0] == "study" {
		return studyCommand(ctx, db, args[1:], os.Stdout)
	}
	if len(args) > 0 && args[0] == "experiment" {
		return experimentCommand(ctx, db, args[1:])
	}
	if len(args) > 0 && args[0] == "run" {
		flags := flag.NewFlagSet("run", flag.ContinueOnError)
		config := flags.String("config", "", "versioned provider and pricing JSON file")
		source := flags.String("dataset", "sample-v1", "embedded dataset name or JSON file path")
		delay := flags.Duration("task-delay", 0, "pause before each simulated task")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if *delay < 0 {
			return errors.New("negative task delay")
		}
		eng, err := loadEngine(*config)
		if err != nil {
			return err
		}
		d, err := loadDataset(*source, eng.config.Provider)
		if err != nil {
			return err
		}
		policies := flags.Args()
		if len(policies) == 0 {
			policies = []string{"fixed-v1", "category-v1"}
		}
		ids, e := eng.evaluateRuns(ctx, db, d, *delay, policies...)
		if e == nil {
			fmt.Println("Saved runs", ids)
		}
		return e
	}
	if len(args) > 0 {
		return errors.New("usage: costwise [run|experiment|study]")
	}
	if e = seedDemo(ctx, db); e != nil {
		return e
	}
	srv := http.Server{Addr: env("COSTWISE_ADDR", "127.0.0.1:8080"), Handler: handler(db), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	slog.Info("serving dashboard", "address", srv.Addr)
	select {
	case e := <-done:
		return e
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(stop)
	}
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if e := execute(ctx, os.Args[1:]); e != nil {
		slog.Error("costwise", "error", e)
		os.Exit(1)
	}
}
