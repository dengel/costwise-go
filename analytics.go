package main

import (
	"fmt"
	"math"
	"sort"
	"time"
)

type estimate struct{ Rate, Low, High float64 }

// Wilson score interval with 95% two-sided coverage for a binomial proportion.
func passEstimate(passes, n int) estimate {
	if n == 0 {
		return estimate{}
	}
	const z = 1.959963984540054
	count := float64(n)
	p := float64(passes) / count
	denom := 1 + z*z/count
	center := (p + z*z/(2*count)) / denom
	margin := z * math.Sqrt((p*(1-p)+z*z/(4*count))/count) / denom
	return estimate{100 * p, 100 * max(0, center-margin), 100 * min(1, center+margin)}
}

type observation struct {
	ID                                int64
	Policy, Created, Link             string
	Date                              time.Time
	Passed, N                         int
	CostKnown, LatencyKnown, Frontier bool
	Cost, Rate, LatencyMS, Savings    float64
}
type dot struct {
	X, Y        float64
	Label, Link string
	Frontier    bool
}
type plot struct {
	Title, XLabel, YLabel, Left, Right, Top, Bottom string
	Dots                                            []dot
}
type analytics struct {
	Baseline, Candidate estimate
	Delta               float64
	Improved, Regressed []string
	History             []observation
	Charts              []plot
	Frontier            plot
	SavingsPercent      float64
	HasSavingsPercent   bool
}

func observe(r Run, t Totals) observation {
	n := float64(t.Tasks)
	o := observation{ID: r.ID, Policy: r.Policy, Created: r.Created, N: t.Tasks, Passed: t.Passed, Rate: 100 * float64(t.Passed) / n, CostKnown: t.Known == t.Attempts, LatencyKnown: true}
	o.Date, _ = time.Parse(time.RFC3339Nano, r.Created)
	for _, task := range r.Results {
		if len(task.Attempts) == 0 {
			o.LatencyKnown = false
			o.CostKnown = false
		}
		for _, a := range task.Attempts {
			if a.LocalExecutionNS == nil {
				o.LatencyKnown = false
			} else {
				o.LatencyMS += float64(*a.LocalExecutionNS) / 1e6
			}
		}
	}
	o.Cost = float64(t.Cost) / n
	o.LatencyMS /= n
	return o
}
func markFrontier(rows []observation) {
	// All comparable runs have the same task count. Scan cost groups from
	// cheapest upward so exact ties can share frontier membership.
	var ids []int
	for i, r := range rows {
		if r.CostKnown {
			ids = append(ids, i)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return rows[ids[i]].Cost < rows[ids[j]].Cost })
	best := -1
	for len(ids) > 0 {
		end := 1
		groupBest := rows[ids[0]].Passed
		for end < len(ids) && rows[ids[end]].Cost == rows[ids[0]].Cost {
			groupBest = max(groupBest, rows[ids[end]].Passed)
			end++
		}
		for _, i := range ids[:end] {
			rows[i].Frontier = groupBest > best && rows[i].Passed == groupBest
		}
		best = max(best, groupBest)
		ids = ids[end:]
	}
}
func analyze(v comparison, runs []Run) analytics {
	a := analytics{Baseline: passEstimate(v.A.Passed, v.A.Tasks), Candidate: passEstimate(v.B.Passed, v.B.Tasks)}
	a.Delta = a.Candidate.Rate - a.Baseline.Rate
	if v.Complete && v.A.Cost > 0 {
		pct := 100 * float64(v.Savings) / float64(v.A.Cost)
		a.SavingsPercent = pct
		a.HasSavingsPercent = true
	}
	for _, p := range v.Rows {
		if p.A.Passed && !p.B.Passed {
			a.Regressed = append(a.Regressed, p.A.ID)
		}
		if !p.A.Passed && p.B.Passed {
			a.Improved = append(a.Improved, p.A.ID)
		}
	}
	for _, r := range runs {
		if len(r.Results) == 0 {
			continue
		}
		c, err := compare(v.Base, r)
		if err != nil {
			continue
		}
		o := observe(r, c.B)
		o.Savings = float64(c.Savings) / float64(o.N)
		candidate := r.ID
		if r.ID == v.Base.ID {
			candidate = v.Candidate.ID
		}
		o.Link = fmt.Sprintf("/?base=%d&candidate=%d#tasks", v.Base.ID, candidate)
		a.History = append(a.History, o)
	}
	sort.SliceStable(a.History, func(i, j int) bool { return a.History[i].Date.Before(a.History[j].Date) })
	markFrontier(a.History)
	f := plot{Title: "Cost versus quality", XLabel: "Mean execution cost per task (µUSD)", YLabel: "Pass rate (%)", Left: "0", Bottom: "0", Top: "100"}
	maxCost := 1.0
	for _, r := range a.History {
		if r.CostKnown {
			maxCost = max(maxCost, r.Cost)
		}
	}
	f.Right = fmt.Sprintf("%.2f", maxCost)
	for _, r := range a.History {
		if r.CostKnown {
			f.Dots = append(f.Dots, point(r, r.Cost/maxCost, r.Rate/100))
		}
	}
	a.Frontier = f
	if len(a.History) == 0 {
		return a
	}
	for _, metric := range []string{"Pass rate (%)", "Cost per task (µUSD)", "Latency per task (ms)", "Savings per task vs baseline (µUSD)"} {
		first, last := a.History[0].Date, a.History[len(a.History)-1].Date
		chart := plot{Title: metric, XLabel: "Run start (UTC)", Left: first.UTC().Format("01-02 15:04:05"), Right: last.UTC().Format("01-02 15:04:05")}
		type sample struct {
			o observation
			y float64
		}
		var samples []sample
		low, high := 0.0, 0.0
		for _, r := range a.History {
			y := r.Rate
			switch metric {
			case "Pass rate (%)":
				high = 100
			case "Cost per task (µUSD)":
				if !r.CostKnown {
					continue
				}
				y = r.Cost
			case "Latency per task (ms)":
				if !r.LatencyKnown {
					continue
				}
				y = r.LatencyMS
			default:
				if !r.CostKnown || v.A.Known != v.A.Attempts {
					continue
				}
				y = r.Savings
			}
			samples = append(samples, sample{r, y})
			low = min(low, y)
			high = max(high, y)
		}
		if high == low {
			high++
		}
		chart.Top = fmt.Sprintf("%.4g", high)
		chart.Bottom = fmt.Sprintf("%.4g", low)
		for _, s := range samples {
			x := 0.5
			if last.After(first) {
				x = float64(s.o.Date.Sub(first)) / float64(last.Sub(first))
			}
			chart.Dots = append(chart.Dots, point(s.o, x, (s.y-low)/(high-low)))
		}
		a.Charts = append(a.Charts, chart)
	}
	return a
}
func point(r observation, x, y float64) dot {
	return dot{56 + 320*x, 110 - 88*y, fmt.Sprintf("Run #%d · %s · %d/%d passed", r.ID, r.Policy, r.Passed, r.N), r.Link, r.Frontier}
}
