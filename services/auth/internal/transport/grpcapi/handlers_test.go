package grpcapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/accounts"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/oauth"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/steam"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/tvlogin"
)

// feats is every feature at once: each call answers err, or its canned value without one.
type feats struct{ err error }

var (
	theUser = account.User{ID: 7, Email: "alice@example.com", Username: "alice", Provider: account.ProviderLocal, EmailVerified: true, SteamID: 76561198000000001}
	tokens  = account.LoginResponse{SessionID: "s", AccessToken: "a", RefreshToken: "r", ClientAdress: "https://site.example"}
)

func (f feats) Register(context.Context, string, string, string, string) error { return f.err }
func (f feats) InviteRequired() bool                                           { return true }
func (f feats) Login(context.Context, string, string, int32, string, string) (account.User, account.LoginResponse, error) {
	return theUser, tokens, f.err
}

func (f feats) ChangePassword(context.Context, string, string, string, string) error { return f.err }

func (f feats) RecoveryAccount(context.Context, string) (int64, error) { return 7, f.err }

func (f feats) ResetPasswordByRecovery(context.Context, int64, string) error { return f.err }

func (f feats) CheckPassword(context.Context, int64, string) (bool, error) { return true, f.err }

func (f feats) Logout(context.Context, string) error { return f.err }

func (f feats) Refresh(context.Context, string, string) (account.RefreshTokenResponse, error) {
	return account.RefreshTokenResponse{AccessToken: "a", RefreshToken: "r"}, f.err
}

func (f feats) List(context.Context, string, int32) ([]account.SessionResponce, error) {
	return []account.SessionResponce{{SessionID: "s", Country: "DE"}}, f.err
}
func (f feats) Revoke(context.Context, string, int32, string) error   { return f.err }
func (f feats) RevokeApp(context.Context, string, int32, int32) error { return f.err }
func (f feats) RevokeAll(context.Context, string, int32) error        { return f.err }
func (f feats) VerifyAccess(context.Context, string, string) (account.User, error) {
	return theUser, f.err
}
func (f feats) Me(context.Context, string, string) (account.User, error) { return theUser, f.err }
func (f feats) SessionAlive(context.Context, int64, string) (bool, error) {
	return true, f.err
}
func (f feats) SendVerification(context.Context, string, string) error            { return f.err }
func (f feats) VerifyEmail(context.Context, string, string, string) error         { return f.err }
func (f feats) RequestPasswordReset(context.Context, string) error                { return f.err }
func (f feats) ResetPasswordByCode(context.Context, string, string, string) error { return f.err }
func (f feats) Notify(context.Context, int64, string, string) error               { return f.err }
func (f feats) Begin(context.Context, string, int32) (string, error) {
	return "https://github.example", f.err
}

func (f feats) Callback(context.Context, string, string, string, string, string) (account.User, account.LoginResponse, error) {
	return theUser, tokens, f.err
}

func (f feats) Link(context.Context, string, string) (string, error) {
	return "https://steam.example", f.err
}
func (f feats) Unlink(context.Context, string, string) error { return f.err }
func (f feats) Create(context.Context, int32, string) (int64, string, time.Time, error) {
	return 1, "code", time.Unix(1, 0), f.err
}

func (f feats) Start(context.Context, int32, string, string) (string, string, time.Time, error) {
	return "ABCDEFGH", "device-code", time.Unix(1, 0), f.err
}

func (f feats) Get(context.Context, string) (string, string, string, error) {
	return "ABCDEFGH", "key", "pending", f.err
}

func (f feats) Claim(context.Context, string, string, string) (string, string, error) {
	return "tv", "key", f.err
}
func (f feats) Finish(context.Context, string, string, string, string) error { return f.err }
func (f feats) Poll(context.Context, string) (tvlogin.PollResult, error) {
	return tvlogin.PollResult{Status: "approved", AccessToken: "a", SessionID: "tv"}, f.err
}
func (f feats) Block(context.Context, int32, string, string) error { return f.err }

// steamFeat is feats as Steam: its Callback is Steam's, not OAuth's.
type steamFeat struct{ feats }

func (s steamFeat) Callback(context.Context, string, string, string, url.Values) (uint64, error) {
	return 76561198000000001, s.err
}

// invitesFeat is feats as the invites: its Revoke and List are the invites'.
type invitesFeat struct{ feats }

func (i invitesFeat) Revoke(context.Context, int32, string, int64) error { return i.err }
func (i invitesFeat) List(context.Context, int32, string) ([]invites.Invite, error) {
	return []invites.Invite{{ID: 1}}, i.err
}

func api(err error) *authAPI {
	f := feats{err: err}

	return &authAPI{deps: Deps{
		Accounts: f, Sessions: f, Mailing: f, Invites: invitesFeat{f}, OAuth: f, Steam: steamFeat{f}, TV: f, Admin: f,
	}}
}

const sessionUUID = "0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c"

// loggedIn is a gateway call with the login cookies.
func loggedIn() context.Context {
	return gatewayContext("access_token=a; session_id=" + sessionUUID + "; refresh_token=r")
}

var errDB = errors.New("db is gone")

// mapping calls a handler with each error of the feature and checks the code the client gets; nil
// is the call that succeeds.
func mapping(t *testing.T, name string, call func(a *authAPI) error, want map[error]codes.Code) {
	t.Helper()

	want[nil] = codes.OK
	want[errDB] = codes.Internal
	want[sessions.ErrAppNotFound] = codes.InvalidArgument

	for err, code := range want {
		in := err
		if err != nil {
			in = fmt.Errorf("feature: %w", err)
		}

		assert.Equal(t, code, status.Code(call(api(in))), "%s: %v", name, err)
	}
}

func TestHandlers_MapTheFeaturesErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	session := map[error]codes.Code{
		account.ErrInvalidToken:    codes.Unauthenticated,
		sessions.ErrSessionRevoked: codes.Unauthenticated,
		account.ErrUserBlocked:     codes.PermissionDenied,
	}
	adminErrs := map[error]codes.Code{
		account.ErrInvalidToken:    codes.Unauthenticated,
		sessions.ErrSessionRevoked: codes.Unauthenticated,
		account.ErrUserBlocked:     codes.PermissionDenied,
		sessions.ErrNotAdmin:       codes.PermissionDenied,
	}
	copyOf := func(m, more map[error]codes.Code) map[error]codes.Code {
		out := maps.Clone(m)
		maps.Copy(out, more)

		return out
	}

	mapping(t, "RegisterUser", func(a *authAPI) error {
		_, err := a.RegisterUser(ctx, &sso.RegisterRequest{Email: "a@example.com", Username: "alice", Password: "password1", InviteCode: "code"})
		return err
	}, map[error]codes.Code{
		invites.ErrInvalidInvite:          codes.InvalidArgument,
		accounts.ErrEmailAlreadyExists:    codes.AlreadyExists,
		accounts.ErrUsernameAlreadyExists: codes.AlreadyExists,
	})
	mapping(t, "Login", func(a *authAPI) error {
		_, err := a.Login(ctx, &sso.LoginRequest{Email: "a@example.com", Password: "password1", AppId: 1})
		return err
	}, map[error]codes.Code{
		account.ErrInvalidCredentials: codes.Unauthenticated,
		account.ErrUserBlocked:        codes.PermissionDenied,
		account.ErrUnknownUser:        codes.Unauthenticated,
	})
	mapping(t, "Logout", func(a *authAPI) error {
		_, err := a.Logout(loggedIn(), &sso.LogoutRequest{})
		return err
	}, map[error]codes.Code{})
	mapping(t, "RefreshToken", func(a *authAPI) error {
		_, err := a.RefreshToken(loggedIn(), &sso.RefreshTokenRequest{})
		return err
	}, map[error]codes.Code{
		account.ErrInvalidToken:    codes.Unauthenticated,
		account.ErrUnknownUser:     codes.Unauthenticated,
		sessions.ErrSessionRevoked: codes.Unauthenticated,
		account.ErrUnknownSession:  codes.Unauthenticated,
		account.ErrUserBlocked:     codes.PermissionDenied,
	})
	mapping(t, "OAuth", func(a *authAPI) error {
		_, err := a.OAuth(ctx, &sso.OAuthRequest{Provider: sso.OAuthProvider_GITHUB, AppId: 1})
		return err
	}, map[error]codes.Code{oauth.ErrProviderNotSupported: codes.FailedPrecondition})
	mapping(t, "GithubCallback", func(a *authAPI) error {
		_, err := a.GithubCallback(ctx, &sso.OAuthCallbackRequest{Code: "c", State: "s"})
		return err
	}, map[error]codes.Code{
		oauth.ErrLocalAccountExists: codes.AlreadyExists,
		oauth.ErrRegistrationClosed: codes.PermissionDenied,
		account.ErrUserBlocked:      codes.PermissionDenied,
		account.ErrInvalidToken:     codes.Unauthenticated,
	})
	mapping(t, "ActiveSessions", func(a *authAPI) error {
		_, err := a.ActiveSessions(loggedIn(), &sso.ActiveSessionsRequest{AppId: 1})
		return err
	}, map[error]codes.Code{account.ErrInvalidToken: codes.Unauthenticated})
	mapping(t, "RevokeSession", func(a *authAPI) error {
		_, err := a.RevokeSession(loggedIn(), &sso.RevokeSessionRequest{AppId: 1, SessionId: sessionUUID})
		return err
	}, map[error]codes.Code{account.ErrInvalidToken: codes.Unauthenticated, account.ErrUnknownSession: codes.NotFound})
	mapping(t, "RevokeAppSessions", func(a *authAPI) error {
		_, err := a.RevokeAppSessions(loggedIn(), &sso.RevokeAppSessionsRequest{AppId: 1, TargetAppId: 1})
		return err
	}, map[error]codes.Code{account.ErrInvalidToken: codes.Unauthenticated})
	mapping(t, "RevokeAllSessions", func(a *authAPI) error {
		_, err := a.RevokeAllSessions(loggedIn(), &sso.RevokeAllSessionsRequest{AppId: 1})
		return err
	}, map[error]codes.Code{account.ErrInvalidToken: codes.Unauthenticated})
	mapping(t, "BlockUser", func(a *authAPI) error {
		_, err := a.BlockUser(loggedIn(), &sso.BlockUserRequest{AppId: 1, Email: "bob@example.com"})
		return err
	}, copyOf(adminErrs, map[error]codes.Code{account.ErrUnknownUser: codes.NotFound, admin.ErrBlockFailed: codes.Internal}))
	mapping(t, "SessionAlive", func(a *authAPI) error {
		_, err := a.SessionAlive(ctx, &sso.SessionAliveRequest{UserId: 7, SessionId: sessionUUID})
		return err
	}, map[error]codes.Code{})
	mapping(t, "SteamLink", func(a *authAPI) error {
		_, err := a.SteamLink(loggedIn(), &sso.SteamLinkRequest{})
		return err
	}, copyOf(session, map[error]codes.Code{
		steam.ErrNotConfigured: codes.FailedPrecondition,
		steam.ErrLinkExpired:   codes.FailedPrecondition,
		steam.ErrNotConfirmed:  codes.PermissionDenied,
		steam.ErrAlreadyLinked: codes.AlreadyExists,
	}))
	mapping(t, "SteamCallback", func(a *authAPI) error {
		_, err := a.SteamCallback(ctx, &sso.SteamCallbackRequest{
			AccessToken: "a", SessionId: sessionUUID, State: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			Answer: map[string]string{"openid.mode": "id_res"},
		})

		return err
	}, copyOf(session, map[error]codes.Code{steam.ErrLinkExpired: codes.FailedPrecondition}))
	mapping(t, "SteamUnlink", func(a *authAPI) error {
		_, err := a.SteamUnlink(loggedIn(), &sso.SteamUnlinkRequest{})
		return err
	}, copyOf(session, map[error]codes.Code{steam.ErrNotConfigured: codes.FailedPrecondition}))
	mapping(t, "CreateInvite", func(a *authAPI) error {
		_, err := a.CreateInvite(loggedIn(), &sso.CreateInviteRequest{AppId: 1})
		return err
	}, adminErrs)
	mapping(t, "RevokeInvite", func(a *authAPI) error {
		_, err := a.RevokeInvite(loggedIn(), &sso.RevokeInviteRequest{AppId: 1, Id: 1})
		return err
	}, copyOf(adminErrs, map[error]codes.Code{invites.ErrInvalidInvite: codes.FailedPrecondition}))
	mapping(t, "Invites", func(a *authAPI) error {
		_, err := a.Invites(loggedIn(), &sso.InvitesRequest{AppId: 1})
		return err
	}, adminErrs)
	mapping(t, "ChangePassword", func(a *authAPI) error {
		_, err := a.ChangePassword(loggedIn(), &sso.ChangePasswordRequest{OldPassword: "password1", NewPassword: "password2"})
		return err
	}, copyOf(session, map[error]codes.Code{account.ErrInvalidCredentials: codes.Unauthenticated}))
	mapping(t, "RecoveryAccount", func(a *authAPI) error {
		_, err := a.RecoveryAccount(ctx, &sso.RecoveryAccountRequest{Email: "a@example.com"})
		return err
	}, map[error]codes.Code{})
	mapping(t, "ResetPasswordByRecovery", func(a *authAPI) error {
		_, err := a.ResetPasswordByRecovery(ctx, &sso.ResetPasswordByRecoveryRequest{UserId: 7, NewPassword: "password2"})
		return err
	}, copyOf(session, nil))
	mapping(t, "VerifyEmail", func(a *authAPI) error {
		_, err := a.VerifyEmail(loggedIn(), &sso.VerifyEmailRequest{Code: "123456"})
		return err
	}, copyOf(session, map[error]codes.Code{mailing.ErrBadCode: codes.InvalidArgument, mailing.ErrTooSoon: codes.ResourceExhausted}))
	mapping(t, "ResendVerification", func(a *authAPI) error {
		_, err := a.ResendVerification(loggedIn(), &sso.ResendVerificationRequest{})
		return err
	}, copyOf(session, map[error]codes.Code{mailing.ErrTooSoon: codes.ResourceExhausted}))
	mapping(t, "RequestPasswordReset", func(a *authAPI) error {
		_, err := a.RequestPasswordReset(ctx, &sso.RequestPasswordResetRequest{Email: "a@example.com"})
		return err
	}, map[error]codes.Code{})
	mapping(t, "ResetPasswordByCode", func(a *authAPI) error {
		_, err := a.ResetPasswordByCode(ctx, &sso.ResetPasswordByCodeRequest{Email: "a@example.com", Code: "12345678", NewPassword: "password2"})
		return err
	}, map[error]codes.Code{mailing.ErrBadCode: codes.InvalidArgument, account.ErrUserBlocked: codes.PermissionDenied})
	mapping(t, "CheckPassword", func(a *authAPI) error {
		_, err := a.CheckPassword(ctx, &sso.CheckPasswordRequest{UserId: 7, Password: "password1"})
		return err
	}, map[error]codes.Code{})
	mapping(t, "NotifyAccount", func(a *authAPI) error {
		_, err := a.NotifyAccount(ctx, &sso.NotifyAccountRequest{UserId: 7, Event: mailing.EventDeviceAdded, DeviceName: "Firefox"})
		return err
	}, map[error]codes.Code{})

	tv := copyOf(session, map[error]codes.Code{
		tvlogin.ErrNotFound: codes.NotFound,
		tvlogin.ErrClaimed:  codes.PermissionDenied,
		tvlogin.ErrKey:      codes.InvalidArgument,
	})
	mapping(t, "StartTvLogin", func(a *authAPI) error {
		_, err := a.StartTvLogin(ctx, &sso.StartTvLoginRequest{AppId: 1, PublicKey: "BAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="})
		return err
	}, copyOf(tv, nil))
	mapping(t, "GetTvLogin", func(a *authAPI) error {
		_, err := a.GetTvLogin(ctx, &sso.GetTvLoginRequest{Code: "ABCDEFGH"})
		return err
	}, copyOf(tv, nil))
	mapping(t, "ClaimTvLogin", func(a *authAPI) error {
		_, err := a.ClaimTvLogin(loggedIn(), &sso.ClaimTvLoginRequest{Code: "ABCDEFGH"})
		return err
	}, copyOf(tv, nil))
	mapping(t, "FinishTvLogin", func(a *authAPI) error {
		_, err := a.FinishTvLogin(loggedIn(), &sso.FinishTvLoginRequest{Code: "ABCDEFGH", DeviceId: "device"})
		return err
	}, copyOf(tv, nil))
	mapping(t, "PollTvLogin", func(a *authAPI) error {
		_, err := a.PollTvLogin(ctx, &sso.PollTvLoginRequest{DeviceCode: "device-code-0123456789"})
		return err
	}, copyOf(tv, nil))
}

// What the answers carry, past the codes.
func TestHandlers_Answers(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	a := api(nil)

	reg, err := a.RegisterUser(ctx, &sso.RegisterRequest{Email: "a@example.com", Username: "alice", Password: "password1", InviteCode: "code"})
	require.NoError(t, err)
	assert.True(t, reg.GetSuccess())

	gh, err := a.GithubCallback(ctx, &sso.OAuthCallbackRequest{Code: "c", State: "s"})
	require.NoError(t, err)
	assert.Equal(t, "https://site.example", gh.GetClientAddress())

	sess, err := a.ActiveSessions(loggedIn(), &sso.ActiveSessionsRequest{AppId: 1})
	require.NoError(t, err)
	assert.Equal(t, "DE", sess.GetSessions()[0].GetCountry())

	refreshed, err := a.RefreshToken(loggedIn(), &sso.RefreshTokenRequest{})
	require.NoError(t, err)
	assert.Equal(t, "r", refreshed.GetRefreshToken())

	link, err := a.SteamLink(loggedIn(), &sso.SteamLinkRequest{})
	require.NoError(t, err)
	assert.Equal(t, "https://steam.example", link.GetAuthUrl())

	list, err := a.Invites(loggedIn(), &sso.InvitesRequest{AppId: 1})
	require.NoError(t, err)
	assert.Len(t, list.GetInvites(), 1)

	me, err := a.CurrentUser(loggedIn(), &sso.CurrentUserRequest{})
	require.NoError(t, err)
	assert.Equal(t, "76561198000000001", me.GetUser().GetSteamId())

	poll, err := a.PollTvLogin(ctx, &sso.PollTvLoginRequest{DeviceCode: "device-code-0123456789"})
	require.NoError(t, err)
	assert.Equal(t, "tv", poll.GetSessionId())

	pending := &authAPI{deps: Deps{TV: pendingTV{}}}
	poll, err = pending.PollTvLogin(ctx, &sso.PollTvLoginRequest{DeviceCode: "device-code-0123456789"})
	require.NoError(t, err)
	assert.Empty(t, poll.GetAccessToken())
	assert.Empty(t, steamIDString(0))
}

type pendingTV struct{ feats }

func (pendingTV) Poll(context.Context, string) (tvlogin.PollResult, error) {
	return tvlogin.PollResult{Status: "pending"}, nil
}

// A request that does not validate is refused before the feature.
func TestHandlers_RefuseAnInvalidRequest(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	a := &authAPI{}

	for name, call := range map[string]func() error{
		"RegisterUser":    func() error { _, err := a.RegisterUser(ctx, &sso.RegisterRequest{}); return err },
		"Login":           func() error { _, err := a.Login(ctx, &sso.LoginRequest{}); return err },
		"OAuth":           func() error { _, err := a.OAuth(ctx, &sso.OAuthRequest{}); return err },
		"GithubCallback":  func() error { _, err := a.GithubCallback(ctx, &sso.OAuthCallbackRequest{}); return err },
		"SessionAlive":    func() error { _, err := a.SessionAlive(ctx, &sso.SessionAliveRequest{}); return err },
		"VerifyAccess":    func() error { _, err := a.VerifyAccess(ctx, &sso.VerifyAccessRequest{}); return err },
		"RecoveryAccount": func() error { _, err := a.RecoveryAccount(ctx, &sso.RecoveryAccountRequest{}); return err },
		"ResetPasswordByRecovery": func() error {
			_, err := a.ResetPasswordByRecovery(ctx, &sso.ResetPasswordByRecoveryRequest{})
			return err
		},
		"RequestPasswordReset": func() error { _, err := a.RequestPasswordReset(ctx, &sso.RequestPasswordResetRequest{}); return err },
		"ResetPasswordByCode":  func() error { _, err := a.ResetPasswordByCode(ctx, &sso.ResetPasswordByCodeRequest{}); return err },
		"CheckPassword":        func() error { _, err := a.CheckPassword(ctx, &sso.CheckPasswordRequest{}); return err },
		"NotifyAccount":        func() error { _, err := a.NotifyAccount(ctx, &sso.NotifyAccountRequest{}); return err },
		"StartTvLogin":         func() error { _, err := a.StartTvLogin(ctx, &sso.StartTvLoginRequest{}); return err },
		"GetTvLogin":           func() error { _, err := a.GetTvLogin(ctx, &sso.GetTvLoginRequest{}); return err },
		"PollTvLogin":          func() error { _, err := a.PollTvLogin(ctx, &sso.PollTvLoginRequest{}); return err },
		"ChangePassword":       func() error { _, err := a.ChangePassword(loggedIn(), &sso.ChangePasswordRequest{}); return err },
		"VerifyEmail":          func() error { _, err := a.VerifyEmail(loggedIn(), &sso.VerifyEmailRequest{}); return err },
		"ClaimTvLogin":         func() error { _, err := a.ClaimTvLogin(loggedIn(), &sso.ClaimTvLoginRequest{}); return err },
		"FinishTvLogin":        func() error { _, err := a.FinishTvLogin(loggedIn(), &sso.FinishTvLoginRequest{}); return err },
		"SteamCallback":        func() error { _, err := a.SteamCallback(ctx, &sso.SteamCallbackRequest{}); return err },
	} {
		assert.Equal(t, codes.InvalidArgument, status.Code(call()), name)
	}
}

// Both services register on a server.
func TestRegister(t *testing.T) {
	t.Parallel()

	server := grpc.NewServer()
	New(Deps{}).Register(server)
	NewAdmin(nil).Register(server)

	assert.Contains(t, server.GetServiceInfo(), sso.Auth_ServiceDesc.ServiceName)
	assert.Len(t, server.GetServiceInfo(), 2)
}
