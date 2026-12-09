package sessions

import (
	"context"
	"errors"
	"fmt"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions/token"
)

// VerifyAccess tells who the caller of a browser request is: the access token must be valid for
// its app, its user not blocked, and the server session from the same browser active and owned by
// that user. A revoked, unknown or foreign session is ErrSessionRevoked. With ConfirmedOnly, an
// account whose email is not confirmed is ErrEmailNotVerified: it may only confirm it.
func (s *Service) VerifyAccess(ctx context.Context, accessToken, sessionID string) (account.User, error) {
	user, err := s.Me(ctx, accessToken, sessionID)
	if err != nil {
		return account.User{}, err
	}

	if s.confirmedOnly && !user.EmailConfirmed() {
		return account.User{}, ErrEmailNotVerified
	}

	return user, nil
}

// Me is VerifyAccess that lets an account with its email unconfirmed through: the site asks it for
// the code.
func (s *Service) Me(ctx context.Context, accessToken, sessionID string) (account.User, error) {
	const op = "sessions.Me"

	claims, err := s.verifiedAccessClaims(ctx, accessToken)
	if err != nil {
		return account.User{}, err
	}

	if sessionErr := s.checkLoginSession(ctx, sessionID, claims); sessionErr != nil {
		return account.User{}, sessionErr
	}

	user, err := s.users.UserByID(ctx, claims.UID)
	if errors.Is(err, account.ErrUserNotFound) {
		return account.User{}, account.ErrInvalidToken
	}

	if err != nil {
		return account.User{}, fmt.Errorf("%s: %w", op, err)
	}

	if user.IsBlocked {
		return account.User{}, account.ErrUserBlocked
	}

	return s.withAvatar(ctx, user), nil
}

// Admin is the user of the access token if it is an ADMIN now: the session of the token is live
// and the user is not blocked (VerifyAccess), and the role is read from the database, not from
// the token, so a revoked, blocked or demoted admin loses the right at once rather than when the
// token expires.
func (s *Service) Admin(ctx context.Context, appID int32, accessToken string) (account.User, error) {
	unverified, err := token.ExtractUnverifiedAccessTokenClaims(accessToken)
	if err != nil || unverified.AID != appID {
		return account.User{}, account.ErrInvalidToken
	}

	user, err := s.VerifyAccess(ctx, accessToken, unverified.SID)
	if err != nil {
		return account.User{}, err
	}

	if user.Role != account.RoleAdmin {
		return account.User{}, ErrNotAdmin
	}

	return user, nil
}

// SessionAlive reports whether the user's login session still holds: it exists, is not revoked,
// and the user is not blocked. The hub asks it while the user plays. A missing user or session is
// not alive; only a failure to read is an error.
func (s *Service) SessionAlive(ctx context.Context, userID int64, sessionID string) (bool, error) {
	session, err := s.store.GetBySessionID(ctx, sessionID)
	if errors.Is(err, account.ErrSessionNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	if session.Status != 0 || session.UserID != userID {
		return false, nil
	}

	user, err := s.users.UserByID(ctx, userID)
	if errors.Is(err, account.ErrUserNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return !user.IsBlocked, nil
}

// verifiedAccessClaims are the claims of the access token, verified with the secret of its app.
func (s *Service) verifiedAccessClaims(ctx context.Context, accessToken string) (*token.UserClaims, error) {
	unverified, err := token.ExtractUnverifiedAccessTokenClaims(accessToken)
	if err != nil {
		return nil, account.ErrInvalidToken
	}

	app, err := s.App(ctx, unverified.AID)
	if errors.Is(err, ErrAppNotFound) {
		return nil, account.ErrInvalidToken
	}

	if err != nil {
		return nil, fmt.Errorf("sessions.verifiedAccessClaims: %w", err)
	}

	claims, err := token.VerifyAccessToken(accessToken, app.Secret)
	if err != nil {
		return nil, account.ErrInvalidToken
	}

	return claims, nil
}

// checkLoginSession tells whether the login session is live and the token's own.
func (s *Service) checkLoginSession(ctx context.Context, sessionID string, claims *token.UserClaims) error {
	session, err := s.store.GetBySessionID(ctx, sessionID)
	if errors.Is(err, account.ErrSessionNotFound) {
		return ErrSessionRevoked
	}

	if err != nil {
		return fmt.Errorf("sessions.checkLoginSession: %w", err)
	}

	// The token must belong to this very session of this app: a token of a revoked session does
	// not pass with another live session of the same user.
	if session.Status != 0 || session.UserID != claims.UID || session.AppID != claims.AID || claims.SID != sessionID {
		return ErrSessionRevoked
	}

	return nil
}
