package steamprofile

import (
	"context"
	"errors"
	"strconv"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
)

// AvatarAPI asks Steam for an account's avatar; Client is one.
type AvatarAPI interface {
	Avatar(ctx context.Context, steamID uint64) (string, error)
}

// Cache keeps values for a while; a missing one is redisClient.Nil.
type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value any, expiration time.Duration) error
}

// Cached keeps each account's avatar for ttl, as the hub keeps the games: the site
// asks for it on every look, Steam is asked at most once in ttl.
type Cached struct {
	api   AvatarAPI
	cache Cache
	ttl   time.Duration
}

// NewCached keeps the avatars api tells in cache for ttl.
func NewCached(api AvatarAPI, cache Cache, ttl time.Duration) *Cached {
	return &Cached{api: api, cache: cache, ttl: ttl}
}

func avatarKey(steamID uint64) string {
	return "steam:avatar:" + strconv.FormatUint(steamID, 10)
}

// Avatar returns the account's avatar, from the cache while it holds one; "" — none is known.
// An account without an avatar is kept as such too, so Steam is not asked on every look.
func (c *Cached) Avatar(ctx context.Context, steamID uint64) (string, error) {
	key := avatarKey(steamID)

	avatar, err := c.cache.Get(ctx, key)
	if err == nil {
		return avatar, nil
	}

	if !errors.Is(err, redisClient.Nil) {
		return "", err
	}

	if avatar, err = c.api.Avatar(ctx, steamID); err != nil {
		return "", err
	}

	if err := c.cache.Set(ctx, key, avatar, c.ttl); err != nil {
		return avatar, err
	}

	return avatar, nil
}
