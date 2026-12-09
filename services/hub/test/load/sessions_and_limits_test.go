//go:build load

package load

import (
	"fmt"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	dao "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
)

const playerCount = 10000

func openLoadRedis(b *testing.B, pool int) redisClient.RedisClient {
	b.Helper()

	addr := os.Getenv("HUB_LOAD_REDIS")
	if addr == "" {
		b.Skip("HUB_LOAD_REDIS is not set")
	}

	host, port, _ := net.SplitHostPort(addr)
	ctx := quiet()

	rdb, err := redisClient.New(ctx, &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_LOAD_REDIS_PASSWORD"),
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, PoolSize: pool,
	})
	if err != nil {
		b.Fatal(err)
	}

	b.Cleanup(func() { _ = rdb.Close() })

	return rdb
}

// BenchmarkPlayHotPaths measures per-player session lookup (among 10 000 active sessions),
// rate-limit check, and station lease renewal (among 5 000 stations) on Redis.
func BenchmarkPlayHotPaths(b *testing.B) {
	rdb := openLoadRedis(b, 50)
	ctx := quiet()

	sessions := dao.NewPlaySessionStore(rdb)
	for i := range playerCount {
		if err := sessions.CreateSession(ctx, dao.PlaySessionRecord{
			SessionID:   fmt.Sprintf("sess-%d", i),
			OwnerID:     int64(i + 1),
			StationName: fmt.Sprintf("station-%d", i%stationCount),
			GameID:      "game-1",
		}, time.Minute); err != nil {
			b.Fatal(err)
		}
	}

	b.Run("FindByOwner/players=10000", func(b *testing.B) {
		var seq atomic.Int64

		b.SetParallelism(16)
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				uid := (seq.Add(1) % playerCount) + 1
				if _, _, err := sessions.FindByOwner(ctx, uid); err != nil {
					b.Error(err)
					return
				}
			}
		})
	})

	lim := dao.NewLimit(rdb, "load:play", 1000000, time.Minute)

	b.Run("LimitAllow/players=10000", func(b *testing.B) {
		var seq atomic.Int64

		b.SetParallelism(16)
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				key := fmt.Sprintf("user_%d", (seq.Add(1)%playerCount)+1)
				if _, err := lim.Allow(ctx, key); err != nil {
					b.Error(err)
					return
				}
			}
		})
	})

	reg := dao.NewStationRegistry(rdb, 30*time.Second)

	b.Run("RenewLease/stations=5000", func(b *testing.B) {
		var seq atomic.Int64

		b.SetParallelism(16)
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				id := fmt.Sprintf("station-%d", seq.Add(1)%stationCount)
				if err := reg.RenewLease(ctx, id, "hub-1"); err != nil {
					b.Error(err)
					return
				}
			}
		})
	})
}
