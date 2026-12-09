package redis

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/go-redis/redis/v8"
)

// LoginLimit counts failed logins per email in Redis, so every copy of auth sees the same count.
// An email is refused once it failed Failures times, until Window passes without a failure.
type LoginLimit struct {
	client   redisClient.RedisClient
	key      []byte
	failures int
	window   time.Duration
}

// NewLoginLimit keys the counts by an HMAC of the email under key: Redis holds no email. The key
// may be one that hashes emails for another use too: the input is prefixed with this use.
func NewLoginLimit(client redisClient.RedisClient, key []byte, failures int, window time.Duration) *LoginLimit {
	return &LoginLimit{client: client, key: key, failures: failures, window: window}
}

func (l *LoginLimit) redisKey(email string) string {
	mac := hmac.New(sha256.New, l.key)
	mac.Write([]byte("login_failures\x00" + email))

	return "login_failures:" + hex.EncodeToString(mac.Sum(nil))
}

// Wait is how long the email is refused yet: the rest of its window once it met the limit.
func (l *LoginLimit) Wait(ctx context.Context, email string) (time.Duration, error) {
	key := l.redisKey(email)

	value, err := l.client.Get(ctx, key)
	if errors.Is(err, redisClient.Nil) {
		return 0, nil
	}

	if err != nil {
		return 0, apperror.Wrap(err, account.ErrInternal)
	}

	count, err := strconv.Atoi(value)
	if err != nil || count < l.failures {
		return 0, nil //nolint:nilerr // a count that does not parse refuses no one
	}

	ttl, err := l.client.TTL(ctx, key)
	if err != nil {
		return 0, apperror.Wrap(err, account.ErrInternal)
	}

	if ttl <= 0 {
		return l.window, nil
	}

	return ttl, nil
}

// Failed counts a failure and starts the window again, in one transaction: a count never stays
// without its expiry.
func (l *LoginLimit) Failed(ctx context.Context, email string) error {
	key := l.redisKey(email)

	_, err := l.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Incr(ctx, key)
		pipe.Expire(ctx, key, l.window)

		return nil
	})
	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// Reset forgets the email's failures.
func (l *LoginLimit) Reset(ctx context.Context, email string) error {
	if err := l.client.Del(ctx, l.redisKey(email)); err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}
