// Package steamapi asks the Steam Web API which games an account owns.
package steamapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
)

// DefaultBaseURL is the Steam Web API.
const DefaultBaseURL = "https://api.steampowered.com"

// maxResponseBytes caps the answer; a library of thousands of games is a few hundred KB.
const maxResponseBytes = 8 << 20

// Client implements steam.OwnedGamesAPI with the hub's Web API key.
type Client struct {
	baseURL string
	key     string
	client  *http.Client
}

// New creates a Steam Web API client.
func New(baseURL, key string, timeout time.Duration) *Client {
	return &Client{baseURL: baseURL, key: key, client: &http.Client{Timeout: timeout}}
}

type ownedGames struct {
	Response struct {
		GameCount *int `json:"game_count"`
		Games     []struct {
			AppID           uint32 `json:"appid"`
			PlaytimeForever uint32 `json:"playtime_forever"`
			RtimeLastPlayed int64  `json:"rtime_last_played"`
		} `json:"games"`
	} `json:"response"`
}

// OwnedGames returns the account's games. A profile that hides its games answers without
// game_count: the library is not visible.
func (c *Client) OwnedGames(ctx context.Context, steamID uint64) (steam.Library, error) {
	q := url.Values{
		"key":                       {c.key},
		"steamid":                   {strconv.FormatUint(steamID, 10)},
		"include_played_free_games": {"1"},
		"format":                    {"json"},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/IPlayerService/GetOwnedGames/v1/?"+q.Encode(), http.NoBody)
	if err != nil {
		return steam.Library{}, err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		// The error names the address, and with it the key: only the cause goes on.
		uerr := &url.Error{}
		if errors.As(err, &uerr) {
			err = uerr.Err
		}

		return steam.Library{}, fmt.Errorf("steam web api: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return steam.Library{}, fmt.Errorf("steam web api answered %s", resp.Status)
	}

	var answer ownedGames
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&answer); err != nil {
		return steam.Library{}, fmt.Errorf("steam web api answer: %w", err)
	}

	if answer.Response.GameCount == nil {
		return steam.Library{Visible: false}, nil
	}

	lib := steam.Library{Visible: true, AppIDs: make([]uint32, 0, len(answer.Response.Games))}
	for _, g := range answer.Response.Games {
		lib.AppIDs = append(lib.AppIDs, g.AppID)
		if g.PlaytimeForever > 0 || g.RtimeLastPlayed > 0 {
			if lib.Activity == nil {
				lib.Activity = make(map[uint32]steam.GameActivity)
			}

			lib.Activity[g.AppID] = steam.GameActivity{
				PlayedMinutes: g.PlaytimeForever,
				LastPlayedAt:  g.RtimeLastPlayed,
			}
		}
	}

	return lib, nil
}
