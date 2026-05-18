package mockbackend

import (
	"fmt"
	"math"
	"net/http"
	"sync/atomic"
)

// Metrics tracks vLLM-compatible Prometheus counters using atomic int64 values
// (scaled by 1e9 to preserve nanosecond precision without floating point races).
type Metrics struct {
	ttftSum   atomic.Int64 // nanoseconds
	ttftCount atomic.Int64
	tpotSum   atomic.Int64 // nanoseconds
	tpotCount atomic.Int64
	running   atomic.Int64
	cachePerc atomic.Int64 // percent * 100 (fixed-point)
}

func newMetrics() *Metrics {
	return &Metrics{}
}

// record updates counters atomically after a completed request.
func (m *Metrics) record(ttftSec, tpotSec float64, tokens int) {
	m.ttftSum.Add(int64(ttftSec * 1e9))
	m.ttftCount.Add(1)
	if tokens > 1 {
		m.tpotSum.Add(int64(tpotSec * 1e9))
		m.tpotCount.Add(int64(tokens - 1))
	}
}

func (m *Metrics) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	ttftSum := float64(m.ttftSum.Load()) / 1e9
	ttftCount := m.ttftCount.Load()
	tpotSum := float64(m.tpotSum.Load()) / 1e9
	tpotCount := m.tpotCount.Load()
	running := m.running.Load()

	// Simulate a stable cache usage value for the PoC.
	cachePerc := math.Min(float64(ttftCount)*0.5, 80.0)

	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# HELP vllm:time_to_first_token_seconds_sum Sum of TTFT values\n")
	fmt.Fprintf(w, "# TYPE vllm:time_to_first_token_seconds_sum counter\n")
	fmt.Fprintf(w, "vllm:time_to_first_token_seconds_sum %.9f\n", ttftSum)

	fmt.Fprintf(w, "# HELP vllm:time_to_first_token_seconds_count Number of requests\n")
	fmt.Fprintf(w, "# TYPE vllm:time_to_first_token_seconds_count counter\n")
	fmt.Fprintf(w, "vllm:time_to_first_token_seconds_count %d\n", ttftCount)

	fmt.Fprintf(w, "# HELP vllm:time_per_output_token_seconds_sum Sum of TPOT values\n")
	fmt.Fprintf(w, "# TYPE vllm:time_per_output_token_seconds_sum counter\n")
	fmt.Fprintf(w, "vllm:time_per_output_token_seconds_sum %.9f\n", tpotSum)

	fmt.Fprintf(w, "# HELP vllm:time_per_output_token_seconds_count Number of output tokens\n")
	fmt.Fprintf(w, "# TYPE vllm:time_per_output_token_seconds_count counter\n")
	fmt.Fprintf(w, "vllm:time_per_output_token_seconds_count %d\n", tpotCount)

	fmt.Fprintf(w, "# HELP vllm:num_requests_running Current requests in flight\n")
	fmt.Fprintf(w, "# TYPE vllm:num_requests_running gauge\n")
	fmt.Fprintf(w, "vllm:num_requests_running %d\n", running)

	fmt.Fprintf(w, "# HELP vllm:gpu_cache_usage_perc GPU KV-cache utilization\n")
	fmt.Fprintf(w, "# TYPE vllm:gpu_cache_usage_perc gauge\n")
	fmt.Fprintf(w, "vllm:gpu_cache_usage_perc %.2f\n", cachePerc)
}
