package oauth

import (
	"context"
	"log/slog"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// The errors of an OAuth login.
var (
	ErrProviderNotSupported = apperror.New("auth-service", "AS-008", "authentication provider not supported")
	ErrLocalAccountExists   = apperror.New("auth-service", "AS-009", "a local account is already registered with this email")
	ErrRegistrationClosed   = apperror.New("auth-service", "AS-014", "new accounts are created only with an invite")
)

// States keeps a login's provider session under its state until the provider's answer; taking
// it deletes it, and a missing one is account.ErrSessionNotFound.
type States interface {
	SaveOAuthSession(ctx context.Context, appID int32, provider, session, state string) error
	GetOAuthSession(ctx context.Context, provider, state string) (account.OAuthSession, error)
}

// Users finds the account of an OAuth login's email, and creates one when allowed.
type Users interface {
	Register(ctx context.Context, email, username, passHash, avatarURL, provider string) error
	UserByEmail(ctx context.Context, email string) (account.User, error)
}

// Sessions opens the login session.
type Sessions interface {
	Open(ctx context.Context, user account.User, appID int32, ip, userAgent string) (account.LoginResponse, error)
}

// Avatars adds what is shown with the user but not stored.
type Avatars interface {
	WithAvatar(ctx context.Context, user account.User) account.User
}

// Service logs a player in through an OAuth provider (GitHub). The providers are goth's,
// registered by the app.
type Service struct {
	log      *slog.Logger
	states   States
	users    Users
	sessions Sessions
	avatars  Avatars
	// createsUsers lets the first login of an unknown email create its account.
	createsUsers bool
}

// New is the service; it creates no account until CreatesUsers.
func New(log *slog.Logger, states States, users Users, sessions Sessions, avatars Avatars) *Service {
	return &Service{log: log.With(slog.String("component", "oauth")), states: states, users: users, sessions: sessions, avatars: avatars}
}

// CreatesUsers lets the first OAuth login of an unknown email create its account; off in a closed
// circle, where an OAuth login cannot bypass the invites.
func (s *Service) CreatesUsers(on bool) *Service {
	s.createsUsers = on
	return s
}

func (s *Service) withAvatar(ctx context.Context, user account.User) account.User {
	return s.avatars.WithAvatar(ctx, user)
}
