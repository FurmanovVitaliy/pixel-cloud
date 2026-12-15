package redis

import (
	"context"
	"errors"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/go-redis/redis/v8"
)

func stationGamesKey(stationID string) string {
	return "library:station:" + stationID + ":games"
}

func gameStationsKey(gameID string) string {
	return "library:game:" + gameID + ":stations"
}

// LibraryLinksStore keeps which stations have which games in Redis, shared across hub instances.
type LibraryLinksStore struct {
	client redisClient.RedisClient
}

// NewLibraryLinksStore creates a Redis-backed LinksStore.
func NewLibraryLinksStore(client redisClient.RedisClient) *LibraryLinksStore {
	return &LibraryLinksStore{client: client}
}

// Set makes games the station's games in Redis. With keepUnreported the station keeps its
// previously linked games that are not in games.
func (s *LibraryLinksStore) Set(ctx context.Context, stationID string, games []library.StationGame, keepUnreported bool) error {
	sKey := stationGamesKey(stationID)

	var oldGames map[string]string

	if !keepUnreported {
		var err error

		oldGames, err = s.client.HGetAll(ctx, sKey)
		if err != nil {
			return err
		}
	}

	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		if !keepUnreported && len(oldGames) > 0 {
			for gameID := range oldGames {
				pipe.SRem(ctx, gameStationsKey(gameID), stationID)
			}

			pipe.Del(ctx, sKey)
		}

		for _, game := range games {
			pipe.HSet(ctx, sKey, game.GameID, game.SourceID)
			pipe.SAdd(ctx, gameStationsKey(game.GameID), stationID)
		}

		return nil
	})

	return err
}

// Drop removes all game links for stationID and returns how many it had.
func (s *LibraryLinksStore) Drop(ctx context.Context, stationID string) (int, error) {
	sKey := stationGamesKey(stationID)

	oldGames, err := s.client.HGetAll(ctx, sKey)
	if err != nil { //coverage:ignore Redis failing between two calls of one operation
		return 0, err
	}

	if len(oldGames) == 0 {
		return 0, nil
	}

	_, err = s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		for gameID := range oldGames {
			pipe.SRem(ctx, gameStationsKey(gameID), stationID)
		}

		pipe.Del(ctx, sKey)

		return nil
	})
	if err != nil { //coverage:ignore Redis failing between two calls of one operation
		return 0, err
	}

	return len(oldGames), nil
}

// Stations returns the station IDs that have gameID.
func (s *LibraryLinksStore) Stations(ctx context.Context, gameID string) ([]string, error) {
	return s.client.SMembers(ctx, gameStationsKey(gameID))
}

// Has reports whether at least one station has gameID.
func (s *LibraryLinksStore) Has(ctx context.Context, gameID string) (bool, error) {
	n, err := s.client.SCard(ctx, gameStationsKey(gameID))
	if err != nil {
		return false, err
	}

	return n > 0, nil
}

// HasAny checks in a single pipeline which of gameIDs have at least one station.
func (s *LibraryLinksStore) HasAny(ctx context.Context, gameIDs []string) (map[string]bool, error) {
	out := make(map[string]bool, len(gameIDs))
	if len(gameIDs) == 0 {
		return out, nil
	}

	pipe := s.client.Pipeline()
	cmds := make(map[string]*redis.IntCmd, len(gameIDs))

	for _, id := range gameIDs {
		cmds[id] = pipe.SCard(ctx, gameStationsKey(id))
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}

	for id, cmd := range cmds {
		if n, err := cmd.Result(); err == nil && n > 0 {
			out[id] = true
		}
	}

	return out, nil
}

// SourceID returns the station's own ID for gameID.
func (s *LibraryLinksStore) SourceID(ctx context.Context, stationID, gameID string) (string, bool, error) {
	src, err := s.client.HGet(ctx, stationGamesKey(stationID), gameID)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}

		return "", false, err
	}

	return src, true, nil
}

// Count returns how many games stationID has.
func (s *LibraryLinksStore) Count(ctx context.Context, stationID string) (int, error) {
	pipe := s.client.Pipeline()
	cmd := pipe.HLen(ctx, stationGamesKey(stationID))

	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}

	return int(cmd.Val()), nil
}
