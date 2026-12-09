//go:build e2e

package e2e

import (
	"net/url"
	"path/filepath"
	"testing"
)

// cookie is the value of the site's cookie name in s's jar; "" when there is none.
func cookie(t *testing.T, s *site, name string) string {
	t.Helper()

	u, err := url.Parse(s.url)
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range s.http.Jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}

	return ""
}

// A refresh gives the browser a new refresh token in place of the one it used, and the session
// goes on with it.
//
//nolint:paralleltest // one stack, step by step
func TestRefreshRotation(t *testing.T) {
	env := smokeEnv(t)

	s, err := newSite(env.site, filepath.Join(env.dir, "ca", "rootCA.pem"))
	if err != nil {
		t.Fatal(err)
	}

	registerPlayer(t, env, s)

	before := cookie(t, s, "refresh_token")
	if before == "" {
		t.Fatal("no refresh_token cookie after the login")
	}

	if err := s.post("/auth/refresh-token", map[string]any{}, nil); err != nil {
		t.Fatal(err)
	}

	after := cookie(t, s, "refresh_token")
	if after == "" || after == before {
		t.Fatalf("the refresh did not replace the refresh token (changed: %v)", after != before)
	}

	if err := s.get("/auth/me", nil); err != nil {
		t.Fatalf("the session does not go on after the refresh: %v", err)
	}

	if err := s.post("/auth/refresh-token", map[string]any{}, nil); err != nil {
		t.Fatalf("the new refresh token is not taken: %v", err)
	}
}
