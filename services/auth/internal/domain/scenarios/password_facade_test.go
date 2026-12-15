package scenarios_test

import (
	"context"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
)

// ChangePassword replaces the logged-in user's password (accounts.Service.ChangePassword).
func (a *AuthService) ChangePassword(ctx context.Context, accessToken, sessionID, oldPassword, newPassword string) error {
	return a.accounts().ChangePassword(ctx, accessToken, sessionID, oldPassword, newPassword)
}

// RecoveryAccount is the id of the account a reset with the recovery file is for, or 0.
func (a *AuthService) RecoveryAccount(ctx context.Context, address string) (int64, error) {
	return a.accounts().RecoveryAccount(ctx, address)
}

// ResetPasswordByRecovery gives the account a new password once the hub has checked the recovery
// file.
func (a *AuthService) ResetPasswordByRecovery(ctx context.Context, userID int64, newPassword string) error {
	return a.accounts().ResetPasswordByRecovery(ctx, userID, newPassword)
}

// CheckPassword tells whether the login value is the account's password.
func (a *AuthService) CheckPassword(ctx context.Context, userID int64, password string) (bool, error) {
	return a.accounts().CheckPassword(ctx, userID, password)
}

// Events the hub notifies an account of.
const (
	EventRecoveryMade = mailing.EventRecoveryMade
	EventDeviceAdded  = mailing.EventDeviceAdded
)

// NotifyAccount emails the account a notice of a change the hub made to its keys.
func (a *AuthService) NotifyAccount(ctx context.Context, userID int64, event, deviceName string) error {
	return a.email.Notify(ctx, userID, event, deviceName)
}
