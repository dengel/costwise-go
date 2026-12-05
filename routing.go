package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed configs/mock-v1.json
var defaultConfig []byte

// Rates use micro-USD per thousand tokens and include a separate cached-input rate.
type Tier struct {
	Model                 string
	Input, Cached, Output *int64
}
type requestSettings struct {
	MaxCompletionTokens int    `json:"max_completion_tokens,omitempty"`
	ServiceTier         string `json:"service_tier,omitempty"`
}
type Config struct {
	Request           requestSettings `json:"request,omitzero"`
	Version, Provider string
	Tiers             map[string]Tier
}
type engine struct {
	config Config
	call   provider
}
type provider interface {
	invoke(context.Context, string, string, Task) reply
}
type reply struct {
	output, model, problem string
	retry                  bool
	usage                  *usage
}
type usage struct{ in, cached, out int }

func loadEngine(path string) (engine, error) {
	data := defaultConfig
	if path != "" {
		var err error
		data, err = os.ReadFile(path)
		if err != nil {
			return engine{}, err
		}
	}
	var c Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return engine{}, err
	}
	if dec.Decode(new(any)) != io.EOF || strings.TrimSpace(c.Version) == "" || len(c.Tiers) != 2 {
		return engine{}, errors.New("supply a version and two tiers")
	}
	for _, name := range []string{"economy", "premium"} {
		t := c.Tiers[name]
		if strings.TrimSpace(t.Model) == "" {
			return engine{}, fmt.Errorf("missing model for %s", name)
		}
		for _, rate := range []*int64{t.Input, t.Cached, t.Output} {
			if rate == nil || *rate < 0 || *rate > 1e9 {
				return engine{}, fmt.Errorf("invalid rate for %s", name)
			}
		}
	}
	if c.Request.MaxCompletionTokens < 0 {
		return engine{}, errors.New("negative completion token cap")
	}
	switch c.Request.ServiceTier {
	case "", "default", "auto", "flex", "priority":
	default:
		return engine{}, errors.New("unknown service tier")
	}
	switch c.Provider {
	case "mock":
		return engine{c, mockProvider{}}, nil
	case "openai":
		key := os.Getenv("OPENAI_API_KEY")
		if key == "" {
			return engine{}, errors.New("OPENAI_API_KEY required for openai configuration")
		}
		return engine{c, openAI{&http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, "https://api.openai.com/v1/chat/completions", key, c.Request}}, nil
	default:
		return engine{}, fmt.Errorf("unknown provider %q", c.Provider)
	}
}
func (u usage) valid() bool {
	return u.in >= 0 && u.in <= 1e9 && u.out >= 0 && u.out <= 1e9 && u.cached >= 0 && u.cached <= u.in
}
func (u usage) cost(t Tier) int64 {
	return (int64(u.in-u.cached)*(*t.Input) + int64(u.cached)*(*t.Cached) + int64(u.out)*(*t.Output) + 500) / 1000
}

type mockProvider struct{}

func (mockProvider) invoke(_ context.Context, tier, model string, t Task) reply {
	if tier == "economy" && t.MockEconomyUnavailable {
		return reply{problem: "simulated service unavailable", retry: true, usage: &usage{}}
	}
	output := t.Premium
	if tier == "economy" {
		output = t.Economy
	}
	return reply{output: output, model: model, usage: &usage{in: (len(t.Prompt) + 3) / 4, out: (len(output) + 3) / 4}}
}

type openAI struct {
	client   *http.Client
	url, key string
	settings requestSettings
}

func (p openAI) invoke(ctx context.Context, _ string, model string, t Task) reply {
	payload := map[string]any{"model": model, "messages": []map[string]string{{"role": "system", "content": "Return only the requested answer."}, {"role": "user", "content": t.Prompt}}}
	if p.settings.MaxCompletionTokens > 0 {
		payload["max_completion_tokens"] = p.settings.MaxCompletionTokens
	}
	if p.settings.ServiceTier != "" {
		payload["service_tier"] = p.settings.ServiceTier
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(body))
	if err != nil {
		return reply{problem: "invalid provider request"}
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := p.client.Do(req)
	if err != nil {
		return reply{problem: "provider transport error"}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return reply{problem: fmt.Sprintf("provider HTTP %d", res.StatusCode), retry: res.StatusCode == 429 || res.StatusCode >= 500}
	}
	var data struct {
		Model   string
		Choices []struct{ Message struct{ Content string } }
		Usage   *struct {
			Input   *int `json:"prompt_tokens"`
			Output  *int `json:"completion_tokens"`
			Details struct {
				Cached int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		}
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&data); err != nil {
		return reply{problem: "invalid provider response"}
	}
	r := reply{model: data.Model}
	if u := data.Usage; u != nil && u.Input != nil && u.Output != nil {
		v := usage{*u.Input, u.Details.Cached, *u.Output}
		if v.valid() {
			r.usage = &v
		}
	}
	if len(data.Choices) == 0 {
		r.problem = "missing provider choice"
	} else {
		r.output = data.Choices[0].Message.Content
	}
	return r
}
