package steam

import (
	"context"
	"net/url"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// Store keeps the users' linked Steam accounts.
type Store interface {
	// SetSteamID links the account, or unlinks it with 0; another user's account is
	// account.ErrSteamAlreadyLinked.
	SetSteamID(ctx context.Context, userID int64, steamID uint64) error
}

// States keeps a link's state until Steam's answer; taking it deletes it.
type States interface {
	SaveOAuthSession(ctx context.Context, appID int32, provider, session, state string) error
	GetOAuthSession(ctx context.Context, provider, state string) (account.OAuthSession, error)
}

// Verifier is Steam's OpenID: the sign-in page and the check of its answer.
type Verifier interface {
	AuthURL(returnTo, realm string) string
	Verify(ctx context.Context, answer url.Values, returnTo string) (uint64, error)
}

// Avatars tells an account's avatar, kept no longer than the games.
type Avatars interface {
	Avatar(ctx context.Context, steamID uint64) (string, error)
}

// Access tells who the caller is.
type Access interface {
	VerifyAccess(ctx context.Context, accessToken, sessionID string) (account.User, error)
}
