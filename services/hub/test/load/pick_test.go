//go:build load

// Package load measures the hub's hot paths on a real Redis at the target of R29: picking a station
// for POST /play among 5 000. Run by scripts/load (HUB_LOAD_REDIS).
package load

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"os"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	dao "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
)

const stationCount = 5000

// quiet is a context whose logger writes nothing: the hub logs through it.
func quiet() context.Context {
	return context.Background()
}

func newMetadata(b *testing.B, pool int) *stations.MetadataService {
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

	store := dao.NewStationStorage(rdb)
	r := rand.New(rand.NewPCG(1, 2))

	for i := range stationCount {
		st := stations.Station{
			ID:   fmt.Sprintf("station-%d", i),
			Geo:  stations.Geo{City: "c", Lon: r.Float64()*60 - 10, Lat: r.Float64()*30 + 35},
			Load: stations.Load{CPU: r.Float32() * 100, PlayerSlots: 1 + uint32(r.IntN(4))},
		}
		if err := store.AddMetadata(ctx, st); err != nil {
			b.Fatal(err)
		}

		if err := store.SetConnection(ctx, st.ID, true); err != nil {
			b.Fatal(err)
		}

		if err := store.SetAvailable(ctx, st.ID, i%3 != 0); err != nil {
			b.Fatal(err)
		}
	}

	return stations.NewMetadataService(slog.New(slog.DiscardHandler), store)
}

// BenchmarkFindOptimalStations picks the nearest ready station for a game that 50 of the 5 000
// stations have, and for one that every station has.
func BenchmarkFindOptimalStations(b *testing.B) {
	for _, pool := range []int{10, 50} {
		svc := newMetadata(b, pool)

		for _, owners := range []int{50, stationCount} {
			gameStations := make([]string, owners)
			for i := range owners {
				gameStations[i] = fmt.Sprintf("station-%d", i*(stationCount/owners))
			}

			b.Run(fmt.Sprintf("pool=%d/stations-with-the-game=%d", pool, owners), func(b *testing.B) {
				ctx := quiet()

				b.SetParallelism(16)
				b.ResetTimer()
				b.RunParallel(func(pb *testing.PB) {
					for pb.Next() {
						if _, err := svc.FindOptimalStations(ctx, 13.4, 52.5, gameStations); err != nil {
							b.Error(err)
							return
						}
					}
				})
			})
		}
	}
}
