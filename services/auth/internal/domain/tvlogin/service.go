package tvlogin

import (
	"context"
	"log/slog"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// Store keeps the TV sign-in tickets until their ExpiresAt.
type Store interface {
	SaveTvLogin(ctx context.Context, ticket Ticket) error
	// TvLogin is the ticket of a device code; TvLoginByUserCode is the same by the short code.
	// A missing one is account.ErrSessionNotFound.
	TvLogin(ctx context.Context, deviceCode string) (Ticket, error)
	TvLoginByUserCode(ctx context.Context, userCode string) (Ticket, error)
}

// Apps tells whether an app exists.
type Apps interface {
	App(ctx context.Context, appID int32) (account.App, error)
}

// Access tells who the caller on the phone is, an account with its email unconfirmed too.
type Access interface {
	Me(ctx context.Context, accessToken, sessionID string) (account.User, error)
}

// Sessions opens the TV's login session.
type Sessions interface {
	Open(ctx context.Context, user account.User, appID int32, ip, userAgent string) (account.LoginResponse, error)
}

// Service signs a TV in with a code a logged-in phone confirms.
type Service struct {
	log      *slog.Logger
	store    Store
	apps     Apps
	access   Access
	sessions Sessions
}

// New is the service over the store.
func New(log *slog.Logger, store Store, apps Apps, access Access, sessions Sessions) *Service {
	return &Service{log: log.With(slog.String("component", "tvlogin")), store: store, apps: apps, access: access, sessions: sessions}
}
