package config

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// GitHub login is optional: the client has none. Set wholly or not at all.
func TestGitHubProvider(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		github  Provider
		enabled bool
		err     string
	}{
		{"off", Provider{}, false, ""},
		{"on", Provider{ID: "id", Secret: "secret", Callback: "https://example.org/auth/github-callback"}, true, ""},
		{"half set", Provider{ID: "id"}, true, "github provider: set id, secret and callback, or none of them"},
	} {
		var p Providers

		p.GitHub = tc.github

		err := errors.Join(p.validate()...)
		if tc.err == "" {
			require.NoError(t, err, tc.name)
		} else {
			require.EqualError(t, err, tc.err, tc.name)
		}

		assert.Equal(t, tc.enabled, p.GitHubEnabled(), tc.name)
	}
}

// Linking Steam is optional; its return address is the site's own, without a query: the
// service adds the state to it.
func TestSteamProvider(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		steam SteamProvider
		ok    bool
	}{
		{"off", SteamProvider{}, true},
		{"on", SteamProvider{ReturnTo: "https://example.com/auth/steam-callback", Realm: "https://example.com"}, true},
		{"relative", SteamProvider{ReturnTo: "/auth/steam-callback", Realm: "https://example.com"}, false},
		{"with a query", SteamProvider{ReturnTo: "https://example.com/auth/steam-callback?x=1", Realm: "https://example.com"}, false},
		{"outside the realm", SteamProvider{ReturnTo: "https://evil.example/cb", Realm: "https://example.com"}, false},
	} {
		var p Providers

		p.Steam = tc.steam
		p.Steam.Timeout = 10 * time.Second

		if tc.ok {
			assert.Empty(t, p.validate(), tc.name)
		} else {
			assert.NotEmpty(t, p.validate(), tc.name)
		}
	}
}
