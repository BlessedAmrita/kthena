package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/loadgen"
	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/mockbackend"
	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/reporter"
	"github.com/BlessedAmrita/kthena-benchmark-poc/pkg/scenario"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: orchestrator <subcommand> [flags]\n")
		fmt.Fprintf(os.Stderr, "Subcommands: run, report\n")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "run":
		runCmd(os.Args[2:])
	case "report":
		fmt.Println("report: not yet implemented in PoC")
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", os.Args[1])
		os.Exit(1)
	}
}

func runCmd(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	scenarioPath := fs.String("scenario", "", "path to scenario YAML (required)")
	routerURL := fs.String("router", "", "router URL (optional; starts local mock if empty)")
	if err := fs.Parse(args); err != nil {
		log.Fatal(err)
	}

	if *scenarioPath == "" {
		fmt.Fprintf(os.Stderr, "error: --scenario is required\n")
		fs.Usage()
		os.Exit(1)
	}

	// 1. Load and validate scenario.
	sc, err := scenario.LoadFromFile(*scenarioPath)
	if err != nil {
		log.Fatalf("load scenario: %v", err)
	}
	if err := sc.Validate(); err != nil {
		log.Fatalf("invalid scenario: %v", err)
	}
	fmt.Printf("Loaded scenario: %s\n", sc.Name)

	// 2. Start mock backends if no router is specified.
	var servers []*mockbackend.Server
	target := *routerURL

	if target == "" {
		for i := 0; i < sc.Backends.Count; i++ {
			srv := mockbackend.NewServer(mockbackend.BackendConfig{
				TTFTMs:         sc.Backends.TTFTMs,
				TPOTMs:         sc.Backends.TPOTMs,
				ResponseTokens: sc.Backends.ResponseTokens,
			})
			if err := srv.Start(); err != nil {
				log.Fatalf("start mock backend %d: %v", i, err)
			}
			servers = append(servers, srv)
			fmt.Printf("Mock backend %d listening on %s\n", i, srv.Addr())
		}
		// Direct traffic to the first mock backend.
		target = "http://" + servers[0].Addr()
	}

	// 3. Run load generator.
	fmt.Printf("Running load against %s for %ds at %d QPS...\n",
		target, sc.Load.DurationSec, sc.Load.QPS)

	g := loadgen.New(target, sc.Load)
	ctx := context.Background()
	start := time.Now()

	errCh := make(chan error, 1)
	go func() { errCh <- g.Run(ctx) }()

	// Collect all results from the channel (closed by Run when done).
	var results []loadgen.Result
	for r := range g.Results {
		results = append(results, r)
	}
	if err := <-errCh; err != nil {
		log.Fatalf("loadgen: %v", err)
	}
	end := time.Now()

	// 4. Stop backends.
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, srv := range servers {
		if err := srv.Stop(stopCtx); err != nil {
			log.Printf("stop backend: %v", err)
		}
	}

	// 5. Compute and print summary.
	sum := reporter.Compute(sc.Name, results, start, end)
	reporter.PrintStdout(sum)

	// 6. Write JSON output if requested.
	if sc.Output.Format == "json" && sc.Output.Path != "" {
		if err := reporter.WriteJSON(sum, sc.Output.Path); err != nil {
			log.Printf("write JSON: %v", err)
		} else {
			fmt.Printf("Results written to %s\n", sc.Output.Path)
		}
	}
}
