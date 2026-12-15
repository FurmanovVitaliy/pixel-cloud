package debug

import (
	"context"
	_ "embed"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
)

// iceGatheringTimeout is how long the stream handler waits for the candidates of the
// station before answering with what it has; it stays below the server write timeout.
const iceGatheringTimeout = 6 * time.Second

//go:embed player.html
var playerHTML []byte

// signalCollector gathers the offer and the candidates of the station, so that they
// can be returned in one HTTP response instead of being trickled through the hub.
type signalCollector struct {
	mu         sync.Mutex
	offer      string
	candidates []IceCandidate
	gathered   chan struct{}
	once       sync.Once
}

func newSignalCollector() *signalCollector {
	return &signalCollector{gathered: make(chan struct{})}
}

func (c *signalCollector) SendSignal(signal streaming.Signal) {
	c.mu.Lock()
	defer c.mu.Unlock()

	switch signal.Type {
	case streaming.SignalOffer:
		c.offer = signal.SDP
	case streaming.SignalCandidate:
		c.candidates = append(c.candidates, IceCandidate{
			Candidate:     signal.Candidate,
			SDPMid:        signal.SDPMid,
			SDPMLineIndex: signal.SDPMLineIndex,
		})
	case streaming.SignalGatheringComplete:
		c.once.Do(func() { close(c.gathered) })
	default:
		// The station sends no answer to the debug client.
	}
}

func (c *signalCollector) response() SessionStreamResponse {
	c.mu.Lock()
	defer c.mu.Unlock()

	return SessionStreamResponse{
		Offer:      SessionDescription{Type: "offer", SDP: c.offer},
		Candidates: append([]IceCandidate{}, c.candidates...),
	}
}

// handleSessionStream opens the WebRTC connection of a session without the hub.
func (s *Server) handleSessionStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req SessionStreamRequest
	if err := parseJSONBody(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), sessionRequestTimeout)
	defer cancel()

	collector := newSignalCollector()
	if err := s.deps.SessionService.StartStreaming(ctx, req.SessionID, collector); err != nil {
		s.log.ErrorContext(r.Context(), "failed to start session stream", slog.Any("error", err))
		respondError(w, http.StatusInternalServerError, err.Error())

		return
	}

	select {
	case <-collector.gathered:
	case <-time.After(iceGatheringTimeout):
		s.log.WarnContext(r.Context(), "ice gathering did not finish in time, answering with gathered candidates")
	}

	respondJSON(w, http.StatusOK, collector.response())
}

// handleSessionAnswer applies the answer of the player to the session stream.
func (s *Server) handleSessionAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req SessionAnswerRequest
	if err := parseJSONBody(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	err := s.deps.SessionService.HandleSignal(streaming.Signal{
		SessionID: req.SessionID,
		Type:      streaming.SignalAnswer,
		SDP:       req.SDP,
	})
	if err != nil {
		s.log.ErrorContext(r.Context(), "failed to apply session answer", slog.Any("error", err))
		respondError(w, http.StatusInternalServerError, err.Error())

		return
	}

	respondSuccess(w, "answer applied", nil)
}

// handleSessionPlayer serves a test page that plays a session in the browser.
func (s *Server) handleSessionPlayer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(playerHTML)
}
