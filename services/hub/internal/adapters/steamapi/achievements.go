package steamapi

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
)

// Achievements reports counts and up to three recent unlocks. A hidden profile or
// unavailable game must not masquerade as an empty list of achievements.
func (c *Client) Achievements(ctx context.Context, steamID uint64, appID uint32) (*steam.Achievements, error) {
	var response struct {
		Stats struct {
			Success bool `json:"success"`
			Items   []struct {
				Name       string `json:"name"`
				APIName    string `json:"apiname"`
				Achieved   int    `json:"achieved"`
				UnlockedAt uint32 `json:"unlocktime"`
			} `json:"achievements"`
		} `json:"playerstats"`
	}

	q := url.Values{"appid": {strconv.FormatUint(uint64(appID), 10)}, "l": {"english"}}
	if err := c.get(ctx, "/ISteamUserStats/GetPlayerAchievements/v1/", steamID, q, &response); err != nil {
		return nil, err
	}

	if !response.Stats.Success {
		return nil, errors.New("steam achievements unavailable")
	}

	var out steam.Achievements
	for _, item := range response.Stats.Items {
		out.Total++

		if item.Achieved != 1 {
			continue
		}

		out.Unlocked++
		if name := cmp.Or(item.Name, item.APIName); name != "" {
			out.Recent = append(out.Recent, steam.Unlock{Name: name, UnlockedAt: item.UnlockedAt})
		}
	}

	slices.SortStableFunc(out.Recent, func(a, b steam.Unlock) int { return cmp.Compare(b.UnlockedAt, a.UnlockedAt) })
	out.Recent = out.Recent[:min(3, len(out.Recent))]

	return &out, nil
}
