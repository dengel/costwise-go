package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
)

// A study runs each policy once on the same ordered tasks and configuration.
func studyCommand(ctx context.Context, db *sql.DB, args []string, out io.Writer) error {
	f := flag.NewFlagSet("study", flag.ContinueOnError)
	source := f.String("dataset", "sample-v1", "embedded dataset or JSON path")
	config := f.String("config", "", "provider and pricing JSON path")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("study accepts only -dataset and -config")
	}
	e, err := loadEngine(*config)
	if err != nil {
		return err
	}
	d, err := loadDataset(*source, e.config.Provider)
	if err != nil {
		return err
	}
	var runs []Run
	for _, policy := range []string{"fixed-economy-v1", "category-v1", "fixed-v1"} {
		id, err := e.executeRun(ctx, db, d, 0, e.newRun(d, policy))
		if err != nil {
			return fmt.Errorf("%s run %d: %w", policy, id, err)
		}
		var raw string
		if err := db.QueryRowContext(ctx, "SELECT snapshot FROM runs WHERE id=?", id).Scan(&raw); err != nil {
			return err
		}
		var r Run
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			return err
		}
		r.ID = id
		runs = append(runs, r)
	}
	return reportStudy(out, runs[0], runs[1], runs[2])
}

func reportStudy(out io.Writer, economy, routed, premium Run) error {
	fmt.Fprintf(out, "%s · %s · %s\n", economy.Dataset, economy.Mode, economy.DatasetHash)
	clean := true
	knownCosts := true
	for _, r := range []Run{economy, routed, premium} {
		total := totals(r)
		cost := "unknown"
		if total.Known == total.Attempts {
			cost = fmt.Sprintf("$%.6f", float64(total.Cost)/1e6)
		} else {
			knownCosts = false
		}
		fallbacks, failures := 0, 0
		for _, task := range r.Results {
			if task.Fallback {
				fallbacks++
			}
			for _, a := range task.Attempts {
				if a.Error != "" {
					failures++
				}
			}
		}
		if fallbacks+failures > 0 {
			clean = false
		}
		fmt.Fprintf(out, "%s (#%d): %d/%d correct, %s, %d fallback(s), %d attempt error(s), %d missing costs\n", r.Policy, r.ID, total.Passed, total.Tasks, cost, fallbacks, failures, total.Attempts-total.Known)
	}
	slots, replay := 0, 0
	for i, low := range economy.Results {
		mid, high := routed.Results[i], premium.Results[i]
		chosen := low
		if mid.SelectedTier == "premium" {
			slots++
			chosen = high
		}
		if chosen.Passed {
			replay++
		}
		if low.Output != mid.Output || mid.Output != high.Output {
			fmt.Fprintf(out, "%s expected=%q economy=%q category=%q premium=%q\n", low.ID, low.Expected, low.Output, mid.Output, high.Output)
		}
	}
	if !clean {
		_, err := fmt.Fprintln(out, "Allocation replay unavailable due to provider errors or fallback.")
		return err
	}
	n := len(economy.Results)
	fraction := float64(slots) / float64(n)
	low, high := totals(economy), totals(premium)
	mean := float64(low.Passed)*(1-fraction) + float64(high.Passed)*fraction
	_, err := fmt.Fprintf(out, "Fixed-output replay (%d/%d premium): category %d correct, uniform random mean %.3f correct, difference %+.3f\n", slots, n, replay, mean, float64(replay)-mean)
	if err == nil && knownCosts {
		_, err = fmt.Fprintf(out, "Uniform random mean estimated cost $%.6f\n", (float64(low.Cost)*(1-fraction)+float64(high.Cost)*fraction)/1e6)
	}
	return err
}
