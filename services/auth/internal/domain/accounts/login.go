package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// Login authenticates the user by email and password and opens a session. Every refusal of a
// wrong email or password takes as long as a bcrypt comparison and counts against the email.
func (s *Service) Login(ctx context.Context, email, password string, appID int32, ip, userAgent string) (account.User, account.LoginResponse, error) {
	const op = "accounts.Login"

	if err := s.loginAllowed(ctx, email); err != nil {
		return account.User{}, account.LoginResponse{}, err
	}

	user, err := s.Users.UserByEmail(ctx, email)
	if errors.Is(err, account.ErrUserNotFound) {
		account.SpendCompare(password)
		s.loginFailed(ctx, email)

		return account.User{}, account.LoginResponse{}, account.ErrUnknownUser
	}

	if err != nil {
		return account.User{}, account.LoginResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	// An account without a password of its own (OAuth) has no hash for bcrypt to work on.
	if len(user.PassHash) == 0 {
		account.SpendCompare(password)
		s.loginFailed(ctx, email)

		return account.User{}, account.LoginResponse{}, account.ErrInvalidCredentials
	}

	if account.ComparePassword(user.PassHash, password) != nil {
		s.loginFailed(ctx, email)

		// Every account, an old one too, answers a wrong password alike: the answer tells no one
		// what kind of account the email has, or that it has one.
		return account.User{}, account.LoginResponse{}, account.ErrInvalidCredentials
	}

	s.loginSucceeded(ctx, email)

	if user.IsBlocked {
		return account.User{}, account.LoginResponse{}, account.ErrUserBlocked
	}

	resp, err := s.Sessions.Open(ctx, user, appID, ip, userAgent)
	if err != nil {
		return account.User{}, account.LoginResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	return s.Avatars.WithAvatar(ctx, user), resp, nil
}

// loginAllowed refuses an email that met the limit of failed logins.
func (s *Service) loginAllowed(ctx context.Context, email string) error {
	if s.LoginLimit == nil {
		return nil
	}

	wait, err := s.LoginLimit.Wait(ctx, account.NormalizeEmail(email))
	if err != nil {
		return err
	}

	if wait > 0 {
		return &TooManyLoginsError{RetryAfter: wait}
	}

	return nil
}

// loginFailed counts a failed login; a failure to count is only logged, the login is refused anyway.
func (s *Service) loginFailed(ctx context.Context, email string) {
	if s.LoginLimit == nil {
		return
	}

	if err := s.LoginLimit.Failed(ctx, account.NormalizeEmail(email)); err != nil {
		s.log.WarnContext(ctx, "failed to count a failed login", slog.Any("error", err))
	}
}

// loginSucceeded forgets the email's failures.
func (s *Service) loginSucceeded(ctx context.Context, email string) {
	if s.LoginLimit == nil {
		return
	}

	if err := s.LoginLimit.Reset(ctx, account.NormalizeEmail(email)); err != nil {
		s.log.WarnContext(ctx, "failed to reset the failed logins", slog.Any("error", err))
	}
}
