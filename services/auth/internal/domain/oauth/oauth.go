package oauth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/markbates/goth"
)

// Begin returns the provider's authorization URL to start an OAuth login.
func (s *Service) Begin(ctx context.Context, providerName string, appID int32) (authURL string, err error) {
	const op = "oauth.Begin"

	log := s.log.With(
		slog.String("op", op),
		slog.String("provider", providerName),
	)

	provider, err := goth.GetProvider(strings.ToLower(providerName))
	if err != nil {
		return "", ErrProviderNotSupported
	}

	state, err := account.NewState()
	if err != nil { //coverage:ignore crypto/rand does not fail
		return "", fmt.Errorf("%s: %w", op, err)
	}

	session, err := provider.BeginAuth(state)
	if err != nil {
		log.ErrorContext(ctx, "failed to begin auth", slog.Any("error", err))
		return "", fmt.Errorf("%s: %w", op, err)
	}

	sessionString := session.Marshal()

	err = s.states.SaveOAuthSession(ctx, appID, providerName, sessionString, state)
	if err != nil {
		log.ErrorContext(ctx, "failed to save oauth session", slog.Any("error", err))
		return "", fmt.Errorf("%s: %w", op, err)
	}

	authURL, err = session.GetAuthURL()
	if err != nil {
		log.ErrorContext(ctx, "failed to get auth url", slog.Any("error", err))
		return "", fmt.Errorf("%s: %w", op, err)
	}

	return authURL, nil
}

// Callback completes an OAuth login with the provider's code and state.
func (s *Service) Callback(ctx context.Context, providerName, code, state, userIP, userAgent string) (user account.User, resp account.LoginResponse, err error) {
	const op = "oauth.Callback"

	log := s.log.With(
		slog.String("op", op),
		slog.String("provider", providerName),
	)

	user, appID, err := s.complete(ctx, providerName, code, state)
	if err != nil {
		return account.User{}, account.LoginResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	existingUser, err := s.accountOf(ctx, user.Email, user.Username, user.Avatar, providerName)
	if err != nil {
		return account.User{}, account.LoginResponse{}, err
	}

	if existingUser.IsBlocked {
		return account.User{}, account.LoginResponse{}, account.ErrUserBlocked
	}

	resp, err = s.sessions.Open(ctx, existingUser, appID, userIP, userAgent)
	if err != nil {
		log.ErrorContext(ctx, "failed to create tokens and session", slog.Any("error", err))
		return account.User{}, account.LoginResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	return s.withAvatar(ctx, existingUser), resp, nil
}

func (s *Service) complete(ctx context.Context, providerName, code, state string) (account.User, int32, error) {
	const op = "oauth.complete"

	log := s.log.With(
		slog.String("op", op),
		slog.String("provider", providerName),
	)

	oauthSession, err := s.states.GetOAuthSession(ctx, providerName, state)
	if errors.Is(err, account.ErrSessionNotFound) {
		// Unknown, expired or answered already: the login has to start again.
		return account.User{}, 0, account.ErrInvalidToken
	}

	if err != nil {
		log.ErrorContext(ctx, "failed to get session", slog.Any("error", err))
		return account.User{}, 0, fmt.Errorf("%s: %w", op, err)
	}

	provider, err := goth.GetProvider(providerName)
	if err != nil {
		log.ErrorContext(ctx, "failed to get provider", slog.Any("error", err))
		return account.User{}, 0, fmt.Errorf("%s: %w", op, err)
	}

	session, err := provider.UnmarshalSession(oauthSession.Session)
	if err != nil {
		log.ErrorContext(ctx, "failed to unmarshal session", slog.Any("error", err))
		return account.User{}, 0, fmt.Errorf("%s: %w", op, err)
	}

	_, err = session.Authorize(provider, url.Values{"code": {code}, "state": {state}})
	if err != nil {
		log.ErrorContext(ctx, "failed to authorize", slog.Any("error", err))
		return account.User{}, 0, fmt.Errorf("%s: %w", op, err)
	}

	userInfo, err := provider.FetchUser(session)
	if err != nil {
		log.ErrorContext(ctx, "failed to fetch user", slog.Any("error", err))
		return account.User{}, 0, fmt.Errorf("%s: %w", op, err)
	}

	email := userInfo.Email
	if email == "" {
		log.WarnContext(ctx, "OAuth provider did not return an email")

		email = fmt.Sprintf("%s_%s@oauth.mock", providerName, userInfo.UserID)
	}

	username := generateUsername(userInfo)

	return account.User{
		Email:    email,
		Username: username,
		Provider: providerName,
		Avatar:   userInfo.AvatarURL,
	}, oauthSession.AppID, nil
}

func (s *Service) accountOf(ctx context.Context, email, username, avatar, provider string) (account.User, error) {
	const op = "oauth.accountOf"

	log := s.log.With(
		slog.String("op", op),
	)

	existingUser, err := s.users.UserByEmail(ctx, email)
	if err != nil && !errors.Is(err, account.ErrUserNotFound) {
		log.ErrorContext(ctx, "failed to get the user", slog.Any("error", err))
		return account.User{}, fmt.Errorf("%s: %w", op, err)
	}

	if err == nil {
		if existingUser.Provider == account.ProviderLocal {
			return account.User{}, ErrLocalAccountExists
		}

		return existingUser, nil
	}

	if !s.createsUsers {
		// A closed circle: an OAuth login cannot bypass the invites.
		return account.User{}, ErrRegistrationClosed
	}

	if err := s.users.Register(ctx, account.NormalizeEmail(email), username, "", avatar, provider); err != nil {
		return account.User{}, err
	}

	return s.users.UserByEmail(ctx, email)
}
