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
	infos   gameInfos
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
	var answer ownedGames

	err := c.get(ctx, "/IPlayerService/GetOwnedGames/v1/", url.Values{"steamid": {strconv.FormatUint(steamID, 10)}, "include_played_free_games": {"1"}}, &answer)
	if err != nil {
		return steam.Library{}, err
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

// maxRefusalBytes caps what is read of an answer that is not 200.
const maxRefusalBytes = 1 << 10

// refusal is an answer that is not 200, with what Steam says in it.
type refusal struct{ status, why string }

func (r *refusal) Error() string { return "steam web api answered " + r.status }

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	q.Set("format", "json")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, http.NoBody)
	if err != nil {
		return err
	}

	q.Set("key", c.key)
	req.URL.RawQuery = q.Encode()

	resp, err := c.client.Do(req)
	if err != nil {
		// The error names the address, and with it the key: only the cause goes on.
		uerr := &url.Error{}
		if errors.As(err, &uerr) {
			err = uerr.Err
		}

		return fmt.Errorf("steam web api: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		why, _ := io.ReadAll(io.LimitReader(resp.Body, maxRefusalBytes))
		return &refusal{status: resp.Status, why: string(why)}
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out); err != nil {
		return fmt.Errorf("steam web api answer: %w", err)
	}

	return nil
}
