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

// IGDB names a rating by organization and rating_category since 2026-11.
func TestGetRatingPEGI(t *testing.T) {
	t.Parallel()

	var asked string

	// As IGDB answers for Hollow Knight, the rating in digits.
	answer := `[{"id":23050,"rating_category":{"id":9,"rating":"7"}}]`
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = r.URL.Path + " " + string(body) + " " + r.Header.Get("Client-ID")
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(site.Close)

	c := &Client{config: &Config{ClientID: "id", APIToken: "token", QueryTimeout: time.Second}, http: site.Client(), api: site.URL + "/"}

	age, err := c.GetRatingPEGI(context.Background(), &igdb.Game{AgeRatings: []int{5, 6}})
	require.NoError(t, err)
	assert.Equal(t, "7+", age)
	assert.Equal(t, "/age_ratings fields rating_category.rating; where id = (5,6) & organization = 2; limit 10; id", asked)

	answer = `[]`
	age, err = c.GetRatingPEGI(context.Background(), &igdb.Game{AgeRatings: []int{5}})
	require.NoError(t, err)
	assert.Equal(t, "unknown", age, "a game without a PEGI rating")

	age, err = c.GetRatingPEGI(context.Background(), &igdb.Game{})
	require.NoError(t, err)
	assert.Equal(t, "unknown", age)
}

func TestPegiAge(t *testing.T) {
	t.Parallel()

	for rating, age := range map[string]string{"Three": "3+", "eighteen": "18+", "PEGI 16": "16+", "7": "7+", "RP": "", "": ""} {
		assert.Equal(t, age, pegiAge(rating), rating)
	}
}

func TestGetTimeToBeat(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		body   string
		status int
		want   [3]uint32
	}{
		{`[{"hastily":1800,"normally":3600,"completely":7200}]`, http.StatusOK, [3]uint32{1800, 3600, 7200}},
		{`[{"normally":90}]`, http.StatusOK, [3]uint32{0, 90, 0}},
		{`[]`, http.StatusOK, [3]uint32{}},
		{"", http.StatusTooManyRequests, [3]uint32{}},
	} {
		site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/game_time_to_beats", r.URL.Path)
			assert.Equal(t, "id", r.Header.Get("Client-ID"))
			assert.Equal(t, "Bearer token", r.Header.Get("Authorization"))
			assert.Equal(t, "fields hastily,normally,completely; where game_id = 123; limit 1;", string(body))
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		t.Cleanup(site.Close)
		client := &Client{config: &Config{ClientID: "id", APIToken: "token", QueryTimeout: time.Second}, http: site.Client(), api: site.URL + "/"}
		main, extras, complete := client.GetTimeToBeat(t.Context(), 123)
		assert.Equal(t, tc.want, [3]uint32{main, extras, complete})
		main, extras, complete = client.GetTimeToBeat(t.Context(), 0)
		assert.Equal(t, [3]uint32{}, [3]uint32{main, extras, complete})
	}
}
