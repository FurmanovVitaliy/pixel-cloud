package steam

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// stateProvider names the Steam links among the OAuth states.
const stateProvider = "steam"

// avatarWait caps how long a page waits for Steam's avatar; without it the page shows the OAuth
// one.
const avatarWait = 3 * time.Second

// Service links a player's Steam account through Steam's OpenID: Steam sends the browser back to
// returnTo, which the gateway serves, within realm (the site). A nil *Service is Steam switched
// off: its calls answer ErrNotConfigured and add no avatar.
type Service struct {
	log      *slog.Logger
	access   Access
	states   States
	store    Store
	verifier Verifier
	returnTo string
	realm    string
	// avatars is nil without a Web API key: the site shows no Steam avatar.
	avatars Avatars
}

// Config is where Steam sends the browser back.
type Config struct {
	ReturnTo string
	Realm    string
}

// New is the service; Steam sends the browser back to cfg.ReturnTo.
func New(log *slog.Logger, access Access, states States, store Store, verifier Verifier, cfg Config) *Service {
	return &Service{
		log:      log.With(slog.String("component", "steam")),
		access:   access,
		states:   states,
		store:    store,
		verifier: verifier,
		returnTo: cfg.ReturnTo,
		realm:    cfg.Realm,
	}
}

// WithAvatars shows the avatar of a linked Steam account.
func (s *Service) WithAvatars(avatars Avatars) *Service {
	s.avatars = avatars
	return s
}

func (s *Service) returnAddress(state string) string {
	return s.returnTo + "?" + url.Values{"state": {state}}.Encode()
}

// Link starts linking the logged-in player's Steam account: the address of Steam's sign-in page.
// The link is the player's for 5 minutes and once.
func (s *Service) Link(ctx context.Context, accessToken, sessionID string) (string, error) {
	if s == nil {
		return "", ErrNotConfigured
	}

	user, err := s.access.VerifyAccess(ctx, accessToken, sessionID)
	if err != nil {
		return "", err
	}

	state, err := account.NewState()
	if err != nil { //coverage:ignore crypto/rand does not fail
		return "", err
	}

	if err := s.states.SaveOAuthSession(ctx, 0, stateProvider, strconv.FormatInt(user.ID, 10), state); err != nil {
		return "", fmt.Errorf("steam.Link: %w", err)
	}

	return s.verifier.AuthURL(s.returnAddress(state), s.realm), nil
}

// Callback ends the link with the answer Steam sent the browser back with: the player who started
// it, logged in still, gets the Steam account Steam confirms.
func (s *Service) Callback(ctx context.Context, accessToken, sessionID, state string, answer url.Values) (uint64, error) {
	if s == nil {
		return 0, ErrNotConfigured
	}

	user, err := s.access.VerifyAccess(ctx, accessToken, sessionID)
	if err != nil {
		return 0, err
	}

	// GetOAuthSession takes the state: a second answer with it is refused.
	link, err := s.states.GetOAuthSession(ctx, stateProvider, state)
	if err != nil || link.Session != strconv.FormatInt(user.ID, 10) {
		return 0, ErrLinkExpired
	}

	steamID, err := s.verifier.Verify(ctx, answer, s.returnAddress(state))
	if err != nil {
		s.log.WarnContext(ctx, "Steam did not confirm a link", slog.Int64("user_id", user.ID), slog.Any("error", err))
		return 0, ErrNotConfirmed
	}

	if err := s.store.SetSteamID(ctx, user.ID, steamID); err != nil {
		if errors.Is(err, account.ErrSteamAlreadyLinked) {
			return 0, ErrAlreadyLinked
		}

		return 0, fmt.Errorf("steam.Callback: %w", err)
	}

	s.log.InfoContext(ctx, "Steam account linked", slog.Int64("user_id", user.ID))

	return steamID, nil
}

// Unlink removes the logged-in player's Steam account.
func (s *Service) Unlink(ctx context.Context, accessToken, sessionID string) error {
	if s == nil {
		return ErrNotConfigured
	}

	user, err := s.access.VerifyAccess(ctx, accessToken, sessionID)
	if err != nil {
		return err
	}

	return s.store.SetSteamID(ctx, user.ID, 0)
}

// WithAvatar gives the user the avatar of their linked Steam account, asked for as the site shows
// them, the way the hub asks for their games. Steam's silence leaves the OAuth one.
func (s *Service) WithAvatar(ctx context.Context, user account.User) account.User {
	if s == nil || s.avatars == nil || user.SteamID == 0 {
		return user
	}

	askCtx, cancel := context.WithTimeout(ctx, avatarWait)
	defer cancel()

	avatar, err := s.avatars.Avatar(askCtx, user.SteamID)
	if err != nil {
		s.log.WarnContext(ctx, "Steam did not give the avatar", slog.Int64("user_id", user.ID), slog.Any("error", err))
	}

	user.SteamAvatar = avatar

	return user
}
