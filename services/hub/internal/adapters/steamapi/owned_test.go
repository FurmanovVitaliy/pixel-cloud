package steamapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	lib, err := api(t, `{"response":{"game_count":2,"games":[{"appid":620,"playtime_forever":5,"rtime_last_played":1751000000},{"appid":367520}]}}`).
		OwnedGames(context.Background(), 76561197960287930)
	require.NoError(t, err)
	assert.True(t, lib.Visible)
	assert.Equal(t, []uint32{620, 367520}, lib.AppIDs)
	assert.Len(t, lib.Playtime, 1)
	assert.EqualValues(t, 300000, lib.Playtime[620].PlayedMS)
	assert.EqualValues(t, 1751000000000, lib.Playtime[620].LastPlayedAtMS)
	assert.True(t, lib.Owns(620))
	assert.False(t, lib.Owns(70))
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/ISteamUserStats/GetPlayerAchievements/v1/", r.URL.Path)
		assert.Equal(t, "the-key", r.URL.Query().Get("key"))
		assert.Equal(t, "76561197960287930", r.URL.Query().Get("steamid"))
		assert.Equal(t, "english", r.URL.Query().Get("l"))

		switch r.URL.Query().Get("appid") {
		case "620":
			_, _ = w.Write([]byte(`{"playerstats":{"success":true,"achievements":[
        {"name":"Locked","achieved":0},
        {"name":"First","achieved":1,"unlocktime":5},
        {"name":"Newest","achieved":1,"unlocktime":31},
        {"name":"Third","achieved":1,"unlocktime":18},
        {"apiname":"Second","achieved":1,"unlocktime":19}
      ]}}`))
		case "1":
			_, _ = w.Write([]byte(`{"playerstats":{"success":true}}`))
		case "2":
			_, _ = w.Write([]byte(`{"playerstats":{"success":false}}`))
		case "3":
			_, _ = w.Write([]byte("bad json"))
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "the-key", time.Second)

	const account = 76561197960287930

	got, err := c.Achievements(t.Context(), account, 620)
	require.NoError(t, err)
	assert.EqualValues(t, 5, got.Total)
	assert.EqualValues(t, 4, got.Unlocked)
	require.Len(t, got.Recent, 3)
	assert.Equal(t, "Newest", got.Recent[0].Name)
	assert.EqualValues(t, 31, got.Recent[0].UnlockedAt)
	assert.Equal(t, "Second", got.Recent[1].Name)
	assert.Equal(t, "Third", got.Recent[2].Name)

	got, err = c.Achievements(t.Context(), account, 1)
	require.NoError(t, err)
	assert.Zero(t, got.Total)

	for _, id := range []uint32{2, 3, 4} {
		got, err = c.Achievements(t.Context(), account, id)
		require.Error(t, err)
		assert.Nil(t, got)
		assert.NotContains(t, err.Error(), "the-key")
	}

	_, err = New("::", "the-key", time.Second).Achievements(t.Context(), account, 620)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "the-key")
}
