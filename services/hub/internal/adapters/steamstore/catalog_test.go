package steamstore

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// storeAnswering is the store answering body; its image server has the portrait cover of
// Hollow Knight (367520) only.
func storeAnswering(t *testing.T, body string) *Catalog {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			if r.URL.Path != "/steam/apps/367520/library_600x900.jpg" {
				w.WriteHeader(http.StatusNotFound)
			}

			return
		}

		assert.Equal(t, "/api/appdetails", r.URL.Path)
		assert.Equal(t, "english", r.URL.Query().Get("l"))

		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	c := NewCatalog(server.URL, "english", time.Second)
	c.coverBaseURL = server.URL
	c.apiBaseURL = "http://127.0.0.1:1"

	return c
}

func TestDescribeAppTakesTheGame(t *testing.T) {
	t.Parallel()
	c := storeAnswering(t, `{"367520":{"success":true,"data":{"type":"game","name":"Hollow Knight",
		"required_age":"0","short_description":"Forge your own path.","header_image":"https://img/h.jpg",
		"developers":["Team Cherry"],"publishers":["Team Cherry"],"metacritic":{"score":87},
		"genres":[{"description":"Action"},{"description":"Indie"}],
		"screenshots":[{"path_full":"a"},{"path_full":"b"},{"path_full":"c"},{"path_full":"d"},{"path_full":"e"},{"path_full":"f"}],
		"release_date":{"date":"24 Feb, 2017"}}}}`)

	game, found, err := c.DescribeApp(context.Background(), 367520)

	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "Hollow Knight", game.Name)
	assert.Equal(t, uint32(367520), game.SteamAppID)
	assert.Equal(t, "https://store.steampowered.com/app/367520", game.URL)
	assert.Equal(t, int32(2017), game.ReleaseDate)
	assert.InDelta(t, float32(87), game.Rating, 1e-6)
	assert.Empty(t, game.AgeRating)
	assert.Equal(t, []string{"Action", "Indie"}, game.Genres)
	assert.Len(t, game.Screenshots, maxScreenshots)
	assert.Equal(t, "https://img/h.jpg", game.Screenshots[0], "the wide header first, for the banner")
	assert.Equal(t, c.coverBaseURL+"/steam/apps/367520/library_600x900.jpg", game.Poster)
}

// New apps keep their covers under hashed paths: the image server has none at the plain one,
// and the card is left without a poster for IGDB's to take its place.
func TestDescribeAppLeavesNoPosterWithoutCover(t *testing.T) {
	t.Parallel()
	c := storeAnswering(t, `{"3949040":{"success":true,"data":{"type":"game","name":"RV There Yet?"}}}`)

	game, found, err := c.DescribeApp(context.Background(), 3949040)

	require.NoError(t, err)
	require.True(t, found)
	assert.Empty(t, game.Poster)
}

// Tools, soundtracks and apps the store does not know are not games of the library.
func TestDescribeAppSkipsWhatIsNotAGame(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"tool":    `{"1493710":{"success":true,"data":{"type":"tool","name":"Proton Experimental"}}}`,
		"unknown": `{"1":{"success":false}}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, found, err := storeAnswering(t, body).DescribeApp(context.Background(), 1493710)
			require.NoError(t, err)
			assert.False(t, found)
		})
	}
}

func TestAgeRatingTakesNumberOrString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "18+", ageRating(float64(18)))
	assert.Equal(t, "16+", ageRating("16"))
	assert.Empty(t, ageRating(nil))
}

// An image server that cannot tell does not cost the card its cover.
func TestDescribeAppKeepsCoverWhenImageServerIsDown(t *testing.T) {
	t.Parallel()
	c := storeAnswering(t, `{"3949040":{"success":true,"data":{"type":"game","name":"RV There Yet?"}}}`)
	c.coverBaseURL = "http://127.0.0.1:1"

	game, found, err := c.DescribeApp(context.Background(), 3949040)

	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "http://127.0.0.1:1/steam/apps/3949040/library_600x900.jpg", game.Poster)
}
