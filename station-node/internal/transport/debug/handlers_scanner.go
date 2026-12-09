package debug

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// handleScannerGames returns list of scanned games.
func (s *Server) handleScannerGames(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Get games from scanner service (returns games, hash, and error)
	games, hash, err := s.deps.ScannerService.GetGames(ctx)
	if err != nil {
		s.log.ErrorContext(r.Context(), "failed to get games from scanner", slog.Any("error", err))
		respondError(w, http.StatusInternalServerError, "failed to get games")

		return
	}

	response := ScannerGamesResponse{
		Games: games,
		Hash:  hash,
		Count: len(games),
	}

	respondJSON(w, http.StatusOK, response)
}

// handleScannerHash returns current library hash.
func (s *Server) handleScannerHash(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Get games to extract hash
	_, hash, err := s.deps.ScannerService.GetGames(ctx)
	if err != nil {
		s.log.ErrorContext(r.Context(), "failed to get library hash", slog.Any("error", err))
		respondError(w, http.StatusInternalServerError, "failed to get hash")

		return
	}

	respondSuccess(w, "current library hash", map[string]any{
		"hash": hash,
	})
}

// handleScannerTrigger triggers a manual scan.
func (s *Server) handleScannerTrigger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req TriggerScanRequest
	if err := parseJSONBody(r, &req); err != nil {
		// Default to force scan if body parsing fails
		req.Force = true
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	s.log.InfoContext(r.Context(), "triggering manual scan via debug API",
		slog.Bool("force", req.Force))

	// Trigger force rescan
	if err := s.deps.ScannerService.ForceRescan(ctx); err != nil {
		s.log.ErrorContext(r.Context(), "failed to trigger scan", slog.Any("error", err))
		respondError(w, http.StatusInternalServerError, "failed to trigger scan")

		return
	}

	respondSuccess(w, "scan triggered successfully", map[string]any{
		"force": req.Force,
		"note":  "scan is running asynchronously",
	})
}
