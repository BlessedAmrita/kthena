package reporter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/loadgen"
)

// Summary holds computed benchmark statistics.
type Summary struct {
	ScenarioName string    `json:"scenario"`
	StartTime    time.Time `json:"start_time"`
	EndTime      time.Time `json:"end_time"`
	TotalSent    int       `json:"total_sent"`
	Success      int       `json:"success"`
	Errors       int       `json:"errors"`
	TTFT         Percentiles `json:"ttft_ms"`
	E2E          Percentiles `json:"e2e_ms"`
	ThroughputRPS float64   `json:"throughput_rps"`
}

// Percentiles holds P50/P95/P99 values in milliseconds.
type Percentiles struct {
	P50 float64 `json:"p50"`
	P95 float64 `json:"p95"`
	P99 float64 `json:"p99"`
}

// Compute builds a Summary from a slice of Results.
func Compute(name string, results []loadgen.Result, start, end time.Time) Summary {
	s := Summary{
		ScenarioName: name,
		StartTime:    start,
		EndTime:      end,
		TotalSent:    len(results),
	}

	var ttfts, e2es []float64
	for _, r := range results {
		if r.Err != nil || r.Status != 200 {
			s.Errors++
			continue
		}
		s.Success++
		if !r.FirstByte.IsZero() && !r.Sent.IsZero() {
			ttfts = append(ttfts, float64(r.FirstByte.Sub(r.Sent).Milliseconds()))
		}
		if !r.LastByte.IsZero() && !r.Sent.IsZero() {
			e2es = append(e2es, float64(r.LastByte.Sub(r.Sent).Milliseconds()))
		}
	}

	elapsed := end.Sub(start).Seconds()
	if elapsed > 0 {
		s.ThroughputRPS = float64(s.Success) / elapsed
	}

	s.TTFT = percentiles(ttfts)
	s.E2E = percentiles(e2es)
	return s
}

func percentiles(vals []float64) Percentiles {
	if len(vals) == 0 {
		return Percentiles{}
	}
	sorted := make([]float64, len(vals))
	copy(sorted, vals)
	sort.Float64s(sorted)
	return Percentiles{
		P50: pctile(sorted, 0.50),
		P95: pctile(sorted, 0.95),
		P99: pctile(sorted, 0.99),
	}
}

func pctile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	idx := int(p * float64(n))
	if idx >= n {
		idx = n - 1
	}
	return sorted[idx]
}

// PrintStdout writes the summary to stdout.
func PrintStdout(s Summary) {
	fmt.Printf("Scenario: %s\n", s.ScenarioName)
	fmt.Printf("Requests: %d sent, %d success, %d errors\n", s.TotalSent, s.Success, s.Errors)
	fmt.Printf("TTFT  P50: %.1fms  P95: %.1fms  P99: %.1fms\n",
		s.TTFT.P50, s.TTFT.P95, s.TTFT.P99)
	fmt.Printf("E2E   P50: %.1fms  P95: %.1fms  P99: %.1fms\n",
		s.E2E.P50, s.E2E.P95, s.E2E.P99)
	fmt.Printf("Throughput: %.2f req/s\n", s.ThroughputRPS)
}

// WriteJSON serialises the summary to a JSON file at path.
func WriteJSON(s Summary, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}
