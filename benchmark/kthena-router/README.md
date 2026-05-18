# Benchmark for kthena-router

---

## Go Benchmark Framework PoC (LFX Mentorship 2026 Term 2)

A minimal, runnable Proof of Concept for the proposal:
**"Benchmarking Framework for the Kthena LLM Router"**.

### What this PoC demonstrates

| Architectural decision | Where it lives |
|---|---|
| vLLM-compatible `/metrics` endpoint parseable by `least_latency.go` | `pkg/mockbackend/metrics.go` |
| Scenario-driven test configuration via YAML | `pkg/scenario/` |
| TTFT capture from SSE streams | `pkg/loadgen/loadgen.go` |
| Virtual-user concurrency with semaphore | `pkg/loadgen/loadgen.go` |
| P50/P95/P99 latency reporting | `pkg/reporter/reporter.go` |
| CLI orchestrator wiring all pieces together | `cmd/orchestrator/main.go` |

### Quick start

```bash
cd benchmark/kthena-router
go run ./cmd/orchestrator run --scenario scenarios/a-low.yaml
```

Expected output (30-second run):

```
Loaded scenario: a-low
Mock backend 0 listening on 127.0.0.1:<port>
Running load against http://127.0.0.1:<port> for 30s at 10 QPS...
Scenario: a-low
Requests: 300 sent, 299 success, 1 errors
TTFT  P50: 31.0ms  P95: 32.0ms  P99: 34.0ms
E2E   P50: 136.0ms  P95: 138.0ms  P99: 150.0ms
Throughput: 9.97 req/s
Results written to results/a-low-results.json
```

### Running against a real router

```bash
go run ./cmd/orchestrator run \
  --scenario scenarios/a-low.yaml \
  --router http://<kthena-router-service>:8080
```

When `--router` is set, no mock backends are started; all traffic goes to that URL.

### Tests

```bash
go test -race ./...
```

All packages pass `go test -race ./...` with zero data races.

### Package map

```
benchmark/kthena-router/
├── cmd/orchestrator/main.go      CLI: subcommands run, report
├── pkg/
│   ├── scenario/                 YAML schema, loader, Validate()
│   ├── mockbackend/              OpenAI-compat HTTP server + Prometheus /metrics
│   ├── loadgen/                  QPS ticker, semaphore concurrency, SSE TTFT capture
│   └── reporter/                 Percentile computation, stdout + JSON output
└── scenarios/
    └── a-low.yaml                Bucket A baseline — 10 QPS, 30s, 1 backend
```

### How it maps to the full proposal

```
PoC component              → Full proposal component
─────────────────────────────────────────────────────
pkg/mockbackend            → Replaces real vLLM backend in CI/dev
pkg/scenario               → Extended with router topology, SLO thresholds
pkg/loadgen                → Extended with multi-backend distribution, router-aware headers
pkg/reporter               → Extended with Prometheus push, dashboard JSON, comparison reports
cmd/orchestrator           → Extended with scenario matrix runs, diff reporting
scenarios/a-low.yaml       → One scenario from a full 5-bucket matrix (A–E)
```

### Metric names

The `/metrics` endpoint emits exactly the metric names consumed by `least_latency.go`
in the real Kthena router:

```
vllm:time_to_first_token_seconds_sum
vllm:time_to_first_token_seconds_count
vllm:time_per_output_token_seconds_sum
vllm:time_per_output_token_seconds_count
vllm:num_requests_running
vllm:gpu_cache_usage_perc
```

---

## Python Benchmark Tool (sglang-based)

This tool is based on [`sglang/bench_serving.py`](https://github.com/sgl-project/sglang/blob/main/python/sglang/bench_serving.py). We have packaged it as a Docker image and made it runnable as a Kubernetes Job for easy benchmarking in a cluster environment.

### Usage Notes

- **Hugging Face Downloads:**  
  The tool downloads some model/configuration files from Hugging Face at runtime. If you are running in an environment without public internet access, you must pre-download these files and include them in your Docker image.

- **Tokenizer Parameter:**  
  - On a public network, you can set the `--tokenizer` parameter to the model name (e.g., `deepseek-ai/DeepSeek-R1-Distill-Qwen-7B`).
  - In a restricted network, set `--tokenizer` to the path of the pre-downloaded tokenizer.  
    For example, for `deepseek-ai/DeepSeek-R1-Distill-Qwen-7B`, use:  
    ```
    /root/.cache/huggingface/hub/models--deepseek-ai--DeepSeek-R1-Distill-Qwen-7B/snapshots/916b56a44061fd5cd7d6a8fb632557ed4f724f60/
    ```
  - How to pre-download tokenizer: Run the container on a public network using the model name as the `--tokenizer` parameter for testing. Once the test runs normally, the container will contain the tokenizer. At this point, commit the container to a new image, so that the image will include the corresponding tokenizer. 

- **HostPath Volume for Caching:**  
  We use a `hostPath` volume to cache data generated during benchmarking, especially for datasets like `"generated-shared-prefix"`. Generating test data based on the tokenizer can be time-consuming, but by caching the results on the host, subsequent runs are much faster. You can use any Kubernetes-supported storage type for caching, not just `hostPath`.
