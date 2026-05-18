package scenario

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Scenario struct {
	Name        string       `yaml:"name"`
	Description string       `yaml:"description"`
	Load        LoadSpec     `yaml:"load"`
	Backends    BackendsSpec `yaml:"backends"`
	Output      OutputSpec   `yaml:"output"`
}

type LoadSpec struct {
	QPS          int  `yaml:"qps"`
	Concurrency  int  `yaml:"concurrency"`
	DurationSec  int  `yaml:"duration_seconds"`
	PromptTokens int  `yaml:"prompt_tokens"`
	MaxTokens    int  `yaml:"max_tokens"`
	Stream       bool `yaml:"stream"`
}

type BackendsSpec struct {
	Count          int `yaml:"count"`
	TTFTMs         int `yaml:"ttft_ms"`
	TPOTMs         int `yaml:"tpot_ms"`
	ResponseTokens int `yaml:"response_tokens"`
}

type OutputSpec struct {
	Format string `yaml:"format"`
	Path   string `yaml:"path"`
}

func LoadFromFile(path string) (*Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read scenario file: %w", err)
	}
	var s Scenario
	if err := yaml.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse scenario YAML: %w", err)
	}
	return &s, nil
}

func (s *Scenario) Validate() error {
	if s.Load.QPS <= 0 {
		return fmt.Errorf("load.qps must be > 0, got %d", s.Load.QPS)
	}
	if s.Load.Concurrency <= 0 {
		return fmt.Errorf("load.concurrency must be > 0, got %d", s.Load.Concurrency)
	}
	if s.Load.DurationSec <= 0 {
		return fmt.Errorf("load.duration_seconds must be > 0, got %d", s.Load.DurationSec)
	}
	if s.Backends.Count <= 0 {
		return fmt.Errorf("backends.count must be > 0, got %d", s.Backends.Count)
	}
	return nil
}
