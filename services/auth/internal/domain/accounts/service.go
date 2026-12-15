package accounts

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// The errors of registration.
var (
	ErrEmailAlreadyExists    = apperror.New("auth-service", "AS-000", "the specified email is already registered")
	ErrUsernameAlreadyExists = apperror.New("auth-service", "AS-001", "the specified username is already taken")
)

// TooManyLoginsError is the refusal of an email that met the limit of failed logins, for
// RetryAfter.
type TooManyLoginsError struct {
	RetryAfter time.Duration
}

func (e *TooManyLoginsError) Error() string {
	return fmt.Sprintf("too many failed logins, wait %s", e.RetryAfter)
}

// Users keeps the accounts.
type Users interface {
	Register(ctx context.Context, email, username, passHash, avatarURL, provider string) error
	UserByEmail(ctx context.Context, email string) (account.User, error)
	UserByID(ctx context.Context, userID int64) (account.User, error)
	Update(ctx context.Context, userID int64, email, username, passHash, avatarURL *string, isBlocked *bool) error
}

// Invites creates an account with the invite of a code and spends the invite.
type Invites interface {
	Register(ctx context.Context, code, email, username, passHash string) error
}

// Sessions opens a login session, tells who the caller is, and ends a user's sessions.
type Sessions interface {
	Open(ctx context.Context, user account.User, appID int32, ip, userAgent string) (account.LoginResponse, error)
	VerifyAccess(ctx context.Context, accessToken, sessionID string) (account.User, error)
	EndAll(ctx context.Context, userID int64, keep string) error
}

// Notices emails an account what happened to it.
type Notices interface {
	Registered(ctx context.Context, email string)
	PasswordChanged(ctx context.Context, user account.User)
	PasswordReset(ctx context.Context, user account.User, how string)
}

// Avatars adds what is shown with the user but not stored.
type Avatars interface {
	WithAvatar(ctx context.Context, user account.User) account.User
}

// LoginLimiter counts the failed logins of each email, in one place for every copy of auth. It is
// keyed by the email whether or not an account has it: a limit only accounts met would tell which
// emails have one.
type LoginLimiter interface {
	// Wait is how long logins with the email are refused yet; zero lets one through.
	Wait(ctx context.Context, email string) (time.Duration, error)
	// Failed counts a failed login with the email.
	Failed(ctx context.Context, email string) error
	// Reset forgets the email's failures: its password was given.
	Reset(ctx context.Context, email string) error
}

// Deps are what the service works with.
type Deps struct {
	Users    Users
	Sessions Sessions
	Notices  Notices
	Avatars  Avatars
	// Invites is nil when anyone may register without one.
	Invites Invites
	// LoginLimit is nil without a limit of failed logins.
	LoginLimit LoginLimiter
}

// Service registers accounts, logs them in by email and password, and changes and resets their
// passwords.
type Service struct {
	log *slog.Logger
	Deps
}

// New is the service over deps.
func New(log *slog.Logger, deps Deps) *Service {
	return &Service{log: log.With(slog.String("component", "accounts")), Deps: deps}
}
