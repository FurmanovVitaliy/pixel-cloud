package stats

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPoints_HostingCountsTwice(t *testing.T) {
	t.Parallel()
	assert.Equal(t, int64(0), Points(59*time.Minute, 0))
	assert.Equal(t, int64(5), Points(time.Hour, 2*time.Hour))
	assert.Equal(t, int64(1), Points(30*time.Minute, 15*time.Minute))
}

func TestBadges_CapProgressAtGoal(t *testing.T) {
	t.Parallel()

	badges := Badges(Summary{Played: 12 * time.Hour, Sessions: 3, Guests: 2})

	byID := map[string]Badge{}
	for _, b := range badges {
		byID[b.ID] = b
	}

	assert.Equal(t, Badge{ID: "player-10h", Progress: 10, Goal: 10, Earned: true, Reward: 25}, byID["player-10h"])
	assert.Equal(t, Badge{ID: "player-100h", Progress: 12, Goal: 100, Reward: 100}, byID["player-100h"])
	assert.True(t, byID["first-guest"].Earned)
	assert.Equal(t, Badge{ID: "guests-5", Progress: 2, Goal: 5, Reward: 50}, byID["guests-5"])
	assert.False(t, byID["host-10h"].Earned)
}

func TestTotal_AddsEarnedBadgesOnly(t *testing.T) {
	t.Parallel()

	sum := Summary{Played: 12 * time.Hour, Sessions: 3, Guests: 2}
	sum.Badges = Badges(sum)

	// 12 h played, then first-session 10, player-10h 25 and first-guest 10; player-100h and
	// guests-5 are not earned yet.
	assert.Equal(t, int64(12+10+25+10), Total(sum))
}
