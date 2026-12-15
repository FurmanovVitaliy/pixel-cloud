package grpcapi

import (
	"context"
	"log/slog"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	hubredis "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stuckCatalog answers only when the context ends, like IGDB that does not answer.
type stuckCatalog struct{ calls atomic.Int32 }

func (c *stuckCatalog) Describe(ctx context.Context, _ ...string) (library.Game, bool, error) {
	c.calls.Add(1)
	<-ctx.Done()

	return library.Game{}, false, ctx.Err()
}

type ids struct{ n atomic.Int64 }

func (i *ids) GenerateID() string   { return "id-" + string(rune('a'+i.n.Add(1))) }
func (i *ids) GenerateName() string { return i.GenerateID() }

func libraryReport(name string) stations.StationMessage {
	return stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeGames,
		GamesData:   &stations.ReportedGames{Games: []library.ReportedGame{{ID: "src", Name: name}}, Hash: "h"},
	}
}

// A library report waiting for IGDB holds neither the stream nor the station's disconnect.
func TestLibraryReports_DoNotHoldTheStream(t *testing.T) {
	t.Parallel()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	// Database 11: the policy tests empty 15, and go test runs packages at once.
	client, err := redisClient.New(context.Background(), &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: 11,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	log := slog.New(slog.DiscardHandler)
	catalog := &stuckCatalog{}
	lib := library.NewService(log, hubredis.NewLibraryStorage(client)).WithCatalog(catalog)
	meta := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	lifecycle := stations.NewLifecycle(log, "hub-1", meta, nil, nil, lib, &ids{})
	h := &hubStationAPI{stations: lifecycle}

	submit, stop := h.applyLibraryReports(context.Background(), "station-1")
	returned := make(chan struct{})

	go func() {
		submit(libraryReport("Game A"))
		assert.Eventually(t, func() bool { return catalog.calls.Load() == 1 }, time.Second, time.Millisecond)
		// Two more while the first is stuck: the later replaces the earlier.
		submit(libraryReport("Game B"))
		submit(libraryReport("Game C"))
		stop()
		close(returned)
	}()

	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("a stuck library report held the stream")
	}

	assert.Equal(t, int32(1), catalog.calls.Load(), "nothing is applied after stop")
}
