package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSameOrigin(t *testing.T) {
	t.Parallel()

	const site = "https://play.example.com"

	handler := SameOrigin([]string{site})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name, method, origin, contentType, body string
		want                                    int
	}{
		{"the site's own JSON request", http.MethodPost, site, "application/json", `{"appId":1}`, http.StatusOK},
		{"JSON with a charset", http.MethodPost, site, "application/json; charset=utf-8", `{}`, http.StatusOK},
		{"origin in another case", http.MethodPost, "HTTPS://PLAY.EXAMPLE.COM", "application/json", `{}`, http.StatusOK},
		{"a form of another site", http.MethodPost, "https://evil.example", "text/plain", `{"appId":1}`, http.StatusForbidden},
		{"JSON from another site", http.MethodPost, "https://evil.example", "application/json", `{}`, http.StatusForbidden},
		{"a text/plain body from the site", http.MethodPost, site, "text/plain", `{"appId":1}`, http.StatusUnsupportedMediaType},
		{"an urlencoded form", http.MethodPost, site, "application/x-www-form-urlencoded", "appId=1", http.StatusUnsupportedMediaType},
		{"no Origin: the TV or the station, with JSON", http.MethodPost, "", "application/json", `{}`, http.StatusOK},
		{"no Origin and no JSON", http.MethodPost, "", "text/plain", `{}`, http.StatusUnsupportedMediaType},
		{"an empty POST from the site", http.MethodPost, site, "", "", http.StatusOK},
		{"a read from anywhere", http.MethodGet, "https://evil.example", "", "", http.StatusOK},
		{"a DELETE from another site", http.MethodDelete, "https://evil.example", "", "", http.StatusForbidden},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), c.method, "/auth/revoke-app-sessions", strings.NewReader(c.body))
			if c.origin != "" {
				req.Header.Set("Origin", c.origin)
			}

			if c.contentType != "" {
				req.Header.Set("Content-Type", c.contentType)
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, c.want, rec.Code)
		})
	}
}
