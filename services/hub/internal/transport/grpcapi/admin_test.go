package grpcapi

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeAdminPolicy struct {
	stations     []play.AdminStationDTO
	sessions     []play.AdminPlaySessionDTO
	stopped      []string
	playing      int64
	disconnected []string
}

func (f *fakeAdminPolicy) DisconnectStation(_ context.Context, stationID string) error {
	f.disconnected = append(f.disconnected, stationID)

	return nil
}

func (f *fakeAdminPolicy) AdminRestoreSaves(_ context.Context, userID int64, restore func() error) error {
	if userID == f.playing {
		return play.ErrPlayerInSession
	}

	return restore()
}

func (f *fakeAdminPolicy) AdminForgetSaves(_ context.Context, userID int64) error {
	if userID == f.playing {
		return play.ErrPlayerInSession
	}

	return nil
}

func (f *fakeAdminPolicy) AdminStations(context.Context) ([]play.AdminStationDTO, error) {
	return f.stations, nil
}

func (f *fakeAdminPolicy) AdminPlaySessions(context.Context) []play.AdminPlaySessionDTO {
	return f.sessions
}

func (f *fakeAdminPolicy) AdminStopPlaySession(_ context.Context, id string) error {
	for _, s := range f.sessions {
		if s.ID == id {
			f.stopped = append(f.stopped, id)
			return nil
		}
	}

	return play.ErrPlaySessionNotFound
}

const sessionID = "2b5a6f2e-0000-4000-8000-000000000001"

func newAdminAPI(t *testing.T) (*hubAdminAPI, *fakeAdminPolicy, *saves.Store) {
	t.Helper()

	store, err := saves.NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)

	since := time.Unix(1_700_000_000, 0)
	f := &fakeAdminPolicy{
		stations: []play.AdminStationDTO{{
			Name: "station-1", Address: "192.0.2.2", ConnectedSince: since,
			Load: stations.Load{CPU: 12, GPU: 30, RAM: 40, NET: 5, PlayerSlots: 2}, Games: 4, Available: true, Connected: true,
		}},
		sessions: []play.AdminPlaySessionDTO{{
			ID: sessionID, PlayerID: 7, GameID: "g", GameName: "Elden Ring",
			Station: "station-1", PlayerConnected: true, Started: since,
		}},
	}

	return &hubAdminAPI{play: f, stations: f, saves: store}, f, store
}

func TestAdmin_ListStations(t *testing.T) {
	t.Parallel()
	a, _, _ := newAdminAPI(t)
	res, err := a.ListStations(context.Background(), &pb.ListStationsRequest{})
	require.NoError(t, err)
	require.Len(t, res.Stations, 1)
	s := res.Stations[0]
	assert.Equal(t, "station-1", s.Name)
	assert.Equal(t, "192.0.2.2", s.Address)
	assert.Equal(t, int64(1_700_000_000), s.ConnectedSince)
	assert.InDelta(t, float32(12), s.Cpu, 1e-6)
	assert.InDelta(t, float32(40), s.Memory, 1e-6)
	assert.Equal(t, uint32(2), s.PlayerSlots)
	assert.Equal(t, uint32(4), s.Games)
	assert.True(t, s.Available)
	assert.True(t, s.Connected)
}

func TestAdmin_ListPlaySessions(t *testing.T) {
	t.Parallel()
	a, _, _ := newAdminAPI(t)
	res, err := a.ListPlaySessions(context.Background(), &pb.ListPlaySessionsRequest{})
	require.NoError(t, err)
	require.Len(t, res.Sessions, 1)
	assert.Equal(t, &pb.PlaySession{
		Id: sessionID, PlayerId: 7, GameId: "g", GameName: "Elden Ring",
		Station: "station-1", PlayerConnected: true, Started: 1_700_000_000,
	}, res.Sessions[0])
}

func TestAdmin_StopPlaySession(t *testing.T) {
	t.Parallel()
	a, f, _ := newAdminAPI(t)
	_, err := a.StopPlaySession(context.Background(), &pb.StopPlaySessionRequest{Id: "not-a-uuid"})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = a.StopPlaySession(context.Background(), &pb.StopPlaySessionRequest{Id: "2b5a6f2e-0000-4000-8000-000000000002"})
	assert.Equal(t, codes.NotFound, status.Code(err))
	_, err = a.StopPlaySession(context.Background(), &pb.StopPlaySessionRequest{Id: sessionID})
	require.NoError(t, err)
	assert.Equal(t, []string{sessionID}, f.stopped)
}

func TestAdmin_DeleteSaves(t *testing.T) {
	t.Parallel()
	a, f, store := newAdminAPI(t)
	_, err := store.Put("user_7", strings.NewReader("data"))
	require.NoError(t, err)
	_, err = a.DeleteSaves(context.Background(), &pb.DeleteSavesRequest{PlayerId: 0})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	f.playing = 7
	_, err = a.DeleteSaves(context.Background(), &pb.DeleteSavesRequest{PlayerId: 7})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err), "the session still open")
	_, _, err = store.Open("user_7")
	require.NoError(t, err, "the copy stays")

	f.playing = 0
	_, err = a.DeleteSaves(context.Background(), &pb.DeleteSavesRequest{PlayerId: 7})
	require.NoError(t, err)
	_, _, err = store.Open("user_7")
	assert.ErrorIs(t, err, saves.ErrNoSaves)
}

// The owner sees the player's copies and makes an older one the newest, not while they play.
func TestAdmin_ListAndRestoreSaves(t *testing.T) {
	t.Parallel()
	a, f, store := newAdminAPI(t)
	store.KeepVersions(3)
	v1, err := store.Put("user_7", strings.NewReader("good"))
	require.NoError(t, err)
	_, err = store.Put("user_7", strings.NewReader("broken"))
	require.NoError(t, err)

	list, err := a.ListSaves(context.Background(), &pb.ListSavesRequest{PlayerId: 7})
	require.NoError(t, err)
	require.Len(t, list.Versions, 2)
	assert.Equal(t, v1, list.Versions[1].Version)
	assert.Equal(t, int64(len("good")), list.Versions[1].Size)

	f.playing = 7
	_, err = a.RestoreSaves(context.Background(), &pb.RestoreSavesRequest{PlayerId: 7, Version: v1})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	f.playing = 0
	_, err = a.RestoreSaves(context.Background(), &pb.RestoreSavesRequest{PlayerId: 7, Version: 1})
	assert.Equal(t, codes.NotFound, status.Code(err))
	res, err := a.RestoreSaves(context.Background(), &pb.RestoreSavesRequest{PlayerId: 7, Version: v1})
	require.NoError(t, err)
	version, file, err := store.Open("user_7")
	require.NoError(t, err)

	defer file.Close()

	data, _ := io.ReadAll(file)

	assert.Equal(t, res.Version, version)
	assert.Equal(t, "good", string(data))
}
