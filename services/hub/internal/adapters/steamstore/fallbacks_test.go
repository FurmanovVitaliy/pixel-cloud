package steamstore

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const noCritics = `{"2827200":{"success":true,"data":{"type":"game","name":"MIMESIS","required_age":0,
	"ratings":{"dejus":{"rating":"16"},"steam_germany":{"rating":"16"},"usk":{"rating":"BANNED"}}}}}`

// A game without a critics' score and without an age limit gets its reviews' and its boards'.
func TestDescribeAppFallsBackToReviewsAndBoards(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		status int
		body   string
		rating float32
	}{
		"reviews": {200, `{"response":{"store_items":[{"appid":2827200,"reviews":{"summary_filtered":{"review_count":8991,"percent_positive":84}}}]}}`, 84},
		"too few": {200, `{"response":{"store_items":[{"appid":2827200,"reviews":{"summary_filtered":{"review_count":3,"percent_positive":100}}}]}}`, 0},
		"none":    {200, `{"response":{}}`, 0},
		"no json": {200, `<html>`, 0},
		"refused": {http.StatusForbidden, `{}`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/IStoreBrowseService/GetItems/v1/", r.URL.Path)
				assert.Contains(t, r.URL.Query().Get("input_json"), `"appid":2827200`)
				w.WriteHeader(test.status)

				_, _ = w.Write([]byte(test.body))
			}))
			t.Cleanup(api.Close)

			c := storeAnswering(t, noCritics)
			c.apiBaseURL = api.URL

			game, found, err := c.DescribeApp(context.Background(), 2827200)
			require.NoError(t, err)
			require.True(t, found)
			assert.InDelta(t, test.rating, game.Rating, 1e-6)
			assert.Equal(t, "16+", game.AgeRating)
		})
	}
}

func TestReviews_BadAddress(t *testing.T) {
	t.Parallel()

	c := storeAnswering(t, noCritics)
	assert.Zero(t, c.reviews(context.Background(), 1), "no answer")

	c.apiBaseURL = "http://bad\x7f"
	assert.Zero(t, c.reviews(context.Background(), 1))
}

// PEGI goes first, and a game without boards comes with an empty list in the place of the object.
func TestBoardAge(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]string{
		`{"steam_germany":{"rating":"16"},"pegi":{"rating":"12"}}`: "12+",
		`{"steam_germany":{"rating":"0"}}`:                         "",
		`{"dejus":{"rating":"14"}}`:                                "",
		`[]`:                                                       "",
		`null`:                                                     "",
		``:                                                         "",
	} {
		assert.Equal(t, want, boardAge(json.RawMessage(raw)), raw)
	}
}
