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
	"net/http"
	"strings"
	"time"
)

type trialRef struct {
	ExperimentID int64
	Number       int
	Role         string
}
type experiment struct {
	ID                                                              int64
	Name, Dataset, Revision, Baseline, Candidate, Created, Provider string
	Trials, Tasks                                                   int
}

func validPolicy(p string) bool {
	return p == "fixed-v1" || p == "fixed-economy-v1" || p == "category-v1" || p == "complexity-v1"
}
func experimentCommand(ctx context.Context, db *sql.DB, args []string) error {
	f := flag.NewFlagSet("experiment", flag.ContinueOnError)
	name := f.String("name", "", "experiment name")
	dataset := f.String("dataset", "sample-v1", "dataset name or file")
	config := f.String("config", "", "provider and price configuration")
	base := f.String("baseline", "fixed-v1", "baseline policy")
	candidate := f.String("candidate", "category-v1", "candidate policy")
	trials := f.Int("trials", 3, "paired trials")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || strings.TrimSpace(*name) == "" || *trials < 1 || !validPolicy(*base) || !validPolicy(*candidate) {
		return errors.New("provide -name, a positive -trials count and valid policies")
	}
	e, err := loadEngine(*config)
	if err != nil {
		return err
	}
	d, err := loadDataset(*dataset, e.config.Provider)
	if err != nil {
		return err
	}
	spec := experiment{Name: strings.TrimSpace(*name), Dataset: d.label(), Revision: d.Hash, Baseline: *base, Candidate: *candidate, Created: time.Now().UTC().Format(time.RFC3339Nano), Trials: *trials, Tasks: len(d.Tasks), Provider: e.config.Provider}
	b, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	row, err := db.ExecContext(ctx, "INSERT INTO experiments(spec) VALUES(?)", string(b))
	if err != nil {
		return err
	}
	id, err := row.LastInsertId()
	if err != nil {
		return err
	}
	fmt.Printf("Experiment #%d · /experiments/%d\n", id, id)
	for i := 0; i < spec.Trials; i++ {
		for _, role := range []string{"baseline", "candidate"} {
			policy := spec.Baseline
			if role == "candidate" {
				policy = spec.Candidate
			}
			r := e.newRun(d, policy)
			r.Trial = &trialRef{id, i + 1, role}
			if _, err = e.executeRun(ctx, db, d, 0, r); err != nil {
				return err
			}
		}
	}
	return nil
}

type span struct {
	Low, High float64
	N         int
}

func (s *span) add(x float64) {
	if s.N == 0 {
		s.Low = x
		s.High = x
	} else {
		s.Low = min(s.Low, x)
		s.High = max(s.High, x)
	}
	s.N++
}

type trialPair struct {
	Number          int
	Base, Candidate Run
	Matched         bool
	Saving          string
}
type consistency struct{ BaselinePass, CandidatePass, Regressed int }
type report struct {
	Spec                                             experiment
	Pairs                                            []trialPair
	Complete, Finished                               int
	Tasks                                            map[string]*consistency
	BaseRate, CandidateRate, BaseCost, CandidateCost span
}

func summarize(spec experiment, runs []Run) report {
	v := report{Spec: spec, Tasks: map[string]*consistency{}}
	// Allocate rows only for trials that actually started.
	groups := map[int]*trialPair{}
	for _, r := range runs {
		ref := r.Trial
		if ref == nil || ref.ExperimentID != spec.ID {
			continue
		}
		p := groups[ref.Number]
		if p == nil {
			p = &trialPair{Number: ref.Number, Saving: "Unknown"}
			groups[ref.Number] = p
		}
		if ref.Role == "baseline" {
			p.Base = r
		} else {
			p.Candidate = r
		}
		if r.Status == "completed" {
			v.Finished++
		}
	}
	for i := 1; i <= len(groups); i++ {
		p := groups[i]
		if p == nil {
			continue
		}
		c, err := compare(p.Base, p.Candidate)
		if err == nil && c.A.Tasks > 0 {
			p.Matched = true
			v.Complete++
			v.BaseRate.add(100 * float64(c.A.Passed) / float64(c.A.Tasks))
			v.CandidateRate.add(100 * float64(c.B.Passed) / float64(c.B.Tasks))
			if c.A.Known == c.A.Attempts {
				v.BaseCost.add(float64(c.A.Cost) / 1e6)
			}
			if c.B.Known == c.B.Attempts {
				v.CandidateCost.add(float64(c.B.Cost) / 1e6)
			}
			if c.Complete && c.A.Cost > 0 {
				p.Saving = fmt.Sprintf("%.1f%%", 100*float64(c.Savings)/float64(c.A.Cost))
			}
			for _, pair := range c.Rows {
				s := v.Tasks[pair.A.ID]
				if s == nil {
					s = &consistency{}
					v.Tasks[pair.A.ID] = s
				}
				if pair.A.Passed {
					s.BaselinePass++
				}
				if pair.B.Passed {
					s.CandidatePass++
				}
				if pair.A.Passed && !pair.B.Passed {
					s.Regressed++
				}
			}
		}
		v.Pairs = append(v.Pairs, *p)
	}
	return v
}

//go:embed experiments.html
var experimentHTML string
var experimentsPage = template.Must(template.New("experiments").Parse(experimentHTML))

func registerExperiments(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("GET /experiments", func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), "SELECT id,spec FROM experiments ORDER BY id DESC")
		if err != nil {
			http.Error(w, "cannot read history", 500)
			return
		}
		defer rows.Close()
		var items []experiment
		for rows.Next() {
			var id int64
			var raw string
			var s experiment
			if rows.Scan(&id, &raw) != nil || json.Unmarshal([]byte(raw), &s) != nil {
				http.Error(w, "invalid experiment", 500)
				return
			}
			s.ID = id
			items = append(items, s)
		}
		if rows.Err() != nil {
			http.Error(w, "cannot read history", 500)
			return
		}
		experimentsPage.ExecuteTemplate(w, "history", items)
	})
	mux.HandleFunc("GET /experiments/{id}", func(w http.ResponseWriter, r *http.Request) {
		var spec experiment
		var raw string
		var id int64
		err := db.QueryRowContext(r.Context(), "SELECT id,spec FROM experiments WHERE id=?", r.PathValue("id")).Scan(&id, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil || json.Unmarshal([]byte(raw), &spec) != nil {
			http.Error(w, "invalid experiment", 500)
			return
		}
		spec.ID = id
		runs, err := readRuns(r.Context(), db)
		if err != nil {
			http.Error(w, "cannot read runs", 500)
			return
		}
		experimentsPage.ExecuteTemplate(w, "detail", summarize(spec, runs))
	})
}
