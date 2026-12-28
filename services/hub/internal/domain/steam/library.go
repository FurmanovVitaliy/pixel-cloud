// Package steam tells which Steam games a player owns, after the Steam Web API. It is
// the soft check: the catalog and the hub's refusal to start a game. Steam itself checks the
// license when the game starts.
package steam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/go-redis/redis/v8"
)

// GameActivity is the playtime and last-played time Steam reported for one app.
type GameActivity struct {
	PlayedMinutes uint32 `json:"played_min,omitempty"`
	LastPlayedAt  int64  `json:"last_played,omitempty"`
}

// Library is what a player's Steam profile tells of their games.
type Library struct {
	// Visible: the profile shows its games. When it does not, AppIDs is empty and nothing
	// is known of the player's games.
	Visible   bool                    `json:"visible"`
	AppIDs    []uint32                `json:"app_ids"`
	Activity  map[uint32]GameActivity `json:"activity,omitempty"`
	FetchedAt time.Time               `json:"fetched_at"`
}

// Achievements is the on-demand response for one player and game. It is not cached with Library.
type Achievements struct {
	Total, Unlocked uint32
	Items           []Achievement
}

// Achievement is one achievement of a game as the player has it. The icons and Rarity are of the
// game, not of the player, and are missing when Steam did not tell them.
type Achievement struct {
	Name, Description string
	Unlocked          bool
	UnlockedAt        uint32 // Unix seconds
	Icon, IconLocked  string
	Rarity            *float32 // percent of the game's players
}

// Owns tells whether the library has the app.
func (l Library) Owns(appID uint32) bool {
	return slices.Contains(l.AppIDs, appID)
}

// OwnedGamesAPI asks Steam for the games of an account.
type OwnedGamesAPI interface {
	OwnedGames(ctx context.Context, steamID uint64) (Library, error)
}

// Libraries keeps each player's library for ttl, so the catalog does not ask Steam on every
// look; a player may ask again sooner, but not more often than minRefresh.
type Libraries struct {
	api        OwnedGamesAPI
	cache      redisClient.RedisClient
	ttl        time.Duration
	minRefresh time.Duration
	now        func() time.Time
}

// NewLibraries creates a libraries.
func NewLibraries(api OwnedGamesAPI, cache redisClient.RedisClient, ttl time.Duration) *Libraries {
	return &Libraries{api: api, cache: cache, ttl: ttl, minRefresh: time.Minute, now: time.Now}
}

// cacheKey: the library of the player's current Steam account; a newly linked account is
// asked anew.
func cacheKey(userID int64, steamID uint64) string {
	return "steam:owned:" + strconv.FormatInt(userID, 10) + ":" + strconv.FormatUint(steamID, 10)
}

// Owned returns the player's library, from the cache unless refresh asks Steam again.
func (l *Libraries) Owned(ctx context.Context, userID int64, steamID uint64, refresh bool) (Library, error) {
	key := cacheKey(userID, steamID)

	cached, found, err := l.cached(ctx, key)
	if err != nil {
		return Library{}, err
	}

	if found && (!refresh || l.now().Sub(cached.FetchedAt) < l.minRefresh) {
		return cached, nil
	}

	lib, err := l.api.OwnedGames(ctx, steamID)
	if err != nil {
		if found {
			return cached, nil
		}

		return Library{}, err
	}

	lib.FetchedAt = l.now()

	data, err := json.Marshal(lib)
	if err != nil { //coverage:ignore Library is plain JSON fields
		return Library{}, err
	}

	if err := l.cache.Set(ctx, key, data, l.ttl); err != nil {
		return Library{}, fmt.Errorf("keep the Steam library: %w", err)
	}

	return lib, nil
}

func (l *Libraries) cached(ctx context.Context, key string) (Library, bool, error) {
	data, err := l.cache.Get(ctx, key)
	if errors.Is(err, redis.Nil) {
		return Library{}, false, nil
	}

	if err != nil {
		return Library{}, false, fmt.Errorf("read the Steam library: %w", err)
	}

	var lib Library
	if err := json.Unmarshal([]byte(data), &lib); err != nil {
		return Library{}, false, nil //nolint:nilerr // an unreadable cached library is as good as none
	}

	return lib, true, nil
}
