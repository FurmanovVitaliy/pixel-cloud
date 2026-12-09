package grpcapi

import (
	"context"
	"testing"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/stretchr/testify/assert"
)

// A browser without the login cookies is told it is not logged in, before its request is read:
// an empty or malformed body must not turn that into a validation error. The service is nil, so
// a handler that reached it would panic.
func TestCookieRoutes_RefuseAnAnonymousCallerBeforeTheBody(t *testing.T) {
	t.Parallel()

	api := &authAPI{}

	calls := map[string]func(ctx context.Context) error{
		"Logout": func(ctx context.Context) error {
			_, err := api.Logout(ctx, &sso.LogoutRequest{SessionId: "not-a-uuid"})
			return err
		},
		"RefreshToken": func(ctx context.Context) error {
			_, err := api.RefreshToken(ctx, &sso.RefreshTokenRequest{})
			return err
		},
		"ActiveSessions": func(ctx context.Context) error {
			_, err := api.ActiveSessions(ctx, &sso.ActiveSessionsRequest{})
			return err
		},
		"RevokeSession": func(ctx context.Context) error {
			_, err := api.RevokeSession(ctx, &sso.RevokeSessionRequest{})
			return err
		},
		"RevokeAppSessions": func(ctx context.Context) error {
			_, err := api.RevokeAppSessions(ctx, &sso.RevokeAppSessionsRequest{})
			return err
		},
		"RevokeAllSessions": func(ctx context.Context) error {
			_, err := api.RevokeAllSessions(ctx, &sso.RevokeAllSessionsRequest{})
			return err
		},
		"ChangePassword": func(ctx context.Context) error {
			_, err := api.ChangePassword(ctx, &sso.ChangePasswordRequest{})
			return err
		},
		"VerifyEmail": func(ctx context.Context) error {
			_, err := api.VerifyEmail(ctx, &sso.VerifyEmailRequest{})
			return err
		},
		"ClaimTvLogin": func(ctx context.Context) error {
			_, err := api.ClaimTvLogin(ctx, &sso.ClaimTvLoginRequest{})
			return err
		},
		"FinishTvLogin": func(ctx context.Context) error {
			_, err := api.FinishTvLogin(ctx, &sso.FinishTvLoginRequest{})
			return err
		},
		"BlockUser": func(ctx context.Context) error {
			_, err := api.BlockUser(ctx, &sso.BlockUserRequest{})
			return err
		},
		"CreateInvite": func(ctx context.Context) error {
			_, err := api.CreateInvite(ctx, &sso.CreateInviteRequest{})
			return err
		},
		"Invites": func(ctx context.Context) error {
			_, err := api.Invites(ctx, &sso.InvitesRequest{})
			return err
		},
		"RevokeInvite": func(ctx context.Context) error {
			_, err := api.RevokeInvite(ctx, &sso.RevokeInviteRequest{})
			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := call(gatewayContext(""))
			assert.Equal(t, codes.Unauthenticated, status.Code(err), "got %v", err)
		})
	}
}

// fakeNotAdmin answers every admin call as the service does for a player.
type fakeNotAdmin struct {
	Invites
}

func (fakeNotAdmin) Revoke(context.Context, int32, string, int64) error {
	return sessions.ErrNotAdmin
}

// A player is refused an admin's call whatever it names: the role is checked before the id.
func TestRevokeInvite_RefusesAPlayerBeforeTheID(t *testing.T) {
	t.Parallel()

	api := &authAPI{deps: Deps{Invites: fakeNotAdmin{}}}

	_, err := api.RevokeInvite(gatewayContext("access_token=t"), &sso.RevokeInviteRequest{Id: 0})
	assert.Equal(t, codes.PermissionDenied, status.Code(err), "got %v", err)
}
