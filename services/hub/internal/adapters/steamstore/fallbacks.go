package steamstore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// DefaultAPIBaseURL is Steam's Web API; the part of it asked here needs no key.
const DefaultAPIBaseURL = "https://api.steampowered.com"

// minReviews is how many reviews make a rating. Steam gives a game no score below it either.
const minReviews = 10

// ageBoards are the boards of the store's answer that name an age, the closest to PEGI first. Most
// small games have never been to PEGI and have only the age Steam itself gives them for Germany.
var ageBoards = []string{"pegi", "usk", "steam_germany"}

// boardAge returns the age of the first board that has one. The store sends the boards as an object,
// or as an empty list for a game without any.
func boardAge(raw json.RawMessage) string {
	var boards map[string]struct {
		Rating any `json:"rating"`
	}
	if json.Unmarshal(raw, &boards) != nil {
		return ""
	}

	for _, board := range ageBoards {
		if age := ageRating(boards[board].Rating); age != "" {
			return age
		}
	}

	return ""
}

// reviews returns the share of the game's Steam reviews that are positive, 0 to 100: the rating of a
// game the critics passed by. 0 is no rating, and so is any failure: it is not a reason to lose the
// game.
func (c *Catalog) reviews(ctx context.Context, appID uint32) float32 {
	question := fmt.Sprintf(`{"ids":[{"appid":%d}],"context":{"language":"english","country_code":"US"},"data_request":{"include_reviews":true}}`, appID)
	address := c.apiBaseURL + "/IStoreBrowseService/GetItems/v1/?" + url.Values{"input_json": {question}}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return 0
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()

	var answer struct {
		Response struct {
			Items []struct {
				AppID   uint32 `json:"appid"`
				Reviews struct {
					Summary struct {
						Count    int     `json:"review_count"`
						Positive float32 `json:"percent_positive"`
					} `json:"summary_filtered"`
				} `json:"reviews"`
			} `json:"store_items"`
		} `json:"response"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&answer) != nil {
		return 0
	}

	for _, item := range answer.Response.Items {
		if item.AppID == appID && item.Reviews.Summary.Count >= minReviews {
			return item.Reviews.Summary.Positive
		}
	}

	return 0
}
