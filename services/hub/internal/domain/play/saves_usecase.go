package play

import (
	"context"
	"strconv"
	"strings"
	"time"
)

const savesGrantAfterSession = 45 * time.Minute

func (s *Service) grantSaves(ctx context.Context, user, station string, d time.Duration) time.Time {
	return s.grants.Grant(ctx, user, station, d)
}

func (s *Service) undoGrant(ctx context.Context, user, station string, before time.Time) {
	s.grants.Undo(ctx, user, station, before)
}

// AdminForgetSaves stops every exchange of the player's data before the owner deletes their
// copy.
func (s *Service) AdminForgetSaves(ctx context.Context, userID int64) error {
	unlock, err := s.lockPlayer(ctx, userID)
	if err != nil {
		return err
	}
	defer unlock()

	if _, ok, err := s.sessions.FindByOwner(ctx, userID); err == nil && ok {
		return ErrPlayerInSession
	}

	s.grants.Forget(ctx, Player{UserID: userID}.DirectoryName())

	return nil
}

// AdminRestoreSaves runs restore while no session of the player is open.
func (s *Service) AdminRestoreSaves(ctx context.Context, userID int64, restore func() error) error {
	unlock, err := s.lockPlayer(ctx, userID)
	if err != nil {
		return err
	}
	defer unlock()

	user := Player{UserID: userID}.DirectoryName()
	if s.SavesForgotten(ctx, user) {
		return ErrPlayerForgotten
	}

	if _, ok, err := s.sessions.FindByOwner(ctx, userID); err == nil && ok {
		return ErrPlayerInSession
	}

	s.grants.Revoke(ctx, user)

	return restore()
}

// SavesForgotten reports whether the owner deleted the player's copy.
func (s *Service) SavesForgotten(ctx context.Context, user string) bool {
	return s.grants.Forgotten(ctx, user)
}

// SavesAllowed reports whether station may send or fetch the data of user.
func (s *Service) SavesAllowed(ctx context.Context, station, user string) bool {
	if station == "" || s.SavesForgotten(ctx, user) {
		return false
	}

	if id, ok := strings.CutPrefix(user, "user_"); ok {
		if uid, err := strconv.ParseInt(id, 10, 64); err == nil {
			if sess, ok, err := s.sessions.FindByOwner(ctx, uid); err == nil && ok && sess.StationName == station {
				return true
			}
		}
	}

	return s.grants.Granted(ctx, user, station)
}
