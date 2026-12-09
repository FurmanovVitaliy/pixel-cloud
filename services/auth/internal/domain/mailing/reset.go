package mailing

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// RequestPasswordReset emails a confirmed account with a password of its own a code of 8 digits
// that resets it. It answers the same whether or not there is such an account; only a failure of
// the storage is an error.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	if s.sender == nil {
		return nil
	}

	user, err := s.users.UserByEmail(ctx, account.NormalizeEmail(email))
	if errors.Is(err, account.ErrUserNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	if user.Provider != account.ProviderLocal || !user.EmailVerified || user.IsBlocked {
		return nil
	}

	now := s.now()

	// The code is made, kept and sent in the background: how long the request takes must not tell
	// whether the account exists (bcrypt alone takes tens of milliseconds).
	s.inBackground(ctx, func(ctx context.Context) {
		sent, err := s.codes.CountEmailTokensSince(ctx, user.ID, TokenReset, now.Add(-time.Hour))
		if err != nil || sent >= resetsPerHour {
			return
		}

		code, added, err := s.newCodeWithinLimit(ctx, user.ID, TokenReset, 8, now, now.Add(-time.Hour), resetsPerHour)
		if err != nil {
			s.log.ErrorContext(ctx, "failed to keep a reset code", slog.Any("error", err))
			return
		}

		if !added {
			return
		}

		s.sendNow(ctx, user, resetCodeMessage(code))
	})

	return nil
}

// ResetPasswordByCode gives the account a new password on the code of the newest reset email, and
// ends its sessions. An email of no such account answers as a wrong code.
func (s *Service) ResetPasswordByCode(ctx context.Context, email, code, newPassword string) error {
	if s.sender == nil {
		return ErrBadCode
	}

	user, err := s.users.UserByEmail(ctx, account.NormalizeEmail(email))
	if errors.Is(err, account.ErrUserNotFound) {
		account.SpendCompare(code)
		return ErrBadCode
	}

	if err != nil {
		return err
	}

	if user.Provider != account.ProviderLocal {
		account.SpendCompare(code)
		return ErrBadCode
	}

	if err := s.takeCode(ctx, user.ID, TokenReset, code); err != nil {
		return err
	}

	if user.IsBlocked {
		return account.ErrUserBlocked
	}

	if err := s.setPassword(ctx, user, newPassword); err != nil {
		return err
	}

	if err := s.codes.DeleteEmailTokens(ctx, user.ID, TokenReset); err != nil {
		return err
	}

	s.PasswordReset(ctx, user, "with a code from email")

	return s.sessions.EndAll(ctx, user.ID, "")
}
