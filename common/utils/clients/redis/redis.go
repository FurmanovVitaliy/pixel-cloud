//nolint:staticcheck // ST1003: MixedCaps package name; rename deferred to a cross-module pass
package redisClient

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
)

// Nil is the redis.Nil sentinel: a missing key.
const Nil = redis.Nil //nolint:errname // Nil mirrors the redis.Nil name for API compatibility

// Client is a Redis client with a retrying connection and a fixed read timeout.
type Client struct {
	client  *redis.Client
	version string
	config  *Config
	log     *slog.Logger
}

// Config holds the Redis connection settings.
type Config struct {
	Host string
	Port string
	// Username is the service's ACL user; empty is the default user, with Password as requirepass.
	Username    string
	Password    string
	DB          int
	MaxAttempts int           // Max connection attempts
	RetryDelay  time.Duration // Delay between attempts
	DialTimeout time.Duration // Connection timeout
	ReadTimeout time.Duration // Read timeout
	PoolSize    int           // Connection pool size
	// PoolTimeout is how long a call waits for a free connection when all PoolSize are busy; zero
	// is ReadTimeout + 1 s.
	PoolTimeout time.Duration
}

// RedisClient is the interface the services use to talk to Redis.
type RedisClient interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value any, expiration time.Duration) error
	SetNX(ctx context.Context, key string, value any, expiration time.Duration) (bool, error)
	Del(ctx context.Context, keys ...string) error
	Ping(ctx context.Context) error
	Keys(ctx context.Context, pattern string) ([]string, error)
	TTL(ctx context.Context, key string) (time.Duration, error)
	HGetAll(ctx context.Context, key string) (map[string]string, error)
	HGet(ctx context.Context, key, field string) (string, error)
	SCard(ctx context.Context, key string) (int64, error)
	SAdd(ctx context.Context, key string, members ...any) error
	SRem(ctx context.Context, key string, members ...any) error
	SMembers(ctx context.Context, key string) ([]string, error)
	Scan(ctx context.Context, cursor uint64, match string, count int64) ([]string, uint64, error)
	Pipeline() redis.Pipeliner
	TxPipeline() redis.Pipeliner
	TxPipelined(ctx context.Context, fn func(pipe redis.Pipeliner) error) ([]redis.Cmder, error)
	SInter(ctx context.Context, keys ...string) ([]string, error)
	GeoRadius(ctx context.Context, key string, longitude, latitude float64, query *redis.GeoRadiusQuery) ([]redis.GeoLocation, error)
	// Eval runs a Lua script atomically: what reads and then writes a key without a race.
	Eval(ctx context.Context, script string, keys []string, args ...any) (any, error)
	Publish(ctx context.Context, channel string, message any) error
	Subscribe(ctx context.Context, channels ...string) *redis.PubSub
	Close() error
}

// New creates a Redis client and retries the connection until MaxAttempts.
func New(ctx context.Context, config *Config) (RedisClient, error) {
	const op = "redisClient.New"

	log := slog.Default().With(slog.String("operation", op))

	addr := fmt.Sprintf("%s:%s", config.Host, config.Port)
	opts := &redis.Options{
		Addr:        addr,
		Username:    config.Username,
		Password:    config.Password,
		DB:          config.DB,
		DialTimeout: config.DialTimeout,
		ReadTimeout: config.ReadTimeout,
		PoolSize:    config.PoolSize,
		PoolTimeout: config.PoolTimeout,
	}

	var client *redis.Client

	var err error

	for attempt := 1; attempt <= config.MaxAttempts; attempt++ {
		client = redis.NewClient(opts)

		pingCtx, cancel := context.WithTimeout(ctx, config.DialTimeout)

		_, err = client.Ping(pingCtx).Result()

		cancel()

		version, _ := client.Info(ctx, "server").Result()
		version = parseRedisInfo(version)

		if err == nil {
			log.InfoContext(ctx, "successfully connected to Redis", slog.String("version", version))

			return &Client{
				client:  client,
				version: version,
				config:  config,
				log:     log,
			}, nil
		}

		if attempt < config.MaxAttempts {
			log.WarnContext(ctx, "connection attempt failed", slog.Int("attempt", attempt), slog.String("addr", addr), slog.String("error", err.Error()))
			time.Sleep(config.RetryDelay)
			client.Close() //nolint:errcheck,gosec // closing a failed client; the error is not actionable
		}
	}

	if client != nil {
		client.Close() //nolint:errcheck,gosec // closing a failed client; the error is not actionable
	}

	log.ErrorContext(ctx, "failed to connect to Redis", slog.String("addr", addr), slog.String("error", err.Error()))

	return nil, fmt.Errorf("failed to connect to Redis after %d attempts: %w", config.MaxAttempts, err)
}

// Get returns the value of key.
func (c *Client) Get(ctx context.Context, key string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.Get(ctx, key).Result()
}

// Set stores value under key with the given expiration.
func (c *Client) Set(ctx context.Context, key string, value any, expiration time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.Set(ctx, key, value, expiration).Err()
}

// SetNX stores value under key only if key does not exist.
func (c *Client) SetNX(ctx context.Context, key string, value any, expiration time.Duration) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.SetNX(ctx, key, value, expiration).Result()
}

// Del removes the given keys.
func (c *Client) Del(ctx context.Context, keys ...string) error {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.Del(ctx, keys...).Err()
}

// Ping checks the connection.
func (c *Client) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.config.DialTimeout)
	defer cancel()

	return c.client.Ping(ctx).Err()
}

// Keys lists the keys matching the pattern.
func (c *Client) Keys(ctx context.Context, pattern string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.Keys(ctx, pattern).Result()
}

// TTL returns the remaining time to live of key.
func (c *Client) TTL(ctx context.Context, key string) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.TTL(ctx, key).Result()
}

// HGetAll returns all fields and values of the hash at key.
func (c *Client) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.HGetAll(ctx, key).Result()
}

// HGet returns the value of field in the hash at key.
func (c *Client) HGet(ctx context.Context, key, field string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.HGet(ctx, key, field).Result()
}

// SCard returns the number of members in the set at key.
func (c *Client) SCard(ctx context.Context, key string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.SCard(ctx, key).Result()
}

// SAdd adds the members to the set at key.
func (c *Client) SAdd(ctx context.Context, key string, members ...any) error {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.SAdd(ctx, key, members...).Err()
}

// SRem removes the members from the set at key.
func (c *Client) SRem(ctx context.Context, key string, members ...any) error {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.SRem(ctx, key, members...).Err()
}

// SMembers returns all members of the set at key.
func (c *Client) SMembers(ctx context.Context, key string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.SMembers(ctx, key).Result()
}

// Scan iterates over the keys matching the pattern from the given cursor.
func (c *Client) Scan(ctx context.Context, cursor uint64, match string, count int64) ([]string, uint64, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.Scan(ctx, cursor, match, count).Result()
}

// Pipeline starts a non-transactional pipeline.
func (c *Client) Pipeline() redis.Pipeliner {
	return c.client.Pipeline()
}

// TxPipeline starts a transactional pipeline.
func (c *Client) TxPipeline() redis.Pipeliner {
	return c.client.TxPipeline()
}

// TxPipelined runs fn on a transactional pipeline and executes it.
func (c *Client) TxPipelined(ctx context.Context, fn func(pipe redis.Pipeliner) error) ([]redis.Cmder, error) {
	return c.client.TxPipelined(ctx, fn)
}

// SInter returns the intersection of the given sets.
func (c *Client) SInter(ctx context.Context, keys ...string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.SInter(ctx, keys...).Result()
}

// GeoRadius returns the locations in the geo set at key within the query radius.
func (c *Client) GeoRadius(ctx context.Context, key string, longitude, latitude float64, query *redis.GeoRadiusQuery) ([]redis.GeoLocation, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.GeoRadius(ctx, key, longitude, latitude, query).Result()
}

// Eval runs a Lua script on keys with args, atomically.
func (c *Client) Eval(ctx context.Context, script string, keys []string, args ...any) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.Eval(ctx, script, keys, args...).Result()
}

// Publish sends message to a Redis Pub/Sub channel.
func (c *Client) Publish(ctx context.Context, channel string, message any) error {
	ctx, cancel := context.WithTimeout(ctx, c.config.ReadTimeout)
	defer cancel()

	return c.client.Publish(ctx, channel, message).Err()
}

// Subscribe opens a Redis Pub/Sub subscription to the given channels.
func (c *Client) Subscribe(ctx context.Context, channels ...string) *redis.PubSub {
	return c.client.Subscribe(ctx, channels...)
}

// Close closes the Redis connection.
func (c *Client) Close() error {
	const op = "redisClient.Close"

	log := c.log.With(slog.String("op", op))
	log.Info("stopping Redis connection")

	return c.client.Close()
}

// MockClient is a mock of RedisClient for testing.
type MockClient struct {
	MockGet         func(ctx context.Context, key string) (string, error)
	MockSet         func(ctx context.Context, key string, value any, expiration time.Duration) error
	MockSetNX       func(ctx context.Context, key string, value any, expiration time.Duration) (bool, error)
	MockDel         func(ctx context.Context, keys ...string) error
	MockPing        func(ctx context.Context) error
	MockKeys        func(ctx context.Context, pattern string) ([]string, error)
	MockTTL         func(ctx context.Context, key string) (time.Duration, error)
	MockHGet        func(ctx context.Context, key, field string) (string, error)
	MockHGetAll     func(ctx context.Context, key string) (map[string]string, error)
	MockSCard       func(ctx context.Context, key string) (int64, error)
	MockSAdd        func(ctx context.Context, key string, members ...any) error
	MockSRem        func(ctx context.Context, key string, members ...any) error
	MockSMembers    func(ctx context.Context, key string) ([]string, error)
	MockScan        func(ctx context.Context, cursor uint64, match string, count int64) ([]string, uint64, error)
	MockTxPipeline  func() redis.Pipeliner
	MockPipeline    func() redis.Pipeliner
	MockTxPipelined func(ctx context.Context, fn func(pipe redis.Pipeliner) error) ([]redis.Cmder, error)
	MockSInter      func(ctx context.Context, keys ...string) ([]string, error)
	MockGeoRadius   func(ctx context.Context, key string, longitude, latitude, radius float64, query *redis.GeoRadiusQuery) ([]redis.GeoLocation, error)
	MockPublish     func(ctx context.Context, channel string, message any) error
	MockSubscribe   func(ctx context.Context, channels ...string) *redis.PubSub
	MockClose       func() error
}

// Get returns the value of key.
func (m *MockClient) Get(ctx context.Context, key string) (string, error) {
	return m.MockGet(ctx, key)
}

// Set stores value under key with the given expiration.
func (m *MockClient) Set(ctx context.Context, key string, value any, expiration time.Duration) error {
	return m.MockSet(ctx, key, value, expiration)
}

// SetNX stores value under key only if key does not exist.
func (m *MockClient) SetNX(ctx context.Context, key string, value any, expiration time.Duration) (bool, error) {
	return m.MockSetNX(ctx, key, value, expiration)
}

// Del removes the given keys.
func (m *MockClient) Del(ctx context.Context, keys ...string) error {
	return m.MockDel(ctx, keys...)
}

// Ping checks the connection.
func (m *MockClient) Ping(ctx context.Context) error {
	return m.MockPing(ctx)
}

// Keys lists the keys matching the pattern.
func (m *MockClient) Keys(ctx context.Context, pattern string) ([]string, error) {
	return m.MockKeys(ctx, pattern)
}

// TTL returns the remaining time to live of key.
func (m *MockClient) TTL(ctx context.Context, key string) (time.Duration, error) {
	return m.MockTTL(ctx, key)
}

// HGet returns the value of field in the hash at key.
func (m *MockClient) HGet(ctx context.Context, key, field string) (string, error) {
	return m.MockHGet(ctx, key, field)
}

// HGetAll returns all fields and values of the hash at key.
func (m *MockClient) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	return m.MockHGetAll(ctx, key)
}

// SCard returns the number of members in the set at key.
func (m *MockClient) SCard(ctx context.Context, key string) (int64, error) {
	return m.MockSCard(ctx, key)
}

// SAdd adds the members to the set at key.
func (m *MockClient) SAdd(ctx context.Context, key string, members ...any) error {
	return m.MockSAdd(ctx, key, members...)
}

// SRem removes the members from the set at key.
func (m *MockClient) SRem(ctx context.Context, key string, members ...any) error {
	return m.MockSRem(ctx, key, members...)
}

// SMembers returns all members of the set at key.
func (m *MockClient) SMembers(ctx context.Context, key string) ([]string, error) {
	return m.MockSMembers(ctx, key)
}

// Scan iterates over the keys matching the pattern from the given cursor.
func (m *MockClient) Scan(ctx context.Context, cursor uint64, match string, count int64) ([]string, uint64, error) {
	return m.MockScan(ctx, cursor, match, count)
}

// TxPipeline starts a transactional pipeline.
func (m *MockClient) TxPipeline() redis.Pipeliner {
	return m.MockTxPipeline()
}

// Pipeline starts a non-transactional pipeline.
func (m *MockClient) Pipeline() redis.Pipeliner {
	return m.MockPipeline()
}

// TxPipelined runs fn on a transactional pipeline and executes it.
func (m *MockClient) TxPipelined(ctx context.Context, fn func(pipe redis.Pipeliner) error) ([]redis.Cmder, error) {
	return m.MockTxPipelined(ctx, fn)
}

// SInter returns the intersection of the given sets.
func (m *MockClient) SInter(ctx context.Context, keys ...string) ([]string, error) {
	return m.MockSInter(ctx, keys...)
}

// GeoRadius returns the locations in the geo set at key within the query radius.
func (m *MockClient) GeoRadius(ctx context.Context, key string, longitude, latitude, radius float64, query *redis.GeoRadiusQuery) ([]redis.GeoLocation, error) {
	return m.MockGeoRadius(ctx, key, longitude, latitude, radius, query)
}

// Publish sends message to a Redis Pub/Sub channel.
func (m *MockClient) Publish(ctx context.Context, channel string, message any) error {
	return m.MockPublish(ctx, channel, message)
}

// Subscribe opens a Redis Pub/Sub subscription to the given channels.
func (m *MockClient) Subscribe(ctx context.Context, channels ...string) *redis.PubSub {
	return m.MockSubscribe(ctx, channels...)
}

// Close closes the Redis connection.
func (m *MockClient) Close() error {
	return m.MockClose()
}

func parseRedisInfo(info string) string {
	var redisVersion, gccVersion, osInfo string

	for line := range strings.SplitSeq(info, "\n") {
		switch {
		case strings.HasPrefix(line, "redis_version:"):
			redisVersion = strings.TrimSpace(strings.TrimPrefix(line, "redis_version:"))
		case strings.HasPrefix(line, "gcc_version:"):
			gccVersion = strings.TrimSpace(strings.TrimPrefix(line, "gcc_version:"))
		case strings.HasPrefix(line, "os:"):
			osInfo = strings.TrimSpace(strings.TrimPrefix(line, "os:"))
		}
	}

	return fmt.Sprintf("Redis: %s on %s, compiled by gcc %s",
		redisVersion, osInfo, gccVersion)
}
