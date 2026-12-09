package stations

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Distances as Redis's GEODIST gives them: Moscow to Saint Petersburg is about 634 km.
func TestDistanceKm(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 634, distanceKm(37.6173, 55.7558, 30.3351, 59.9343), 2)
	assert.InDelta(t, 0, distanceKm(10, 10, 10, 10), 1e-9)
}

// The nearest of the ready stations comes first, however many stations nearer to the player
// have no copy of the game; stations without a place keep their order after the rest.
func TestNearestFirst(t *testing.T) {
	t.Parallel()

	positions := map[string]GeoLocation{}

	var ids []string

	// 200 ready stations, the farther the higher their number; one with no place at the start.
	ids = append(ids, "nowhere")

	for i := 199; i >= 0; i-- {
		id := fmt.Sprintf("s%03d", i)
		ids = append(ids, id)
		positions[id] = GeoLocation{StationID: id, Longitude: 30 + float64(i)*0.01, Latitude: 60}
	}

	ordered, distances := nearestFirst(ids, positions, 30, 60)

	assert.Equal(t, "s000", ordered[0])
	assert.Equal(t, "s199", ordered[199])
	assert.Equal(t, "nowhere", ordered[200], "a station without a place comes last")
	assert.InDelta(t, 0, distances["s000"], 1e-6)
	assert.NotContains(t, distances, "nowhere")
}
