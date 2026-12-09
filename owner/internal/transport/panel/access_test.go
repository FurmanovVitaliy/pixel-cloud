package panel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// concretePath is a route's path with its wildcards filled in.
func concretePath(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	path = strings.ReplaceAll(path, "{$}", "")

	for strings.Contains(path, "{") {
		i, j := strings.Index(path, "{"), strings.Index(path, "}")
		path = path[:i] + "x" + path[j+1:]
	}

	return method, path
}

// Every route of the panel, the static files among them, answers only the logged-in owner, only at
// the panel's own address, and a change only from the panel's own page. Only GET /login is open:
// it checks its one-time token itself (TestLogin_*). A new route is in the table, so here, at once.
func TestAccessMatrix(t *testing.T) {
	t.Parallel()
	p := newPanel(t)

	routes := append(p.s.routeTable(), route{pattern: "GET /static/panel.css"})
	assert.Len(t, routes, 49)

	for _, r := range routes {
		method, path := concretePath(r.pattern)

		send := func(host, origin string, cookie *http.Cookie) int {
			req := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
			req.Host = host

			if origin != "" {
				req.Header.Set("Origin", origin)
			}

			if cookie != nil {
				req.AddCookie(cookie)
			}

			w := httptest.NewRecorder()
			p.s.ServeHTTP(w, req)

			return w.Code
		}

		origin := ""
		if method == http.MethodPost {
			origin = "http://" + testHost
		}

		assert.Equal(t, http.StatusUnauthorized, send(testHost, origin, nil), "%s: anonymous", r.pattern)
		assert.Equal(t, http.StatusUnauthorized, send(testHost, origin, &http.Cookie{Name: sessionCookie, Value: "guess"}), "%s: a guessed session", r.pattern)
		assert.Equal(t, http.StatusForbidden, send("evil.example:41234", origin, p.cookie), "%s: another host", r.pattern)

		if method == http.MethodPost {
			assert.Equal(t, http.StatusForbidden, send(testHost, "", p.cookie), "%s: no origin", r.pattern)
			assert.Equal(t, http.StatusForbidden, send(testHost, "http://evil.example", p.cookie), "%s: another origin", r.pattern)
		}
	}
}
