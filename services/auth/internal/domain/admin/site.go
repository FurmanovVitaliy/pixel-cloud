package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// ErrBlockFailed is a block the storage did not take.
var ErrBlockFailed = apperror.New("auth-service", "AS-011", "failed to block user")

// SiteUsers is what an ADMIN of the site needs of the users.
type SiteUsers interface {
	UserByEmail(ctx context.Context, email string) (account.User, error)
	Update(ctx context.Context, userID int64, email, username, passHash, avatarURL *string, isBlocked *bool) error
}

// Admins tells whether the caller of the site is an ADMIN now.
type Admins interface {
	Admin(ctx context.Context, appID int32, accessToken string) (account.User, error)
}

// SessionsEnder ends every session of a user.
type SessionsEnder interface {
	EndAll(ctx context.Context, userID int64, keep string) error
}

// Site is what an ADMIN does on the site, with an access token.
type Site struct {
	log      *slog.Logger
	admins   Admins
	users    SiteUsers
	sessions SessionsEnder
}

// NewSite is the ADMIN's actions on the site.
func NewSite(log *slog.Logger, admins Admins, users SiteUsers, sessions SessionsEnder) *Site {
	return &Site{log: log.With(slog.String("component", "admin")), admins: admins, users: users, sessions: sessions}
}

// Block blocks the user with the email and ends their sessions; the caller must be an ADMIN.
func (s *Site) Block(ctx context.Context, appID int32, accessToken, email string) error {
	admin, err := s.admins.Admin(ctx, appID, accessToken)
	if err != nil {
		return err
	}

	user, err := s.users.UserByEmail(ctx, email)
	if errors.Is(err, account.ErrUserNotFound) {
		return account.ErrUnknownUser
	}

	if err != nil {
		return fmt.Errorf("admin.Block: %w", err)
	}

	blocked := true

	if err := s.users.Update(ctx, user.ID, nil, nil, nil, nil, &blocked); err != nil {
		return ErrBlockFailed
	}

	if err := s.sessions.EndAll(ctx, user.ID, ""); err != nil {
		s.log.ErrorContext(ctx, "failed to end the sessions of the blocked user", slog.Any("error", err))
	}

	s.log.InfoContext(ctx, "user blocked by an admin", slog.Int64("admin_id", admin.ID), slog.Int64("user_id", user.ID))

	return nil
}
