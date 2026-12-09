package redis

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
)

const unlockScript = `
if redis.call("get", KEYS[1]) == ARGV[1] then
	return redis.call("del", KEYS[1])
end
return 0
`

const (
	defaultLockTTL   = 3 * time.Minute
	lockRetryBackoff = 15 * time.Millisecond
)

// DistributedLock provides mutual exclusion across hub instances using Redis SET NX PX.
type DistributedLock struct {
	client redisClient.RedisClient
	ttl    time.Duration
}

// NewDistributedLock creates a Redis-backed lock with a default TTL covering BindPlayer.
func NewDistributedLock(client redisClient.RedisClient) *DistributedLock {
	return &DistributedLock{client: client, ttl: defaultLockTTL}
}

// Lock acquires the lock for key, retrying until acquired or ctx is done.
func (l *DistributedLock) Lock(ctx context.Context, key string) (func(), error) {
	token := randomToken()
	fullKey := "lock:" + key

	for {
		ok, err := l.client.SetNX(ctx, fullKey, token, l.ttl)
		if err != nil {
			return nil, err
		}

		if ok {
			return func() {
				unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()

				_, _ = l.client.Eval(unlockCtx, unlockScript, []string{fullKey}, token)
			}, nil
		}

		timer := time.NewTimer(lockRetryBackoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func randomToken() string {
	var b [16]byte

	_, _ = rand.Read(b[:])

	return hex.EncodeToString(b[:])
}
