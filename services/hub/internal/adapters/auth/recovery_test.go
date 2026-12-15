package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// recoveryAuth answers every call of auth with err, or with what it is set to; it notes whether a
// call came with a deadline.
type recoveryAuth struct {
	sso.AuthClient

	err      error
	userID   int64
	ok       bool
	deadline []bool
}

func (a *recoveryAuth) call(ctx context.Context) error {
	_, has := ctx.Deadline()
	a.deadline = append(a.deadline, has)

	return a.err
}

func (a *recoveryAuth) VerifyAccess(ctx context.Context, _ *sso.VerifyAccessRequest, _ ...grpclib.CallOption) (*sso.VerifyAccessResponse, error) {
	return &sso.VerifyAccessResponse{UserId: a.userID}, a.call(ctx)
}

func (a *recoveryAuth) SessionAlive(ctx context.Context, _ *sso.SessionAliveRequest, _ ...grpclib.CallOption) (*sso.SessionAliveResponse, error) {
	return &sso.SessionAliveResponse{Alive: a.ok}, a.call(ctx)
}

func (a *recoveryAuth) RecoveryAccount(ctx context.Context, _ *sso.RecoveryAccountRequest, _ ...grpclib.CallOption) (*sso.RecoveryAccountResponse, error) {
	return &sso.RecoveryAccountResponse{UserId: a.userID}, a.call(ctx)
}

func (a *recoveryAuth) ResetPasswordByRecovery(ctx context.Context, _ *sso.ResetPasswordByRecoveryRequest, _ ...grpclib.CallOption) (*sso.ResetPasswordByRecoveryResponse, error) {
	return &sso.ResetPasswordByRecoveryResponse{}, a.call(ctx)
}

func (a *recoveryAuth) CheckPassword(ctx context.Context, _ *sso.CheckPasswordRequest, _ ...grpclib.CallOption) (*sso.CheckPasswordResponse, error) {
	return &sso.CheckPasswordResponse{Ok: a.ok}, a.call(ctx)
}

func (a *recoveryAuth) NotifyAccount(ctx context.Context, _ *sso.NotifyAccountRequest, _ ...grpclib.CallOption) (*sso.NotifyAccountResponse, error) {
	return &sso.NotifyAccountResponse{}, a.call(ctx)
}

// The recovery file's questions go to auth as they are; an email or password auth refuses as
// malformed is no account and a wrong password, other failures are errors.
func TestRecoveryAccounts(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	auth := &recoveryAuth{userID: 7, ok: true}
	r := NewRecoveryAccounts(auth)

	id, err := r.RecoveryAccount(ctx, "a@example.com")
	require.NoError(t, err)
	assert.Equal(t, int64(7), id)

	ok, err := r.CheckPassword(ctx, 7, "pw")
	require.NoError(t, err)
	assert.True(t, ok)

	require.NoError(t, r.ResetPasswordByRecovery(ctx, 7, "new"))
	require.NoError(t, r.NotifyAccount(ctx, 7, "device_added", "laptop"))

	auth.err = status.Error(codes.InvalidArgument, "bad")

	id, err = r.RecoveryAccount(ctx, "bad")
	require.NoError(t, err)
	assert.Zero(t, id)

	ok, err = r.CheckPassword(ctx, 7, "")
	require.NoError(t, err)
	assert.False(t, ok)

	auth.err = status.Error(codes.Unavailable, "down")

	_, err = r.RecoveryAccount(ctx, "a@example.com")
	require.Error(t, err)

	_, err = r.CheckPassword(ctx, 7, "pw")
	require.Error(t, err)
	require.Error(t, r.ResetPasswordByRecovery(ctx, 7, "new"))
	require.Error(t, r.NotifyAccount(ctx, 7, "device_added", "laptop"))
}

// Every call through WithTimeout carries a deadline; an answer auth gives no code for is an
// error, not a player.
func TestWithTimeout_BoundsEveryCall(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	auth := &recoveryAuth{userID: 7, ok: true}
	bounded := WithTimeout(auth, time.Minute)

	_, _ = bounded.VerifyAccess(ctx, &sso.VerifyAccessRequest{})
	_, _ = bounded.SessionAlive(ctx, &sso.SessionAliveRequest{})
	_, _ = bounded.RecoveryAccount(ctx, &sso.RecoveryAccountRequest{})
	_, _ = bounded.ResetPasswordByRecovery(ctx, &sso.ResetPasswordByRecoveryRequest{})
	_, _ = bounded.CheckPassword(ctx, &sso.CheckPasswordRequest{})
	_, _ = bounded.NotifyAccount(ctx, &sso.NotifyAccountRequest{})

	assert.Equal(t, []bool{true, true, true, true, true, true}, auth.deadline)

	auth.err = status.Error(codes.Internal, "boom")
	_, err := NewVerifier(bounded).VerifyPlayer(ctx, play.Credentials{})
	require.Error(t, err)

	_, err = NewVerifier(&recoveryAuth{err: errors.New("down")}).LoginAlive(ctx, 1, "s")
	require.Error(t, err)
}
