package accounts

import (
	"context"
	"errors"
	"fmt"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// The player's password never reaches the server: the browser derives from it a value to log in
// with, which is what the server keeps a hash of, and apart from it a key to the player's saves.
// Changing the password and resetting it with the recovery file work on those values the same
// way; the server cannot open the saves with any of them. The recovery file is checked by the
// hub, against the player's keys.

// ChangePassword replaces the logged-in user's password; the old one must be given. The other
// logins came with the old password: they end, this one stays.
func (s *Service) ChangePassword(ctx context.Context, accessToken, sessionID, oldPassword, newPassword string) error {
	caller, err := s.Sessions.VerifyAccess(ctx, accessToken, sessionID)
	if err != nil {
		return err
	}

	user, err := s.Users.UserByID(ctx, caller.ID)
	if err != nil {
		return fmt.Errorf("accounts.ChangePassword: %w", err)
	}

	if err := account.ComparePassword(user.PassHash, oldPassword); err != nil {
		return account.ErrInvalidCredentials
	}

	if err := s.setPassword(ctx, user, newPassword); err != nil {
		return err
	}

	s.Notices.PasswordChanged(ctx, user)

	return s.Sessions.EndAll(ctx, user.ID, sessionID)
}

// RecoveryAccount is the id of the local, unblocked account a password reset with the recovery
// file is for, or 0. The hub checks the file; the account's existence is not told further.
func (s *Service) RecoveryAccount(ctx context.Context, email string) (int64, error) {
	user, err := s.Users.UserByEmail(ctx, account.NormalizeEmail(email))
	if errors.Is(err, account.ErrUserNotFound) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	if user.Provider != account.ProviderLocal || user.IsBlocked {
		return 0, nil
	}

	return user.ID, nil
}

// ResetPasswordByRecovery gives the account a new password once the hub has checked the identity
// key's signature from the recovery file, and ends its sessions: whoever had them logged in with
// the password the player lost.
func (s *Service) ResetPasswordByRecovery(ctx context.Context, userID int64, newPassword string) error {
	user, err := s.Users.UserByID(ctx, userID)
	if err != nil {
		return err
	}

	if user.IsBlocked || user.Provider != account.ProviderLocal {
		return account.ErrUserBlocked
	}

	if err := s.setPassword(ctx, user, newPassword); err != nil {
		return err
	}

	s.Notices.PasswordReset(ctx, user, "with your recovery file")

	return s.Sessions.EndAll(ctx, user.ID, "")
}

// CheckPassword tells whether the login value is the account's password.
func (s *Service) CheckPassword(ctx context.Context, userID int64, password string) (bool, error) {
	user, err := s.Users.UserByID(ctx, userID)
	if errors.Is(err, account.ErrUserNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return user.Provider == account.ProviderLocal && !user.IsBlocked && account.ComparePassword(user.PassHash, password) == nil, nil
}

// setPassword keeps the hash of the account's new password.
func (s *Service) setPassword(ctx context.Context, user account.User, password string) error {
	hash, err := account.HashPassword(password)
	if err != nil {
		return err
	}

	return s.Users.Update(ctx, user.ID, nil, nil, &hash, nil, nil)
}
