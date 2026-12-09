package debug

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

// loggingMiddleware logs HTTP requests.
func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Create response writer wrapper to capture status code
		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(rw, r)

		duration := time.Since(start)

		s.log.InfoContext(r.Context(), "HTTP request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.String("remote_addr", r.RemoteAddr),
			slog.Int("status", rw.statusCode),
			slog.Duration("duration", duration),
		)
	})
}

// recoveryMiddleware recovers from panics.
func (s *Server) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				s.log.ErrorContext(r.Context(), "panic recovered in HTTP handler",
					slog.String("path", r.URL.Path),
					slog.String("error", fmt.Sprintf("%v", err)))

				respondError(w, http.StatusInternalServerError, "internal server error")
			}
		}()

		next.ServeHTTP(w, r)
	})
}

// ipRestrictionMiddleware restricts access by IP.
func (s *Server) ipRestrictionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract IP from RemoteAddr
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			s.log.WarnContext(r.Context(), "failed to parse remote address", slog.Any("error", err))
			respondError(w, http.StatusForbidden, "access denied")

			return
		}

		// Check if IP is in allowed list
		allowed := false

		for _, allowedIP := range s.cfg.AllowedIPs {
			if ip == allowedIP || allowedIP == "0.0.0.0" {
				allowed = true
				break
			}
		}

		// Check for localhost variations
		if !allowed && (ip == "127.0.0.1" || ip == "::1" || strings.HasPrefix(ip, "127.")) {
			for _, allowedIP := range s.cfg.AllowedIPs {
				if allowedIP == "127.0.0.1" || allowedIP == "localhost" {
					allowed = true
					break
				}
			}
		}

		if !allowed {
			s.log.WarnContext(r.Context(), "access denied for IP", slog.String("ip", ip))
			respondError(w, http.StatusForbidden, "access denied")

			return
		}

		next.ServeHTTP(w, r)
	})
}

// responseWriter wraps http.ResponseWriter to capture status code.
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}
