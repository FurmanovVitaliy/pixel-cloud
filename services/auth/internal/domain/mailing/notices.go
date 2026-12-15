package mailing

import (
	"context"
	"log/slog"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// Events the hub notifies an account of.
const (
	EventRecoveryMade = "recovery_made"
	EventDeviceAdded  = "device_added"
)

// PasswordChanged tells the account its password was changed on its page.
func (s *Service) PasswordChanged(ctx context.Context, user account.User) {
	s.notify(ctx, user, passwordChangedMessage(s.now()))
}

// PasswordReset tells the account its password was reset; how is "with a code from email" or
// "with your recovery file".
func (s *Service) PasswordReset(ctx context.Context, user account.User, how string) {
	s.notify(ctx, user, passwordResetMessage(s.now(), how))
}

// Notify emails the account a notice of a change the hub made to its keys; an unknown event
// sends nothing.
func (s *Service) Notify(ctx context.Context, userID int64, event, deviceName string) error {
	user, err := s.users.UserByID(ctx, userID)
	if err != nil {
		return err
	}

	switch event {
	case EventRecoveryMade:
		s.notify(ctx, user, recoveryMadeMessage(s.now()))
	case EventDeviceAdded:
		s.notify(ctx, user, deviceAddedMessage(s.now(), deviceName))
	}

	return nil
}

// notify emails an account with a password of its own a notice in the background: a failure is
// only logged.
func (s *Service) notify(ctx context.Context, user account.User, m Message) {
	if s.sender == nil || user.Provider != account.ProviderLocal {
		return
	}

	s.inBackground(ctx, func(ctx context.Context) { s.sendNow(ctx, user, m) })
}

// sendNow sends the email; a failure is only logged.
func (s *Service) sendNow(ctx context.Context, user account.User, m Message) {
	if err := s.sender.Send(ctx, user.Email, m); err != nil {
		s.log.ErrorContext(ctx, "failed to send an email", slog.String("subject", m.Subject), slog.Any("error", err))
	}
}
