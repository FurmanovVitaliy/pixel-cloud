package scenarios_test

import (
	"context"
	"net/url"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/steam"
)

// Errors returned by Steam account linking, named here for the transport.
var (
	ErrSteamNotConfigured = steam.ErrNotConfigured
	ErrSteamLinkExpired   = steam.ErrLinkExpired
	ErrSteamNotConfirmed  = steam.ErrNotConfirmed
	ErrSteamAlreadyLinked = steam.ErrAlreadyLinked
)

// SteamStore is steam.Store, under the name the app knows.
type SteamStore = steam.Store

// SteamAvatars is steam.Avatars, under the name the app knows.
type SteamAvatars = steam.Avatars

// SteamVerifier is steam.Verifier, under the name the app knows.
type SteamVerifier = steam.Verifier

// WithSteam lets players link their Steam account.
func (a *AuthService) WithSteam(store SteamStore, verifier SteamVerifier, returnTo, realm string) *AuthService {
	a.steam = steam.New(a.log, a.sessions, a.sessionProvider, store, verifier, steam.Config{ReturnTo: returnTo, Realm: realm})
	return a
}

// WithSteamAvatars shows the avatar of a linked Steam account.
func (a *AuthService) WithSteamAvatars(avatars SteamAvatars) *AuthService {
	if a.steam != nil {
		a.steam.WithAvatars(avatars)
	}

	return a
}

// SteamLink starts linking the logged-in player's Steam account (steam.Service.Link).
func (a *AuthService) SteamLink(ctx context.Context, accessToken, sessionID string) (string, error) {
	if a.steam == nil {
		return "", ErrSteamNotConfigured
	}

	return a.steam.Link(ctx, accessToken, sessionID)
}

// SteamCallback ends the link with Steam's answer (steam.Service.Callback).
func (a *AuthService) SteamCallback(ctx context.Context, accessToken, sessionID, state string, answer url.Values) (uint64, error) {
	if a.steam == nil {
		return 0, ErrSteamNotConfigured
	}

	return a.steam.Callback(ctx, accessToken, sessionID, state, answer)
}

// SteamUnlink removes the logged-in player's Steam account.
func (a *AuthService) SteamUnlink(ctx context.Context, accessToken, sessionID string) error {
	if a.steam == nil {
		return ErrSteamNotConfigured
	}

	return a.steam.Unlink(ctx, accessToken, sessionID)
}

// WithAvatar gives the user the avatar of their linked Steam account, for the sessions' checks.
func (a *AuthService) WithAvatar(ctx context.Context, user account.User) account.User {
	if a.steam == nil {
		return user
	}

	return a.steam.WithAvatar(ctx, user)
}
