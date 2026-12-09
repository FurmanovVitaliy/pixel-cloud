package debug

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

// sessionRequestTimeout covers resource allocation and the start or stop of the container.
// It stays below the write timeout of the debug server, so that the answer still reaches
// the client; a stop that runs out of time falls back to a forced removal.
const sessionRequestTimeout = 8 * time.Second

// handleSessionCreate starts a game session without the hub: a clean profile, for no browser
// gives the player's keys here.
func (s *Server) handleSessionCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req SessionCreateRequest
	if err := parseJSONBody(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), sessionRequestTimeout)
	defer cancel()

	created, err := s.deps.SessionService.CreateSession(ctx, sessions.CreateParams{
		SessionID:    req.SessionID,
		Username:     req.Username,
		GameID:       req.GameID,
		InputVendor:  req.InputVendor,
		InputProduct: req.InputProduct,
	})
	if err != nil {
		s.log.ErrorContext(r.Context(), "failed to create session", slog.Any("error", err))
		respondError(w, http.StatusInternalServerError, err.Error())

		return
	}

	if created, err = s.deps.SessionService.Launch(ctx, created.ID, nil, sessions.SteamSignIn{}); err != nil {
		s.log.ErrorContext(r.Context(), "failed to start session", slog.Any("error", err))
		respondError(w, http.StatusInternalServerError, err.Error())

		return
	}

	respondSuccess(w, "session created", toSessionInfo(*created))
}

// handleSessionStop stops a game session.
func (s *Server) handleSessionStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req SessionStopRequest
	if err := parseJSONBody(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), sessionRequestTimeout)
	defer cancel()

	if err := s.deps.SessionService.StopSession(ctx, req.SessionID); err != nil {
		s.log.ErrorContext(r.Context(), "failed to stop session", slog.Any("error", err))
		respondError(w, http.StatusInternalServerError, err.Error())

		return
	}

	respondSuccess(w, "session stopped", nil)
}

// handleSessionList returns running sessions and free slots.
func (s *Server) handleSessionList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	list := s.deps.SessionService.List()

	response := SessionListResponse{
		Sessions:       make([]SessionInfo, 0, len(list)),
		AvailableSlots: s.deps.SessionService.AvailableSlots(),
	}
	for i := range list {
		running := &list[i]
		response.Sessions = append(response.Sessions, toSessionInfo(*running))
	}

	respondJSON(w, http.StatusOK, response)
}

func toSessionInfo(running sessions.Session) SessionInfo {
	return SessionInfo{
		SessionID:   running.ID,
		Username:    running.Username,
		GameID:      running.GameID,
		GameName:    running.GameName,
		Status:      string(running.Status),
		ContainerID: running.ContainerID,
		VideoPort:   running.VideoPort,
		AudioPort:   running.AudioPort,
		InputDevice: running.InputDevice,
		CreatedAt:   running.CreatedAt,
	}
}
