package httpapi

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"html/template"
	"net/http"
	"time"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/middleware"
)

//go:embed templates/oauth_callback.html
var oauthHTML embed.FS

// oauthCSS is the page's style, put inline under the page's nonce.
//
//go:embed templates/oauth_callback.css
var oauthCSS string

// oauthTemplate is parsed once; a template that does not parse fails every test of the package.
var oauthTemplate = template.Must(template.ParseFS(oauthHTML, "templates/oauth_callback.html"))

func (h *handler) HandleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")

	// Only the browser that started the login finishes it: else a callback link of someone
	// else's login would sign this browser in to their account.
	started, cookieErr := r.Cookie(middleware.OAuthStateCookie)

	middleware.ClearOAuthState(w)

	if cookieErr != nil || state == "" || subtle.ConstantTimeCompare([]byte(started.Value), []byte(state)) != 1 {
		http.Error(w, "This login was not started in this browser", http.StatusForbidden)
		return
	}

	resp, err := h.auth.GithubCallback(r.Context(), &sso.OAuthCallbackRequest{Code: code, State: state})
	if err != nil {
		http.Error(w, "Failed to process OAuth callback", http.StatusInternalServerError)
		return
	}

	if resp.ClientAddress == "" {
		http.Error(w, "Missing client address", http.StatusBadRequest)
		return
	}

	//nolint:gosec // G124: SameSite=None is the cookie contract
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    resp.AccessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		Expires:  resp.AccessTokenExpiresAt.AsTime(),
		MaxAge:   int(time.Until(resp.AccessTokenExpiresAt.AsTime()).Seconds()),
	})
	//nolint:gosec // G124: SameSite=None is the cookie contract
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    resp.RefreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		Expires:  resp.RefreshTokenExpiresAt.AsTime(),
		MaxAge:   int(time.Until(resp.RefreshTokenExpiresAt.AsTime()).Seconds()),
	})
	//nolint:gosec // G124: SameSite=None is the cookie contract
	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    resp.SessionId,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteNoneMode,
		Expires:  resp.RefreshTokenExpiresAt.AsTime(),
		MaxAge:   int(time.Until(resp.RefreshTokenExpiresAt.AsTime()).Seconds()),
	})

	// The tokens are delivered as HttpOnly cookies above; the page body must not
	// carry them, or they leak into browser history and proxy logs.
	// The parent window only needs the profile to confirm the login.
	data := map[string]any{
		"user": resp.User,
	}

	jsonData, err := json.Marshal(data)
	if err != nil { //coverage:ignore a map of a generated proto message always encodes
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}

	nonce := rand.Text()

	templateData := struct {
		Payload       template.JS
		Style         template.CSS
		ClientAddress string
		Nonce         string
	}{
		Nonce:         nonce,
		Payload:       template.JS(jsonData),  //nolint:gosec // G203: the payload is JSON produced by json.Marshal
		Style:         template.CSS(oauthCSS), //nolint:gosec // G203: the CSS is an embedded file of the gateway
		ClientAddress: resp.ClientAddress,
	}

	// The page is rendered whole before anything is written: a failure is still a clean 500.
	var page bytes.Buffer
	if err := oauthTemplate.ExecuteTemplate(&page, "oauth_callback.html", templateData); err != nil { //coverage:ignore the embedded template renders any data of this struct
		http.Error(w, "Failed to render the page", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	setPageSecurityHeaders(w.Header(), nonce)
	_, _ = page.WriteTo(w)
}

// setPageSecurityHeaders lets the page run only its own script and style, keeps it out of frames,
// and keeps its URL, which carries the provider's code, out of the Referer of anything it loads.
func setPageSecurityHeaders(h http.Header, nonce string) {
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; style-src 'nonce-"+nonce+
		"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
}
