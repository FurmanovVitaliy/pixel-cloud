package stations_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubMetadataRepo struct {
	stations      map[string]stations.Station
	ready         []string
	positions     map[string]stations.GeoLocation
	list          []string
	addErr        error
	setLocErr     error
	setLoadErr    error
	setAvailErr   error
	setHashErr    error
	setConnErr    error
	readyErr      error
	posErr        error
	getErr        map[string]error
	delErr        error
	listErr       error
	lastAvailable map[string]bool
	lastConnected map[string]bool
}

func newStubMetadataRepo() *stubMetadataRepo {
	return &stubMetadataRepo{
		stations:      map[string]stations.Station{},
		positions:     map[string]stations.GeoLocation{},
		getErr:        map[string]error{},
		lastAvailable: map[string]bool{},
		lastConnected: map[string]bool{},
	}
}

func (r *stubMetadataRepo) AddMetadata(_ context.Context, st stations.Station) error {
	if r.addErr != nil {
		return r.addErr
	}

	r.stations[st.ID] = st

	return nil
}

func (r *stubMetadataRepo) SetLocation(_ context.Context, st stations.Station) error {
	if r.setLocErr != nil {
		return r.setLocErr
	}

	cur := r.stations[st.ID]
	cur.Geo = st.Geo
	r.stations[st.ID] = cur

	return nil
}

func (r *stubMetadataRepo) SetLoad(_ context.Context, id string, load stations.Load) error {
	if r.setLoadErr != nil {
		return r.setLoadErr
	}

	cur := r.stations[id]
	cur.Load = load
	r.stations[id] = cur

	return nil
}

func (r *stubMetadataRepo) SetLibraryHash(_ context.Context, id, hash string) error {
	if r.setHashErr != nil {
		return r.setHashErr
	}

	cur := r.stations[id]
	cur.LibraryHash = hash
	r.stations[id] = cur

	return nil
}

func (r *stubMetadataRepo) SetConnection(_ context.Context, id string, connected bool) error {
	if r.setConnErr != nil {
		return r.setConnErr
	}

	r.lastConnected[id] = connected

	return nil
}

func (r *stubMetadataRepo) SetAvailable(_ context.Context, id string, available bool) error {
	if r.setAvailErr != nil {
		return r.setAvailErr
	}

	r.lastAvailable[id] = available

	return nil
}

func (r *stubMetadataRepo) ReadyStations(_ context.Context, _ []string) ([]string, error) {
	if r.readyErr != nil {
		return nil, r.readyErr
	}

	return r.ready, nil
}

func (r *stubMetadataRepo) Positions(_ context.Context, _ []string) (map[string]stations.GeoLocation, error) {
	if r.posErr != nil {
		return nil, r.posErr
	}

	return r.positions, nil
}

func (r *stubMetadataRepo) GetStation(_ context.Context, id string) (stations.Station, error) {
	if err := r.getErr[id]; err != nil {
		return stations.Station{}, err
	}

	st, ok := r.stations[id]
	if !ok {
		return stations.Station{}, stations.ErrStationNotFound
	}

	return st, nil
}

func (r *stubMetadataRepo) DeleteMetadata(_ context.Context, id string) error {
	if r.delErr != nil {
		return r.delErr
	}

	delete(r.stations, id)

	return nil
}

func (r *stubMetadataRepo) ListStations(_ context.Context) ([]string, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}

	return r.list, nil
}

func TestMetadataService_AddStationAndUpdateLoadThresholds(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := newStubMetadataRepo()
	svc := stations.NewMetadataService(slog.New(slog.DiscardHandler), repo)

	require.NoError(t, svc.AddSatation(ctx, stations.Station{ID: "st-1"}))
	st, err := svc.Station(ctx, "st-1")
	require.NoError(t, err)
	assert.Equal(t, "st-1", st.ID)

	repo.addErr = errors.New("redis down")
	err = svc.AddSatation(ctx, stations.Station{ID: "st-2"})
	require.ErrorIs(t, err, stations.ErrStationRegistrationFailed)

	// Availability thresholds: CPU < 85, RAM < 85, GPU < 66, PlayerSlots > 0.
	// High NET traffic alone must not mark the station unavailable.
	cases := []struct {
		name  string
		load  stations.Load
		avail bool
	}{
		{"healthy with high net", stations.Load{CPU: 84.9, RAM: 84.9, GPU: 65.9, NET: 999, PlayerSlots: 1}, true},
		{"cpu at limit", stations.Load{CPU: 85.0, RAM: 10, GPU: 10, PlayerSlots: 1}, false},
		{"ram at limit", stations.Load{CPU: 10, RAM: 85.0, GPU: 10, PlayerSlots: 1}, false},
		{"gpu at limit", stations.Load{CPU: 10, RAM: 10, GPU: 66.0, PlayerSlots: 1}, false},
		{"no player slots", stations.Load{CPU: 10, RAM: 10, GPU: 10, PlayerSlots: 0}, false},
	}
	for _, tc := range cases {
		require.NoError(t, svc.UpdateStationLoad(ctx, "st-1", tc.load), tc.name)
		assert.Equal(t, tc.avail, repo.lastAvailable["st-1"], tc.name)
	}

	repo.setAvailErr = errors.New("avail fail")

	require.ErrorIs(t, svc.UpdateStationLoad(ctx, "st-1", stations.Load{PlayerSlots: 1}), stations.ErrFailedToUpdateLoad)

	repo.setAvailErr = nil

	repo.setLoadErr = errors.New("load fail")

	require.ErrorIs(t, svc.UpdateStationLoad(ctx, "st-1", stations.Load{PlayerSlots: 1}), stations.ErrFailedToUpdateLoad)
}

func TestMetadataService_LibraryHashMarkConnectedRemoveAndList(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := newStubMetadataRepo()
	svc := stations.NewMetadataService(slog.New(slog.DiscardHandler), repo)

	require.NoError(t, svc.UpdateLibraryHash(ctx, "st-1", "h1"))
	assert.True(t, repo.lastConnected["st-1"])

	// SetConnection failure during UpdateLibraryHash is logged, not returned.
	repo.setConnErr = errors.New("conn fail")

	require.NoError(t, svc.UpdateLibraryHash(ctx, "st-1", "h2"))

	repo.setHashErr = errors.New("hash fail")

	require.ErrorIs(t, svc.UpdateLibraryHash(ctx, "st-1", "h3"), stations.ErrFailedToUpdateGames)

	repo.setHashErr = nil

	// MarkConnected requires both SetLocation and SetConnection.
	require.ErrorIs(t, svc.MarkConnected(ctx, stations.Station{ID: "st-1"}), stations.ErrFailedToUpdateGames)

	repo.setConnErr = nil
	repo.setLocErr = errors.New("loc fail")

	require.ErrorIs(t, svc.MarkConnected(ctx, stations.Station{ID: "st-1"}), stations.ErrFailedToUpdateGames)

	repo.setLocErr = nil

	require.NoError(t, svc.MarkConnected(ctx, stations.Station{ID: "st-1", Geo: stations.Geo{Lon: 4.9, Lat: 52.37}}))

	// ListStations
	repo.list = []string{"st-1", "st-2"}
	got, err := svc.ListStations(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"st-1", "st-2"}, got)

	repo.listErr = errors.New("list fail")
	_, err = svc.ListStations(ctx)
	require.ErrorIs(t, err, stations.ErrFailedToListStations)

	repo.listErr = nil

	// RemoveStation ignores SetConnection/SetAvailable errors and returns DeleteMetadata error.
	repo.setConnErr = errors.New("conn fail")
	repo.setAvailErr = errors.New("avail fail")

	require.NoError(t, svc.RemoveStation(ctx, "st-1"))

	repo.delErr = errors.New("del fail")

	require.ErrorIs(t, svc.RemoveStation(ctx, "st-1"), stations.ErrFailedToUnregister)
}

func TestMetadataService_FindOptimalStations(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	t.Run("repository and empty errors", func(t *testing.T) {
		t.Parallel()

		repo := newStubMetadataRepo()
		svc := stations.NewMetadataService(slog.New(slog.DiscardHandler), repo)

		repo.readyErr = errors.New("redis down")
		_, err := svc.FindOptimalStations(ctx, 4.9, 52.37, []string{"st-1"})
		require.ErrorIs(t, err, stations.ErrFailedToGetOptimalStation)

		repo.readyErr = nil

		_, err = svc.FindOptimalStations(ctx, 4.9, 52.37, []string{"st-1"})
		require.ErrorIs(t, err, stations.ErrNoStationsAvailable)

		repo.ready = []string{"st-1"}
		repo.posErr = errors.New("pos down")
		_, err = svc.FindOptimalStations(ctx, 4.9, 52.37, []string{"st-1"})
		require.ErrorIs(t, err, stations.ErrFailedToGetOptimalStation)
	})

	t.Run("skips failing GetStation and fails if none remain", func(t *testing.T) {
		t.Parallel()

		repo := newStubMetadataRepo()
		repo.ready = []string{"st-bad", "st-good"}
		repo.stations["st-good"] = stations.Station{ID: "st-good", Load: stations.Load{CPU: 10, PlayerSlots: 1}}
		repo.getErr["st-bad"] = errors.New("corrupt")

		svc := stations.NewMetadataService(slog.New(slog.DiscardHandler), repo)
		got, err := svc.FindOptimalStations(ctx, 0, 0, repo.ready) // invalid coords (0,0) skips Positions
		require.NoError(t, err)
		assert.Equal(t, []string{"st-good"}, got)

		repo.ready = []string{"st-bad"}
		_, err = svc.FindOptimalStations(ctx, 200, 10, repo.ready) // out-of-range lon skips Positions
		require.ErrorIs(t, err, stations.ErrNoStationsAvailable)
	})

	t.Run("ranks by load when coords invalid including zero-slot penalty and caps at 5", func(t *testing.T) {
		t.Parallel()

		repo := newStubMetadataRepo()
		svc := stations.NewMetadataService(slog.New(slog.DiscardHandler), repo)

		// 12 ready stations; max 10 checked, max 5 returned.
		// st-zero has low raw CPU/RAM/GPU but 0 PlayerSlots -> 10x penalty, so it loses to loaded stations with slots.
		repo.stations["st-zero"] = stations.Station{ID: "st-zero", Load: stations.Load{CPU: 5, RAM: 5, GPU: 5, PlayerSlots: 0}}
		repo.ready = append(repo.ready, "st-zero")

		for i := 1; i <= 11; i++ {
			id := fmt.Sprintf("st-%02d", i)
			repo.ready = append(repo.ready, id)
			repo.stations[id] = stations.Station{
				ID:   id,
				Load: stations.Load{CPU: float32(i * 5), RAM: 10, GPU: 10, PlayerSlots: 1},
			}
		}

		got, err := svc.FindOptimalStations(ctx, 0, 0, repo.ready)
		require.NoError(t, err)
		require.Len(t, got, 5)
		assert.Equal(t, []string{"st-01", "st-02", "st-03", "st-04", "st-05"}, got)
	})

	t.Run("valid coords order nearest first and rank", func(t *testing.T) {
		t.Parallel()

		repo := newStubMetadataRepo()
		repo.ready = []string{"no-pos-1", "no-pos-2", "far", "near"}
		repo.positions = map[string]stations.GeoLocation{
			"far":  {StationID: "far", Longitude: 13.4, Latitude: 52.52}, // Berlin
			"near": {StationID: "near", Longitude: 4.9, Latitude: 52.37}, // Amsterdam
		}
		repo.stations["far"] = stations.Station{ID: "far", Load: stations.Load{CPU: 1, PlayerSlots: 4}}
		repo.stations["near"] = stations.Station{ID: "near", Load: stations.Load{CPU: 50, PlayerSlots: 1}}
		repo.stations["no-pos-1"] = stations.Station{ID: "no-pos-1", Load: stations.Load{CPU: 20, PlayerSlots: 1}}
		repo.stations["no-pos-2"] = stations.Station{ID: "no-pos-2", Load: stations.Load{CPU: 10, PlayerSlots: 1}}

		svc := stations.NewMetadataService(slog.New(slog.DiscardHandler), repo)
		got, err := svc.FindOptimalStations(ctx, 4.9, 52.37, repo.ready)
		require.NoError(t, err)
		// Stations with known positions come first (near, far), then stations without positions by load (no-pos-2, no-pos-1).
		assert.Equal(t, []string{"near", "far", "no-pos-2", "no-pos-1"}, got)

		// Also verify ordering with 2 stations (known at end, and known at start).
		repo.ready = []string{"no-pos-1", "near"}
		got, err = svc.FindOptimalStations(ctx, 4.9, 52.37, repo.ready)
		require.NoError(t, err)
		assert.Equal(t, []string{"near", "no-pos-1"}, got)

		repo.ready = []string{"near", "no-pos-1"}
		got, err = svc.FindOptimalStations(ctx, 4.9, 52.37, repo.ready)
		require.NoError(t, err)
		assert.Equal(t, []string{"near", "no-pos-1"}, got)
	})
}
