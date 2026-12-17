package sessions

import (
	"context"
	"log/slog"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
)

// StartStreaming opens the WebRTC connection of a running session: the offer and the
// candidates of the station go to the sink.
func (s *Service) StartStreaming(ctx context.Context, sessionID string, sink streaming.SignalSink) error {
	s.mu.Lock()
	session, exists := s.sessions[sessionID]
	devices := s.devices[sessionID]
	stopping := exists && session.Status == StatusStopping
	s.mu.Unlock()

	if !exists {
		return ErrSessionNotFound.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
	}

	if stopping {
		return ErrSessionStopping.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
	}

	s.mu.Lock()
	s.generations[sessionID]++
	generation := s.generations[sessionID]
	s.mu.Unlock()

	// A new stream replaces the one the player may have left behind. Until the player's
	// connection comes up the session keeps waiting: the offer may never reach anybody.
	s.streamer.Stop(sessionID)
	s.armWait(sessionID, s.cfg.ReconnectTimeout)

	err := s.streamer.Start(ctx, streaming.StartParams{
		SessionID: sessionID,
		Media:     devices.listeners,
		OnInput:   routeInput(s.log, sessionID, devices.text, devices.video, devices.input.HandleInput),
		Sink:      sink,
		OnConnected: func() {
			s.streamConnected(sessionID, generation)
			// A new connection starts at the start bitrate, or soon after the last one where that
			// was asked, with a key frame.
			devices.video.restart()
		},
		OnKeyframeRequest: devices.video.keyframe,
		OnBrake:           devices.video.brake,
		OnQueue:           devices.video.pathQueue,
		OnCodec:           devices.video.useCodec,
		OnEnded: func() {
			devices.video.idle()
			// The keys and buttons the player held stay pressed in the game otherwise.
			if devices.text != nil {
				_ = devices.text.send(resetLine)
			}

			devices.cursor.open(nil)

			s.streamEnded(sessionID, generation)
		},
		OnKeysOpen: func(send func([]byte) error) { s.keysOpen(sessionID, generation, send) },
		OnKeys:     func(data []byte) { s.keysCame(sessionID, generation, data) },
		OnPadOpen: func(send func([]byte) error) {
			devices.input.Feedback(send)
			devices.cursor.open(send)
		},
		OnAudioIn: func(packet []byte) {
			if devices.mic != nil {
				_ = devices.mic.sendFrame(packet)
			}
		},
	})
	if err != nil {
		s.armWait(sessionID, s.cfg.ReconnectTimeout)
		return apperror.Wrap(err, ErrStreamStart.WithFields(apperror.ErrorFields{fieldSessionID: sessionID}))
	}

	// The session may have been torn down while the stream was starting; then nobody
	// else is going to stop it.
	s.mu.Lock()
	session, exists = s.sessions[sessionID]
	gone := !exists || session.Status == StatusStopping
	s.mu.Unlock()

	if gone {
		s.streamer.Stop(sessionID)
		return ErrSessionStopping.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
	}

	return nil
}

// PauseSession stops the stream of a session whose player has gone; the game keeps
// running until the player comes back or the reconnect timeout runs out.
func (s *Service) PauseSession(ctx context.Context, sessionID string) error {
	s.mu.Lock()
	session, exists := s.sessions[sessionID]
	stopping := exists && session.Status == StatusStopping
	data := exists && session.Data
	s.mu.Unlock()

	if !exists {
		return ErrSessionNotFound.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
	}

	if stopping {
		return ErrSessionStopping.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
	}

	s.streamer.Stop(sessionID)
	// Stopping a live stream already starts the wait through streamEnded; a session that
	// had no stream needs it started here.
	s.armWait(sessionID, s.cfg.ReconnectTimeout)
	// A copy in case the station goes down before the game ends, of data the
	// player's keys opened only.
	if s.saves != nil && data {
		s.openToStation(ctx, session.UserDir)
		s.saves.Upload(session.Username, false)
	}

	s.log.InfoContext(ctx, "session paused",
		slog.String(fieldSessionID, sessionID))

	return nil
}

// streamConnected ends the wait for the player once the connection of the current stream
// of a session is up.
func (s *Service) streamConnected(sessionID string, generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.generations[sessionID] != generation {
		return
	}
	// The player is here, the keys are next — after the player's answer, when the browser asks
	// about an older copy: a browser that does not give them holds the session no longer than a
	// player who left.
	if session := s.sessions[sessionID]; session != nil && session.Status == StatusWaiting {
		s.armWaitLocked(sessionID, s.cfg.ReconnectTimeout)
		return
	}

	s.disarmWaitLocked(sessionID)
}

// streamEnded starts the wait for the player when the current stream of a session ends
// while the session itself goes on.
func (s *Service) streamEnded(sessionID string, generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, exists := s.sessions[sessionID]
	if !exists || session.Status == StatusStopping || s.generations[sessionID] != generation {
		return
	}

	s.armWaitLocked(sessionID, s.cfg.ReconnectTimeout)
}

// HandleSignal passes a signaling message of the player to the stream of its session.
func (s *Service) HandleSignal(signal streaming.Signal) error {
	return s.streamer.HandleSignal(signal)
}
