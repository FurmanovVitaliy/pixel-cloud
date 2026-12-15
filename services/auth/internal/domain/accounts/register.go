package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// InviteRequired reports whether Register needs an invite: false when anyone may register.
func (s *Service) InviteRequired() bool {
	return s.Invites != nil
}

// Register creates an account with a password of its own, with the invite of inviteCode unless
// anyone may register, and emails it the code that confirms its email.
func (s *Service) Register(ctx context.Context, email, username, password, inviteCode string) error {
	const op = "accounts.Register"

	inviteKey, err := s.checkInviteLimit(ctx, inviteCode)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}

	passHash, err := account.HashPassword(password)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}

	email = account.NormalizeEmail(email)
	if s.Invites == nil {
		err = s.Users.Register(ctx, email, username, passHash, "", account.ProviderLocal)
	} else {
		err = s.Invites.Register(ctx, inviteCode, email, username, passHash)
	}

	s.recordInviteOutcome(ctx, inviteKey, err)

	if err != nil {
		s.log.InfoContext(ctx, "registration refused", slog.Any("error", err))

		return mapRegisterError(op, err)
	}

	s.log.InfoContext(ctx, "new user successfully registered")
	s.Notices.Registered(ctx, email)

	return nil
}

func (s *Service) checkInviteLimit(ctx context.Context, inviteCode string) (string, error) {
	if s.Invites == nil || s.LoginLimit == nil || inviteCode == "" {
		return "", nil
	}

	inviteKey := "invite:" + inviteCode

	wait, err := s.LoginLimit.Wait(ctx, inviteKey)
	if err != nil {
		return "", err
	}

	if wait > 0 {
		return "", &TooManyLoginsError{RetryAfter: wait}
	}

	return inviteKey, nil
}

func (s *Service) recordInviteOutcome(ctx context.Context, inviteKey string, err error) {
	if inviteKey == "" {
		return
	}

	if err != nil {
		if limitErr := s.LoginLimit.Failed(ctx, inviteKey); limitErr != nil {
			s.log.WarnContext(ctx, "failed to record invite registration failure", slog.Any("error", limitErr))
		}

		return
	}

	if limitErr := s.LoginLimit.Reset(ctx, inviteKey); limitErr != nil {
		s.log.WarnContext(ctx, "failed to reset invite registration failures", slog.Any("error", limitErr))
	}
}

func mapRegisterError(op string, err error) error {
	switch {
	case errors.Is(err, account.ErrEmailAlreadyExists):
		return ErrEmailAlreadyExists
	case errors.Is(err, account.ErrUsenameAlreadyExists):
		return ErrUsernameAlreadyExists
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}
