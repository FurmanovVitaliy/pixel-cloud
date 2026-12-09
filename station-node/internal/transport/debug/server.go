package debug

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// Server represents debug HTTP server.
type Server struct {
	cfg    *Config
	deps   *Dependencies
	server *http.Server
	log    *slog.Logger

	startTime time.Time
}

// NewDebugServer creates a new debug HTTP server
// Returns nil if debug API is disabled.
func NewDebugServer(cfg *Config, deps *Dependencies, log *slog.Logger) *Server {
	if cfg == nil || !cfg.Enabled {
		log.Info("debug API is disabled, skipping initialization")
		return nil
	}

	log.Info("initializing debug API server",
		slog.String("port", cfg.Port),
		slog.String("allowed_ips", fmt.Sprintf("%v", cfg.AllowedIPs)))

	s := &Server{
		cfg:       cfg,
		deps:      deps,
		log:       log.With(slog.String("component", "debug-api")),
		startTime: time.Now(),
	}

	// Setup router
	mux := http.NewServeMux()
	s.registerRoutes(mux)

	// Only this machine: the API runs sessions without the hub. allowed_ips narrows it further.
	s.server = &http.Server{
		Addr:         net.JoinHostPort("127.0.0.1", cfg.Port),
		Handler:      s.applyMiddleware(mux),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return s
}

// Start starts the debug HTTP server.
func (s *Server) Start(ctx context.Context) error {
	if s == nil {
		return nil
	}

	s.log.InfoContext(ctx, "starting debug API server", slog.String("addr", s.server.Addr))

	// Start server in goroutine
	go func() {
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.log.ErrorContext(ctx, "debug API server error", slog.Any("error", err))
		}
	}()

	// Wait for context cancellation
	<-ctx.Done()

	return nil
}

// Stop gracefully stops the debug HTTP server.
func (s *Server) Stop() error {
	if s == nil || s.server == nil {
		return nil
	}

	s.log.Info("stopping debug API server")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.server.Shutdown(ctx); err != nil {
		s.log.Error("failed to gracefully shutdown debug API server", slog.Any("error", err))
		return err
	}

	s.log.Info("debug API server stopped successfully")

	return nil
}

// registerRoutes registers all HTTP routes.
func (s *Server) registerRoutes(mux *http.ServeMux) {
	// Health check
	mux.HandleFunc("/debug/health", s.handleHealth)

	// Monitoring endpoints
	mux.HandleFunc("/debug/monitoring/current", s.handleMonitoringCurrent)

	// Scanner endpoints
	mux.HandleFunc("/debug/scanner/games", s.handleScannerGames)
	mux.HandleFunc("/debug/scanner/trigger", s.handleScannerTrigger)
	mux.HandleFunc("/debug/scanner/hash", s.handleScannerHash)

	// Session endpoints
	mux.HandleFunc("/debug/session/create", s.handleSessionCreate)
	mux.HandleFunc("/debug/session/stop", s.handleSessionStop)
	mux.HandleFunc("/debug/session/list", s.handleSessionList)
	mux.HandleFunc("/debug/session/stream", s.handleSessionStream)
	mux.HandleFunc("/debug/session/answer", s.handleSessionAnswer)
	mux.HandleFunc("/debug/session/player", s.handleSessionPlayer)
}

// applyMiddleware applies middleware chain to handler.
func (s *Server) applyMiddleware(handler http.Handler) http.Handler {
	// Apply middleware in reverse order (last middleware wraps first)
	handler = s.recoveryMiddleware(handler)
	handler = s.loggingMiddleware(handler)

	// Only apply IP restriction if IPs are configured
	if len(s.cfg.AllowedIPs) > 0 {
		handler = s.ipRestrictionMiddleware(handler)
	}

	return handler
}
