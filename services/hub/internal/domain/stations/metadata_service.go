package stations

import (
	"cmp"
	"context"
	"log/slog"
	"math"
	"slices"
	"sort"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
)

type repository interface {
	AddMetadata(ctx context.Context, station Station) error
	SetLocation(ctx context.Context, station Station) error
	SetLoad(ctx context.Context, stationID string, load Load) error
	SetLibraryHash(ctx context.Context, stationID, hash string) error
	SetConnection(ctx context.Context, stationID string, connected bool) error
	SetAvailable(ctx context.Context, stationID string, available bool) error
	// ReadyStations are those of ids that are connected and available.
	ReadyStations(ctx context.Context, ids []string) ([]string, error)
	// Positions are where those of ids that have a place are.
	Positions(ctx context.Context, ids []string) (map[string]GeoLocation, error)
	GetStation(ctx context.Context, stationID string) (Station, error)
	DeleteMetadata(ctx context.Context, stationID string) error
	ListStations(ctx context.Context) ([]string, error)
}

// MetadataService is the metadata service.
type MetadataService struct {
	log        *slog.Logger
	repository repository
}

// NewMetadataService creates a metadata service.
func NewMetadataService(log *slog.Logger, repository repository) *MetadataService {
	return &MetadataService{log: log, repository: repository}
}

// AddSatation saves the station's metadata.
func (s *MetadataService) AddSatation(ctx context.Context, station Station) error {
	op := "MetadataService.Register"
	log := s.log.With(slog.String("op", op), slog.String("station_name", station.ID))

	if err := s.repository.AddMetadata(ctx, station); err != nil {
		log.ErrorContext(ctx, "failed to add station", slog.Any("error", err))
		return apperror.Wrap(err, ErrStationRegistrationFailed)
	}

	log.InfoContext(ctx, "station metadata added successfully")

	return nil
}

// UpdateStationLoad saves the station's current load.
func (s *MetadataService) UpdateStationLoad(ctx context.Context, stationID string, load Load) error {
	op := "MetadataService.UpdateStationLoad"
	log := s.log.With(slog.String("op", op), slog.String("station_id", stationID))

	if err := s.repository.SetLoad(ctx, stationID, load); err != nil {
		log.ErrorContext(ctx, "failed to update station load", slog.Any("error", err))
		return apperror.Wrap(err, ErrFailedToUpdateLoad)
	}

	// NET is traffic in Mbit/s, not a share of the link: the station's own downloads do not
	// take it out of play.
	available := load.CPU < 85.0 &&
		load.RAM < 85.0 &&
		load.GPU < 66.0 &&
		load.PlayerSlots > 0

	if err := s.repository.SetAvailable(ctx, stationID, available); err != nil {
		log.ErrorContext(ctx, "failed to update station availability", slog.Any("error", err))
		return apperror.Wrap(err, ErrFailedToUpdateLoad)
	}

	log.InfoContext(ctx, "station load updated successfully")

	return nil
}

// UpdateLibraryHash records the hash of the station's library report; a station that
// reports is connected. Which games it has the library keeps.
func (s *MetadataService) UpdateLibraryHash(ctx context.Context, stationID, hash string) error {
	op := "MetadataService.UpdateLibraryHash"
	log := s.log.With(slog.String("op", op), slog.String("station_id", stationID))

	if err := s.repository.SetLibraryHash(ctx, stationID, hash); err != nil {
		log.ErrorContext(ctx, "failed to update the station's library hash", slog.Any("error", err))
		return apperror.Wrap(err, ErrFailedToUpdateGames)
	}

	if err := s.repository.SetConnection(ctx, stationID, true); err != nil {
		log.ErrorContext(ctx, "failed to set station connected", slog.Any("error", err))
	}

	return nil
}

// MarkConnected records that the station has a command stream to the hub, and where
// it is: a station back after a break lost its place with its metadata.
func (s *MetadataService) MarkConnected(ctx context.Context, station Station) error {
	if err := s.repository.SetLocation(ctx, station); err != nil {
		return apperror.Wrap(err, ErrFailedToUpdateGames)
	}

	if err := s.repository.SetConnection(ctx, station.ID, true); err != nil {
		return apperror.Wrap(err, ErrFailedToUpdateGames)
	}

	return nil
}

// FindOptimalStations returns up to five of gameStations, the stations that have the game,
// nearest first, then least loaded.
func (s *MetadataService) FindOptimalStations(ctx context.Context, lon, lat float64, gameStations []string) ([]string, error) {
	op := "MetadataService.FindOptimalStations"
	log := s.log.With(
		slog.String("op", op),
		slog.Float64("lon", lon),
		slog.Float64("lat", lat),
	)

	// Only the stations that have the game are looked up: the work grows with them, not with
	// every station there is.
	eligibleStationIDs, err := s.repository.ReadyStations(ctx, gameStations)
	if err != nil {
		log.ErrorContext(ctx, "failed to get the ready stations", slog.Any("error", err))
		return nil, apperror.Wrap(err, ErrFailedToGetOptimalStation)
	}

	if len(eligibleStationIDs) == 0 {
		log.WarnContext(ctx, "no eligible stations found")
		return nil, ErrNoStationsAvailable
	}

	log.InfoContext(ctx, "found eligible stations", slog.Int("count", len(eligibleStationIDs)))

	// Nearest first, by the eligible stations' own places; a station without one comes after.
	filteredStationIDs := eligibleStationIDs
	distances := map[string]float64{}

	if isValidCoordinates(lon, lat) {
		positions, err := s.repository.Positions(ctx, eligibleStationIDs)
		if err != nil {
			log.ErrorContext(ctx, "failed to get the stations' places", slog.Any("error", err))
			return nil, apperror.Wrap(err, ErrFailedToGetOptimalStation)
		}

		filteredStationIDs, distances = nearestFirst(eligibleStationIDs, positions, lon, lat)
	} else {
		log.WarnContext(ctx, "invalid coordinates, skipping geo filtering")
	}

	// Step 5: Load station details and calculate scores
	// Limit to top 10 stations to check (performance optimization); with coordinates they are
	// the 10 nearest
	maxStationsToCheck := min(len(filteredStationIDs), 10)

	candidates := make([]stationCandidate, 0, maxStationsToCheck)
	for i := range maxStationsToCheck {
		stationID := filteredStationIDs[i]

		station, err := s.repository.GetStation(ctx, stationID)
		if err != nil {
			log.WarnContext(ctx, "failed to get station details, skipping",
				slog.String("station_id", stationID),
				slog.Any("error", err))

			continue
		}

		distance, known := distances[stationID]
		candidates = append(candidates, stationCandidate{
			stationID:   stationID,
			score:       calculateLoadScore(station.Load),
			distanceKm:  distance,
			hasDistance: known,
		})
	}

	if len(candidates) == 0 {
		log.ErrorContext(ctx, "no valid stations after loading details")
		return nil, ErrNoStationsAvailable
	}

	// Step 6: Nearest first, then least loaded; Step 7: up to 5
	result := rankStations(candidates, 5)

	log.InfoContext(ctx, "successfully found optimal stations",
		slog.Int("result_count", len(result)))

	return result, nil
}

// RemoveStation removes the station's metadata.
func (s *MetadataService) RemoveStation(ctx context.Context, stationID string) error {
	op := "MetadataService.Unregister"
	log := s.log.With(slog.String("op", op), slog.String("station_id", stationID))

	if err := s.repository.SetConnection(ctx, stationID, false); err != nil {
		log.ErrorContext(ctx, "failed to set station disconnected", slog.Any("error", err))
	}

	if err := s.repository.SetAvailable(ctx, stationID, false); err != nil {
		log.ErrorContext(ctx, "failed to set station unavailable", slog.Any("error", err))
	}

	if err := s.repository.DeleteMetadata(ctx, stationID); err != nil {
		log.ErrorContext(ctx, "failed to unregister station", slog.Any("error", err))
		return apperror.Wrap(err, ErrFailedToUnregister)
	}

	return nil
}

// Station is what Redis keeps of the station: load, games hash, connected and available.
func (s *MetadataService) Station(ctx context.Context, stationID string) (Station, error) {
	return s.repository.GetStation(ctx, stationID)
}

// ListStations returns the ids of all stations recorded in Redis, connected or not.
func (s *MetadataService) ListStations(ctx context.Context) ([]string, error) {
	ids, err := s.repository.ListStations(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "failed to list stations", slog.String("op", "MetadataService.ListStations"), slog.Any("error", err))
		return nil, apperror.Wrap(err, ErrFailedToListStations)
	}

	return ids, nil
}

// isValidCoordinates checks if coordinates are valid.
func isValidCoordinates(lon, lat float64) bool {
	// Check for suspicious coordinates (0,0 or out of range)
	if (lon == 0 && lat == 0) || (lon < -180 || lon > 180) || (lat < -90 || lat > 90) {
		return false
	}

	return true
}

// nearestFirst orders ids by their distance from lon, lat in km, the ones without a place last in
// their own order, and gives the distances it knows.
func nearestFirst(ids []string, positions map[string]GeoLocation, lon, lat float64) ([]string, map[string]float64) {
	distances := make(map[string]float64, len(positions))

	for id, pos := range positions {
		distances[id] = distanceKm(lon, lat, pos.Longitude, pos.Latitude)
	}

	ordered := slices.Clone(ids)
	slices.SortStableFunc(ordered, func(a, b string) int {
		da, aKnown := distances[a]
		db, bKnown := distances[b]

		switch {
		case aKnown && bKnown:
			return cmp.Compare(da, db)
		case aKnown:
			return -1
		case bKnown:
			return 1
		}

		return 0
	})

	return ordered, distances
}

// earthRadiusKm is the mean radius Redis's own GEO commands use.
const earthRadiusKm = 6372.797560856

// distanceKm is the great-circle distance between two points, as GEODIST measures it.
func distanceKm(lon1, lat1, lon2, lat2 float64) float64 {
	rad := math.Pi / 180
	dLat, dLon := (lat2-lat1)*rad, (lon2-lon1)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)

	return 2 * earthRadiusKm * math.Asin(math.Sqrt(h))
}

// calculateLoadScore calculates a score based on station load
// Lower score means better (less loaded) station.
func calculateLoadScore(load Load) float32 {
	// Calculate average load across CPU, RAM, GPU (0-100 scale); NET, in Mbit/s, has no
	// common scale with them and is left out.
	avgLoad := (load.CPU + load.RAM + load.GPU) / 3.0

	// Factor in available player slots (more slots = better)
	// If station has free slots, reduce the score
	if load.PlayerSlots > 0 {
		// Normalize by dividing by available slots
		// More slots available = lower score
		avgLoad /= float32(load.PlayerSlots)
	} else {
		// No slots available - heavily penalize this station
		avgLoad *= 10
	}

	return avgLoad
}

// stationCandidate is a station that can take the player, with its load score (lower is
// better) and its distance from the player when the player's place is known.
type stationCandidate struct {
	stationID   string
	score       float32
	distanceKm  float64
	hasDistance bool
}

// distanceBucketKm groups stations at about the same distance from the player: within a
// bucket the latency differs little, so the less loaded station goes first.
const distanceBucketKm = 100

// rankStations orders the candidates nearest first and, among stations about as near, least
// loaded first, and returns up to limit IDs. Without distances it orders by load alone.
func rankStations(candidates []stationCandidate, limit int) []string {
	sorted := append([]stationCandidate(nil), candidates...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.hasDistance && b.hasDistance {
			ba, bb := int(a.distanceKm/distanceBucketKm), int(b.distanceKm/distanceBucketKm)
			if ba != bb {
				return ba < bb
			}
		} else if a.hasDistance != b.hasDistance {
			return a.hasDistance
		}

		return a.score < b.score
	})

	if len(sorted) > limit {
		sorted = sorted[:limit]
	}

	ids := make([]string, len(sorted))
	for i, c := range sorted {
		ids[i] = c.stationID
	}

	return ids
}
