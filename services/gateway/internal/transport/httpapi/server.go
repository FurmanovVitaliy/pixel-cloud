package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
)

// readHeaderTimeout is how long a client has to send its request's headers. Without it the
// headers had the whole ReadTimeout (60 s): a client sending a line a second kept a connection
// for a minute, and enough of them kept the server's connections. Every browser and app sends its
// headers in one go.
const readHeaderTimeout = 10 * time.Second

// maxHeaderBytes bounds a request's headers; a browser's, cookies included, are a few KiB.
const maxHeaderBytes = 64 << 10

// Server serves the gateway's routes over HTTPS, or HTTP when no certificate is configured.
type Server struct {
	httpServer      *http.Server
	certFile        string
	keyFile         string
	shutdownTimeout time.Duration
	log             *slog.Logger
}

// NewServer prepares a server of h; Run starts it.
func NewServer(log *slog.Logger, cfg config.HTTP, tls config.TLS, h http.Handler) *Server {
	return &Server{
		httpServer: &http.Server{
			Addr:              net.JoinHostPort(cfg.Host, cfg.Port),
			Handler:           h,
			IdleTimeout:       cfg.IdleTimeout,
			ReadTimeout:       cfg.ReadTimeout,
			ReadHeaderTimeout: readHeaderTimeout,
			WriteTimeout:      cfg.WriteTimeout,
			MaxHeaderBytes:    maxHeaderBytes,
		},
		certFile:        tls.CertPath,
		keyFile:         tls.KeyPath,
		shutdownTimeout: cfg.ShutdownTimeout,
		log:             log,
	}
}

// Run serves until ctx is done, then lets running requests finish within the shutdown timeout
// and closes what is left. It returns an error when the server could not listen, or the requests
// outlived the timeout.
func (s *Server) Run(ctx context.Context) error {
	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", s.httpServer.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.httpServer.Addr, err)
	}

	return s.serve(ctx, lis)
}

func (s *Server) serve(ctx context.Context, lis net.Listener) error {
	served := make(chan error, 1)

	go func() {
		s.log.InfoContext(ctx, "HTTP server started", slog.String("address", lis.Addr().String()), slog.Bool("tls", s.certFile != ""))

		if s.certFile == "" || s.keyFile == "" {
			served <- s.httpServer.Serve(lis)
		} else {
			served <- s.httpServer.ServeTLS(lis, s.certFile, s.keyFile)
		}
	}()

	select {
	case err := <-served:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	// The stop has its own time: ctx is already done.
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.shutdownTimeout)
	defer cancel()

	// WebSocket connections are hijacked: Shutdown neither waits for them nor closes them, so they
	// end with the process.
	err := s.httpServer.Shutdown(stopCtx)
	if err != nil {
		s.log.WarnContext(ctx, "requests still running after the shutdown timeout, closing them", slog.Any("error", err))
		_ = s.httpServer.Close()
	}

	if serveErr := <-served; !errors.Is(serveErr, http.ErrServerClosed) { //coverage:ignore a server that served returns ErrServerClosed once stopped
		return errors.Join(err, fmt.Errorf("serve: %w", serveErr))
	}

	return err
}
