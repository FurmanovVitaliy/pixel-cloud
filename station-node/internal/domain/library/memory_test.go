package library

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A rescan creates the same folder again before deleting the old record: the new
// record must get its own ID, or the delete takes it too.
func TestGames_RescanKeepsTheNewRecord(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	games := NewGames()
	oldID, err := games.Create(ctx, Game{Name: "Elden Ring", Path: "/games/Elden"})
	require.NoError(t, err)
	newID, err := games.Create(ctx, Game{Name: "Elden Ring", Path: "/games/Elden"})
	require.NoError(t, err)
	require.NotEqual(t, oldID, newID)
	require.NoError(t, games.Delete(ctx, oldID))

	all, err := games.FindAll(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, newID, all[0].ID)

	_, err = games.FindOne(ctx, oldID)
	assert.ErrorIs(t, err, ErrGameNotFound)
}

// Before the first scan there is no hash, which makes the scanner scan.
func TestHash_NotFoundUntilTheFirstScan(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	hash := NewHash()
	_, err := hash.GetGlobalHash(ctx)
	require.ErrorIs(t, err, ErrHashNotFound)

	require.NoError(t, hash.UpsertGlobalHash(ctx, HashRecord{ID: "local_scanner_hash", Hash: "h1"}))
	got, err := hash.GetGlobalHash(ctx)
	require.NoError(t, err)
	assert.Equal(t, "h1", got.Hash)
}

// A game created with an ID replaces the one stored under it.
func TestGames_CreateWithAnIDReplaces(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	games := NewGames()
	id, err := games.Create(ctx, Game{Name: "Old", Path: "/games/a"})
	require.NoError(t, err)

	got, err := games.Create(ctx, Game{ID: id, Name: "New", Path: "/games/a"})
	require.NoError(t, err)
	assert.Equal(t, id, got)

	all, err := games.FindAll(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "New", all[0].Name)
}
