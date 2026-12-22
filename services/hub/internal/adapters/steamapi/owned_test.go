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
