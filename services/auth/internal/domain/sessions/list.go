package sessions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions/token"
)

// Logout ends the session.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	if err := s.store.Revoke(ctx, sessionID); err != nil {
		return fmt.Errorf("sessions.Logout: %w", err)
	}

	return nil
}

// List lists the sessions of the access token's user.
func (s *Service) List(ctx context.Context, accessToken string, appID int32) ([]account.SessionResponce, error) {
	claims, err := s.claimsIn(ctx, accessToken, appID)
	if err != nil {
		return nil, err
	}

	sessions, err := s.store.GetByParam(ctx, account.SessionKey{UserID: claims.UID})
	if err != nil {
		return nil, fmt.Errorf("sessions.List: %w", err)
	}

	var res []account.SessionResponce

	for i := range sessions {
		one := &sessions[i]
		// Sessions written by older versions may lack updated_at.
		lastActivity := one.CreatedAt
		if one.UpdatedAt != nil {
			lastActivity = *one.UpdatedAt
		}

		res = append(res, account.SessionResponce{
			SessionID:    one.ID,
			Country:      one.Country,
			UserDevice:   cmp.Or(one.Device, unknownDevice),
			AppName:      one.AppName,
			Status:       one.Status,
			CreatedAt:    one.CreatedAt,
			LastActivity: lastActivity,
		})
	}

	return res, nil
}

// Revoke ends one session of the access token's user. Another user's session looks like a
// missing one.
func (s *Service) Revoke(ctx context.Context, accessToken string, appID int32, sessionID string) error {
	claims, err := s.claimsIn(ctx, accessToken, appID)
	if err != nil {
		return err
	}

	session, err := s.store.GetBySessionID(ctx, sessionID)
	if errors.Is(err, account.ErrSessionNotFound) || (err == nil && session.UserID != claims.UID) {
		return account.ErrUnknownSession
	}

	if err != nil {
		return fmt.Errorf("sessions.Revoke: %w", err)
	}

	if err := s.store.Revoke(ctx, sessionID); err != nil {
		return fmt.Errorf("sessions.Revoke: %w", err)
	}

	return nil
}

// RevokeApp ends the access token's user's sessions in the target app.
func (s *Service) RevokeApp(ctx context.Context, accessToken string, appID, targetAppID int32) error {
	claims, err := s.claimsIn(ctx, accessToken, appID)
	if err != nil {
		return err
	}

	return s.revokeAll(ctx, account.SessionKey{AppID: targetAppID, UserID: claims.UID}, "")
}

// RevokeAll ends every session of the access token's user.
func (s *Service) RevokeAll(ctx context.Context, accessToken string, appID int32) error {
	claims, err := s.claimsIn(ctx, accessToken, appID)
	if err != nil {
		return err
	}

	return s.revokeAll(ctx, account.SessionKey{UserID: claims.UID}, "")
}

// EndAll ends the user's sessions but keep: at a change of their password, or when they are
// blocked.
func (s *Service) EndAll(ctx context.Context, userID int64, keep string) error {
	return s.revokeAll(ctx, account.SessionKey{UserID: userID}, keep)
}

// revokeAll ends the sessions of the key but keep; a session that fails to end is logged and the
// others still end.
func (s *Service) revokeAll(ctx context.Context, key account.SessionKey, keep string) error {
	sessions, err := s.store.GetByParam(ctx, key)
	if err != nil {
		return fmt.Errorf("sessions.revokeAll: %w", err)
	}

	for i := range sessions {
		if sessions[i].ID == keep {
			continue
		}

		if err := s.store.Revoke(ctx, sessions[i].ID); err != nil {
			s.log.ErrorContext(ctx, "failed to end a session", slog.Any("error", err))
		}
	}

	return nil
}

// claimsIn are the claims of an access token verified with the secret of the app the caller
// names.
func (s *Service) claimsIn(ctx context.Context, accessToken string, appID int32) (*token.UserClaims, error) {
	app, err := s.App(ctx, appID)
	if err != nil {
		return nil, err
	}

	claims, err := token.VerifyAccessToken(accessToken, app.Secret)
	if err != nil {
		return nil, account.ErrInvalidToken
	}

	return claims, nil
}
