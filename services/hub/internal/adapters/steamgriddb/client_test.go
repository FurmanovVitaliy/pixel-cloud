package steamgriddb

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogoForSteamApp_SelectsBestOfficialEnglishLogo(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer test-sgdb-key", r.Header.Get("Authorization"))
		assert.Equal(t, "/api/v2/logos/steam/3527290", r.URL.Path)
		assert.Equal(t, "official,white,custom", r.URL.Query().Get("styles"))

		_, _ = w.Write([]byte(`{
			"success": true,
			"data": [
				{"style":"custom","mime":"image/png","language":"en","score":99,"width":1000,"url":"https://cdn2.steamgriddb.com/logo/custom.png"},
				{"style":"official","mime":"image/png","language":"ru","score":50,"width":1000,"url":"https://cdn2.steamgriddb.com/logo/ru.png"},
				{"style":"official","mime":"image/png","language":"en","score":12,"width":1200,"url":"https://cdn2.steamgriddb.com/logo/official-en.png"},
				{"style":"official","mime":"image/png","language":"en","score":100,"nsfw":true,"url":"https://cdn2.steamgriddb.com/logo/nsfw.png"}
			]
		}`))
	}))
	t.Cleanup(srv.Close)

	logo, err := New(srv.URL, "test-sgdb-key", time.Second).LogoForSteamApp(context.Background(), 3527290)
	require.NoError(t, err)
	assert.Equal(t, "https://cdn2.steamgriddb.com/logo/official-en.png", logo)
}

func TestLogoForName_SearchesAndFetchesLogo(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/search/autocomplete/Hollow Knight":
			_, _ = w.Write([]byte(`{"success":true,"data":[{"id":1,"name":"Hollow Knight: Silksong","verified":true},{"id":42,"name":"Hollow Knight","verified":true}]}`))
		case "/api/v2/logos/game/42":
			_, _ = w.Write([]byte(`{"success":true,"data":[{"style":"white","mime":"image/webp","language":"en","upvotes":8,"width":900,"url":"https://cdn2.steamgriddb.com/logo/hk.webp"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	logo, err := New(srv.URL, "k", time.Second).LogoForName(context.Background(), "Hollow Knight")
	require.NoError(t, err)
	assert.Equal(t, "https://cdn2.steamgriddb.com/logo/hk.webp", logo)
}

type stubSteamCatalog struct {
	game library.Game
}

func (s stubSteamCatalog) DescribeApp(context.Context, uint32) (library.Game, bool, error) {
	return s.game, true, nil
}

func TestSteamCatalog_DegradesGracefullyOnError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	cat := SteamCatalog{
		Next:   stubSteamCatalog{game: library.Game{Name: "Valheim", SteamAppID: 892970}},
		Client: New(srv.URL, "k", time.Second),
		Log:    slog.New(slog.DiscardHandler),
	}

	game, found, err := cat.DescribeApp(context.Background(), 892970)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "Valheim", game.Name)
	assert.Empty(t, game.Logo)
}

func TestLogoForSteamApp_GivesNoLogoWhenSteamGridDBHasNone(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]func(http.ResponseWriter){
		"not found":   func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) },
		"no success":  func(w http.ResponseWriter) { _, _ = w.Write([]byte(`{"success":false}`)) },
		"no fit logo": func(w http.ResponseWriter) { _, _ = w.Write([]byte(`{"success":true,"data":[{"url":""}]}`)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { answer(w) }))
			t.Cleanup(srv.Close)

			logo, err := New(srv.URL, "k", time.Second).LogoForSteamApp(context.Background(), 70)
			require.NoError(t, err)
			assert.Empty(t, logo)
		})
	}

	logo, err := New("http://127.0.0.1:1", "k", time.Second).LogoForSteamApp(context.Background(), 0)
	require.NoError(t, err)
	assert.Empty(t, logo, "no app id asks nothing")
}

func TestLogoForSteamApp_TellsWhatWentWrong(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]func(http.ResponseWriter){
		"refused":  func(w http.ResponseWriter) { w.WriteHeader(http.StatusUnauthorized) },
		"not json": func(w http.ResponseWriter) { _, _ = w.Write([]byte(`<html>`)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { answer(w) }))
			t.Cleanup(srv.Close)

			_, err := New(srv.URL, "k", time.Second).LogoForSteamApp(context.Background(), 70)
			require.Error(t, err)
		})
	}

	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	_, err := New(closed.URL, "k", time.Second).LogoForSteamApp(context.Background(), 70)
	require.Error(t, err, "no answer")

	_, err = New("http://bad\x7fhost", "k", time.Second).LogoForSteamApp(context.Background(), 70)
	require.Error(t, err, "no request")
}

func TestLogoForName_GivesNoLogoWhenTheSearchFindsNone(t *testing.T) {
	t.Parallel()

	for name, search := range map[string]string{
		"no success":  `{"success":false}`,
		"no games":    `{"success":true,"data":[]}`,
		"no game id":  `{"success":true,"data":[{"id":0,"name":"Other"}]}`,
		"no logos":    `{"success":true,"data":[{"id":7,"name":"Other"}]}`,
		"logos error": `{"success":true,"data":[{"id":8,"name":"Other"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/search/autocomplete/Valheim":
					_, _ = w.Write([]byte(search))
				case "/api/v2/logos/game/8":
					w.WriteHeader(http.StatusInternalServerError)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(srv.Close)

			logo, err := New(srv.URL, "k", time.Second).LogoForName(context.Background(), " Valheim ")
			if name == "logos error" {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			assert.Empty(t, logo)
		})
	}

	logo, err := New("http://127.0.0.1:1", "k", time.Second).LogoForName(context.Background(), "  ")
	require.NoError(t, err)
	assert.Empty(t, logo, "no name asks nothing")
}

func TestPickGameID_TakesTheSameNameThenAVerifiedGameThenTheFirst(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 2, pickGameID("portal", []searchItem{{ID: 1, Name: "Portal 2", Verified: true}, {ID: 2, Name: "Portal"}}))
	assert.Equal(t, 4, pickGameID("portal", []searchItem{{ID: 3, Name: "Portal 2"}, {ID: 4, Name: "Portal RTX", Verified: true}}))
	assert.Equal(t, 5, pickGameID("portal", []searchItem{{ID: 5, Name: "Portal 2"}, {ID: 6, Name: "Portal RTX"}}))
}

func TestPickLogo_PrefersStyleThenLanguageThenScoreThenWidth(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		items []logoItem
		want  string
	}{
		"unfit ones are passed over": {items: []logoItem{
			{URL: "humor", Humor: true}, {URL: "epilepsy", Epilepsy: true}, {URL: "svg", Mime: "image/svg+xml"},
		}},
		"official over white over custom over none": {items: []logoItem{
			{URL: "none", Style: "other"}, {URL: "custom", Style: "custom"}, {URL: "white", Style: "white"},
		}, want: "white"},
		"English or neutral over localized": {items: []logoItem{
			{URL: "de", Style: "official", Language: "de"}, {URL: "neutral", Style: "official"},
		}, want: "neutral"},
		"votes count when there is no score": {items: []logoItem{
			{URL: "liked", Upvotes: 5, Downvotes: 1}, {URL: "scored", Score: 3},
		}, want: "liked"},
		"the wider one when all else ties": {items: []logoItem{
			{URL: "narrow", Width: 600}, {URL: "wide", Width: 1200},
		}, want: "wide"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, pickLogo(tc.items))
		})
	}
}

type steamCatalogAnswer struct {
	game  library.Game
	found bool
	err   error
}

func (s steamCatalogAnswer) DescribeApp(context.Context, uint32) (library.Game, bool, error) {
	return s.game, s.found, s.err
}

type gameCatalogAnswer steamCatalogAnswer

func (g gameCatalogAnswer) Describe(context.Context, ...string) (library.Game, bool, error) {
	return g.game, g.found, g.err
}

// logoServer has a logo for Steam app 620 and for the game named "Valheim", and fails on app 500.
func logoServer(t *testing.T) *Client {
	t.Helper()

	logos := `{"success":true,"data":[{"url":"https://logo/%s.png"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/logos/steam/620":
			_, _ = fmt.Fprintf(w, logos, "portal")
		case "/api/v2/logos/steam/500":
			w.WriteHeader(http.StatusBadGateway)
		case "/api/v2/search/autocomplete/Valheim":
			_, _ = w.Write([]byte(`{"success":true,"data":[{"id":9,"name":"Valheim"}]}`))
		case "/api/v2/search/autocomplete/Broken":
			w.WriteHeader(http.StatusBadGateway)
		case "/api/v2/logos/game/9":
			_, _ = fmt.Fprintf(w, logos, "valheim")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	return New(srv.URL, "k", time.Second)
}

func TestSteamCatalog_FillsTheLogoBySteamAppThenByName(t *testing.T) {
	t.Parallel()

	client := logoServer(t)
	describe := func(next library.SteamCatalog, appID uint32, log *slog.Logger) library.Game {
		game, found, err := SteamCatalog{Next: next, Client: client, Log: log}.DescribeApp(context.Background(), appID)
		require.NoError(t, err)
		assert.True(t, found)

		return game
	}

	assert.Equal(t, "https://logo/portal.png", describe(steamCatalogAnswer{found: true}, 620, nil).Logo)
	assert.Equal(t, "https://logo/valheim.png", describe(steamCatalogAnswer{game: library.Game{Name: "Valheim"}, found: true}, 892970, nil).Logo)
	assert.Empty(t, describe(steamCatalogAnswer{game: library.Game{Name: "Broken"}, found: true}, 1, nil).Logo, "a failed search leaves no logo")
	assert.Empty(t, describe(steamCatalogAnswer{game: library.Game{Name: "Portal"}, found: true}, 500, nil).Logo, "a failure without a log leaves no logo")
	assert.Equal(t, "kept", describe(steamCatalogAnswer{game: library.Game{Logo: "kept"}, found: true}, 620, nil).Logo)

	_, found, err := SteamCatalog{Next: steamCatalogAnswer{err: assert.AnError}, Client: client}.DescribeApp(context.Background(), 620)
	require.ErrorIs(t, err, assert.AnError)
	assert.False(t, found)

	game, found, err := SteamCatalog{Next: steamCatalogAnswer{found: true}}.DescribeApp(context.Background(), 620)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Empty(t, game.Logo, "no client, no logo")
}

func TestGameCatalog_FillsTheLogoByName(t *testing.T) {
	t.Parallel()

	client := logoServer(t)
	describe := func(name string, log *slog.Logger) library.Game {
		game, found, err := GameCatalog{Next: gameCatalogAnswer{game: library.Game{Name: name}, found: true}, Client: client, Log: log}.
			Describe(context.Background(), name)
		require.NoError(t, err)
		assert.True(t, found)

		return game
	}

	assert.Equal(t, "https://logo/valheim.png", describe("Valheim", nil).Logo)
	assert.Empty(t, describe("Broken", slog.New(slog.DiscardHandler)).Logo, "a failure is logged and leaves no logo")
	assert.Empty(t, describe("Broken", nil).Logo, "a failure without a log leaves no logo")

	_, found, err := GameCatalog{Next: gameCatalogAnswer{err: assert.AnError}, Client: client}.Describe(context.Background(), "Valheim")
	require.ErrorIs(t, err, assert.AnError)
	assert.False(t, found)
}
