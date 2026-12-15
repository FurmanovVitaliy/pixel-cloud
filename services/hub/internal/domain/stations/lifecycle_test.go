package stations_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	hubredis "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type lcIDs struct{ n atomic.Int64 }

func (s *lcIDs) GenerateID() string   { return "id-" + string(rune('a'+s.n.Add(1))) }
func (s *lcIDs) GenerateName() string { return s.GenerateID() }

// Another station in the tunnel cannot take a station's name: not for its command stream, its
// signaling or its players' data.
func TestCheckStationCaller(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.DiscardHandler)
	commands := stations.NewCommandService(log, &lcIDs{}, time.Second, 0)
	require.NoError(t, commands.RegisterStation(context.Background(), stations.Station{ID: "station-1", Address: "192.0.2.2"}))
	lc := stations.NewLifecycle(log, "hub-1", nil, commands, stations.NewSignalingService(log, time.Hour), nil, &lcIDs{})

	require.NoError(t, lc.CheckStationCaller(context.Background(), "station-1", "192.0.2.2"))
	require.ErrorIs(t, lc.CheckStationCaller(context.Background(), "station-1", "192.0.2.3"), stations.ErrForeignStation)
	assert.ErrorIs(t, lc.CheckStationCaller(context.Background(), "station-9", "192.0.2.2"), stations.ErrStationNotFound,
		"a station of a previous hub process registers again")
}

const grace = 60 * time.Millisecond

func newConnectedStation(t *testing.T) (*stations.Lifecycle, *stations.CommandService, chan *stations.CommandMessage) {
	t.Helper()

	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	commands := stations.NewCommandService(log, &lcIDs{}, time.Second, 0)
	require.NoError(t, commands.RegisterStation(ctx, stations.Station{ID: "station-1"}))

	signaling := stations.NewSignalingService(log, time.Hour)
	lc := stations.NewLifecycle(log, "hub-1", nil, commands, signaling, nil, &lcIDs{}).ForgetStationsAfter(grace)
	require.NoError(t, lc.RegisterStationForSignaling(ctx, "station-1"))

	ch := make(chan *stations.CommandMessage, 1)
	require.NoError(t, lc.SetStationCommandChannel(ctx, "station-1", ch))

	return lc, commands, ch
}

func known(lc *stations.Lifecycle, c *stations.CommandService) bool {
	_, err := lc.GetStationSignalingOutputChannel("station-1")
	return c.HasStation("station-1") && err == nil
}

// A station that does not come back is forgotten, in commands and in signaling.
func TestStationNotComingBackIsForgotten(t *testing.T) {
	t.Parallel()
	lc, commands, ch := newConnectedStation(t)

	lc.ClearStationCommandChannel("station-1", ch)
	assert.True(t, known(lc, commands), "kept while it may come back")

	assert.Eventually(t, func() bool {
		_, err := lc.GetStationSignalingOutputChannel("station-1")
		return !commands.HasStation("station-1") && err != nil
	}, time.Second, 5*time.Millisecond)
}

// A station back in time keeps its name and its sessions.
func TestStationBackInTimeIsKept(t *testing.T) {
	t.Parallel()
	lc, commands, ch := newConnectedStation(t)

	lc.ClearStationCommandChannel("station-1", ch)
	require.NoError(t, lc.SetStationCommandChannel(context.Background(), "station-1", make(chan *stations.CommandMessage, 1)))
	time.Sleep(3 * grace)

	assert.True(t, known(lc, commands))
}

// The timer of an earlier break does not forget a station that came back and broke again:
// the station gets the whole wait after its last break.
func TestEarlierBreakDoesNotCutTheLaterWait(t *testing.T) {
	t.Parallel()
	lc, commands, first := newConnectedStation(t)

	lc.ClearStationCommandChannel("station-1", first)
	time.Sleep(grace / 2)

	second := make(chan *stations.CommandMessage, 1)
	require.NoError(t, lc.SetStationCommandChannel(context.Background(), "station-1", second))
	lc.ClearStationCommandChannel("station-1", second)

	time.Sleep(grace * 3 / 4)
	assert.True(t, known(lc, commands), "the first break's timer has fired by now")
	assert.Eventually(t, func() bool { return !commands.HasStation("station-1") }, time.Second, 5*time.Millisecond)
}

// The end of a stream the station has already replaced does not disconnect it: the hub may
// learn of a broken stream only after the station is back.
func TestReplacedStreamEndDoesNotDisconnect(t *testing.T) {
	t.Parallel()
	lc, commands, old := newConnectedStation(t)
	require.NoError(t, lc.SetStationCommandChannel(context.Background(), "station-1", make(chan *stations.CommandMessage, 1)))

	assert.False(t, lc.ClearStationCommandChannel("station-1", old))
	time.Sleep(3 * grace)
	assert.True(t, known(lc, commands))
}

// A station started again registers under a new name from the same address: its previous
// registration and the play sessions bound to it go at once, so the player may start again.
// A station at another address keeps its wait.
func TestRestartedStationReplacesItsPreviousRegistration(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	commands := stations.NewCommandService(log, &lcIDs{}, time.Second, 0)
	signaling := stations.NewSignalingService(log, time.Hour)
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), commands, signaling, nil, &lcIDs{}).
		ForgetStationsAfter(time.Hour)
	register := func(address string) (string, chan *stations.CommandMessage) {
		id, err := lc.RegisterStation(ctx, stations.RegisterRequest{Address: address})
		require.NoError(t, err)
		require.NoError(t, lc.RegisterStationForSignaling(ctx, id))

		ch := make(chan *stations.CommandMessage, 1)
		require.NoError(t, lc.SetStationCommandChannel(ctx, id, ch))

		return id, ch
	}
	old, oldCh := register("192.0.2.2")
	other, otherCh := register("192.0.2.3")
	_, err := signaling.CreateSession(ctx, "session-1", old, 7, "game-1")
	require.NoError(t, err)
	lc.ClearStationCommandChannel(old, oldCh)
	lc.ClearStationCommandChannel(other, otherCh)

	restarted, _ := register("192.0.2.2")

	assert.NotEqual(t, old, restarted)
	assert.False(t, commands.HasStation(old))

	_, busy := signaling.FindByOwner(7)
	assert.False(t, busy, "the player's session on the old station is closed")
	assert.True(t, commands.HasStation(other), "a station at another address may still come back")
}

// A station this hub no longer knows, whose clean-up failed when its stream ended, goes from
// Redis with the games only it had; it is not left until the hub restarts. A station
// still registering (in Redis, not yet in memory) is not taken for one: it must be missing
// twice in a row.
func TestSweepLostStations(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	commands := stations.NewCommandService(log, &lcIDs{}, time.Second, 0)
	signaling := stations.NewSignalingService(log, time.Hour)
	lc := stations.NewLifecycle(log, "hub-1", metadata, commands, signaling, libraryService, &lcIDs{})

	require.NoError(t, metadata.AddSatation(ctx, stations.Station{ID: "live-station"}))
	require.NoError(t, commands.RegisterStation(ctx, stations.Station{ID: "live-station"}))
	require.NoError(t, metadata.AddSatation(ctx, stations.Station{ID: "lost-station"}))
	require.NoError(t, lc.ProcessStationMessage(ctx, "lost-station", gamesMessage("src-1", "Elden Ring")))

	lc.SweepLostStations(ctx)
	listed, err := metadata.ListStations(ctx)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"live-station", "lost-station"}, listed, "missing once: may be registering")

	lc.SweepLostStations(ctx)
	listed, err = metadata.ListStations(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"live-station"}, listed)

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	assert.Empty(t, games, "the game only the lost station had")
}

// ctxRepo refuses work on a canceled context, as Redis does.
type ctxRepo struct{ *stubMetadataRepo }

func (r ctxRepo) DeleteMetadata(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return r.stubMetadataRepo.DeleteMetadata(ctx, id)
}

// The station's stream has ended, and its context with it, when the hub cleans up after the
// station: the clean-up still reaches Redis, or the station stays listed until the next sweep.
func TestDisconnectStation_RunsAfterTheStreamsContextEnded(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.DiscardHandler)
	repo := ctxRepo{newStubMetadataRepo()}
	repo.stations["station-1"] = stations.Station{ID: "station-1"}
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, repo),
		stations.NewCommandService(log, &lcIDs{}, time.Second, 0), stations.NewSignalingService(log, time.Hour), nil, &lcIDs{})

	ended, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, lc.DisconnectStation(ended, "station-1"))
	assert.NotContains(t, repo.stations, "station-1")
}
