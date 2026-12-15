package auth

import (
	"context"
	"testing"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeAuth struct {
	resp *sso.VerifyAccessResponse
	err  error
	got  *sso.VerifyAccessRequest
}

func (f *fakeAuth) VerifyAccess(_ context.Context, in *sso.VerifyAccessRequest, _ ...grpclib.CallOption) (*sso.VerifyAccessResponse, error) {
	f.got = in
	return f.resp, f.err
}

func (f *fakeAuth) SessionAlive(_ context.Context, in *sso.SessionAliveRequest, _ ...grpclib.CallOption) (*sso.SessionAliveResponse, error) {
	return &sso.SessionAliveResponse{Alive: in.GetSessionId() == "live"}, f.err
}

func TestLoginAlive_AsksAuth(t *testing.T) {
	t.Parallel()

	v := NewVerifier(&fakeAuth{})

	alive, err := v.LoginAlive(context.Background(), 1, "live")
	if err != nil || !alive {
		t.Fatalf("live login: %v, %v", alive, err)
	}

	if alive, _ := v.LoginAlive(context.Background(), 1, "revoked"); alive {
		t.Fatal("a revoked login is alive")
	}
}

func TestVerifier_ReturnsThePlayer(t *testing.T) {
	t.Parallel()

	auth := &fakeAuth{resp: &sso.VerifyAccessResponse{UserId: 7, Username: "alice"}}

	player, err := NewVerifier(auth).VerifyPlayer(context.Background(), play.Credentials{AccessToken: "t", SessionID: "s"})

	require.NoError(t, err)
	assert.Equal(t, play.Player{UserID: 7, Username: "alice"}, player)
	assert.Equal(t, "t", auth.got.GetAccessToken())
	assert.Equal(t, "s", auth.got.GetSessionId())
}

func TestVerifier_MapsAuthAnswers(t *testing.T) {
	t.Parallel()

	for code, want := range map[codes.Code]error{
		codes.Unauthenticated:  play.ErrUnauthenticated,
		codes.InvalidArgument:  play.ErrUnauthenticated,
		codes.PermissionDenied: play.ErrForbidden,
		// An account whose email is not confirmed.
		codes.FailedPrecondition: play.ErrForbidden,
		codes.Unavailable:        play.ErrAuthUnavailable,
		codes.DeadlineExceeded:   play.ErrAuthUnavailable,
	} {
		auth := &fakeAuth{err: status.Error(code, "x")}

		_, err := NewVerifier(auth).VerifyPlayer(context.Background(), play.Credentials{AccessToken: "t", SessionID: "s"})

		assert.ErrorIs(t, err, want, "%s → %v", code, err)
	}
}
