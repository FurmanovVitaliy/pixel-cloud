package library

import (
	"context"
	"log/slog"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// memGames stores games in memory and records the smallest size the collection had.
type memGames struct {
	games  map[string]Game
	next   int
	lowest int
}

func (m *memGames) note() {
	if len(m.games) < m.lowest {
		m.lowest = len(m.games)
	}
}

func (m *memGames) Create(_ context.Context, g Game) (string, error) {
	if g.ID == "" {
		m.next++
		g.ID = strconv.Itoa(m.next)
	}

	m.games[g.ID] = g
	m.note()

	return g.ID, nil
}

func (m *memGames) FindAll(context.Context) ([]Game, error) {
	out := make([]Game, 0, len(m.games))
	//nolint:gocritic // rangeValCopy: map values are not addressable, and the copy is what is collected
	for _, g := range m.games {
		out = append(out, g)
	}

	return out, nil
}

func (m *memGames) FindOne(_ context.Context, id string) (Game, error) { return m.games[id], nil }

func (m *memGames) Drop(context.Context) error {
	m.games = map[string]Game{}
	m.note()

	return nil
}

func (m *memGames) Delete(_ context.Context, id string) error {
	delete(m.games, id)
	m.note()

	return nil
}

// The stored games are never all gone while a scan replaces them.
func TestReplaceGames_NeverLeavesTheCollectionEmpty(t *testing.T) {
	t.Parallel()

	store := &memGames{games: map[string]Game{}, lowest: 1 << 30}
	s := &Service{log: slog.New(slog.DiscardHandler), gameProvider: store}

	ctx := context.Background()
	for _, name := range []string{"Old A", "Old B"} {
		_, err := store.Create(ctx, Game{Name: name})
		require.NoError(t, err)
	}

	store.lowest = len(store.games)

	require.NoError(t, s.replaceGames(ctx, []*Game{{Name: "New A"}, {Name: "New B"}}))

	assert.GreaterOrEqual(t, store.lowest, 2)
	games, _ := store.FindAll(ctx)

	names := []string{}
	for _, g := range games {
		names = append(names, g.Name)
	}

	assert.ElementsMatch(t, []string{"New A", "New B"}, names)
}

// A game rescanned at the same path keeps its ID, a new one gets a new ID, a gone one goes.
func TestReplaceGames_KeepsTheIDOfAGameAtTheSamePath(t *testing.T) {
	t.Parallel()

	store := &memGames{games: map[string]Game{}, lowest: 1 << 30}
	s := &Service{log: slog.New(slog.DiscardHandler), gameProvider: store}

	ctx := context.Background()
	keptID, err := store.Create(ctx, Game{Name: "Zomboid", Path: "/games/zomboid"})
	require.NoError(t, err)
	goneID, err := store.Create(ctx, Game{Name: "Gone", Path: "/games/gone"})
	require.NoError(t, err)

	require.NoError(t, s.replaceGames(ctx, []*Game{
		{Name: "Project Zomboid", Path: "/games/zomboid"},
		{Name: "New", Path: "/games/new"},
	}))

	games, _ := store.FindAll(ctx)
	require.Len(t, games, 2)

	kept, err := store.FindOne(ctx, keptID)
	require.NoError(t, err)
	assert.Equal(t, "Project Zomboid", kept.Name)
	assert.NotContains(t, store.games, goneID)
}
