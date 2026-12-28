package steamapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
)

// gameTTL: how long what is the same for every player of a game is kept. The shares of players move
// slowly, and the rest changes only when the game gets new achievements.
const gameTTL = 12 * time.Hour

// gameInfo is what Steam tells of a game's achievements whoever plays it, by their API names.
type gameInfo struct {
	icons   map[string][2]string // unlocked, locked
	rarity  map[string]float32
	expires time.Time
}

type gameInfos struct {
	mu    sync.Mutex
	games map[uint32]gameInfo
}

// Achievements reports all of the game's achievements as the player has them. A hidden profile or
// unavailable game must not masquerade as an empty list of achievements.
func (c *Client) Achievements(ctx context.Context, steamID uint64, appID uint32) (*steam.Achievements, error) {
	var response struct {
		Stats struct {
			Success bool `json:"success"`
			Items   []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				APIName     string `json:"apiname"`
				Achieved    int    `json:"achieved"`
				UnlockedAt  uint32 `json:"unlocktime"`
			} `json:"achievements"`
		} `json:"playerstats"`
	}

	q := url.Values{
		"steamid": {strconv.FormatUint(steamID, 10)},
		"appid":   {strconv.FormatUint(uint64(appID), 10)},
		"l":       {"english"},
	}
	if err := c.get(ctx, "/ISteamUserStats/GetPlayerAchievements/v1/", q, &response); err != nil {
		// A game that has none is refused too, in these words; a hidden profile in others.
		refused := &refusal{}
		if errors.As(err, &refused) && strings.Contains(refused.why, "no stats") {
			return &steam.Achievements{}, nil
		}

		return nil, err
	}

	if !response.Stats.Success {
		return nil, errors.New("steam achievements unavailable")
	}

	out := &steam.Achievements{}
	if len(response.Stats.Items) == 0 {
		return out, nil
	}

	info := c.gameInfo(ctx, appID)

	for _, item := range response.Stats.Items {
		icons := info.icons[item.APIName]
		one := steam.Achievement{
			Name:        cmp.Or(item.Name, item.APIName),
			Description: item.Description,
			Unlocked:    item.Achieved == 1,
			Icon:        icons[0],
			IconLocked:  icons[1],
		}

		if share, ok := info.rarity[item.APIName]; ok {
			one.Rarity = &share
		}

		out.Total++

		if one.Unlocked {
			out.Unlocked++
			one.UnlockedAt = item.UnlockedAt
		}

		out.Items = append(out.Items, one)
	}

	return out, nil
}

// Steam's API names every icon at its old address, where the newer ones are not: the picture is
// missing there and stands under the same name at the address Steam's own pages use.
const (
	oldIcons = "https://steamcdn-a.akamaihd.net/steamcommunity/public/images/apps/"
	newIcons = "https://shared.akamai.steamstatic.com/community_assets/images/apps/"
)

// iconAddress is where the site finds the icon. It shows pictures over https only, and Steam's hosts
// serve both.
func iconAddress(address string) string {
	if rest, ok := strings.CutPrefix(address, "http://"); ok {
		address = "https://" + rest
	}

	if file, ok := strings.CutPrefix(address, oldIcons); ok {
		return newIcons + file
	}

	return address
}

// gameInfo is an addition to the list: what Steam does not answer is left out, and asked again next
// time.
func (c *Client) gameInfo(ctx context.Context, appID uint32) gameInfo {
	c.infos.mu.Lock()
	info, ok := c.infos.games[appID]
	c.infos.mu.Unlock()

	if ok && time.Now().Before(info.expires) {
		return info
	}

	var (
		schema struct {
			Game struct {
				Stats struct {
					Items []struct {
						Name       string `json:"name"`
						Icon       string `json:"icon"`
						IconLocked string `json:"icongray"`
					} `json:"achievements"`
				} `json:"availableGameStats"`
			} `json:"game"`
		}
		shares struct {
			Result struct {
				Items []struct {
					Name string `json:"name"`
					// A number or a string with one.
					Percent json.Number `json:"percent"`
				} `json:"achievements"`
			} `json:"achievementpercentages"`
		}
		schemaErr, sharesErr error
		wg                   sync.WaitGroup
	)

	app := strconv.FormatUint(uint64(appID), 10)

	wg.Go(func() {
		schemaErr = c.get(ctx, "/ISteamUserStats/GetSchemaForGame/v2/", url.Values{"appid": {app}, "l": {"english"}}, &schema)
	})
	wg.Go(func() {
		sharesErr = c.get(ctx, "/ISteamUserStats/GetGlobalAchievementPercentagesForApp/v2/", url.Values{"gameid": {app}}, &shares)
	})
	wg.Wait()

	info = gameInfo{icons: map[string][2]string{}, rarity: map[string]float32{}, expires: time.Now().Add(gameTTL)}
	for _, item := range schema.Game.Stats.Items {
		info.icons[item.Name] = [2]string{iconAddress(item.Icon), iconAddress(item.IconLocked)}
	}

	for _, item := range shares.Result.Items {
		if share, err := strconv.ParseFloat(item.Percent.String(), 32); err == nil {
			info.rarity[item.Name] = float32(share)
		}
	}

	if schemaErr == nil && sharesErr == nil {
		c.infos.mu.Lock()
		if c.infos.games == nil {
			c.infos.games = make(map[uint32]gameInfo)
		}

		c.infos.games[appID] = info
		c.infos.mu.Unlock()
	}

	return info
}
