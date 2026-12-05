package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIRouting(t *testing.T) {
	for _, status := range []int{429, 503, 401} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload["max_completion_tokens"] != float64(128) || payload["service_tier"] != "default" {
					t.Error("missing study request settings", payload, err)
				}
				if r.Header.Get("Authorization") != "Bearer test" {
					t.Error("missing authorization")
				}
				if requests == 1 {
					w.WriteHeader(status)
					return
				}
				fmt.Fprint(w, `{"model":"resolved","choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":10,"completion_tokens":3,"prompt_tokens_details":{"cached_tokens":4}}}`)
			}))
			defer server.Close()
			e := testEngine(t)
			e.config.Provider = "openai"
			e.call = openAI{server.Client(), server.URL, "test", requestSettings{128, "default"}}
			premium := e.config.Tiers["premium"]
			cached := int64(1000)
			premium.Cached = &cached
			e.config.Tiers["premium"] = premium
			run := e.newRun(Dataset{}, "category-v1")
			r := e.scoreTask(context.Background(), run, Task{Category: "lookup", Expected: "ok"})
			if r.Attempts[0].EstimatedMicroUSD != nil || r.Attempts[0].Error == "" {
				t.Fatal(r)
			}
			if status == 401 {
				if requests != 1 || r.Passed || r.Fallback {
					t.Fatal(r)
				}
				return
			}
			if requests != 2 || !r.Passed || !r.Fallback || run.Mode != "live" {
				t.Fatal(r)
			}
			last := r.Attempts[1]
			if last.UsageSource != "provider" || last.ReportedModel != "resolved" || last.EstimatedMicroUSD == nil || *last.EstimatedMicroUSD != 76 {
				t.Fatal(last)
			}
		})
	}
}
func TestComplexityBoundary(t *testing.T) {
	e := testEngine(t)
	run := e.newRun(Dataset{}, "complexity-v1")
	for _, n := range []int{40, 41} {
		r := e.scoreTask(context.Background(), run, Task{Category: "lookup", Prompt: strings.Repeat("word ", n)})
		if (r.SelectedTier == "premium") != (n > 40) {
			t.Fatal(n, r)
		}
	}
}
