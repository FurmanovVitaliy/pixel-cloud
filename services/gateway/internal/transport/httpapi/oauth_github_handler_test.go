package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/middleware"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type stubAuthServer struct {
	sso.UnimplementedAuthServer
	resp  *sso.OAuthCallbackResponse
	err   error
	calls atomic.Int32
}

func (s *stubAuthServer) GithubCallback(ctx context.Context, req *sso.OAuthCallbackRequest) (*sso.OAuthCallbackResponse, error) {
	s.calls.Add(1)
	return s.resp, s.err
}

func startStubAuthServer(t *testing.T, resp *sso.OAuthCallbackResponse, err error) *grpc.ClientConn {
	t.Helper()

	return startStubAuthServerWith(t, &stubAuthServer{resp: resp, err: err})
}

func startStubAuthServerWith(t *testing.T, stub *stubAuthServer) *grpc.ClientConn {
	t.Helper()

	lis, lisErr := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if lisErr != nil {
		t.Fatalf("listen: %v", lisErr)
	}

	srv := grpc.NewServer()

	sso.RegisterAuthServer(srv, stub)
	go func() {
		_ = srv.Serve(lis)
	}()

	t.Cleanup(srv.Stop)

	conn, connErr := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if connErr != nil {
		t.Fatalf("dial the stub auth server: %v", connErr)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

func TestHandleOAuthCallback_DoesNotLeakTokensIntoHTML(t *testing.T) {
	t.Parallel()

	const (
		accessToken  = "at-leak-check"
		refreshToken = "rt-leak-check"
		sessionID    = "11111111-2222-3333-4444-555555555555"
	)

	conn := startStubAuthServer(t, &sso.OAuthCallbackResponse{
		User:                  &sso.User{Email: "user@example.com", Username: "user"},
		SessionId:             sessionID,
		AccessToken:           accessToken,
		RefreshToken:          refreshToken,
		AccessTokenExpiresAt:  timestamppb.New(time.Now().Add(time.Hour)),
		RefreshTokenExpiresAt: timestamppb.New(time.Now().Add(24 * time.Hour)),
		ClientAddress:         "http://127.0.0.1:3000",
	}, nil)
	h := newHandler(discardLog, conn, nil, nil)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/auth/github-callback?code=code&state=state", http.NoBody)
	req.AddCookie(&http.Cookie{Name: middleware.OAuthStateCookie, Value: "state"})

	rec := httptest.NewRecorder()
	h.HandleOAuthCallback(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	body := rec.Body.String()

	// The tokens and the session id must stay in HttpOnly cookies; the page body
	// leaks into browser history and proxy logs.
	for _, secret := range []string{accessToken, refreshToken, sessionID} {
		if strings.Contains(body, secret) {
			t.Errorf("the page body contains %q; it must stay in HttpOnly cookies", secret)
		}
	}

	// Only the page's own script and style run, with the nonce of this answer.
	csp := rec.Header().Get("Content-Security-Policy")
	_, afterNonce, _ := strings.Cut(csp, "'nonce-")
	nonce, _, _ := strings.Cut(afterNonce, "'")

	if !strings.Contains(csp, "default-src 'none'") || nonce == "" {
		t.Errorf("Content-Security-Policy = %q", csp)
	}

	if strings.Count(body, `nonce="`+nonce+`"`) != 2 || strings.Contains(body, "style=") {
		t.Error("the page's script and style must carry the nonce, and no inline style attribute is allowed")
	}

	if rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Error("the page must keep its URL, which carries the code, out of the Referer")
	}

	if !strings.Contains(body, "user@example.com") {
		t.Error("the page body must carry the user profile")
	}

	byName := map[string]*http.Cookie{}
	for _, c := range rec.Result().Cookies() {
		byName[c.Name] = c
	}

	if c := byName["access_token"]; c == nil || c.Value != accessToken || !c.HttpOnly {
		t.Errorf("access_token cookie = %+v, want the token in an HttpOnly cookie", c)
	}

	if c := byName["refresh_token"]; c == nil || c.Value != refreshToken || !c.HttpOnly {
		t.Errorf("refresh_token cookie = %+v, want the token in an HttpOnly cookie", c)
	}

	if c := byName["session_id"]; c == nil || c.Value != sessionID || !c.HttpOnly {
		t.Errorf("session_id cookie = %+v, want the id in an HttpOnly cookie", c)
	}
}

func TestHandleOAuthCallback_AuthErrorReturns500WithoutCookies(t *testing.T) {
	t.Parallel()
	conn := startStubAuthServer(t, nil, status.Error(codes.Internal, "boom"))
	h := newHandler(discardLog, conn, nil, nil)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/auth/github-callback?code=code&state=state", http.NoBody)
	req.AddCookie(&http.Cookie{Name: middleware.OAuthStateCookie, Value: "state"})

	rec := httptest.NewRecorder()
	h.HandleOAuthCallback(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	for _, c := range rec.Result().Cookies() {
		if c.Name != middleware.OAuthStateCookie {
			t.Errorf("a failed callback set the cookie %q", c.Name)
		}
	}

	if body := rec.Body.String(); !strings.Contains(body, "Failed to process OAuth callback") {
		t.Errorf("body = %q, want the generic failure message", body)
	}
}

// A callback whose state this browser did not start is refused before auth sees it: else a
// link of someone else's login would sign this browser in to their account (login CSRF).
func TestHandleOAuthCallback_RefusesAStateThisBrowserDidNotStart(t *testing.T) {
	t.Parallel()

	cases := map[string]*http.Cookie{
		"no state cookie": nil,
		"another state":   {Name: middleware.OAuthStateCookie, Value: "my-state"},
		"an empty state":  {Name: middleware.OAuthStateCookie, Value: ""},
	}

	for name, cookie := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			stub := &stubAuthServer{resp: &sso.OAuthCallbackResponse{ClientAddress: "http://127.0.0.1:3000"}}
			conn := startStubAuthServerWith(t, stub)
			h := newHandler(discardLog, conn, nil, nil)

			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/auth/github-callback?code=code&state=attacker-state", http.NoBody)
			if cookie != nil {
				req.AddCookie(cookie)
			}

			rec := httptest.NewRecorder()
			h.HandleOAuthCallback(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
			}

			if stub.calls.Load() != 0 {
				t.Error("the callback reached auth")
			}

			for _, c := range rec.Result().Cookies() {
				if c.Name != middleware.OAuthStateCookie || c.MaxAge >= 0 {
					t.Errorf("a refused callback set the cookie %+v", c)
				}
			}
		})
	}
}

// An answer of auth without the site's address cannot name the window to tell: 400, no page.
func TestHandleOAuthCallback_NoClientAddress(t *testing.T) {
	t.Parallel()

	conn := startStubAuthServer(t, &sso.OAuthCallbackResponse{User: &sso.User{}}, nil)
	h := newHandler(discardLog, conn, nil, nil)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/auth/github-callback?code=code&state=state", http.NoBody)
	req.AddCookie(&http.Cookie{Name: middleware.OAuthStateCookie, Value: "state"})

	rec := httptest.NewRecorder()
	h.HandleOAuthCallback(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
