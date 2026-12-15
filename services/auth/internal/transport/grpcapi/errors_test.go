package grpcapi

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/accounts"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInternalOr_UnknownAppIsInvalidArgument(t *testing.T) {
	t.Parallel()

	err := internalOr(fmt.Errorf("auth.Auth.Login: %w", sessions.ErrAppNotFound))

	assert.ErrorIs(t, err, ErrUnknownApp, "got %v", err)
}

func TestInternalOr_OtherErrorsAreInternal(t *testing.T) {
	t.Parallel()
	assert.ErrorIs(t, internalOr(errors.New("boom")), ErrInternal)
}

// fakeRevoker answers RevokeSession like the service does for a foreign or missing session.
type fakeRevoker struct {
	Sessions
}

func (fakeRevoker) Revoke(context.Context, string, int32, string) error {
	return fmt.Errorf("auth.Auth.RevokeSession: %w", account.ErrUnknownSession)
}

// A wrong or foreign session id must not look like the caller's own session having
// expired: a client would log the user out.
func TestRevokeSession_UnknownSessionIsNotFound(t *testing.T) {
	t.Parallel()

	api := &authAPI{deps: Deps{Sessions: fakeRevoker{}}}

	_, err := api.RevokeSession(context.Background(), &sso.RevokeSessionRequest{
		SessionId: "0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c", AccessToken: "token", AppId: 1,
	})

	assert.Equal(t, codes.NotFound, status.Code(err), "got %v", err)
}

type fakeVerifier struct {
	Sessions
	err error
}

func (f fakeVerifier) VerifyAccess(context.Context, string, string) (account.User, error) {
	if f.err != nil {
		return account.User{}, f.err
	}

	return account.User{ID: 7, Username: "alice", Role: 1}, nil
}

// Me answers CurrentUser like VerifyAccess, without the check of the email.
func (f fakeVerifier) Me(ctx context.Context, accessToken, sessionID string) (account.User, error) {
	return f.VerifyAccess(ctx, accessToken, sessionID)
}

func TestVerifyAccess_MapsServiceErrors(t *testing.T) {
	t.Parallel()

	req := &sso.VerifyAccessRequest{AccessToken: "t", SessionId: "0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c"}
	for err, want := range map[error]codes.Code{
		account.ErrInvalidToken:      codes.Unauthenticated,
		sessions.ErrSessionRevoked:   codes.Unauthenticated,
		account.ErrUserBlocked:       codes.PermissionDenied,
		sessions.ErrAppNotFound:      codes.InvalidArgument,
		sessions.ErrEmailNotVerified: codes.FailedPrecondition,
		errors.New("db is gone"):     codes.Internal,
	} {
		_, got := (&authAPI{deps: Deps{Sessions: fakeVerifier{err: fmt.Errorf("wrapped: %w", err)}}}).VerifyAccess(context.Background(), req)
		assert.Equal(t, want, status.Code(got), "for %v", err)
	}

	resp, err := (&authAPI{deps: Deps{Sessions: fakeVerifier{}}}).VerifyAccess(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, int64(7), resp.GetUserId())
	assert.Equal(t, "alice", resp.GetUsername())
	assert.Equal(t, sso.Role_ADMIN, resp.GetRole())
}

func gatewayContext(cookie string) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"grpcgateway-user-agent", "test",
		"grpcgateway-cookie", cookie,
	))
}

func TestCurrentUser_ReturnsTheUserOfTheCookies(t *testing.T) {
	t.Parallel()

	api := &authAPI{deps: Deps{Sessions: fakeVerifier{}}}

	resp, err := api.CurrentUser(gatewayContext("access_token=t; session_id=0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c"), &sso.CurrentUserRequest{})
	require.NoError(t, err)
	assert.Equal(t, "alice", resp.GetUser().GetUsername())
	assert.Equal(t, sso.Role_ADMIN, resp.GetUser().GetRole())
}

func TestCurrentUser_WithoutCookiesIsUnauthenticated(t *testing.T) {
	t.Parallel()

	api := &authAPI{deps: Deps{Sessions: fakeVerifier{}}}

	for _, cookie := range []string{"", "access_token=t", "session_id=0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c"} {
		_, err := api.CurrentUser(gatewayContext(cookie), &sso.CurrentUserRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "cookie %q", cookie)
	}
}

func TestCurrentUser_MapsServiceErrors(t *testing.T) {
	t.Parallel()

	for err, want := range map[error]codes.Code{
		account.ErrInvalidToken:    codes.Unauthenticated,
		sessions.ErrSessionRevoked: codes.Unauthenticated,
		account.ErrUserBlocked:     codes.PermissionDenied,
		errors.New("db is gone"):   codes.Internal,
	} {
		_, got := (&authAPI{deps: Deps{Sessions: fakeVerifier{err: fmt.Errorf("wrapped: %w", err)}}}).CurrentUser(gatewayContext("access_token=t; session_id=0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c"), &sso.CurrentUserRequest{})
		assert.Equal(t, want, status.Code(got), "for %v", err)
	}
}

func TestCurrentUser_RefusesDirectCalls(t *testing.T) {
	t.Parallel()

	_, err := (&authAPI{deps: Deps{Sessions: fakeVerifier{}}}).CurrentUser(context.Background(), &sso.CurrentUserRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

// fakeLogin logs in whoever it is given.
type fakeLogin struct {
	Accounts
	user account.User
}

func (f fakeLogin) Login(context.Context, string, string, int32, string, string) (account.User, account.LoginResponse, error) {
	return f.user, account.LoginResponse{SessionID: "s"}, nil
}

// The login answer carries email_verified as CurrentUser does: the site keeps it as who is logged
// in, and without it every confirmed player is sent to the code screen.
func TestLogin_SaysWhetherTheEmailIsConfirmed(t *testing.T) {
	t.Parallel()

	req := &sso.LoginRequest{Email: "alice@example.com", Password: "password1", AppId: 1}

	for user, want := range map[string]account.User{
		"confirmed": {Provider: "local", EmailVerified: true},
		"oauth":     {Provider: "github"},
	} {
		resp, err := (&authAPI{deps: Deps{Accounts: fakeLogin{user: want}}}).Login(context.Background(), req)
		require.NoError(t, err, user)
		assert.True(t, resp.GetUser().GetEmailVerified(), user)
	}

	resp, err := (&authAPI{deps: Deps{Accounts: fakeLogin{user: account.User{Provider: "local"}}}}).Login(context.Background(), req)
	require.NoError(t, err)
	assert.False(t, resp.GetUser().GetEmailVerified())
}

type fakeOAuth struct {
	OAuth
}

func (fakeOAuth) Callback(context.Context, string, string, string, string, string) (account.User, account.LoginResponse, error) {
	return account.User{}, account.LoginResponse{}, fmt.Errorf("auth.Auth.OAuthCallback: %w", account.ErrInvalidToken)
}

func TestGithubCallback_StaleStateIsUnauthenticated(t *testing.T) {
	t.Parallel()

	_, err := (&authAPI{deps: Deps{OAuth: fakeOAuth{}}}).GithubCallback(context.Background(), &sso.OAuthCallbackRequest{Code: "c", State: "s"})
	assert.Equal(t, codes.Unauthenticated, status.Code(err), "got %v", err)
}

type fakeLimited struct {
	Accounts
}

func (fakeLimited) Login(context.Context, string, string, int32, string, string) (account.User, account.LoginResponse, error) {
	return account.User{}, account.LoginResponse{}, fmt.Errorf("auth.Auth.Login: %w", &accounts.TooManyLoginsError{RetryAfter: 90 * time.Second})
}

// An email over the limit of failed logins is told when to try again.
func TestLogin_TooManyFailuresSaysWhenToRetry(t *testing.T) {
	t.Parallel()

	_, err := (&authAPI{deps: Deps{Accounts: fakeLimited{}}}).Login(context.Background(), &sso.LoginRequest{Email: "a@example.com", Password: "password1", AppId: 1})
	require.ErrorIs(t, err, ErrTooManyLogins)
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))

	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "90", appErr.Fields["retry_after"])
}

// openRegistration is accounts that take anyone, or only the invited.
type openRegistration struct {
	Accounts
	invite bool
}

func (o openRegistration) InviteRequired() bool { return o.invite }

// The sign-up form asks for an invite exactly when RegisterUser needs one.
func TestRegistration_FollowsTheAccountsService(t *testing.T) {
	t.Parallel()

	for _, invite := range []bool{true, false} {
		resp, err := (&authAPI{deps: Deps{Accounts: openRegistration{invite: invite}}}).Registration(context.Background(), &sso.RegistrationRequest{})

		require.NoError(t, err)
		assert.Equal(t, invite, resp.GetInviteRequired())
	}
}
