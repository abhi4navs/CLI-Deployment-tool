package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"deployer/config"
	"deployer/health"
	"deployer/logger"
	"deployer/pipeline"
)

// Server represents the API web server.
type Server struct {
	port       int
	cfgPath    string
	staticPath string
	log        *logger.Logger
	dryRun     bool

	mu        sync.Mutex
	isDeploying bool
}

// NewServer creates a new API server.
func NewServer(port int, cfgPath, staticPath string, log *logger.Logger, dryRun bool) *Server {
	return &Server{
		port:       port,
		cfgPath:    cfgPath,
		staticPath: staticPath,
		log:        log,
		dryRun:     dryRun,
	}
}

// Start runs the HTTP server.
func (s *Server) Start() error {
	mux := http.NewServeMux()

	// API Endpoints
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/deploy", s.handleDeploy)
	mux.HandleFunc("/api/logs", s.handleLogs)

	// Static Files (Frontend UI)
	fs := http.FileServer(http.Dir(s.staticPath))
	mux.Handle("/", fs)

	addr := fmt.Sprintf(":%d", s.port)
	s.log.Info("", "Starting web dashboard on http://localhost%s", addr)
	
	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}
	
	return server.ListenAndServe()
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cfg, err := config.LoadConfig(s.cfgPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(cfg)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cfg, err := config.LoadConfig(s.cfgPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if !cfg.HealthCheck.Enabled {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"enabled": false,
			"results": []health.CheckResult{},
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	results, _ := health.RunChecks(ctx, cfg.HealthCheck)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"enabled": true,
		"results": results,
	})
}

func (s *Server) handleDeploy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	s.mu.Lock()
	if s.isDeploying {
		s.mu.Unlock()
		http.Error(w, "Deployment already in progress", http.StatusConflict)
		return
	}
	s.isDeploying = true
	s.mu.Unlock()

	cfg, err := config.LoadConfig(s.cfgPath)
	if err != nil {
		s.mu.Lock()
		s.isDeploying = false
		s.mu.Unlock()
		http.Error(w, fmt.Sprintf("Failed to load config: %v", err), http.StatusInternalServerError)
		return
	}

	// Run deployment in background
	go func() {
		defer func() {
			s.mu.Lock()
			s.isDeploying = false
			s.mu.Unlock()
		}()

		// Clear logger state if needed, or just let it append
		ctx := context.Background()
		p := pipeline.NewPipeline(cfg, s.log, s.dryRun)
		p.Execute(ctx)
	}()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "Deployment started",
	})
}

// handleLogs streams the log events to the browser using Server-Sent Events (SSE).
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported!", http.StatusInternalServerError)
		return
	}

	// Subscribe to log events
	logChan := s.log.Subscribe()
	defer s.log.Unsubscribe(logChan)

	// Keep connection alive with pings
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			// Client disconnected
			return
		case entry := <-logChan:
			data, err := json.Marshal(entry)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "data: %s\n\n", string(data))
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
