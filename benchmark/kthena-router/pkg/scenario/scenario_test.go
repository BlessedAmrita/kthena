package scenario_test

import (
	"os"
	"testing"

	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/scenario"
)

func TestValidate_HappyPath(t *testing.T) {
	s := &scenario.Scenario{
		Load: scenario.LoadSpec{
			QPS:         10,
			Concurrency: 5,
			DurationSec: 30,
		},
		Backends: scenario.BackendsSpec{Count: 1},
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestValidate_ZeroQPS(t *testing.T) {
	s := &scenario.Scenario{
		Load: scenario.LoadSpec{
			QPS:         0,
			Concurrency: 5,
			DurationSec: 30,
		},
		Backends: scenario.BackendsSpec{Count: 1},
	}
	if err := s.Validate(); err == nil {
		t.Fatal("expected error for zero QPS, got nil")
	}
}

func TestValidate_ZeroConcurrency(t *testing.T) {
	s := &scenario.Scenario{
		Load: scenario.LoadSpec{
			QPS:         10,
			Concurrency: 0,
			DurationSec: 30,
		},
		Backends: scenario.BackendsSpec{Count: 1},
	}
	if err := s.Validate(); err == nil {
		t.Fatal("expected error for zero concurrency, got nil")
	}
}

func TestValidate_ZeroDuration(t *testing.T) {
	s := &scenario.Scenario{
		Load: scenario.LoadSpec{
			QPS:         10,
			Concurrency: 5,
			DurationSec: 0,
		},
		Backends: scenario.BackendsSpec{Count: 1},
	}
	if err := s.Validate(); err == nil {
		t.Fatal("expected error for zero duration, got nil")
	}
}

func TestValidate_ZeroBackends(t *testing.T) {
	s := &scenario.Scenario{
		Load: scenario.LoadSpec{
			QPS:         10,
			Concurrency: 5,
			DurationSec: 30,
		},
		Backends: scenario.BackendsSpec{Count: 0},
	}
	if err := s.Validate(); err == nil {
		t.Fatal("expected error for zero backends, got nil")
	}
}

func TestLoadFromFile(t *testing.T) {
	content := `
name: test-scenario
description: "test"
load:
  qps: 5
  concurrency: 3
  duration_seconds: 10
  prompt_tokens: 50
  max_tokens: 64
  stream: true
backends:
  count: 2
  ttft_ms: 20
  tpot_ms: 3
  response_tokens: 10
output:
  format: json
  path: /tmp/out.json
`
	f, err := os.CreateTemp("", "scenario-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
	f.Close()

	s, err := scenario.LoadFromFile(f.Name())
	if err != nil {
		t.Fatalf("LoadFromFile: %v", err)
	}
	if s.Name != "test-scenario" {
		t.Errorf("name: got %q, want %q", s.Name, "test-scenario")
	}
	if s.Load.QPS != 5 {
		t.Errorf("qps: got %d, want 5", s.Load.QPS)
	}
	if s.Load.Concurrency != 3 {
		t.Errorf("concurrency: got %d, want 3", s.Load.Concurrency)
	}
	if s.Load.DurationSec != 10 {
		t.Errorf("duration: got %d, want 10", s.Load.DurationSec)
	}
	if s.Backends.Count != 2 {
		t.Errorf("backends.count: got %d, want 2", s.Backends.Count)
	}
	if s.Backends.TTFTMs != 20 {
		t.Errorf("backends.ttft_ms: got %d, want 20", s.Backends.TTFTMs)
	}
	if !s.Load.Stream {
		t.Error("expected stream: true")
	}
}
