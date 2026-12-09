package stations_test

import (
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommandBuilderAndExtractPayload(t *testing.T) {
	t.Parallel()

	cmd := stations.NewCommandBuilder[stations.CreatePlaySessionPayload](stations.CommandTypeCreatePlaySession).
		WithTimeout(12 * time.Second).
		WithRetries(0).
		Build(stations.CreatePlaySessionPayload{
			GameID:    "game-1",
			Username:  "alice",
			SessionID: "sess-1",
		})

	assert.Empty(t, cmd.ID)
	assert.Equal(t, int32(5), cmd.Priority)
	assert.Equal(t, 12*time.Second, cmd.Timeout)
	assert.Equal(t, int32(0), cmd.MaxRetries)
	assert.Equal(t, stations.CommandTypeCreatePlaySession, cmd.CommandType)

	got, err := stations.ExtractPayload[stations.CreatePlaySessionPayload](cmd)
	require.NoError(t, err)
	assert.Equal(t, "game-1", got.GameID)
	assert.Equal(t, "alice", got.Username)

	// Wrong target payload type must fail rather than panic or return a zero payload silently.
	_, err = stations.ExtractPayload[stations.SessionCommandPayload](cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid payload type")
}

func TestNewStation_DefaultsDisconnectedAndUnavailable(t *testing.T) {
	t.Parallel()

	geo := stations.Geo{Country: "NL", City: "Amsterdam", Lon: 4.9, Lat: 52.37}
	load := stations.Load{CPU: 10, RAM: 20, GPU: 5, PlayerSlots: 2}
	games := []stations.Game{{ID: "g1", SourceID: "s1"}}

	st := stations.NewStation("st-1", geo, load, games, "hash-1")
	assert.Equal(t, "st-1", st.ID)
	assert.Equal(t, geo, st.Geo)
	assert.Equal(t, load, st.Load)
	assert.Equal(t, games, st.Games)
	assert.Equal(t, "hash-1", st.LibraryHash)
	assert.False(t, st.Connected)
	assert.False(t, st.Available)
	assert.Nil(t, st.CommandWriter)
}

func TestIdentityGenerator_UniqueIDsAndNameWrapAround(t *testing.T) {
	t.Parallel()

	gen := stations.NewIdentityGenerator()

	id1 := gen.GenerateID()
	id2 := gen.GenerateID()
	assert.NotEqual(t, id1, id2)
	_, err := uuid.Parse(id1)
	require.NoError(t, err)

	// First pass: 98 adjectives * 24 scientists = 2352 unique names without suffix.
	const firstPass = 98 * 24

	seen := make(map[string]struct{}, firstPass)
	for range firstPass {
		name := gen.GenerateName()
		_, dup := seen[name]
		require.False(t, dup, "duplicate name %q in first pass", name)
		seen[name] = struct{}{}
	}

	// Second pass must append _1 so names remain unique after exhausting the pool.
	next := gen.GenerateName()
	assert.Regexp(t, `_[a-z]+_1$`, next)
}
