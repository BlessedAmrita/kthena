package mockbackend_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/mockbackend"
)

func startTestServer(t *testing.T, cfg mockbackend.BackendConfig) *mockbackend.Server {
	t.Helper()
	srv := mockbackend.NewServer(cfg)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		srv.Stop(nil) //nolint:errcheck
	})
	return srv
}

func TestHealth(t *testing.T) {
	srv := startTestServer(t, mockbackend.BackendConfig{
		TTFTMs: 5, TPOTMs: 2, ResponseTokens: 3,
	})
	resp, err := http.Get("http://" + srv.Addr() + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status: got %d, want 200", resp.StatusCode)
	}
}

func TestModels(t *testing.T) {
	srv := startTestServer(t, mockbackend.BackendConfig{
		TTFTMs: 5, TPOTMs: 2, ResponseTokens: 3,
	})
	resp, err := http.Get("http://" + srv.Addr() + "/v1/models")
	if err != nil {
		t.Fatalf("GET /v1/models: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status: got %d, want 200", resp.StatusCode)
	}
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result["object"] != "list" {
		t.Errorf("object: got %v, want list", result["object"])
	}
	data, ok := result["data"].([]interface{})
	if !ok || len(data) == 0 {
		t.Fatalf("data: expected non-empty array")
	}
}

func TestStreamingSSE(t *testing.T) {
	const ttftMs = 50
	const tpotMs = 10
	const responseTokens = 5

	srv := startTestServer(t, mockbackend.BackendConfig{
		TTFTMs: ttftMs, TPOTMs: tpotMs, ResponseTokens: responseTokens,
	})

	body := `{"model":"mock-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`
	start := time.Now()
	resp, err := http.Post(
		"http://"+srv.Addr()+"/v1/chat/completions",
		"application/json",
		bytes.NewBufferString(body),
	)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status: got %d, want 200", resp.StatusCode)
	}

	var firstByteTime time.Duration
	var gotDone bool
	chunkCount := 0

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") {
			payload := strings.TrimPrefix(line, "data: ")
			if payload == "[DONE]" {
				gotDone = true
				break
			}
			if chunkCount == 0 {
				firstByteTime = time.Since(start)
			}
			chunkCount++
		}
	}
	if err := scanner.Err(); err != nil && err != io.EOF {
		t.Fatalf("scan: %v", err)
	}

	if !gotDone {
		t.Error("expected [DONE] sentinel")
	}

	// First chunk should arrive after ~TTFTMs (within 20% tolerance)
	minTTFT := time.Duration(float64(ttftMs)*0.8) * time.Millisecond
	maxTTFT := time.Duration(float64(ttftMs)*3.0) * time.Millisecond // generous upper bound for CI
	if firstByteTime < minTTFT || firstByteTime > maxTTFT {
		t.Errorf("TTFT %v not in [%v, %v]", firstByteTime, minTTFT, maxTTFT)
	}

	// Verify metrics were updated
	metricsResp, err := http.Get("http://" + srv.Addr() + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	defer metricsResp.Body.Close()
	metricsBody, _ := io.ReadAll(metricsResp.Body)
	metricsStr := string(metricsBody)

	requiredMetrics := []string{
		"vllm:time_to_first_token_seconds_sum",
		"vllm:time_to_first_token_seconds_count",
		"vllm:time_per_output_token_seconds_sum",
		"vllm:time_per_output_token_seconds_count",
		"vllm:num_requests_running",
		"vllm:gpu_cache_usage_perc",
	}
	for _, m := range requiredMetrics {
		if !strings.Contains(metricsStr, m) {
			t.Errorf("metrics missing: %s", m)
		}
	}

	// ttft_count should be 1
	if !strings.Contains(metricsStr, "vllm:time_to_first_token_seconds_count 1") {
		t.Errorf("expected ttft_count=1 in metrics:\n%s", metricsStr)
	}
}

func TestTTFTPrecision(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping precision test in short mode")
	}
	const ttftMs = 30
	const n = 100

	srv := startTestServer(t, mockbackend.BackendConfig{
		TTFTMs: ttftMs, TPOTMs: 2, ResponseTokens: 5,
	})

	var totalTTFT time.Duration
	body := `{"model":"mock-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`

	for i := 0; i < n; i++ {
		start := time.Now()
		resp, err := http.Post(
			"http://"+srv.Addr()+"/v1/chat/completions",
			"application/json",
			bytes.NewBufferString(body),
		)
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}

		var firstByte time.Duration
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				payload := strings.TrimPrefix(line, "data: ")
				if payload == "[DONE]" {
					break
				}
				if firstByte == 0 {
					firstByte = time.Since(start)
				}
			}
		}
		resp.Body.Close()
		totalTTFT += firstByte
	}

	meanTTFT := totalTTFT / n
	target := time.Duration(ttftMs) * time.Millisecond
	delta := meanTTFT - target
	if delta < 0 {
		delta = -delta
	}
	tolerance := 5 * time.Millisecond
	if delta > tolerance {
		t.Errorf("mean TTFT %v differs from target %v by %v (tolerance ±%v)",
			meanTTFT, target, delta, tolerance)
	}
	fmt.Printf("TestTTFTPrecision: mean TTFT = %v (target %v, delta %v)\n", meanTTFT, target, delta)
}
