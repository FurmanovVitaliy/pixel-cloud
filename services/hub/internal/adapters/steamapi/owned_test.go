package steamapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
)

func api(t *testing.T, body string) *Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/IPlayerService/GetOwnedGames/v1/", r.URL.Path)
		assert.Equal(t, "the-key", r.URL.Query().Get("key"))
		assert.Equal(t, "76561197960287930", r.URL.Query().Get("steamid"))

		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return New(server.URL, "the-key", time.Second)
}

func TestOwnedGames(t *testing.T) {
	t.Parallel()
	lib, err := api(t, `{"response":{"game_count":2,"games":[{"appid":620,"playtime_forever":125,"rtime_last_played":1734500000},{"appid":367520}]}}`).
		OwnedGames(context.Background(), 76561197960287930)
	require.NoError(t, err)
	assert.True(t, lib.Visible)
	assert.Equal(t, []uint32{620, 367520}, lib.AppIDs)
	assert.True(t, lib.Owns(620))
	assert.False(t, lib.Owns(70))
	assert.Equal(t, uint32(125), lib.Activity[620].PlayedMinutes)
	assert.Equal(t, int64(1734500000), lib.Activity[620].LastPlayedAt)
	_, hasZero := lib.Activity[367520]
	assert.False(t, hasZero)
}

// A profile that hides its games answers an empty response: nothing is known, which is not
// the same as owning nothing.
func TestOwnedGames_HiddenProfile(t *testing.T) {
	t.Parallel()
	lib, err := api(t, `{"response":{}}`).OwnedGames(context.Background(), 76561197960287930)
	require.NoError(t, err)
	assert.False(t, lib.Visible)

	lib, err = api(t, `{"response":{"game_count":0}}`).OwnedGames(context.Background(), 76561197960287930)
	require.NoError(t, err)
	assert.True(t, lib.Visible, "a visible profile without games")
}

// The key is in the request's address: an error must not carry it into the logs.
func TestOwnedGames_ErrorHasNoKey(t *testing.T) {
	t.Parallel()

	c := New("http://127.0.0.1:1", "the-key", 100*time.Millisecond)
	_, err := c.OwnedGames(context.Background(), 1)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "the-key")
}

func TestAchievements(t *testing.T) {
	t.Parallel()

	var gameCalls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		assert.Equal(t, "the-key", q.Get("key"))

		switch r.URL.Path {
		case "/ISteamUserStats/GetSchemaForGame/v2/":
			assert.Empty(t, q.Get("steamid"))
			gameCalls.Add(1)

			_, _ = w.Write([]byte(`{"game":{"availableGameStats":{"achievements":[
        {"name":"A","icon":"http://s/a.jpg","icongray":"https://s/a0.jpg"}]}}}`))

			return
		case "/ISteamUserStats/GetGlobalAchievementPercentagesForApp/v2/":
			assert.Empty(t, q.Get("steamid"))
			gameCalls.Add(1)

			if q.Get("gameid") == "5" {
				w.WriteHeader(http.StatusForbidden)
				return
			}

			_, _ = w.Write([]byte(`{"achievementpercentages":{"achievements":[{"name":"A","percent":"13.3"},{"name":"B","percent":40}]}}`))

			return
		}

		assert.Equal(t, "/ISteamUserStats/GetPlayerAchievements/v1/", r.URL.Path)
		assert.Equal(t, "76561197960287930", q.Get("steamid"))
		assert.Equal(t, "english", q.Get("l"))

		switch q.Get("appid") {
		case "620", "5":
			_, _ = w.Write([]byte(`{"playerstats":{"success":true,"achievements":[
        {"apiname":"A","name":"First","description":"Do it","achieved":1,"unlocktime":5},
        {"apiname":"B","achieved":0},
        {"apiname":"C","name":"Third","achieved":0}
      ]}}`))
		case "1":
			_, _ = w.Write([]byte(`{"playerstats":{"success":true}}`))
		case "2":
			_, _ = w.Write([]byte(`{"playerstats":{"success":false}}`))
		case "3":
			_, _ = w.Write([]byte("bad json"))
		case "6":
			w.WriteHeader(http.StatusBadRequest)

			_, _ = w.Write([]byte(`{"playerstats":{"error":"Requested app has no stats","success":false}}`))
		case "7":
			w.WriteHeader(http.StatusForbidden)

			_, _ = w.Write([]byte(`{"playerstats":{"error":"Profile is not public","success":false}}`))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "the-key", time.Second)

	const account = 76561197960287930

	share := func(v float32) *float32 { return &v }
	want := &steam.Achievements{Total: 3, Unlocked: 1, Items: []steam.Achievement{
		{
			Name: "First", Description: "Do it", Unlocked: true, UnlockedAt: 5,
			Icon: "https://s/a.jpg", IconLocked: "https://s/a0.jpg", Rarity: share(13.3),
		},
		{Name: "B", Rarity: share(40)},
		{Name: "Third"},
	}}

	// What is the same for all players is asked once.
	for range 2 {
		got, err := c.Achievements(t.Context(), account, 620)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}

	assert.EqualValues(t, 2, gameCalls.Load())

	// Without the shares the list is still whole, and they are asked for again.
	for range 2 {
		got, err := c.Achievements(t.Context(), account, 5)
		require.NoError(t, err)
		require.Len(t, got.Items, 3)
		assert.Equal(t, "https://s/a.jpg", got.Items[0].Icon)
		assert.Nil(t, got.Items[0].Rarity)
	}

	assert.EqualValues(t, 6, gameCalls.Load())

	// A game with none is told apart from a profile that hides them.
	for _, id := range []uint32{1, 6} {
		got, err := c.Achievements(t.Context(), account, id)
		require.NoError(t, err)
		assert.Zero(t, got.Total)
	}

	for _, id := range []uint32{2, 3, 4, 7} {
		got, err := c.Achievements(t.Context(), account, id)
		require.Error(t, err)
		assert.Nil(t, got)
		assert.NotContains(t, err.Error(), "the-key")
	}

	_, err := New("::", "the-key", time.Second).Achievements(t.Context(), account, 620)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "the-key")
}

// The API names Valheim's icons at the old address, which answers 404 for them.
func TestIconAddress(t *testing.T) {
	t.Parallel()

	for given, want := range map[string]string{
		"https://steamcdn-a.akamaihd.net/steamcommunity/public/images/apps/892970/ab.jpg": "https://shared.akamai.steamstatic.com/community_assets/images/apps/892970/ab.jpg",
		"http://steamcdn-a.akamaihd.net/steamcommunity/public/images/apps/440/cd.jpg":     "https://shared.akamai.steamstatic.com/community_assets/images/apps/440/cd.jpg",
		"http://s/a.jpg": "https://s/a.jpg",
		"":               "",
	} {
		assert.Equal(t, want, iconAddress(given))
	}
}
