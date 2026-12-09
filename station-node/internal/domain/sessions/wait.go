package sessions

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
)

func (s *Service) armWait(sessionID string, timeout time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.armWaitLocked(sessionID, timeout)
}

// armWaitLocked (re)starts the wait for the player; when it runs out the session is
// stopped. The caller holds s.mu.
func (s *Service) armWaitLocked(sessionID string, timeout time.Duration) {
	s.disarmWaitLocked(sessionID)

	if timeout <= 0 || s.stopped {
		return
	}

	var timer *time.Timer

	timer = time.AfterFunc(timeout, func() {
		s.mu.Lock()

		current := s.waits[sessionID] == timer
		if current {
			delete(s.waits, sessionID)
		}
		s.mu.Unlock()

		if current {
			s.waitExpired(sessionID)
		}
	})
	s.waits[sessionID] = timer
}

func (s *Service) disarmWaitLocked(sessionID string) {
	if timer, exists := s.waits[sessionID]; exists {
		timer.Stop()
		delete(s.waits, sessionID)
	}
}

func (s *Service) waitExpired(sessionID string) {
	log := s.log.With("op", "session.Service.waitExpired")
	log.Info("player did not come back, stopping session", slog.String(fieldSessionID, sessionID))

	err := s.StopSession(context.Background(), sessionID)
	if err != nil && !errors.Is(err, ErrSessionNotFound) && !errors.Is(err, ErrSessionStopping) {
		log.Error("failed to stop a session without a player",
			slog.String(fieldSessionID, sessionID), slog.Any("error", err))
	}
}

// watch releases the session when its container ends by itself: the game was closed
// or one of the streams died.
func (s *Service) watch(sessionID, containerID string) {
	defer s.wg.Done()

	log := s.log.With("op", "session.Service.watch")

	code, err := s.runner.WaitExit(s.ctx, containerID)
	if err != nil {
		if s.ctx.Err() != nil {
			return // the service is stopping, Stop tears the sessions down
		}
		// Whether the container still runs is unknown, so it is removed before
		// anything of the session is given back.
		log.Warn("failed to wait for session container, removing it",
			slog.String(fieldSessionID, sessionID), slog.Any("error", err))

		if removeErr := s.runner.Remove(context.Background(), containerID); removeErr != nil {
			log.Error("session container could not be removed, its resources stay reserved",
				slog.String(fieldSessionID, sessionID), slog.Any("error", removeErr))

			return
		}
	}

	session, _, err := s.claim(sessionID)
	if err != nil {
		return // stopped explicitly, that path releases the session
	}

	log.Info("session container exited", slog.String(fieldSessionID, sessionID), slog.Int("code", code))

	if err := s.release(context.Background(), session); err != nil {
		log.Error("failed to release resources of an exited session",
			slog.String(fieldSessionID, sessionID), slog.Any("error", err))
	}

	if ran := time.Since(session.StartedAt); failedExit(code, ran) {
		s.report(session, reasonExit, "", code)
	}
}

// claim marks the session as stopping so that exactly one caller tears it down, and gives the
// start of the session if one has begun. The session keeps its slot and its user until release.
func (s *Service) claim(sessionID string) (*Session, *waiting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, exists := s.sessions[sessionID]
	if !exists {
		return nil, nil, ErrSessionNotFound.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
	}

	if session.Status == StatusStopping {
		return nil, nil, ErrSessionStopping.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
	}

	session.Status = StatusStopping

	if start := s.waiting[sessionID]; start != nil && start.done != nil {
		return session, start, nil
	}

	return session, nil, nil
}

// unclaim returns a session whose container could not be stopped to the running state.
func (s *Service) unclaim(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if session, exists := s.sessions[sessionID]; exists {
		session.Status = StatusReady
	}
}
