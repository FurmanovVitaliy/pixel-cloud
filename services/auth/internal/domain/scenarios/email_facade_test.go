package scenarios_test

import (
	"context"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions"
)

// EmailTokenStore keeps the hashes of the codes emailed (mailing.Codes).
type EmailTokenStore = mailing.Codes

// Errors of the emailed codes, named here for the transport.
var (
	ErrEmailNotVerified = sessions.ErrEmailNotVerified
	ErrBadCode          = mailing.ErrBadCode
	ErrTooSoon          = mailing.ErrTooSoon
)

// WithMail makes the service confirm emails, reset passwords by email and send notices.
func (a *AuthService) WithMail(store EmailTokenStore, sender mailing.Sender) *AuthService {
	a.email.WithMail(store, sender)
	a.sessions.ConfirmedOnly(a.email.Sends())

	return a
}

// WithClock replaces the time the codes expire by; for tests.
func (a *AuthService) WithClock(now func() time.Time) *AuthService {
	a.email.WithClock(now)
	return a
}

// WithBackground replaces how an email is sent in the background; for tests.
func (a *AuthService) WithBackground(run func(send func())) *AuthService {
	a.email.WithBackground(run)
	return a
}

// SendVerification sends the logged-in player a new code.
func (a *AuthService) SendVerification(ctx context.Context, accessToken, sessionID string) error {
	return a.email.SendVerification(ctx, accessToken, sessionID)
}

// VerifyEmail confirms the logged-in player's email with the code from the newest email.
func (a *AuthService) VerifyEmail(ctx context.Context, accessToken, sessionID, code string) error {
	return a.email.VerifyEmail(ctx, accessToken, sessionID, code)
}

// RequestPasswordReset emails a code that resets the password (mailing.Service.RequestPasswordReset).
func (a *AuthService) RequestPasswordReset(ctx context.Context, address string) error {
	return a.email.RequestPasswordReset(ctx, address)
}

// ResetPasswordByCode gives the account a new password on an emailed code.
func (a *AuthService) ResetPasswordByCode(ctx context.Context, address, code, newPassword string) error {
	return a.email.ResetPasswordByCode(ctx, address, code, newPassword)
}
