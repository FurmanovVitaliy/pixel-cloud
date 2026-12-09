package library

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingHash is a hash store whose reads or writes fail.
type failingHash struct {
	get, put error
	stored   *HashRecord
}

func (f *failingHash) GetGlobalHash(context.Context) (HashRecord, error) {
	if f.get != nil {
		return HashRecord{}, f.get
	}

	if f.stored == nil {
		return HashRecord{}, ErrHashNotFound
	}

	return *f.stored, nil
}

func (f *failingHash) UpsertGlobalHash(context.Context, HashRecord) error { return f.put }

// A hash that cannot be read or written, or catalogs that cannot be measured, fail the check.
func TestLocalScanner_CheckForChangesFails(t *testing.T) {
	t.Parallel()

	catalog := t.TempDir()
	put(t, catalog, "Celeste/Celeste.exe", 100)

	for name, hash := range map[string]*failingHash{
		"read fails":         {get: errors.New("down")},
		"first write fails":  {put: errors.New("full")},
		"update write fails": {put: errors.New("full"), stored: &HashRecord{Hash: "old"}},
	} {
		s, err := NewLocalScanner(slog.New(slog.DiscardHandler), LocalScannerParams{Catalogs: []string{catalog}}, hash)
		require.NoError(t, err)

		_, _, err = s.CheckForChanges(context.Background())
		require.Error(t, err, name)
	}

	gone := t.TempDir()
	s, err := NewLocalScanner(slog.New(slog.DiscardHandler), LocalScannerParams{Catalogs: []string{gone}}, NewHash())
	require.NoError(t, err)
	require.NoError(t, os.Remove(gone))

	_, _, err = s.CheckForChanges(context.Background())
	require.Error(t, err, "a catalog removed since")

	games, err := s.Scan(context.Background())
	require.NoError(t, err)
	assert.Empty(t, games, "a catalog that is gone has no games")
}

// A scan stops with its context, before it starts or while it waits for a worker; a walk stops too.
func TestLocalScanner_StopsWithItsContext(t *testing.T) {
	t.Parallel()

	catalog := t.TempDir()
	put(t, catalog, "Celeste/Celeste.exe", 100)

	s := newCatalogScanner(t, catalog)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := s.Scan(ctx)
	require.ErrorIs(t, err, context.Canceled)

	dir := gameDirectory{name: "Celeste", path: filepath.Join(catalog, "Celeste")}
	s.findGameCandidates(ctx, &dir)
	assert.Empty(t, dir.candidates)

	for range cap(s.parallelSem) {
		s.parallelSem <- struct{}{}
	}

	ctx, cancel = context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		_, err := s.Scan(ctx)
		done <- err
	}()

	time.Sleep(20 * time.Millisecond)
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
}

// A folder the station cannot read is passed over; the rest of the game's folder is scanned.
func TestLocalScanner_AFolderItCannotRead(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root reads any folder")
	}

	catalog := t.TempDir()
	put(t, catalog, "Celeste/Celeste.exe", 100)
	locked := filepath.Join(catalog, "Celeste", "locked")
	require.NoError(t, os.MkdirAll(locked, 0o755))
	require.NoError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	games, err := newCatalogScanner(t, catalog).Scan(context.Background())
	require.NoError(t, err)
	assert.Len(t, games, 1)
}

// A game's folder removed after the catalog was read has no candidates.
func TestLocalScanner_AFolderThatIsGone(t *testing.T) {
	t.Parallel()

	catalog := t.TempDir()
	dir := gameDirectory{name: "Gone", path: filepath.Join(catalog, "Gone")}
	newCatalogScanner(t, catalog).findGameCandidates(context.Background(), &dir)
	assert.Empty(t, dir.candidates)
}
