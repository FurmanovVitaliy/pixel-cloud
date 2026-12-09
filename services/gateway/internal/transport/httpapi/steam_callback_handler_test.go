package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

type stubSteamAuth struct {
	sso.UnimplementedAuthServer
	got *sso.SteamCallbackRequest
	err error
}

func (s *stubSteamAuth) SteamCallback(_ context.Context, req *sso.SteamCallbackRequest) (*sso.SteamCallbackResponse, error) {
	s.got = req
	if s.err != nil {
		return nil, s.err
	}

	return &sso.SteamCallbackResponse{SteamId: "76561197960287930"}, nil
}

func steamHandler(t *testing.T, auth *stubSteamAuth) *handler {
	t.Helper()

	lis, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := grpc.NewServer()

	sso.RegisterAuthServer(srv, auth)
	go func() { _ = srv.Serve(lis) }()

	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return newHandler(discardLog, conn, nil, nil)
}

func steamCallback(h *handler, withCookies bool) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/auth/steam-callback?state=s1&openid.mode=id_res&openid.claimed_id=x&other=y", http.NoBody)
	if withCookies {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: "at"})
		req.AddCookie(&http.Cookie{Name: "session_id", Value: "sid"})
	}

	rec := httptest.NewRecorder()
	h.HandleSteamCallback(rec, req)

	return rec
}

// The answer goes to auth with the browser's cookies, only its OpenID fields; the browser
// goes to the account page with the outcome.
func TestHandleSteamCallback(t *testing.T) {
	t.Parallel()

	auth := &stubSteamAuth{}
	rec := steamCallback(steamHandler(t, auth), true)

	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/account?steam=linked", rec.Header().Get("Location"))
	require.NotNil(t, auth.got)
	assert.Equal(t, "at", auth.got.GetAccessToken())
	assert.Equal(t, "sid", auth.got.GetSessionId())
	assert.Equal(t, "s1", auth.got.GetState())
	assert.Equal(t, map[string]string{"openid.mode": "id_res", "openid.claimed_id": "x"}, auth.got.GetAnswer())
}

func TestHandleSteamCallback_Outcomes(t *testing.T) {
	t.Parallel()

	for code, outcome := range map[codes.Code]string{
		codes.AlreadyExists:      "taken",
		codes.PermissionDenied:   "refused",
		codes.FailedPrecondition: "expired",
		codes.Internal:           "error",
	} {
		rec := steamCallback(steamHandler(t, &stubSteamAuth{err: status.Error(code, "x")}), true)
		assert.Equal(t, "/account?steam="+outcome, rec.Header().Get("Location"), code.String())
	}

	auth := &stubSteamAuth{}
	rec := steamCallback(steamHandler(t, auth), false)
	assert.Equal(t, "/account?steam=login", rec.Header().Get("Location"))
	assert.Nil(t, auth.got, "without cookies auth is not asked")
}
