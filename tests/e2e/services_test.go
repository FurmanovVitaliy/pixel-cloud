//go:build e2e

package e2e

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// TestSmokeServices is what runs without a station (SMOKE_STATION=0, a machine without a GPU, as in
// CI): auth, hub and gateway answer a player, and refuse what a player may not do.
//
//nolint:paralleltest // one stack, step by step
func TestSmokeServices(t *testing.T) {
	env := smokeEnv(t)

	newSiteOf := func(t *testing.T) *site {
		t.Helper()

		s, err := newSite(env.site, filepath.Join(env.dir, "ca", "rootCA.pem"))
		if err != nil {
			t.Fatal(err)
		}

		return s
	}

	anon := newSiteOf(t)

	must(t, t.Run("an anonymous caller is refused", func(t *testing.T) {
		// A well-formed request, so that what refuses it is who asks, not what it says.
		// GET /auth/sessions answers 400, not 401, for now (notes: auth's defects).
		play := map[string]any{"gameId": "00000000-0000-0000-0000-000000000001", "playerEnv": map[string]any{
			"platform": "PLATFORM_WEB", "displayWidth": 1920, "displayHeight": 1080,
			"inputType": "INPUT_GAMEPAD", "inputVendor": "045e", "inputProduct": "02fd",
		}}

		for _, c := range []struct {
			method, path string
			body         any
		}{
			{"GET", "/games", nil},
			{"POST", "/play", play},
			{"GET", "/play/current", nil},
		} {
			var err error
			if c.method == "GET" {
				err = anon.get(c.path, nil)
			} else {
				err = anon.post(c.path, c.body, nil)
			}

			// Refused for who it is, not for a path that is not there.
			if err == nil || !strings.Contains(err.Error(), ": 401 ") && !strings.Contains(err.Error(), ": 403 ") {
				t.Errorf("%s %s: want 401 or 403 for an anonymous caller, got %v", c.method, c.path, err)
			}
		}
	}))

	player := newSiteOf(t)

	var a account

	must(t, t.Run("register by invite", func(t *testing.T) {
		a = registerPlayer(t, env, player)
	}))

	must(t, t.Run("a logged-in player reads the library", func(t *testing.T) {
		var catalog struct {
			Games []struct {
				ID string `json:"id"`
			} `json:"games"`
		}

		if err := player.get("/games", &catalog); err != nil {
			t.Fatal(err)
		}

		var current struct {
			Active bool `json:"active"`
		}

		if err := player.get("/play/current", &current); err != nil {
			t.Fatal(err)
		}

		if current.Active {
			t.Error("a new player has a play session")
		}
	}))

	must(t, t.Run("another site cannot act with the player's cookies", func(t *testing.T) {
		// A form any page can send without a CORS preflight: the browser adds the cookies.
		code, err := player.raw("POST", "/auth/revoke-app-sessions", "https://evil.example", "text/plain", `{"appId":1}`)
		if err != nil {
			t.Fatal(err)
		}

		if code != http.StatusForbidden {
			t.Errorf("a cross-site form got %d, want 403", code)
		}

		if err := player.get("/auth/me", nil); err != nil {
			t.Errorf("the player was logged out by another site: %v", err)
		}
	}))

	must(t, t.Run("a body over the limit is refused before it is read", func(t *testing.T) {
		code, err := anon.raw("POST", "/auth/login", env.site, "application/json", `{"email":"`+strings.Repeat("a", 2<<20)+`"}`)
		if err != nil {
			t.Fatal(err)
		}

		if code != http.StatusRequestEntityTooLarge {
			t.Errorf("a 2 MiB body got %d, want 413", code)
		}
	}))

	must(t, t.Run("wrong credentials and a spent invite are refused", func(t *testing.T) {
		other := newSiteOf(t)

		err := other.post("/auth/login", map[string]any{"email": a.email, "password": strings.Repeat("0", 64), "appId": 1}, nil)
		if err == nil {
			t.Error("a wrong password logged in")
		}

		b := newAccount(t)
		invite := newInvite(t, env)

		if err := other.post("/auth/register", map[string]string{"email": b.email, "username": b.username, "password": b.password, "inviteCode": invite}, nil); err != nil {
			t.Fatal(err)
		}

		c := newAccount(t)
		if err := other.post("/auth/register", map[string]string{"email": c.email, "username": c.username, "password": c.password, "inviteCode": invite}, nil); err == nil {
			t.Error("an invite was used twice")
		}
	}))
}
