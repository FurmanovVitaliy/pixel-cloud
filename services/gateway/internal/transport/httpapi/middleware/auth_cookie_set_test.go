package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func cookieByName(t *testing.T, cookies []*http.Cookie, name string) *http.Cookie {
	t.Helper()

	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}

	t.Fatalf("cookie %q is not set", name)

	return nil
}

func TestSetAuthCookies_LoginSuccessSetsCookies(t *testing.T) {
	t.Parallel()

	body, _ := json.Marshal(map[string]string{
		"accessToken":           "at-value",
		"refreshToken":          "rt-value",
		"sessionId":             "sid-value",
		"accessTokenExpiresAt":  time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		"refreshTokenExpiresAt": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
	})

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	mw := SetAuthCookies(next)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/login", http.NoBody)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	cookies := rec.Result().Cookies()

	at := cookieByName(t, cookies, "access_token")
	if at.Value != "at-value" || !at.HttpOnly || at.MaxAge <= 0 {
		t.Errorf("access_token cookie = %+v, want the token in an HttpOnly cookie with a positive MaxAge", at)
	}

	rt := cookieByName(t, cookies, "refresh_token")
	if rt.Value != "rt-value" || !rt.HttpOnly || rt.MaxAge <= 0 {
		t.Errorf("refresh_token cookie = %+v, want the token in an HttpOnly cookie with a positive MaxAge", rt)
	}

	sid := cookieByName(t, cookies, "session_id")
	if sid.Value != "sid-value" || !sid.HttpOnly || sid.MaxAge <= 0 {
		t.Errorf("session_id cookie = %+v, want the id in an HttpOnly cookie with a positive MaxAge", sid)
	}
}

func TestSetAuthCookies_FailedLoginDoesNotTouchCookies(t *testing.T) {
	t.Parallel()

	const wantBody = `{"code":16,"message":"invalid credentials"}`

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(wantBody))
	})
	mw := SetAuthCookies(next)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/login", http.NoBody)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	// A failed login must not set or clear any cookie, or it wipes the active
	// session.
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("failed login must not set cookies, got %v", got)
	}

	if body := rec.Body.String(); body != wantBody {
		t.Errorf("body = %q, want the upstream error body %q", body, wantBody)
	}
}

func TestSetAuthCookies_LoginServerErrorDoesNotTouchCookies(t *testing.T) {
	t.Parallel()

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal error"))
	})
	mw := SetAuthCookies(next)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/login", http.NoBody)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("server error must not set cookies, got %v", got)
	}
}

func TestSetAuthCookies_RefreshSuccessSetsAccessToken(t *testing.T) {
	t.Parallel()

	body, _ := json.Marshal(map[string]string{
		"accessToken":          "new-at",
		"accessTokenExpiresAt": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
	})

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	mw := SetAuthCookies(next)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/refresh-token", http.NoBody)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("a successful refresh must set exactly one cookie, got %d", len(cookies))
	}

	at := cookieByName(t, cookies, "access_token")
	if at.Value != "new-at" || !at.HttpOnly || at.MaxAge <= 0 {
		t.Errorf("access_token cookie = %+v, want the new token in an HttpOnly cookie", at)
	}
}

func TestSetAuthCookies_RefreshFailureDoesNotTouchCookies(t *testing.T) {
	t.Parallel()

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":16,"message":"invalid refresh token"}`))
	})
	mw := SetAuthCookies(next)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/refresh-token", http.NoBody)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}

	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("a failed refresh must not set cookies, got %v", got)
	}
}

func TestSetAuthCookies_LogoutClearsCookies(t *testing.T) {
	t.Parallel()

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})
	mw := SetAuthCookies(next)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/logout", http.NoBody)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	cookies := rec.Result().Cookies()
	for _, name := range []string{"access_token", "refresh_token", "session_id"} {
		c := cookieByName(t, cookies, name)
		if c.MaxAge >= 0 {
			t.Errorf("cookie %s MaxAge = %d, want a negative value (cleared)", name, c.MaxAge)
		}
	}
}

func TestSetAuthCookies_TvPollPendingSetsNothing(t *testing.T) {
	t.Parallel()

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"pending"}`))
	})
	mw := SetAuthCookies(next)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/tv-login/poll", http.NoBody)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("a pending TV poll must not set cookies, got %v", got)
	}
}

func TestSetAuthCookies_TvPollApprovedSetsCookies(t *testing.T) {
	t.Parallel()

	body, _ := json.Marshal(map[string]string{
		"status":                "approved",
		"accessToken":           "at-value",
		"refreshToken":          "rt-value",
		"sessionId":             "sid-value",
		"accessTokenExpiresAt":  time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		"refreshTokenExpiresAt": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
	})

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	})
	mw := SetAuthCookies(next)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/tv-login/poll", http.NoBody)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if cookieByName(t, rec.Result().Cookies(), "access_token").Value != "at-value" {
		t.Fatal("an approved TV poll must set the access cookie the TV's jar keeps")
	}
}

// A refresh replaces the refresh token too: the browser keeps the new one, for as long as the
// session lasts.
func TestSetAuthCookies_RefreshRotatesTheRefreshToken(t *testing.T) {
	t.Parallel()

	sessionEnd := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)

	for name, c := range map[string]struct {
		expires string
		rotated bool
	}{
		"a new token":          {sessionEnd.Format(time.RFC3339), true},
		"an unreadable expiry": {"tomorrow", false},
	} {
		body, _ := json.Marshal(map[string]string{
			"accessToken":           "new-at",
			"accessTokenExpiresAt":  time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			"refreshToken":          "new-rt",
			"refreshTokenExpiresAt": c.expires,
		})

		next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) })
		rec := httptest.NewRecorder()
		SetAuthCookies(next).ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/refresh-token", http.NoBody))

		cookies := rec.Result().Cookies()
		cookieByName(t, cookies, "access_token")

		var rt *http.Cookie

		for _, ck := range cookies {
			if ck.Name == "refresh_token" {
				rt = ck
			}
		}

		if !c.rotated {
			assert.Nil(t, rt, name)
			continue
		}

		require.NotNil(t, rt, name)
		assert.Equal(t, "new-rt", rt.Value, name)
		assert.True(t, rt.HttpOnly && rt.Secure, name)
		assert.True(t, rt.Expires.Equal(sessionEnd), "%s: expires %v", name, rt.Expires)
	}
}
