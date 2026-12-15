package play_test

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	hubredis "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBindPlayer_OneSessionPerPlayer(t *testing.T) {
	t.Parallel()
	p, _, _, fake, _ := newPlayWithSession(t)

	id, err := p.BindPlayer(context.Background(), play.BindPlayerInputDTO{Credentials: alice, GameID: "game-1"})
	require.NoError(t, err)
	assert.Equal(t, "session-1", id)

	_, err = p.BindPlayer(context.Background(), play.BindPlayerInputDTO{Credentials: alice, GameID: "game-2"})
	require.ErrorIs(t, err, play.ErrPlayerHasSession)

	assert.Empty(t, fake.types())
}

func TestSessionEndedClosesTheSession(t *testing.T) {
	t.Parallel()
	_, lc, signaling, _, _ := newPlayWithSession(t)
	ended := stations.StationMessage{
		MessageType:    stations.StationMessageTypeTask,
		TaskType:       stations.TaskTypeSessionEnded,
		EndedSessionID: "session-1",
	}

	require.NoError(t, lc.ProcessStationMessage(context.Background(), "station-2", ended))

	_, err := signaling.GetSession("session-1")
	require.NoError(t, err)

	require.NoError(t, lc.ProcessStationMessage(context.Background(), "station-1", ended))

	_, err = signaling.GetSession("session-1")
	require.Error(t, err)

	_, busy := signaling.FindByOwner(aliceID)
	assert.False(t, busy)
}

func TestSavesAllowed(t *testing.T) {
	t.Parallel()
	p, lc, _, _, _ := newPlayWithSession(t)
	ctx := context.Background()

	assert.True(t, p.SavesAllowed(ctx, "station-1", "user_1"))
	assert.False(t, p.SavesAllowed(ctx, "station-2", "user_1"), "another station")
	assert.False(t, p.SavesAllowed(ctx, "station-1", "user_2"), "another player")
	assert.False(t, p.SavesAllowed(ctx, "", "user_1"), "a caller that does not name itself")

	ended := stations.StationMessage{
		MessageType:    stations.StationMessageTypeTask,
		TaskType:       stations.TaskTypeSessionEnded,
		EndedSessionID: "session-1",
	}
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", ended))

	assert.True(t, p.SavesAllowed(ctx, "station-1", "user_1"), "the final upload after the end")
	assert.False(t, p.SavesAllowed(ctx, "station-2", "user_1"))
}

func TestForgetSaves(t *testing.T) {
	t.Parallel()
	p, lc, _, _, _ := newPlayWithSession(t)
	ctx := context.Background()

	require.ErrorIs(t, p.AdminForgetSaves(ctx, aliceID), play.ErrPlayerInSession)
	assert.True(t, p.SavesAllowed(ctx, "station-1", "user_1"), "a refusal changes nothing")

	ended := stations.StationMessage{
		MessageType:    stations.StationMessageTypeTask,
		TaskType:       stations.TaskTypeSessionEnded,
		EndedSessionID: "session-1",
	}
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", ended))
	require.True(t, p.SavesAllowed(ctx, "station-1", "user_1"))

	require.NoError(t, p.AdminForgetSaves(ctx, aliceID))
	assert.False(t, p.SavesAllowed(ctx, "station-1", "user_1"), "the final upload is refused")
	assert.True(t, p.SavesForgotten(ctx, "user_1"))
	assert.False(t, p.SavesForgotten(ctx, "user_2"))
	require.NoError(t, p.AdminForgetSaves(ctx, aliceID), "once more")

	_, err := p.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: "game-1"})
	assert.ErrorIs(t, err, play.ErrPlayerForgotten, "no session to send the data from")
}

func TestRestoreSaves(t *testing.T) {
	t.Parallel()
	p, lc, _, _, _ := newPlayWithSession(t)
	ctx := context.Background()
	ran := 0
	restore := func() error { ran++; return nil }

	require.ErrorIs(t, p.AdminRestoreSaves(ctx, aliceID, restore), play.ErrPlayerInSession)

	ended := stations.StationMessage{
		MessageType:    stations.StationMessageTypeTask,
		TaskType:       stations.TaskTypeSessionEnded,
		EndedSessionID: "session-1",
	}
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", ended))
	require.True(t, p.SavesAllowed(ctx, "station-1", "user_1"), "the final upload the end allows")
	require.NoError(t, p.AdminRestoreSaves(ctx, aliceID, restore))
	assert.Equal(t, 1, ran)
	assert.False(t, p.SavesAllowed(ctx, "station-1", "user_1"), "it would replace the restored copy")

	require.NoError(t, p.AdminForgetSaves(ctx, aliceID))
	require.ErrorIs(t, p.AdminRestoreSaves(ctx, aliceID, restore), play.ErrPlayerForgotten)
	assert.Equal(t, 1, ran)
}

func TestEndPlay_EndsTheOwnSessionOfTheNamedGame(t *testing.T) {
	t.Parallel()
	p, _, signaling, fake, _ := newPlayWithSession(t)
	ctx := context.Background()

	bob := play.Credentials{AccessToken: "bob-token", SessionID: "b"}
	require.NoError(t, p.EndPlay(ctx, bob, "game-1"), "a player with no session has nothing to end")

	require.ErrorIs(t, p.EndPlay(ctx, alice, "game-2"), play.ErrPlaySessionNotFound)
	assert.Empty(t, fake.types())

	require.NoError(t, p.EndPlay(ctx, alice, "game-1"))
	assert.Equal(t, []stations.CommandType{stations.CommandTypeStopPlaySession}, fake.types())

	_, busy := signaling.FindByOwner(aliceID)
	assert.False(t, busy)
	assert.True(t, p.SavesAllowed(ctx, "station-1", "user_1"), "the stopped station still sends the final data")

	require.ErrorIs(t, p.EndPlay(ctx, play.Credentials{AccessToken: "nobody"}, "game-1"), play.ErrUnauthenticated)
}

// The player's request may go before the station has stopped the game (the browser's connection
// dropped): the hub still waits for the station's answer, which then finds it waiting.
func TestEndPlay_WaitsForTheStationWhenTheRequestGoes(t *testing.T) {
	t.Parallel()

	completed := stations.CommandStatusCompleted
	p, _, signaling, fake, _ := newPlayWithStation(t, func(ct stations.CommandType) *stations.CommandStatus {
		if ct == stations.CommandTypeStopPlaySession {
			time.Sleep(100 * time.Millisecond)
		}

		return &completed
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	require.NoError(t, p.EndPlay(ctx, alice, "game-1"))
	require.Eventually(t, func() bool { n, _ := fake.answers(); return n == 1 }, time.Second, 5*time.Millisecond)

	_, refused := fake.answers()
	assert.Empty(t, refused, "the hub waited for the station's answer")

	_, busy := signaling.FindByOwner(aliceID)
	assert.False(t, busy)
}

func TestSavesAllowed_TheLastStationKeepsItsFinalUpload(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	ids := &seqIDs{}
	commands := stations.NewCommandService(log, ids, time.Second, 0)
	signaling := stations.NewSignalingService(log, time.Hour)
	lc := stations.NewLifecycle(log, "hub-1", metadata, commands, signaling, libraryService, ids)
	p := play.NewService(log, libraryService, metadata, commands, lc, play.NewLocalSessionRouter(signaling), ids, fakePlayers{}, nil)

	refuse := map[string]bool{}

	var refuseMu sync.Mutex

	addStation := func(game, source string) string {
		id, err := lc.RegisterStation(ctx, stations.RegisterRequest{Country: "DE", City: "Berlin", Lat: 52.52, Lon: 13.40, PlayerSlots: 1})
		require.NoError(t, err)
		require.NoError(t, signaling.RegisterStation(ctx, id))
		t.Cleanup(func() { signaling.UnregisterStation(context.Background(), id) })
		require.NoError(t, lc.MarkStationConnected(ctx, id))
		require.NoError(t, lc.ProcessStationMessage(ctx, id, gamesMessage(source, game)))
		require.NoError(t, lc.ProcessStationMessage(ctx, id, loadMessage(stations.Load{PlayerSlots: 1})))

		ch := make(chan *stations.CommandMessage, 10)
		require.NoError(t, commands.SetStationCommandChannel(ctx, id, ch))
		t.Cleanup(func() { close(ch) })

		go func() {
			for cmd := range ch {
				refuseMu.Lock()

				status := stations.CommandStatusCompleted
				if refuse[id] && cmd.CommandType == stations.CommandTypeCreatePlaySession {
					status = stations.CommandStatusFailed
				}
				refuseMu.Unlock()

				_ = commands.HandleCommandResponse(ctx, id, &stations.CommandResponse{ID: cmd.ID, Status: status, ErrorMessage: "refused"})
			}
		}()

		return id
	}
	first := addStation("Elden Ring", "src-1")
	second := addStation("Hades", "src-2")

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 2)

	gameIDs := map[string]string{}
	for _, g := range games {
		gameIDs[g.Name] = g.ID
	}

	bind := func(game string) {
		_, bindErr := p.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: gameIDs[game], Lat: 52.52, Lon: 13.40})
		require.NoError(t, bindErr)
	}

	bind("Elden Ring")
	require.NoError(t, p.EndPlay(ctx, alice, gameIDs["Elden Ring"]))
	bind("Hades")

	assert.True(t, p.SavesAllowed(ctx, first, "user_1"), "the first station's final upload")
	assert.True(t, p.SavesAllowed(ctx, second, "user_1"), "the new session")
	assert.False(t, p.SavesAllowed(ctx, "station-3", "user_1"))

	require.NoError(t, p.EndPlay(ctx, alice, gameIDs["Hades"]))
	refuseMu.Lock()
	refuse[first], refuse[second] = true, true
	refuseMu.Unlock()

	_, err = p.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: gameIDs["Elden Ring"], Lat: 52.52, Lon: 13.40})
	require.Error(t, err)
	assert.True(t, p.SavesAllowed(ctx, first, "user_1"), "the first station's final upload, after its refusal")
	assert.True(t, p.SavesAllowed(ctx, second, "user_1"), "the second station's final upload")
}

func TestSavesAllowed_ARefusingStationGetsNoGrant(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	ids := &seqIDs{}
	commands := stations.NewCommandService(log, ids, time.Second, 0)
	signaling := stations.NewSignalingService(log, time.Hour)
	lc := stations.NewLifecycle(log, "hub-1", metadata, commands, signaling, libraryService, ids)
	p := play.NewService(log, libraryService, metadata, commands, lc, play.NewLocalSessionRouter(signaling), ids, fakePlayers{}, nil)

	id, err := lc.RegisterStation(ctx, stations.RegisterRequest{Country: "DE", City: "Berlin", Lat: 52.52, Lon: 13.40, PlayerSlots: 1})
	require.NoError(t, err)
	require.NoError(t, signaling.RegisterStation(ctx, id))
	t.Cleanup(func() { signaling.UnregisterStation(context.Background(), id) })
	require.NoError(t, lc.MarkStationConnected(ctx, id))
	require.NoError(t, lc.ProcessStationMessage(ctx, id, gamesMessage("src-1", "Elden Ring")))
	require.NoError(t, lc.ProcessStationMessage(ctx, id, loadMessage(stations.Load{PlayerSlots: 1})))

	ch := make(chan *stations.CommandMessage, 10)
	require.NoError(t, commands.SetStationCommandChannel(ctx, id, ch))
	t.Cleanup(func() { close(ch) })

	go func() {
		for cmd := range ch {
			_ = commands.HandleCommandResponse(ctx, id, &stations.CommandResponse{ID: cmd.ID, Status: stations.CommandStatusFailed, ErrorMessage: "refused"})
		}
	}()

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)

	_, err = p.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: games[0].ID, Lat: 52.52, Lon: 13.40})
	require.Error(t, err)
	assert.False(t, p.SavesAllowed(ctx, id, "user_1"))
}
