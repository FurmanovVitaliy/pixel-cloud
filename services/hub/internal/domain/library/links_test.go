package library

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A report replaces the station's games; one with a failed game keeps the games it left out;
// a station that leaves takes only its own links with it.
func TestLinks(t *testing.T) {
	t.Parallel()

	l := newLinks()
	l.set("a", []StationGame{{GameID: "elden", SourceID: "1"}, {GameID: "hades", SourceID: "2"}}, false)
	l.set("b", []StationGame{{GameID: "hades", SourceID: "9"}}, false)

	l.set("a", []StationGame{{GameID: "elden", SourceID: "3"}}, true)
	assert.Equal(t, 2, l.count("a"), "a report with a failed game keeps the others")

	sourceID, ok := l.sourceID("a", "elden")
	assert.True(t, ok)
	assert.Equal(t, "3", sourceID)

	l.set("a", []StationGame{{GameID: "elden", SourceID: "3"}}, false)
	assert.Equal(t, []string{"b"}, l.stations("hades"))

	assert.Equal(t, 1, l.drop("a"))
	assert.False(t, l.has("elden"))
	assert.True(t, l.has("hades"))
	_, ok = l.sourceID("a", "elden")
	assert.False(t, ok)

	l.set("c", nil, false)
	assert.Zero(t, l.count("c"))
	assert.NotContains(t, l.byStation, "c", "a station with no games holds no entry")
}
