package redis

import (
	"context"
	"errors"
	"strconv"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/go-redis/redis/v8"
)

// Errors returned by the station storage.
var (
	ErrFailedToAddMetadata    = apperror.New("station-dao", "SD-000", "failed to add station metadata")
	ErrFailedToSetLoad        = apperror.New("station-dao", "SD-001", "failed to set station load")
	ErrFailedToSetLibrary     = apperror.New("station-dao", "SD-002", "failed to set station library")
	ErrFailedToGetStationGame = apperror.New("station-dao", "SD-003", "failed to get station game")
	ErrFailedToDeleteMetadata = apperror.New("station-dao", "SD-004", "failed to delete station metadata")
	ErrFailedToListStations   = apperror.New("station-dao", "SD-005", "failed to list stations")
)

// The keys of the stations. A station's own keys are stationKeys; knownKey lists every station that
// has any, so nothing walks the keyspace to find them.
const (
	knownKey     = "stations:known"
	connectedKey = "stations:connected"
	availableKey = "stations:available"
	geoKey       = "stations:geo_index"
)

// stationKeys are the keys a station has of its own.
func stationKeys(stationID string) []string {
	key := "stations:" + stationID

	return []string{key + ":location", key + ":load", key + ":library_hash", key + ":owner", key + ":meta"}
}

// StationStorage keeps the stations' metadata, games and load in Redis.
type StationStorage struct {
	client redisClient.RedisClient
}

// NewStationStorage creates the station storage over the Redis client.
func NewStationStorage(client redisClient.RedisClient) *StationStorage {
	return &StationStorage{client: client}
}

// AddMetadata saves the station's metadata.
func (s *StationStorage) AddMetadata(ctx context.Context, station stations.Station) error {
	pipe := s.client.TxPipeline()
	stationKey := "stations:" + station.ID

	pipe.SAdd(ctx, knownKey, station.ID)
	addLocation(ctx, pipe, station)

	pipe.HSet(ctx, stationKey+":load", map[string]any{
		"cpu":          station.Load.CPU,
		"ram":          station.Load.RAM,
		"gpu":          station.Load.GPU,
		"net":          station.Load.NET,
		"player_slots": station.Load.PlayerSlots,
	})

	if _, err := pipe.Exec(ctx); err != nil {
		return apperror.Wrap(err, ErrFailedToAddMetadata)
	}

	return nil
}

// SetLocation writes where the station is, as AddMetadata does, and leaves its load alone.
func (s *StationStorage) SetLocation(ctx context.Context, station stations.Station) error {
	pipe := s.client.TxPipeline()
	addLocation(ctx, pipe, station)

	if _, err := pipe.Exec(ctx); err != nil {
		return apperror.Wrap(err, ErrFailedToAddMetadata)
	}

	return nil
}

func addLocation(ctx context.Context, pipe redis.Pipeliner, station stations.Station) {
	pipe.SAdd(ctx, knownKey, station.ID)
	pipe.HSet(ctx, "stations:"+station.ID+":location", map[string]any{
		"country":  station.Geo.Country,
		"region":   station.Geo.Region,
		"city":     station.Geo.City,
		"timezone": station.Geo.Timezone,
	})
	pipe.GeoAdd(ctx, geoKey, &redis.GeoLocation{
		Name:      station.ID,
		Longitude: float64(station.Geo.Lon),
		Latitude:  float64(station.Geo.Lat),
	})
}

// SetLoad saves the station's load.
func (s *StationStorage) SetLoad(ctx context.Context, stationID string, load stations.Load) error {
	pipe := s.client.TxPipeline()
	pipe.SAdd(ctx, knownKey, stationID)
	pipe.HSet(ctx, "stations:"+stationID+":load", map[string]any{
		"cpu": load.CPU, "gpu": load.GPU, "ram": load.RAM, "net": load.NET, "player_slots": load.PlayerSlots,
	})

	_, err := pipe.Exec(ctx)
	if err != nil {
		return ErrFailedToSetLoad
	}

	return nil
}

// SetLibraryHash records the hash of the station's last library report.
func (s *StationStorage) SetLibraryHash(ctx context.Context, stationID, hash string) error {
	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.SAdd(ctx, knownKey, stationID)
		pipe.Set(ctx, "stations:"+stationID+":library_hash", hash, 0)

		return nil
	})
	if err != nil {
		return apperror.Wrap(err, ErrFailedToSetLibrary)
	}

	return nil
}

// SetConnection adds the station to the connected set, or removes it.
func (s *StationStorage) SetConnection(ctx context.Context, stationID string, connected bool) error {
	if connected {
		_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
			pipe.SAdd(ctx, knownKey, stationID)
			pipe.SAdd(ctx, connectedKey, stationID)

			return nil
		})

		return err
	}

	return s.client.SRem(ctx, connectedKey, stationID)
}

// SetAvailable adds the station to the available set, or removes it.
func (s *StationStorage) SetAvailable(ctx context.Context, stationID string, available bool) error {
	if available {
		return s.client.SAdd(ctx, availableKey, stationID)
	}

	return s.client.SRem(ctx, availableKey, stationID)
}

// DeleteMetadata removes everything Redis holds for the station, by name: its own keys and its place
// in the sets, at once.
func (s *StationStorage) DeleteMetadata(ctx context.Context, stationID string) error {
	addr, _ := s.client.HGet(ctx, stationMetaKey(stationID), "address")

	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(ctx, stationKeys(stationID)...)
		pipe.ZRem(ctx, geoKey, stationID)
		pipe.SRem(ctx, availableKey, stationID)
		pipe.SRem(ctx, connectedKey, stationID)
		pipe.SRem(ctx, knownKey, stationID)

		if addr != "" {
			pipe.SRem(ctx, stationsByAddressKey(addr), stationID)
		}

		return nil
	})
	if err != nil {
		return apperror.Wrap(err, ErrFailedToDeleteMetadata)
	}

	return nil
}

// ListStations returns every station Redis holds anything for: the known set, and the connected,
// available and geo sets for what an older hub recorded before the known set.
func (s *StationStorage) ListStations(ctx context.Context) ([]string, error) {
	pipe := s.client.Pipeline()
	known := pipe.SMembers(ctx, knownKey)
	connected := pipe.SMembers(ctx, connectedKey)
	available := pipe.SMembers(ctx, availableKey)
	geo := pipe.ZRange(ctx, geoKey, 0, -1)

	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, apperror.Wrap(err, ErrFailedToListStations)
	}

	ids := make(map[string]struct{})

	for _, cmd := range []*redis.StringSliceCmd{known, connected, available, geo} {
		for _, id := range cmd.Val() {
			ids[id] = struct{}{}
		}
	}

	stationIDs := make([]string, 0, len(ids))
	for id := range ids {
		stationIDs = append(stationIDs, id)
	}

	return stationIDs, nil
}

// ReadyStations are those of ids that are connected and available, in their order: two set
// lookups of just these ids, whatever the number of stations.
func (s *StationStorage) ReadyStations(ctx context.Context, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	members := make([]any, len(ids))
	for i, id := range ids {
		members[i] = id
	}

	pipe := s.client.Pipeline()
	connected := pipe.Do(ctx, append([]any{"SMISMEMBER", connectedKey}, members...)...)
	available := pipe.Do(ctx, append([]any{"SMISMEMBER", availableKey}, members...)...)

	if _, err := pipe.Exec(ctx); err != nil {
		return nil, apperror.Wrap(err, ErrFailedToGetStationGame)
	}

	isConnected, err := connected.Int64Slice()
	if err != nil { //coverage:ignore SMISMEMBER answers integers
		return nil, apperror.Wrap(err, ErrFailedToGetStationGame)
	}

	isAvailable, err := available.Int64Slice()
	if err != nil { //coverage:ignore SMISMEMBER answers integers
		return nil, apperror.Wrap(err, ErrFailedToGetStationGame)
	}

	ready := make([]string, 0, len(ids))

	for i, id := range ids {
		if isConnected[i] == 1 && isAvailable[i] == 1 {
			ready = append(ready, id)
		}
	}

	return ready, nil
}

// Positions are where those of ids that have a place are, by id.
func (s *StationStorage) Positions(ctx context.Context, ids []string) (map[string]stations.GeoLocation, error) {
	if len(ids) == 0 {
		return map[string]stations.GeoLocation{}, nil
	}

	pipe := s.client.Pipeline()
	cmd := pipe.GeoPos(ctx, geoKey, ids...)

	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, apperror.Wrap(err, ErrFailedToGetStationGame)
	}

	positions := make(map[string]stations.GeoLocation, len(ids))

	for i, pos := range cmd.Val() {
		if pos != nil {
			positions[ids[i]] = stations.GeoLocation{StationID: ids[i], Longitude: pos.Longitude, Latitude: pos.Latitude}
		}
	}

	return positions, nil
}

// GetStation returns full station information by ID.
func (s *StationStorage) GetStation(ctx context.Context, stationID string) (stations.Station, error) {
	pipe := s.client.Pipeline()
	stationKey := "stations:" + stationID

	locationCmd := pipe.HGetAll(ctx, stationKey+":location")
	libraryHashCmd := pipe.Get(ctx, stationKey+":library_hash")
	loadCmd := pipe.HGetAll(ctx, stationKey+":load")
	geoCmd := pipe.GeoPos(ctx, geoKey, stationID)
	connectedCmd := pipe.SIsMember(ctx, connectedKey, stationID)
	availableCmd := pipe.SIsMember(ctx, availableKey, stationID)

	// Execute all commands at once
	_, err := pipe.Exec(ctx)
	if err != nil && !errors.Is(err, redis.Nil) {
		return stations.Station{}, apperror.Wrap(err, ErrFailedToGetStationGame)
	}

	// Process location data
	location, err := locationCmd.Result()
	if err != nil { //coverage:ignore Redis failing between two calls of one operation
		return stations.Station{}, apperror.Wrap(err, ErrFailedToGetStationGame).WithFields(apperror.ErrorFields{
			"station_id": stationID,
		})
	}
	// A station Redis no longer keeps, as one whose stream ended, has no location. Wrap of a
	// nil error is nil, so this is said on its own.
	if len(location) == 0 {
		return stations.Station{}, ErrFailedToGetStationGame.WithFields(apperror.ErrorFields{
			"station_id": stationID,
		})
	}

	station := stations.Station{
		ID: stationID,
		Geo: stations.Geo{
			Country:  location["country"],
			Region:   location["region"],
			City:     location["city"],
			Timezone: location["timezone"],
		},
	}

	// Process library hash
	if hash, err := libraryHashCmd.Result(); err == nil {
		station.LibraryHash = hash
	}

	// Process load data
	if load, err := loadCmd.Result(); err == nil {
		station.Load = parseLoad(load)
	}

	// Process geo coordinates
	if geoPos, err := geoCmd.Result(); err == nil && len(geoPos) > 0 && geoPos[0] != nil {
		station.Geo.Lon = geoPos[0].Longitude
		station.Geo.Lat = geoPos[0].Latitude
	}

	// Check connection and availability status
	station.Connected, _ = connectedCmd.Result()
	station.Available, _ = availableCmd.Result()

	return station, nil
}

// parseLoad is a helper function to parse load data from Redis hash.
func parseLoad(loadData map[string]string) stations.Load {
	return stations.Load{
		CPU:         parseFloat32(loadData["cpu"]),
		RAM:         parseFloat32(loadData["ram"]),
		GPU:         parseFloat32(loadData["gpu"]),
		NET:         parseFloat32(loadData["net"]),
		PlayerSlots: uint32(parseInt(loadData["player_slots"])), //nolint:gosec // G115: the station reported the value as uint32
	}
}

// parseFloat32 converts string to float32.
func parseFloat32(s string) float32 {
	v, _ := strconv.ParseFloat(s, 32)
	return float32(v)
}

// parseInt converts string to int.
func parseInt(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}
