package library

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
)

func newCatalogService(t *testing.T, catalog string, every time.Duration) *Service {
	t.Helper()

	s, err := New(slog.New(slog.DiscardHandler),
		&Config{RescanInterval: every, ParallelWorkers: 1, EnableLocalScanner: true},
		&SearchConfig{Catalogs: []string{catalog}, TargetExtensions: []string{".exe"}, MaxParallelScans: 1},
		NewHash(), NewGames())
	require.NoError(t, err)

	return s
}

// The library scans at its start and again at its interval; it gives its games with their hash,
// finds a new one, and leaves nothing running once stopped.
func TestService_Lifecycle(t *testing.T) {
	t.Parallel()

	catalog := t.TempDir()
	put(t, catalog, "Celeste/Celeste.exe", 100)

	s := newCatalogService(t, catalog, 10*time.Millisecond)
	require.NoError(t, s.Start(context.Background()))
	require.NoError(t, s.Start(context.Background()), "a second start does nothing")

	var (
		games []Game
		hash  string
	)

	require.Eventually(t, func() bool {
		var err error

		games, hash, err = s.GetGames(context.Background())

		return err == nil && len(games) == 1
	}, 5*time.Second, 10*time.Millisecond)

	got, err := s.GetGameByID(context.Background(), games[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "celeste", got.Name)

	assert.NotEmpty(t, hash)

	put(t, catalog, "Hollow Knight/hk.exe", 100)
	require.Eventually(t, func() bool {
		games, _, err := s.GetGames(context.Background())
		return err == nil && len(games) == 2
	}, 5*time.Second, 10*time.Millisecond, "a new game is found")

	time.Sleep(30 * time.Millisecond) // a few ticks of the loop

	require.NoError(t, s.Stop())
	require.NoError(t, s.Stop(), "a second stop does nothing")
}

// failingScanner fails what it is asked.
type failingScanner struct {
	changes error
	scan    error
}

func (f failingScanner) Name() string    { return "failing" }
func (f failingScanner) IsEnabled() bool { return true }

func (f failingScanner) CheckForChanges(context.Context) (bool, string, error) {
	return true, "h", f.changes
}

func (f failingScanner) Scan(context.Context) ([]*Game, error) {
	if f.scan != nil {
		return nil, f.scan
	}

	return []*Game{{Name: ""}}, nil // a game the processor refuses
}

// failingGames is a store that fails.
type failingGames struct{ *Games }

func (failingGames) FindAll(context.Context) ([]Game, error) { return nil, errors.New("store down") }

// A scanner that cannot tell its changes fails the library's answers; one that cannot scan is
// left out, a game the processor refuses is logged, and a store that fails the scan.
func TestService_WhatFails(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler), modes: mode.NewSwitch(), gameProvider: NewGames()}
	s.processors = []GameProcessor{CreateGameProcessor(s.log)}

	s.scanners = []GameScanner{failingScanner{changes: errors.New("disk")}}
	_, _, err := s.GetGames(context.Background())
	require.Error(t, err)
	require.Error(t, s.ForceRescan(context.Background()))

	s.scanners = []GameScanner{failingScanner{scan: errors.New("disk")}, failingScanner{}}
	require.NoError(t, s.ForceRescan(context.Background()))

	games, _, err := s.GetGames(context.Background())
	require.NoError(t, err)
	assert.Len(t, games, 1, "the refused game is kept as the scan found it")

	s.gameProvider = failingGames{NewGames()}
	require.Error(t, s.ForceRescan(context.Background()))
	_, _, err = s.GetGames(context.Background())
	require.Error(t, err)
}

// SetMode to the mode it has does nothing; a wait for a running scan gives up with its context.
func TestService_ModeAndWait(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler), modes: mode.NewSwitch(), gameProvider: NewGames()}
	require.NoError(t, s.SetMode(context.Background(), s.modes.Get()))

	s.scanInProgress.Store(true)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, s.waitForScan(ctx), context.Canceled)
	require.ErrorIs(t, s.SetMode(ctx, mode.Steam), context.Canceled)
}

// A library whose catalog is not there is not made.
func TestNew_ACatalogThatIsNotThere(t *testing.T) {
	t.Parallel()

	_, err := New(slog.New(slog.DiscardHandler),
		&Config{ParallelWorkers: 1, EnableLocalScanner: true},
		&SearchConfig{Catalogs: []string{t.TempDir() + "/none"}, ExcludedDirs: []string{"backup"}},
		NewHash(), NewGames())
	require.Error(t, err)
}

// A scan asked for while one runs is not started beside it; one that fails is logged.
func TestPerformScanAsync(t *testing.T) {
	t.Parallel()

	s := &Service{
		log: slog.New(slog.DiscardHandler), modes: mode.NewSwitch(), gameProvider: NewGames(),
		workersSem: make(chan struct{}, 1), ctx: context.Background(),
		scanners: []GameScanner{failingScanner{changes: errors.New("disk")}},
	}

	s.scanInProgress.Store(true)
	s.performScanAsync()
	s.scanInProgress.Store(false)

	s.performScanAsync()
	s.wg.Wait()
	assert.False(t, s.scanInProgress.Load())
}

// brokenGames is a store whose writes fail.
type brokenGames struct{ *Games }

func (brokenGames) Create(context.Context, Game) (string, error) { return "", errors.New("store full") }
func (brokenGames) Delete(context.Context, string) error         { return errors.New("store down") }

// Games the store does not take, or old ones it does not delete, are logged and the scan goes on.
func TestReplaceGames_AStoreThatFailsWrites(t *testing.T) {
	t.Parallel()

	store := brokenGames{NewGames()}
	_, err := store.Games.Create(context.Background(), Game{ID: "old", Name: "old", Path: "/old"})
	require.NoError(t, err)

	s := &Service{log: slog.New(slog.DiscardHandler), gameProvider: store}
	require.NoError(t, s.replaceGames(context.Background(), []*Game{{Name: "new", Path: "/new"}}))
}
