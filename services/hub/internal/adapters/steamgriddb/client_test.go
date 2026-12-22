package steamgriddb

import (
	"context"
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
