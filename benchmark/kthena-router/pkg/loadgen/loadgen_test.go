package loadgen_test

import (
	"context"
	"testing"
	"time"

	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/loadgen"
	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/mockbackend"
	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/scenario"
)

func TestRun_BasicSmoke(t *testing.T) {
	srv := mockbackend.NewServer(mockbackend.BackendConfig{
		TTFTMs: 5, TPOTMs: 2, ResponseTokens: 5,
	})
	if err := srv.Start(); err != nil {
		t.Fatalf("start backend: %v", err)
	}
	t.Cleanup(func() { srv.Stop(nil) }) //nolint:errcheck

	spec := scenario.LoadSpec{
		QPS:          5,
		Concurrency:  5,
		DurationSec:  5,
		PromptTokens: 10,
		MaxTokens:    20,
		Stream:       true,
	}
	g := loadgen.New("http://"+srv.Addr(), spec)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- g.Run(ctx) }()

	var results []loadgen.Result
	for r := range g.Results {
		results = append(results, r)
	}

	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(results) < 20 {
		t.Errorf("expected >20 results, got %d", len(results))
	}

	var errCount int
	for _, r := range results {
		if r.Err != nil || (r.Status != 0 && r.Status != 200) {
			errCount++
		}
	}
	errorRate := float64(errCount) / float64(len(results))
	if errorRate >= 0.05 {
		t.Errorf("error rate %.1f%% >= 5%%", errorRate*100)
	}
}
