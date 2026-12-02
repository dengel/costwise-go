package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

//go:embed datasets/*.json
var fixtures embed.FS

type Task struct {
	ID, Category, Prompt, Expected, Premium, Economy string
	MockEconomyUnavailable                           bool `json:",omitempty"`
}
type Dataset struct {
	Name    string
	Version int
	Tasks   []Task
	Hash    string `json:"-"`
}

func (d Dataset) label() string { return fmt.Sprintf("%s-v%d", d.Name, d.Version) }
func loadDataset(source, provider string) (Dataset, error) {
	var raw []byte
	var err error
	switch source {
	case "sample-v1", "support-v1", "fallback-v1":
		raw, err = fixtures.ReadFile("datasets/" + source + ".json")
	default:
		raw, err = os.ReadFile(source)
	}
	var d Dataset
	if err != nil {
		return d, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&d); err != nil {
		return d, err
	}
	if err = dec.Decode(new(any)); err != io.EOF {
		return d, fmt.Errorf("unexpected trailing dataset content")
	}
	if strings.TrimSpace(d.Name) == "" || d.Version < 1 || len(d.Tasks) == 0 {
		return d, fmt.Errorf("dataset requires a name, positive version and tasks")
	}
	seen := map[string]bool{}
	for _, t := range d.Tasks {
		if strings.TrimSpace(t.ID) == "" || seen[t.ID] || t.Prompt == "" || t.Expected == "" || (t.Category != "lookup" && t.Category != "reasoning") {
			return d, fmt.Errorf("invalid or duplicate task %q", t.ID)
		}
		if provider == "mock" && (t.Premium == "" || t.Economy == "") {
			return d, fmt.Errorf("task %q requires both premium and economy outputs for the mock provider", t.ID)
		}
		seen[t.ID] = true
	}
	canonical, err := json.Marshal(d)
	if err != nil {
		return d, err
	}
	d.Hash = fmt.Sprintf("%x", sha256.Sum256(canonical))
	return d, nil
}
