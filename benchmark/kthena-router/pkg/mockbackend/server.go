package mockbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"
)

// BackendConfig holds the mock server configuration.
type BackendConfig struct {
	TTFTMs         int
	TPOTMs         int
	ResponseTokens int
	ListenAddr     string
}

// Server is an OpenAI-compatible mock LLM HTTP server.
type Server struct {
	cfg      BackendConfig
	metrics  *Metrics
	httpSrv  *http.Server
	listener net.Listener
}

// NewServer creates a Server with the given config.
func NewServer(cfg BackendConfig) *Server {
	s := &Server{
		cfg:     cfg,
		metrics: newMetrics(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/v1/models", s.handleModels)
	mux.HandleFunc("/v1/chat/completions", s.handleChat)
	mux.HandleFunc("/metrics", s.metrics.handleMetrics)
	s.httpSrv = &http.Server{Handler: mux}
	return s
}

// Addr returns the server's listening address (available after Start).
func (s *Server) Addr() string {
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return s.cfg.ListenAddr
}

// Start begins listening non-blocking. If ListenAddr is empty, a random port is used.
func (s *Server) Start() error {
	addr := s.cfg.ListenAddr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	s.listener = ln
	go s.httpSrv.Serve(ln) //nolint:errcheck
	return nil
}

// Stop gracefully shuts down the server.
func (s *Server) Stop(ctx context.Context) error {
	return s.httpSrv.Shutdown(ctx)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleModels(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{ //nolint:errcheck
		"object": "list",
		"data": []map[string]interface{}{
			{"id": "mock-model", "object": "model"},
		},
	})
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Stream bool `json:"stream"`
	}
	json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck

	if body.Stream {
		s.streamResponse(w, r)
	} else {
		s.fullResponse(w)
	}
}

func (s *Server) streamResponse(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	start := time.Now()

	// TTFT delay — sleep before first token
	select {
	case <-time.After(time.Duration(s.cfg.TTFTMs) * time.Millisecond):
	case <-r.Context().Done():
		return
	}

	ttft := time.Since(start).Seconds()

	chunk := `data: {"id":"chatcmpl-1","object":"chat.completion.chunk","choices":[{"delta":{"content":"tok"},"index":0}]}` + "\n\n"
	fmt.Fprint(w, chunk)
	flusher.Flush()

	// Stream remaining tokens
	for i := 1; i < s.cfg.ResponseTokens; i++ {
		select {
		case <-time.After(time.Duration(s.cfg.TPOTMs) * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, chunk)
		flusher.Flush()
	}

	fmt.Fprint(w, "data: [DONE]\n\n")
	flusher.Flush()

	totalSec := time.Since(start).Seconds()
	tpot := 0.0
	if s.cfg.ResponseTokens > 1 {
		tpot = (totalSec - ttft) / float64(s.cfg.ResponseTokens-1)
	}
	s.metrics.record(ttft, tpot, s.cfg.ResponseTokens)
}

func (s *Server) fullResponse(w http.ResponseWriter) {
	total := time.Duration(s.cfg.TTFTMs)*time.Millisecond +
		time.Duration(s.cfg.ResponseTokens)*time.Duration(s.cfg.TPOTMs)*time.Millisecond
	time.Sleep(total)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{ //nolint:errcheck
		"id":     "chatcmpl-1",
		"object": "chat.completion",
		"choices": []map[string]interface{}{
			{"message": map[string]string{"role": "assistant", "content": "response"}, "index": 0},
		},
	})
	s.metrics.record(float64(s.cfg.TTFTMs)/1000, float64(s.cfg.TPOTMs)/1000, s.cfg.ResponseTokens)
}
