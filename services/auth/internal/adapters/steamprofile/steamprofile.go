// Package steamprofile asks the Steam Web API for the avatar of a linked Steam account.
package steamprofile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the Steam Web API.
const DefaultBaseURL = "https://api.steampowered.com"

// maxResponseBytes caps the answer; one player's summary is under a kilobyte.
const maxResponseBytes = 64 << 10

// Client asks the Steam Web API with the key; Cached keeps its answers.
type Client struct {
	baseURL string
	key     string
	client  *http.Client
}

// New creates a Steam Web API client.
func New(baseURL, key string, timeout time.Duration) *Client {
	return &Client{baseURL: baseURL, key: key, client: &http.Client{Timeout: timeout}}
}

type playerSummaries struct {
	Response struct {
		Players []struct {
			AvatarFull string `json:"avatarfull"`
		} `json:"players"`
	} `json:"response"`
}

// Avatar returns the account's full-size avatar, or "" when Steam knows no such account.
func (c *Client) Avatar(ctx context.Context, steamID uint64) (string, error) {
	q := url.Values{
		"key":      {c.key},
		"steamids": {strconv.FormatUint(steamID, 10)},
		"format":   {"json"},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/ISteamUser/GetPlayerSummaries/v2/?"+q.Encode(), http.NoBody)
	if err != nil {
		return "", err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		// The error names the address, and with it the key: only the cause goes on.
		uerr := &url.Error{}
		if errors.As(err, &uerr) {
			err = uerr.Err
		}

		return "", fmt.Errorf("steam web api: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("steam web api answered %s", resp.Status)
	}

	var answer playerSummaries
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&answer); err != nil {
		return "", fmt.Errorf("steam web api answer: %w", err)
	}

	if len(answer.Response.Players) == 0 {
		return "", nil
	}
	// The site shows it in an <img>: only an https address is taken.
	avatar := answer.Response.Players[0].AvatarFull
	if !strings.HasPrefix(avatar, "https://") {
		return "", nil
	}

	return avatar, nil
}
