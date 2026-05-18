package loadgen

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/scenario"
)

// Result holds timing data for a single request.
type Result struct {
	Sent      time.Time
	FirstByte time.Time
	LastByte  time.Time
	Status    int
	Err       error
}

// LoadGen drives virtual users against a target URL.
type LoadGen struct {
	Target  string
	Spec    scenario.LoadSpec
	Results chan Result
}

// New creates a LoadGen. Results channel is buffered to 10000.
func New(target string, spec scenario.LoadSpec) *LoadGen {
	return &LoadGen{
		Target:  target,
		Spec:    spec,
		Results: make(chan Result, 10000),
	}
}

// Run sends requests at the configured QPS for DurationSec seconds (or until
// ctx is cancelled). It closes Results when done.
func (g *LoadGen) Run(ctx context.Context) error {
	duration := time.Duration(g.Spec.DurationSec) * time.Second
	runCtx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()

	// Semaphore limits in-flight goroutines.
	sem := make(chan struct{}, g.Spec.Concurrency)

	interval := time.Second / time.Duration(g.Spec.QPS)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var wg sync.WaitGroup

	for {
		select {
		case <-runCtx.Done():
			wg.Wait()
			close(g.Results)
			return nil
		case <-ticker.C:
			sem <- struct{}{}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				r := g.doRequest(runCtx)
				select {
				case g.Results <- r:
				default:
					// Buffer full — drop the result rather than block.
				}
			}()
		}
	}
}

func (g *LoadGen) doRequest(ctx context.Context) Result {
	r := Result{Sent: time.Now()}

	payload, err := json.Marshal(map[string]interface{}{
		"model":  "mock-model",
		"stream": g.Spec.Stream,
		"messages": []map[string]string{
			{"role": "user", "content": fmt.Sprintf("prompt with ~%d tokens", g.Spec.PromptTokens)},
		},
		"max_tokens": g.Spec.MaxTokens,
	})
	if err != nil {
		r.Err = err
		return r
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		g.Target+"/v1/chat/completions", bytes.NewReader(payload))
	if err != nil {
		r.Err = err
		return r
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		r.Err = err
		return r
	}
	defer resp.Body.Close()
	r.Status = resp.StatusCode

	if g.Spec.Stream {
		r = g.consumeSSE(r, resp)
	} else {
		r.FirstByte = time.Now()
		r.LastByte = time.Now()
	}
	return r
}

// consumeSSE reads the SSE stream, recording FirstByte on the first data line
// and LastByte when [DONE] is received.
func (g *LoadGen) consumeSSE(r Result, resp *http.Response) Result {
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		payload := strings.TrimPrefix(line, "data: ")
		if r.FirstByte.IsZero() {
			r.FirstByte = time.Now()
		}
		if payload == "[DONE]" {
			r.LastByte = time.Now()
			break
		}
	}
	if r.LastByte.IsZero() {
		r.LastByte = time.Now()
	}
	return r
}
