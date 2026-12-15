package middleware

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
)

// OAuthStateCookie holds the state of the OAuth login this browser started. The callback
// accepts only its own state: a callback link someone else started does not sign this browser
// in to their account (login CSRF).
const OAuthStateCookie = "oauth_state"

// OAuthCallbackPath is where the provider sends the browser back; the state cookie goes only there.
const OAuthCallbackPath = "/auth/github-callback"

// oauthStateMaxAge is how long a started login may take at the provider.
const oauthStateMaxAge = 10 * 60

// serveOAuthStart passes the start of an OAuth login on and binds its state to the browser.
func serveOAuthStart(w http.ResponseWriter, r *http.Request, next http.Handler) {
	rec := httptest.NewRecorder()
	next.ServeHTTP(rec, r)

	maps.Copy(w.Header(), rec.Header())

	var resp struct {
		AuthURL string `json:"authUrl"`
	}

	body := rec.Body.Bytes()

	if rec.Code == http.StatusOK && json.Unmarshal(body, &resp) == nil {
		if u, err := url.Parse(resp.AuthURL); err == nil && u.Query().Get("state") != "" {
			// SameSite=None: the login starts with a cross-site fetch, and a browser keeps no
			// Lax cookie from that answer.
			//nolint:gosec // G124: SameSite=None is the cookie contract
			http.SetCookie(w, &http.Cookie{
				Name:     OAuthStateCookie,
				Value:    u.Query().Get("state"),
				Path:     OAuthCallbackPath,
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteNoneMode,
				MaxAge:   oauthStateMaxAge,
			})
		}
	}

	w.WriteHeader(rec.Code)
	_, _ = w.Write(body)
}

// ClearOAuthState expires the state cookie: a state serves one callback.
func ClearOAuthState(w http.ResponseWriter) {
	//nolint:gosec // G124: SameSite=None is the cookie contract
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookie,
		Value:    "",
		Path:     OAuthCallbackPath,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		MaxAge:   -1,
	})
}
