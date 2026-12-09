package redis

import (
	"context"
	"errors"
	"strconv"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/go-redis/redis/v8"
)

func saveGrantKey(user, station string) string {
	return "saves:grant:" + user + ":" + station
}

func saveUserGrantsKey(user string) string {
	return "saves:user_grants:" + user
}

func saveForgottenKey(user string) string {
	return "saves:forgotten:" + user
}

// SavesGrantsStore persists save upload grants and forgotten players in Redis.
type SavesGrantsStore struct {
	client redisClient.RedisClient
}

// NewSavesGrantsStore creates a Redis-backed saves.GrantsStore.
func NewSavesGrantsStore(client redisClient.RedisClient) *SavesGrantsStore {
	return &SavesGrantsStore{client: client}
}

// Grant lets station exchange user's saves for d and returns the previous grant expiry (zero if none).
func (s *SavesGrantsStore) Grant(ctx context.Context, user, station string, d time.Duration) (time.Time, error) {
	forgotten, err := s.Forgotten(ctx, user)
	if err != nil || forgotten {
		return time.Time{}, err
	}

	key := saveGrantKey(user, station)

	var before time.Time

	if raw, getErr := s.client.Get(ctx, key); getErr == nil {
		if ns, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil {
			t := time.Unix(0, ns)
			if time.Now().Before(t) {
				before = t
			}
		}
	}

	until := time.Now().Add(d)

	_, err = s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, key, strconv.FormatInt(until.UnixNano(), 10), d)
		pipe.SAdd(ctx, saveUserGrantsKey(user), station)

		return nil
	})
	if err != nil { //coverage:ignore Redis failing between two calls of one operation
		return time.Time{}, err
	}

	return before, nil
}

// Undo restores the previous grant expiry (or removes the grant if before is zero/expired).
func (s *SavesGrantsStore) Undo(ctx context.Context, user, station string, before time.Time) error {
	key := saveGrantKey(user, station)

	if !before.IsZero() && time.Now().Before(before) {
		forgotten, err := s.Forgotten(ctx, user)
		if err != nil {
			return err
		}

		if !forgotten {
			return s.client.Set(ctx, key, strconv.FormatInt(before.UnixNano(), 10), time.Until(before))
		}
	}

	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(ctx, key)
		pipe.SRem(ctx, saveUserGrantsKey(user), station)

		return nil
	})

	return err
}

// Revoke removes all active save grants for user.
func (s *SavesGrantsStore) Revoke(ctx context.Context, user string) error {
	uKey := saveUserGrantsKey(user)

	stations, err := s.client.SMembers(ctx, uKey)
	if err != nil {
		return err
	}

	_, err = s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, st := range stations {
			pipe.Del(ctx, saveGrantKey(user, st))
		}

		pipe.Del(ctx, uKey)

		return nil
	})

	return err
}

// Forget marks user as forgotten and revokes all their save grants.
func (s *SavesGrantsStore) Forget(ctx context.Context, user string) error {
	if err := s.client.Set(ctx, saveForgottenKey(user), "1", 0); err != nil {
		return err
	}

	return s.Revoke(ctx, user)
}

// Forgotten reports whether user was forgotten.
func (s *SavesGrantsStore) Forgotten(ctx context.Context, user string) (bool, error) {
	_, err := s.client.Get(ctx, saveForgottenKey(user))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}

		return false, err
	}

	return true, nil
}

// Granted reports whether station currently holds a valid save grant for user.
func (s *SavesGrantsStore) Granted(ctx context.Context, user, station string) (bool, error) {
	raw, err := s.client.Get(ctx, saveGrantKey(user, station))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}

		return false, err
	}

	ns, parseErr := strconv.ParseInt(raw, 10, 64)
	if parseErr != nil {
		return false, nil //nolint:nilerr // corrupt expiry is treated as expired
	}

	return time.Now().Before(time.Unix(0, ns)), nil
}
