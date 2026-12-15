package stations

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A near station goes before a far one even if it is busier; stations about as near go least
// loaded first.
func TestRankStations_NearestThenLeastLoaded(t *testing.T) {
	t.Parallel()

	got := rankStations([]stationCandidate{
		{stationID: "far-idle", score: 1, distanceKm: 900, hasDistance: true},
		{stationID: "near-busy", score: 40, distanceKm: 20, hasDistance: true},
		{stationID: "near-idle", score: 5, distanceKm: 70, hasDistance: true},
	}, 5)

	assert.Equal(t, []string{"near-idle", "near-busy", "far-idle"}, got)
}

// Without the player's place the load alone decides, and the limit holds.
func TestRankStations_ByLoadWithoutDistances(t *testing.T) {
	t.Parallel()

	got := rankStations([]stationCandidate{
		{stationID: "b", score: 30},
		{stationID: "a", score: 10},
		{stationID: "c", score: 20},
	}, 2)

	assert.Equal(t, []string{"a", "c"}, got)
}
