//nolint:staticcheck // ST1003: the package's name, as in igdb.go
package igdbClient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Henry-Sarabia/igdb/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A key art with the game's logo stood in the game page's carousel, cut by its frame.
func TestGetArtworkURLs(t *testing.T) {
	t.Parallel()

	var asked string

	answer, status := "", http.StatusOK
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = r.URL.Path + " " + string(body)

		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(site.Close)

	c := &Client{config: &Config{ClientID: "id", APIToken: "token", QueryTimeout: time.Second}, http: site.Client(), api: site.URL + "/"}
	game := &igdb.Game{Artworks: []int{9, 3, 5, 7, 4}}

	answer = `[
		{"id":3,"url":"//i/with.jpg","image_type":{"id":2,"name":"Key art with logo"}},
		{"id":4,"url":"//i/art.jpg","image_type":{"id":1,"name":"Artwork"}},
		{"id":5,"url":"//i/clean.jpg","image_type":{"id":3,"name":"Key art without logo"}},
		{"id":7,"url":"//i/map.jpg","image_type":{"id":4,"name":"Infographic"}},
		{"id":9,"url":"//i/untyped.jpg"}
	]`
	urls, err := c.GetArtworkURLs(context.Background(), game, 5)
	require.NoError(t, err)
	assert.Equal(t, []string{"//i/clean.jpg", "//i/art.jpg", "//i/untyped.jpg"}, urls)
	assert.Equal(t, "/artworks fields url,image_type.name; where id = (9,3,5,7,4); limit 5;", asked)

	urls, err = c.GetArtworkURLs(context.Background(), game, 1)
	require.NoError(t, err)
	assert.Equal(t, []string{"//i/clean.jpg"}, urls, "the limit counts the pictures kept")

	asked = ""
	urls, err = c.GetArtworkURLs(context.Background(), &igdb.Game{}, 5)
	require.NoError(t, err)
	assert.Empty(t, urls)
	assert.Empty(t, asked, "a game without artworks asks nothing")

	status = http.StatusTooManyRequests
	_, err = c.GetArtworkURLs(context.Background(), game, 5)
	require.Error(t, err)
}
