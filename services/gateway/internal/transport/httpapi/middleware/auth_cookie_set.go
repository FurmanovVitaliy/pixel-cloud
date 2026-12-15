package middleware

import (
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"time"
)

// SetAuthCookies turns the tokens of the login and refresh answers into cookies, and clears
// them on logout.
func SetAuthCookies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The TV learns it is signed in by polling, and its jar keeps the cookies of that
		// answer the same way a browser keeps the login's. A pending poll has no
		// access token, so serveLogin sets nothing.
		if (r.URL.Path == "/auth/login" || r.URL.Path == "/auth/tv-login/poll") && r.Method == http.MethodPost {
			serveLogin(w, r, next)
			return
		}
		// The route of the RefreshToken RPC (sso.proto); it used to be "/auth/refresh".
		if r.URL.Path == "/auth/refresh-token" && r.Method == http.MethodPost {
			serveRefresh(w, r, next)
			return
		}

		if r.URL.Path == "/auth/oauth" && r.Method == http.MethodPost {
			serveOAuthStart(w, r, next)
			return
		}

		if r.URL.Path == "/auth/logout" && r.Method == http.MethodPost {
			clearAuthCookies(w)
		}

		next.ServeHTTP(w, r)
	})
}

// serveLogin passes the login on and sets the cookies of a successful answer.
func serveLogin(w http.ResponseWriter, r *http.Request, next http.Handler) {
	rec := httptest.NewRecorder()
	next.ServeHTTP(rec, r)

	// copy the headers
	maps.Copy(w.Header(), rec.Header())

	var resp struct {
		AccessToken           string `json:"accessToken"`
		RefreshToken          string `json:"refreshToken"`
		SessionID             string `json:"sessionId"`
		AccessTokenExpiresAt  string `json:"accessTokenExpiresAt"`
		RefreshTokenExpiresAt string `json:"refreshTokenExpiresAt"`
	}

	body := rec.Body.Bytes()

	// Only a successful login carries tokens. An error response must not touch
	// the cookies: a failed attempt used to wipe the active session.
	if rec.Code == http.StatusOK && json.Unmarshal(body, &resp) == nil && resp.AccessToken != "" {
		accessTokenexpirationTime, errA := time.Parse(time.RFC3339, resp.AccessTokenExpiresAt)

		refreshTokenexpirationTime, errR := time.Parse(time.RFC3339, resp.RefreshTokenExpiresAt)
		if errA == nil && errR == nil {
			//nolint:gosec // G124: SameSite=None is the cookie contract
			http.SetCookie(w, &http.Cookie{
				Name:     "access_token",
				Value:    resp.AccessToken,
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteNoneMode,
				Expires:  accessTokenexpirationTime,
				MaxAge:   int(time.Until(accessTokenexpirationTime).Seconds()),
			})
			//nolint:gosec // G124: SameSite=None is the cookie contract
			http.SetCookie(w, &http.Cookie{
				Name:     "refresh_token",
				Value:    resp.RefreshToken,
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteNoneMode,
				Expires:  refreshTokenexpirationTime,
				MaxAge:   int(time.Until(refreshTokenexpirationTime).Seconds()),
			})
			//nolint:gosec // G124: SameSite=None is the cookie contract
			http.SetCookie(w, &http.Cookie{
				Name:     "session_id",
				Value:    resp.SessionID,
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteNoneMode,
				Expires:  refreshTokenexpirationTime,
				MaxAge:   int(time.Until(refreshTokenexpirationTime).Seconds()),
			})
		}
	}

	// send the body
	w.WriteHeader(rec.Code)
	_, _ = w.Write(body)
}

// serveRefresh passes the refresh on and sets the cookies of a successful answer: the new access
// token, and the new refresh token that replaces the one just used.
func serveRefresh(w http.ResponseWriter, r *http.Request, next http.Handler) {
	rec := httptest.NewRecorder()
	next.ServeHTTP(rec, r)
	// copy the headers
	maps.Copy(w.Header(), rec.Header())

	var resp struct {
		AccessToken           string `json:"accessToken"`
		AccessTokenExpiresAt  string `json:"accessTokenExpiresAt"`
		RefreshToken          string `json:"refreshToken"`
		RefreshTokenExpiresAt string `json:"refreshTokenExpiresAt"`
	}

	body := rec.Body.Bytes()

	// A refresh replaces the refresh token too: the old one, used again, revokes the session. An
	// answer without one (the token was replaced a moment ago by a parallel refresh) leaves the
	// cookie as it is.
	if rec.Code == http.StatusOK && json.Unmarshal(body, &resp) == nil && resp.RefreshToken != "" {
		if expires, err := time.Parse(time.RFC3339, resp.RefreshTokenExpiresAt); err == nil {
			//nolint:gosec // G124: SameSite=None is the cookie contract
			http.SetCookie(w, &http.Cookie{
				Name:     "refresh_token",
				Value:    resp.RefreshToken,
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteNoneMode,
				Expires:  expires,
				MaxAge:   int(time.Until(expires).Seconds()),
			})
		}
	}

	// Only a successful refresh carries a new token.
	if rec.Code == http.StatusOK && resp.AccessToken != "" {
		accessTokenexpirationTime, err := time.Parse(time.RFC3339, resp.AccessTokenExpiresAt)
		if err == nil {
			//nolint:gosec // G124: SameSite=None is the cookie contract
			http.SetCookie(w, &http.Cookie{
				Name:     "access_token",
				Value:    resp.AccessToken,
				Path:     "/",
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteNoneMode,
				Expires:  accessTokenexpirationTime,
				MaxAge:   int(time.Until(accessTokenexpirationTime).Seconds()),
			})
		}
	}
	// send the body
	w.WriteHeader(rec.Code)
	_, _ = w.Write(body)
}

// clearAuthCookies expires the auth cookies.
func clearAuthCookies(w http.ResponseWriter) {
	//nolint:gosec // G124: SameSite=None is the cookie contract
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		MaxAge:   -1,
	})
	//nolint:gosec // G124: SameSite=None is the cookie contract
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		MaxAge:   -1,
	})
	//nolint:gosec // G124: SameSite=None is the cookie contract
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		MaxAge:   -1,
	})
}

// DropClientForwarding removes the forwarding headers a client sent: the gateway is the edge,
// so the only address to trust is the peer of the connection, which grpc-gateway forwards.
func DropClientForwarding(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("X-Forwarded-For")
		r.Header.Del("X-Real-IP")
		r.Header.Del("Forwarded")
		next.ServeHTTP(w, r)
	})
}

// FromProxy is DropClientForwarding for a gateway behind the proxy on the same VPS:
// a connection from loopback is the proxy's, and the client is the last address it put in
// X-Forwarded-For. Any other peer is the client itself.
func FromProxy(next http.Handler) http.Handler {
	drop := DropClientForwarding(next)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyClient(r)
		drop.ServeHTTP(w, r)
	})
}

func proxyClient(r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return
	}

	if peer, parseAddrErr := netip.ParseAddr(host); parseAddrErr != nil || !peer.IsLoopback() {
		return
	}

	forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")

	client, err := netip.ParseAddr(strings.TrimSpace(forwarded[len(forwarded)-1]))
	if err != nil {
		return
	}

	r.RemoteAddr = netip.AddrPortFrom(client.Unmap(), 0).String()
}

// FixedClientIP names ip as the client of every request: on a local run the peer is loopback, and
// the hub could not place the player.
func FixedClientIP(ip string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set("X-Forwarded-For", ip)
			next.ServeHTTP(w, r)
		})
	}
}
