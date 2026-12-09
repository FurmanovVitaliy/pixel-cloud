//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"testing"
)

// route is one row of the access matrix (.internal roadmap 2.5B-1): who may call it.
type route struct {
	method, path string
	who          string // "player" or "admin"
	// changes marks a call that would end the caller's own login or sessions: not made as the player.
	changes bool
}

var matrix = []route{
	{"GET", "/auth/me", "player", false},
	{"POST", "/auth/logout", "player", true},
	{"GET", "/auth/sessions?app_id=1", "player", false},
	{"POST", "/auth/revoke-session", "player", false},
	{"POST", "/auth/revoke-app-sessions", "player", true},
	{"POST", "/auth/revoke-all-sessions", "player", true},
	{"POST", "/auth/change-password", "player", false},
	{"POST", "/auth/verify-email", "player", false},
	{"POST", "/auth/verify-email/resend", "player", false},
	{"POST", "/auth/steam/link", "player", false},
	{"POST", "/auth/steam/unlink", "player", false},
	{"POST", "/auth/tv-login/claim", "player", false},
	{"POST", "/auth/tv-login/finish", "player", false},
	{"GET", "/games", "player", false},
	{"GET", "/games/00000000-0000-0000-0000-000000000001", "player", false},
	{"POST", "/games/steam/refresh", "player", false},
	{"POST", "/stations/install-code", "player", false},
	{"POST", "/play/end", "player", false},
	{"GET", "/play/current", "player", false},
	{"GET", "/play/stats", "player", false},
	{"GET", "/play/ice-servers", "player", false},
	{"GET", "/play/keys", "player", false},
	{"POST", "/play/keys/devices", "player", false},
	{"POST", "/play/keys/devices/remove", "player", false},
	{"POST", "/play/keys/next", "player", false},
	{"POST", "/play/keys/steam-sign-in", "player", false},
	{"POST", "/auth/admin/block-user", "admin", false},
	{"POST", "/auth/admin/invites", "admin", false},
	{"GET", "/auth/admin/invites?app_id=1", "admin", false},
	{"POST", "/auth/admin/invites/revoke", "admin", false},
}

// anonymousNot401 are the rows that refuse an anonymous caller with 400 before they check who it
// is (.internal notes/defects.md); none is left.
var anonymousNot401 = map[string]bool{}

// call makes the request as the site does: auth's routes name the application (appId) the login is
// for, and a login is checked against it.
// playerNot403 are the admin's rows that refuse a player with 400 before they check the role
// (.internal notes/defects.md); none is left.
var playerNot403 = map[string]bool{}

func call(s *site, r route) (int, error) {
	body := ""
	if r.method == "POST" {
		body = `{"appId":1}`
	}

	return s.raw(r.method, r.path, s.url, "application/json", body)
}

// TestAccessMatrix calls each route of the matrix as an anonymous caller, a player and an admin:
// an anonymous caller is refused everything, a player the admin's routes, and a player cannot touch
// another player's login.
//
//nolint:paralleltest // one stack, step by step
func TestAccessMatrix(t *testing.T) {
	env := smokeEnv(t)

	siteOf := func(t *testing.T) *site {
		t.Helper()

		s, err := newSite(env.site, filepath.Join(env.dir, "ca", "rootCA.pem"))
		if err != nil {
			t.Fatal(err)
		}

		return s
	}

	anon, player, other, admin := siteOf(t), siteOf(t), siteOf(t), siteOf(t)
	registerPlayer(t, env, player)
	registerPlayer(t, env, other)
	registerPlayer(t, env, admin, "-admin")

	for _, r := range matrix {
		name := r.method + " " + r.path

		t.Run("anonymous "+name, func(t *testing.T) {
			code, err := call(anon, r)
			if err != nil {
				t.Fatal(err)
			}

			switch {
			case code/100 == 2:
				t.Errorf("an anonymous caller got %d", code)
			case anonymousNot401[name]:
				if code != http.StatusBadRequest {
					t.Errorf("got %d: the known 400 changed; update anonymousNot401", code)
				}
			case code != http.StatusUnauthorized:
				t.Errorf("an anonymous caller got %d, want 401", code)
			}
		})

		if r.who == "admin" {
			t.Run("player "+name, func(t *testing.T) {
				code, err := call(player, r)
				if err != nil {
					t.Fatal(err)
				}

				switch {
				case code/100 == 2:
					t.Errorf("a player got %d on an admin's route", code)
				case playerNot403[name]:
					if code != http.StatusBadRequest {
						t.Errorf("got %d: the known 400 changed; update playerNot403", code)
					}
				case code != http.StatusForbidden:
					t.Errorf("a player got %d on an admin's route, want 403", code)
				}
			})
		}

		if r.changes {
			continue
		}

		caller := player
		if r.who == "admin" {
			caller = admin
		}

		t.Run(r.who+" "+name, func(t *testing.T) {
			code, err := call(caller, r)
			if err != nil {
				t.Fatal(err)
			}

			if code == http.StatusUnauthorized || code == http.StatusForbidden {
				t.Errorf("a %s was refused with %d", r.who, code)
			}
		})
	}

	t.Run("a player cannot end another player's login", func(t *testing.T) {
		var sessions struct {
			Sessions []struct {
				ID string `json:"sessionId"`
			} `json:"sessions"`
		}

		if err := player.get("/auth/sessions?app_id=1", &sessions); err != nil || len(sessions.Sessions) == 0 {
			t.Fatalf("the player's sessions: %v %v", sessions, err)
		}

		theirs := sessions.Sessions[0].ID
		if !regexp.MustCompile(`\S`).MatchString(theirs) {
			t.Fatalf("no session id in %v", sessions)
		}

		code, err := other.raw("POST", "/auth/revoke-session", other.url, "application/json",
			fmt.Sprintf(`{"sessionId":%q,"appId":1}`, theirs))
		if err != nil {
			t.Fatal(err)
		}

		if code/100 == 2 {
			t.Errorf("another player revoked the player's session: %d", code)
		}

		if err := player.get("/auth/me", nil); err != nil {
			t.Errorf("the player was logged out by another: %v", err)
		}
	})
}
