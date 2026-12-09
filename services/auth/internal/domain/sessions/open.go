package sessions

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions/token"
)

// Open opens a login session of the user in the app and issues its tokens. The session keeps the
// device the user agent names and the country of the address, not the address or the agent.
func (s *Service) Open(ctx context.Context, user account.User, appID int32, ip, userAgent string) (account.LoginResponse, error) {
	const op = "sessions.Open"

	app, err := s.App(ctx, appID)
	if err != nil {
		return account.LoginResponse{}, err
	}

	refreshSecret, err := newSecret(32)
	if err != nil { //coverage:ignore crypto/rand does not fail
		return account.LoginResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	sessionID, err := newID()
	if err != nil { //coverage:ignore crypto/rand does not fail
		return account.LoginResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	access, ac, err := token.CreateAccessToken(user.ID, app.ID, sessionID, user.Email, user.Role, s.accessTTL, app.Secret)
	if err != nil { //coverage:ignore signing with an HMAC key does not fail
		return account.LoginResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	refresh, rc, err := token.CreateRefreshToken(user.ID, app.ID, sessionID, s.refreshTTL, refreshSecret)
	if err != nil { //coverage:ignore signing with an HMAC key does not fail
		return account.LoginResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	key := account.SessionKey{AppID: app.ID, UserID: user.ID, SessionID: sessionID}

	err = s.store.Create(ctx, key, app.Name, deviceName(userAgent), s.country(ip), hashToken(refresh), refreshSecret, rc.ExpiresAt.Time)
	if err != nil {
		s.log.ErrorContext(ctx, "failed to create the session", slog.Any("error", err))
		return account.LoginResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	return account.LoginResponse{
		SessionID:             sessionID,
		AccessToken:           access,
		RefreshToken:          refresh,
		AccessTokenExpiresAt:  ac.ExpiresAt.Time,
		RefreshTokenExpiresAt: rc.ExpiresAt.Time,
		ClientAdress:          app.Address,
	}, nil
}
