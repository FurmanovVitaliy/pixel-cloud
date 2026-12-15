package mailing

import (
	"context"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// Sender sends an email.
type Sender interface {
	Send(ctx context.Context, to string, m Message) error
}

// Users reads the accounts the emails go to and sets a password reset by code.
type Users interface {
	UserByEmail(ctx context.Context, email string) (account.User, error)
	UserByID(ctx context.Context, userID int64) (account.User, error)
	Update(ctx context.Context, userID int64, email, username, passHash, avatarURL *string, isBlocked *bool) error
}

// Codes keeps the hashes of the codes emailed.
type Codes interface {
	AddEmailToken(ctx context.Context, userID int64, kind string, hash []byte, expiresAt time.Time) error
	// AddEmailTokenWithinLimit keeps the hash only when fewer than limit tokens of the kind were
	// saved since then, atomically across all auth instances.
	AddEmailTokenWithinLimit(ctx context.Context, userID int64, kind string, hash []byte, expiresAt, since time.Time, limit int) (bool, error)
	// LastEmailToken is the newest code of the kind; account.ErrTokenNotFound when none was sent.
	LastEmailToken(ctx context.Context, userID int64, kind string) (Token, error)
	CountEmailTokensSince(ctx context.Context, userID int64, kind string, since time.Time) (int, error)
	// TakeEmailTokenAttempt counts a try at the newest code of the kind and gives it;
	// account.ErrTokenNotFound when none is left with tries.
	TakeEmailTokenAttempt(ctx context.Context, userID int64, kind string, maxAttempts int) (Token, error)
	DeleteEmailTokens(ctx context.Context, userID int64, kind string) error
	SetEmailVerified(ctx context.Context, userID int64) error
}

// Access tells who the caller is, letting an account with its email unconfirmed through.
type Access interface {
	Me(ctx context.Context, accessToken, sessionID string) (account.User, error)
}

// Sessions ends the sessions of an account whose password was reset.
type Sessions interface {
	EndAll(ctx context.Context, userID int64, keep string) error
}
