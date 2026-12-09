package mailing

import (
	"context"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// The limits of email codes.
const (
	codeTTL         = 15 * time.Minute
	codeTries       = 5
	codeResendAfter = time.Minute
	codesPerHour    = 5
	resetsPerHour   = 3
)

// backgroundTimeout bounds an email sent after the request answered.
const backgroundTimeout = 30 * time.Second

// Service confirms emails and resets passwords with emailed codes, and emails the notices of
// changes to an account. Without a sender (WithMail) it asks no one to confirm and sends nothing.
type Service struct {
	log      *slog.Logger
	users    Users
	access   Access
	sessions Sessions
	codes    Codes
	sender   Sender
	now      func() time.Time
	// background runs a send without the request waiting for it; nil — a goroutine.
	background func(send func())
}

// New is the service; it sends nothing until WithMail.
func New(log *slog.Logger, users Users, access Access, sessions Sessions) *Service {
	return &Service{log: log.With(slog.String("component", "email")), users: users, access: access, sessions: sessions, now: time.Now}
}

// WithMail makes the service confirm emails, reset passwords by email and send notices.
func (s *Service) WithMail(codes Codes, sender Sender) *Service {
	s.codes, s.sender = codes, sender
	return s
}

// WithClock replaces the time the codes expire by; for tests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// WithBackground replaces how an email is sent in the background; for tests.
func (s *Service) WithBackground(run func(send func())) *Service {
	s.background = run
	return s
}

// Sends tells whether the service sends emails: then accounts confirm theirs.
func (s *Service) Sends() bool {
	return s.sender != nil
}

// confirmed tells whether the account may act. Without mail nothing is asked.
func (s *Service) confirmed(user account.User) bool {
	return s.sender == nil || user.EmailConfirmed()
}

// inBackground runs work after the request, with a context of its own that ends in
// backgroundTimeout.
func (s *Service) inBackground(ctx context.Context, work func(ctx context.Context)) {
	run := func() {
		workCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), backgroundTimeout)
		defer cancel()

		work(workCtx)
	}

	if s.background != nil {
		s.background(run)
	} else {
		go run()
	}
}

// setPassword keeps the hash of the account's new password.
func (s *Service) setPassword(ctx context.Context, user account.User, password string) error {
	hash, err := account.HashPassword(password)
	if err != nil {
		return err
	}

	return s.users.Update(ctx, user.ID, nil, nil, &hash, nil, nil)
}
