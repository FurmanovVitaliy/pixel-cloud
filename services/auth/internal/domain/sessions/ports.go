package sessions

import (
	"context"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// Users reads the accounts: a session is worth only as much as its user, read on every check.
type Users interface {
	UserByID(ctx context.Context, userID int64) (account.User, error)
}

// Apps reads the clients tokens are issued to; a missing one is account.ErrAppNotFound.
type Apps interface {
	App(ctx context.Context, appID int32) (account.App, error)
}

// Store keeps the login sessions.
type Store interface {
	Create(ctx context.Context, key account.SessionKey, appName, device, country, refreshHash, refreshSecret string, exp time.Time) error
	GetByID(ctx context.Context, key account.SessionKey) (account.Session, error)
	// GetBySessionID is the session of the id; a missing one is account.ErrSessionNotFound.
	GetBySessionID(ctx context.Context, sessionID string) (account.Session, error)
	// GetByParam lists the sessions of the key's user, of its app too when it names one.
	GetByParam(ctx context.Context, key account.SessionKey) ([]account.Session, error)
	Revoke(ctx context.Context, sessionID string) error
	// RotateRefresh replaces the session's refresh token hash presentedHash by nextHash at once,
	// for ttl; a hash replaced less than grace ago is RefreshGrace, any other RefreshReused.
	RotateRefresh(ctx context.Context, session account.Session, presentedHash, nextHash string, ttl, grace time.Duration) (account.RefreshRotation, error)
	// Touch records activity of the session.
	Touch(ctx context.Context, sessionID string) error
	// NameDevice records a device name learned after the session was opened.
	NameDevice(ctx context.Context, sessionID, device string) error
}

// Places names the city and the country of an IP address; either is "" when unknown.
type Places interface {
	Place(ip string) (city, country string)
}

// Avatars adds to a user what is shown with them but not stored, such as a linked Steam
// account's avatar.
type Avatars interface {
	WithAvatar(ctx context.Context, user account.User) account.User
}
