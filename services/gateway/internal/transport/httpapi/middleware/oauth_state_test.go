package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func startOAuth(t *testing.T, code int, body string) *httptest.ResponseRecorder {
	t.Helper()

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	})

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/oauth", http.NoBody)
	rec := httptest.NewRecorder()
	SetAuthCookies(next).ServeHTTP(rec, req)

	return rec
}

// The start of a login binds its state to the browser, only for the callback's path.
func TestSetAuthCookies_OAuthStartBindsTheState(t *testing.T) {
	t.Parallel()

	const body = `{"authUrl":"https://github.com/login/oauth/authorize?client_id=x&state=abc123","provider":"github"}`

	rec := startOAuth(t, http.StatusOK, body)

	if rec.Code != http.StatusOK || rec.Body.String() != body {
		t.Fatalf("got %d %q, want the answer as it was", rec.Code, rec.Body.String())
	}

	c := cookieByName(t, rec.Result().Cookies(), OAuthStateCookie)
	if c.Value != "abc123" || c.Path != OAuthCallbackPath || !c.HttpOnly || !c.Secure || c.MaxAge <= 0 {
		t.Errorf("state cookie = %+v", c)
	}
}

// No state to bind: a failed start, or an answer without a state, sets no cookie.
func TestSetAuthCookies_OAuthStartWithoutAStateSetsNothing(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		code int
		body string
	}{
		"an error":     {http.StatusBadRequest, `{"code":3,"message":"bad provider"}`},
		"no state":     {http.StatusOK, `{"authUrl":"https://github.com/login/oauth/authorize"}`},
		"not JSON":     {http.StatusOK, `not json`},
		"a broken URL": {http.StatusOK, `{"authUrl":"://%zz"}`},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rec := startOAuth(t, c.code, c.body)

			if rec.Code != c.code || rec.Body.String() != c.body {
				t.Errorf("got %d %q, want the answer as it was", rec.Code, rec.Body.String())
			}

			if cookies := rec.Result().Cookies(); len(cookies) != 0 {
				t.Errorf("cookies = %+v, want none", cookies)
			}
		})
	}
}

func TestClearOAuthState(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	ClearOAuthState(rec)

	c := cookieByName(t, rec.Result().Cookies(), OAuthStateCookie)
	if c.MaxAge >= 0 || c.Path != OAuthCallbackPath {
		t.Errorf("cleared cookie = %+v", c)
	}
}
