package sessions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions/token"
)

// refreshGrace is how long a refresh token just replaced still answers, with an access token
// and no new refresh token: two tabs exchanging the same token at once must not look like theft.
const refreshGrace = 30 * time.Second

// unknownDevice is what a session is named whose user agent names nothing.
const unknownDevice = "Unknown device"

// Refresh exchanges the refresh token for a new access token and a new refresh token. agent is the
// client's user agent: it names a session opened before its client named itself.
func (s *Service) Refresh(ctx context.Context, refreshToken, agent string) (account.RefreshTokenResponse, error) {
	const op = "sessions.Refresh"

	// Anyone can send any token: what does not parse or verify is the caller's, not ours, and is
	// not logged as an error.
	claims, err := token.ExtractUnverifiedRefreshTokenClaims(refreshToken)
	if err != nil {
		s.log.DebugContext(ctx, "a refresh token that does not parse", slog.Any("error", err))
		return account.RefreshTokenResponse{}, account.ErrInvalidToken
	}

	session, err := s.store.GetByID(ctx, account.SessionKey{SessionID: claims.SID, UserID: claims.UID, AppID: claims.AID})
	if err != nil {
		s.log.DebugContext(ctx, "no session for a refresh token", slog.Any("error", err))
		return account.RefreshTokenResponse{}, account.ErrUnknownSession
	}

	if session.Status != 0 {
		s.log.WarnContext(ctx, "session is not active")
		return account.RefreshTokenResponse{}, ErrSessionRevoked
	}

	claims, err = token.VerifyRefreshToken(refreshToken, session.RefreshSecret)
	if err != nil {
		s.log.WarnContext(ctx, "a refresh token that does not verify", slog.Any("error", err))
		return account.RefreshTokenResponse{}, account.ErrInvalidToken
	}

	app, err := s.App(ctx, claims.AID)
	if err != nil {
		return account.RefreshTokenResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	user, err := s.users.UserByID(ctx, claims.UID)
	if errors.Is(err, account.ErrUserNotFound) {
		return account.RefreshTokenResponse{}, account.ErrUnknownUser
	}

	if err != nil {
		return account.RefreshTokenResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	if user.IsBlocked {
		return account.RefreshTokenResponse{}, account.ErrUserBlocked
	}

	resp, err := s.rotate(ctx, session, refreshToken, claims)
	if err != nil {
		return account.RefreshTokenResponse{}, err
	}

	access, ac, err := token.CreateAccessToken(user.ID, app.ID, session.ID, user.Email, user.Role, s.accessTTL, app.Secret)
	if err != nil { //coverage:ignore signing with an HMAC key does not fail
		return account.RefreshTokenResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	// A refresh is the activity the session list shows; failing to record it does not fail the
	// refresh.
	if err := s.store.Touch(ctx, session.ID); err != nil {
		s.log.WarnContext(ctx, "failed to record session activity", slog.Any("error", err))
	}

	// A session opened before its client named itself stays "Unknown device". The refresh carries
	// the user agent, so the list can learn the name without a new login.
	s.learnDevice(ctx, session, agent)

	resp.AccessToken, resp.AccessTokenExpiresAt = access, ac.ExpiresAt.Time

	return resp, nil
}

// rotate replaces the refresh token exchanged by a new one that ends with the session. An old
// token exchanged again means someone else holds the session's tokens: the session ends.
func (s *Service) rotate(ctx context.Context, session account.Session, presented string, claims *token.RefreshTokenClaims) (account.RefreshTokenResponse, error) {
	const op = "sessions.rotate"

	expires := claims.ExpiresAt.Time

	next, nextClaims, err := token.CreateRefreshToken(claims.UID, claims.AID, session.ID, time.Until(expires), session.RefreshSecret)
	if err != nil { //coverage:ignore signing with an HMAC key does not fail
		return account.RefreshTokenResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	rotation, err := s.store.RotateRefresh(ctx, session, hashToken(presented), hashToken(next), time.Until(expires), refreshGrace)
	if err != nil {
		return account.RefreshTokenResponse{}, fmt.Errorf("%s: %w", op, err)
	}

	switch rotation {
	case account.RefreshRotated:
		return account.RefreshTokenResponse{RefreshToken: next, RefreshTokenExpiresAt: nextClaims.ExpiresAt.Time}, nil
	case account.RefreshGrace:
		return account.RefreshTokenResponse{}, nil
	default:
		s.log.WarnContext(ctx, "a refresh token was used again: the session ends", slog.Int64("user_id", claims.UID))

		if err := s.store.Revoke(ctx, session.ID); err != nil {
			return account.RefreshTokenResponse{}, fmt.Errorf("%s: %w", op, err)
		}

		return account.RefreshTokenResponse{}, ErrSessionRevoked
	}
}

// learnDevice names a session whose device was still unknown. A name already stored stays: a
// refresh must not relabel "Chrome on Linux" because this request looks different. Failing to
// write the name does not fail the refresh.
func (s *Service) learnDevice(ctx context.Context, session account.Session, agent string) {
	if session.Device != "" && session.Device != unknownDevice {
		return
	}

	name := deviceName(agent)
	if name == unknownDevice {
		return
	}

	if err := s.store.NameDevice(ctx, session.ID, name); err != nil {
		s.log.WarnContext(ctx, "failed to name the session device", slog.Any("error", err))
	}
}
