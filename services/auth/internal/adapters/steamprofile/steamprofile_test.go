package steamprofile

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAvatar(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, body, want string
	}{
		{"avatar", `{"response":{"players":[{"avatarfull":"https://avatars.steamstatic.com/a_full.jpg"}]}}`, "https://avatars.steamstatic.com/a_full.jpg"},
		{"no such account", `{"response":{"players":[]}}`, ""},
		{"not https", `{"response":{"players":[{"avatarfull":"javascript:alert(1)"}]}}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/ISteamUser/GetPlayerSummaries/v2/" || r.URL.Query().Get("steamids") != "76561197960287930" || r.URL.Query().Get("key") != "k" {
					http.Error(w, "bad request", http.StatusBadRequest)
					return
				}

				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			got, err := New(srv.URL, "k", time.Second).Avatar(context.Background(), 76561197960287930)
			if err != nil || got != tc.want {
				t.Fatalf("Avatar() = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestAvatarKeyNotInError(t *testing.T) {
	t.Parallel()

	_, err := New("http://127.0.0.1:1", "secret-key", time.Second).Avatar(context.Background(), 1)
	if err == nil {
		t.Fatal("want an error")
	}

	if got := err.Error(); strings.Contains(got, "secret-key") {
		t.Fatalf("error %q names the key", got)
	}
}

// An answer Steam does not give as it should is an error: a status other than 200, a body that is
// not its JSON, and a base address that is no address at all.
func TestAvatarRefusesABadAnswer(t *testing.T) {
	t.Parallel()

	for name, handler := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusForbidden) },
		"json":   func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) },
	} {
		srv := httptest.NewServer(handler)
		_, err := New(srv.URL, "k", time.Second).Avatar(context.Background(), 1)
		srv.Close()

		if err == nil {
			t.Errorf("%s: want an error", name)
		}
	}

	if _, err := New("http://bad\x7fhost", "k", time.Second).Avatar(context.Background(), 1); err == nil {
		t.Error("a bad base address: want an error")
	}
}
