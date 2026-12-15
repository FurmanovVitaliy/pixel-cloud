package library_test

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errStore = errors.New("the store failed")

// store is the library's storage in memory; fail makes the named method fail.
type store struct {
	mu      sync.Mutex
	cards   map[string]library.Game
	names   map[string]string
	steam   map[uint32]string
	aliases map[string]string
	fail    map[string]bool
}

func newStore() *store {
	return &store{cards: map[string]library.Game{}, names: map[string]string{}, steam: map[uint32]string{}, aliases: map[string]string{}, fail: map[string]bool{}}
}

func (s *store) failing(method string) error {
	if s.fail[method] {
		return errStore
	}

	return nil
}

func (s *store) Game(_ context.Context, id string) (library.Game, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.failing("Game"); err != nil {
		return library.Game{}, err
	}

	g, ok := s.cards[id]
	if !ok {
		return library.Game{}, library.ErrGameNotFound
	}

	return g, nil
}

func (s *store) Games(context.Context) ([]library.Game, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.failing("Games"); err != nil {
		return nil, err
	}

	out := make([]library.Game, 0, len(s.cards))
	for id := range s.cards {
		out = append(out, s.cards[id])
	}

	return out, nil
}

func (s *store) AddGame(_ context.Context, g library.Game) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.failing("AddGame"); err != nil {
		return err
	}

	if g.SteamAppID != 0 {
		s.steam[g.SteamAppID] = g.ID
	} else {
		s.names[library.SanitizeName(g.Name)] = g.ID
	}

	s.cards[g.ID] = g

	return nil
}

func (s *store) ExistsGame(_ context.Context, name string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.failing("ExistsGame"); err != nil {
		return "", false, err
	}

	id, ok := s.names[library.SanitizeName(name)]

	return id, ok, nil
}

func (s *store) CatalogName(_ context.Context, name string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.failing("CatalogName"); err != nil {
		return "", false, err
	}

	n, ok := s.aliases[name]

	return n, ok, nil
}

func (s *store) RememberCatalogName(_ context.Context, name, catalogName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.failing("RememberCatalogName"); err != nil {
		return err
	}

	s.aliases[name] = catalogName

	return nil
}

func (s *store) ExistsSteamGame(_ context.Context, appID uint32) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.failing("ExistsSteamGame"); err != nil {
		return "", false, err
	}

	id, ok := s.steam[appID]

	return id, ok, nil
}

func (s *store) DropAll(context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	n := len(s.cards)
	s.cards = map[string]library.Game{}

	return n, s.failing("DropAll")
}

// catalog knows games by any of their names and counts the questions.
type catalog struct {
	known map[string]library.Game
	err   error
	asked [][]string
}

func (c *catalog) Describe(_ context.Context, names ...string) (library.Game, bool, error) {
	c.asked = append(c.asked, names)
	if c.err != nil {
		return library.Game{}, false, c.err
	}

	for _, n := range names {
		if g, ok := c.known[n]; ok {
			return g, true, nil
		}
	}

	return library.Game{}, false, nil
}

// steamCatalog knows Steam games by app id.
type steamCatalog struct {
	known map[uint32]library.Game
	err   error
	asked int
}

func (c *steamCatalog) DescribeApp(_ context.Context, appID uint32) (library.Game, bool, error) {
	c.asked++
	if c.err != nil {
		return library.Game{}, false, c.err
	}

	g, ok := c.known[appID]

	return g, ok, nil
}

func newService(s *store) *library.Service {
	return library.NewService(slog.New(slog.DiscardHandler), s)
}

// A game is in the library while a station has it: a card no station has is not listed nor
// found.
func TestService_AGameIsThereWhileAStationHasIt(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := newStore()
	lib := newService(st)

	require.NoError(t, lib.AddGame(ctx, library.Game{ID: "g1", Name: "One"}))
	require.NoError(t, lib.AddGame(ctx, library.Game{ID: "g2", Name: "Two"}))

	games, err := lib.GamesLibrary(ctx)
	require.NoError(t, err)
	assert.Empty(t, games)

	_, err = lib.Game(ctx, "g1")
	require.ErrorIs(t, err, library.ErrGameNotFound)

	require.NoError(t, lib.SetStationGames(ctx, "s1", []library.StationGame{{GameID: "g1", SourceID: "src1"}}, false))

	games, err = lib.GamesLibrary(ctx)
	require.NoError(t, err)
	assert.Equal(t, []library.Game{{ID: "g1", Name: "One"}}, games)

	got, err := lib.Game(ctx, "g1")
	require.NoError(t, err)
	assert.Equal(t, "One", got.Name)

	assert.Equal(t, []string{"s1"}, lib.GameStations(ctx, "g1"))
	assert.Equal(t, 1, lib.StationGameCount(ctx, "s1"))

	src, ok := lib.SourceID(ctx, "s1", "g1")
	assert.True(t, ok)
	assert.Equal(t, "src1", src)

	id, ok, err := lib.ExistsGame(ctx, "One")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "g1", id)

	dropped, err := lib.DropStation(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, 1, dropped)

	_, err = lib.Game(ctx, "g1")
	require.ErrorIs(t, err, library.ErrGameNotFound)

	n, err := lib.DropAll(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
}

// The store's failures come back from the service.
func TestService_StoreFailures(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := newStore()
	lib := newService(st)
	require.NoError(t, lib.AddGame(ctx, library.Game{ID: "g1", Name: "One"}))
	require.NoError(t, lib.SetStationGames(ctx, "s1", []library.StationGame{{GameID: "g1", SourceID: "1"}}, false))

	for _, m := range []string{"Games", "Game", "AddGame", "ExistsGame", "CatalogName", "RememberCatalogName", "ExistsSteamGame"} {
		st.fail[m] = true
	}

	_, err := lib.GamesLibrary(ctx)
	require.ErrorIs(t, err, errStore)

	_, err = lib.Game(ctx, "g1")
	require.ErrorIs(t, err, errStore)

	require.ErrorIs(t, lib.AddGame(ctx, library.Game{ID: "g2"}), errStore)

	_, _, err = lib.ExistsGame(ctx, "One")
	require.ErrorIs(t, err, errStore)

	_, _, err = lib.CatalogName(ctx, "x")
	require.ErrorIs(t, err, errStore)

	require.ErrorIs(t, lib.RememberCatalogName(ctx, "x", "y"), errStore)

	_, _, err = lib.ExistsSteamGame(ctx, 1)
	require.ErrorIs(t, err, errStore)
}

// In the circle mode a game is one game by its catalog name: the catalog names a new game once,
// and the name a station gave is remembered; a game the catalog does not know keeps the
// station's name and description.
func TestResolve_Circle(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := newStore()
	cat := &catalog{known: map[string]library.Game{"hollow": {Name: "Hollow Knight", Summary: "bugs"}}}
	lib := newService(st).WithCatalog(cat)

	res, err := lib.Resolve(ctx, "s1", []library.ReportedGame{
		{ID: "1", Name: "hollow_knight", Folder: "hollow", Platform: "linux"},
		{ID: "2", Name: "Homebrew", Summary: "the station's own", Platform: "linux"},
		{ID: "3", Name: ""},
		{ID: "4", Name: strings.Repeat("x", 201)},
	})
	require.NoError(t, err)
	require.Len(t, res.Games, 2)
	assert.False(t, res.Partial)

	hollow, err := st.Game(ctx, res.Games[0].GameID)
	require.NoError(t, err)
	assert.Equal(t, library.Game{ID: library.NamedGameID("Hollow Knight"), Name: "Hollow Knight", Summary: "bugs", Platform: "linux"}, hollow)

	homebrew, err := st.Game(ctx, res.Games[1].GameID)
	require.NoError(t, err)
	assert.Equal(t, "the station's own", homebrew.Summary)

	// The next report finds both without the catalog: one by the remembered name, one by its own.
	asked := len(cat.asked)
	again, err := lib.Resolve(ctx, "s2", []library.ReportedGame{{ID: "9", Name: "hollow_knight"}, {ID: "8", Name: "Homebrew"}})
	require.NoError(t, err)
	assert.Equal(t, []library.StationGame{{GameID: hollow.ID, SourceID: "9"}, {GameID: homebrew.ID, SourceID: "8"}}, again.Games)
	assert.Len(t, cat.asked, asked)

	// A station's other name of a game the library has under the catalog's name is that game.
	cat.known["HK"] = library.Game{Name: "Hollow Knight"}
	other, err := lib.Resolve(ctx, "s3", []library.ReportedGame{{ID: "7", Name: "HK"}})
	require.NoError(t, err)
	assert.Equal(t, hollow.ID, other.Games[0].GameID)
}

// A catalog that cannot tell keeps the station's name; a report asks it at most 50 times, and the
// rest of its games wait for the next report.
func TestResolve_CatalogBounds(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	down := newService(newStore()).WithCatalog(&catalog{err: errors.New("IGDB is down")})

	res, err := down.Resolve(ctx, "s1", []library.ReportedGame{{ID: "1", Name: "Game"}})
	require.NoError(t, err)
	require.Len(t, res.Games, 1)
	assert.Equal(t, library.NamedGameID("Game"), res.Games[0].GameID)

	cat := &catalog{}
	lib := newService(newStore()).WithCatalog(cat)

	games := make([]library.ReportedGame, 60)
	for i := range games {
		games[i] = library.ReportedGame{ID: strconv.Itoa(i), Name: "Game " + strconv.Itoa(i)}
	}

	res, err = lib.Resolve(ctx, "s1", games)
	require.NoError(t, err)
	assert.Len(t, res.Games, 50)
	assert.Equal(t, 10, res.Postponed)
	assert.Len(t, cat.asked, 50)

	many := make([]library.ReportedGame, 2001)
	for i := range many {
		many[i] = library.ReportedGame{ID: strconv.Itoa(i)}
	}

	res, err = newService(newStore()).Resolve(ctx, "s1", many)
	require.NoError(t, err)
	assert.Empty(t, res.Games, "nameless games are left out, and past 2000 not even read")
}

// A failed game makes the result partial; a report whose context ends stops.
func TestResolve_Failures(t *testing.T) {
	t.Parallel()

	st := newStore()
	st.fail["CatalogName"] = true
	res, err := newService(st).Resolve(context.Background(), "s1", []library.ReportedGame{{ID: "1", Name: "A"}})
	require.NoError(t, err)
	assert.True(t, res.Partial)
	assert.Empty(t, res.Games)

	for _, m := range []string{"ExistsGame", "AddGame"} {
		failing := newStore()
		failing.fail[m] = true
		partial, resolveErr := newService(failing).WithCatalog(&catalog{known: map[string]library.Game{"A": {Name: "Alpha"}}}).
			Resolve(context.Background(), "s1", []library.ReportedGame{{ID: "1", Name: "A"}})
		require.NoError(t, resolveErr, m)
		assert.True(t, partial.Partial, m)
	}

	// A catalog name that cannot be remembered costs only the next lookup.
	st = newStore()
	st.fail["RememberCatalogName"] = true
	res, err = newService(st).WithCatalog(&catalog{known: map[string]library.Game{"A": {Name: "Alpha"}}}).
		Resolve(context.Background(), "s1", []library.ReportedGame{{ID: "1", Name: "A"}})
	require.NoError(t, err)
	assert.Len(t, res.Games, 1)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = newService(newStore()).Resolve(ctx, "s1", []library.ReportedGame{{ID: "1", Name: "A"}})
	require.ErrorIs(t, err, context.Canceled)
}

// In the steam mode a game is one game by its Steam app id, described by the store; a game
// without one is left out, and one the store cannot tell keeps the station's name.
func TestResolve_Steam(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := newStore()
	store := &steamCatalog{known: map[uint32]library.Game{10: {Name: "Doom", Summary: "demons"}}}
	lib := newService(st).WithSteamCatalog(store).SteamMode(true)

	res, err := lib.Resolve(ctx, "s1", []library.ReportedGame{
		{ID: "1", Name: "doom", SteamAppID: 10, Platform: "windows"},
		{ID: "2", Name: "Tool", SteamAppID: 20},
		{ID: "3", Name: "Not Steam"},
	})
	require.NoError(t, err)
	require.Len(t, res.Games, 2)

	doom, err := st.Game(ctx, library.SteamGameID(10))
	require.NoError(t, err)
	assert.Equal(t, library.Game{ID: library.SteamGameID(10), Name: "Doom", Summary: "demons", Platform: "windows", SteamAppID: 10}, doom)

	tool, err := st.Game(ctx, library.SteamGameID(20))
	require.NoError(t, err)
	assert.Equal(t, "Tool", tool.Name)

	asked := store.asked
	again, err := lib.Resolve(ctx, "s2", []library.ReportedGame{{ID: "9", Name: "doom", SteamAppID: 10}})
	require.NoError(t, err)
	assert.Equal(t, doom.ID, again.Games[0].GameID)
	assert.Equal(t, asked, store.asked, "a game the library has is not asked about")

	store.err = errors.New("the store is down")
	down, err := lib.Resolve(ctx, "s1", []library.ReportedGame{{ID: "5", Name: "Quake", SteamAppID: 30}})
	require.NoError(t, err)
	quake, err := st.Game(ctx, down.Games[0].GameID)
	require.NoError(t, err)
	assert.Equal(t, "Quake", quake.Name)

	games := make([]library.ReportedGame, 60)
	for i := range games {
		games[i] = library.ReportedGame{ID: strconv.Itoa(i), Name: "G", SteamAppID: uint32(100 + i)}
	}

	res, err = lib.Resolve(ctx, "s1", games)
	require.NoError(t, err)
	assert.Equal(t, 10, res.Postponed)

	for _, m := range []string{"ExistsSteamGame", "AddGame"} {
		failing := newStore()
		failing.fail[m] = true
		partial, resolveErr := newService(failing).SteamMode(true).Resolve(ctx, "s1", []library.ReportedGame{{ID: "1", Name: "A", SteamAppID: 1}})
		require.NoError(t, resolveErr, m)
		assert.True(t, partial.Partial, m)
	}
}

// Game ids are stable: by Steam app id in the steam mode, by catalog name in the circle mode,
// where a colon is not part of the key.
func TestGameIDs(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "aac79a20-a3ff-5201-8a01-d1724d552fbf", library.SteamGameID(10), "the id of a process before stays")
	assert.NotEqual(t, library.SteamGameID(10), library.SteamGameID(11))
	assert.Equal(t, library.NamedGameID("Halo: Reach"), library.NamedGameID("Halo - Reach"))
	assert.Equal(t, "Halo - Reach", library.SanitizeName("Halo: Reach"))
}

type failingLinks struct{ err error }

func (f failingLinks) Set(context.Context, string, []library.StationGame, bool) error { return f.err }

func (f failingLinks) Drop(context.Context, string) (int, error) { return 0, f.err }

func (f failingLinks) Stations(context.Context, string) ([]string, error) { return nil, f.err }

func (f failingLinks) Has(context.Context, string) (bool, error) { return false, f.err }

func (f failingLinks) HasAny(context.Context, []string) (map[string]bool, error) { return nil, f.err }

func (f failingLinks) SourceID(context.Context, string, string) (string, bool, error) {
	return "", false, f.err
}
func (f failingLinks) Count(context.Context, string) (int, error) { return 0, f.err }

func TestService_WithLinksErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := newStore()
	require.NoError(t, st.AddGame(ctx, library.Game{ID: "g1", Name: "Doom"}))

	lib := newService(st).WithLinks(nil).WithLinks(failingLinks{err: errors.New("redis down")})

	_, err := lib.GamesLibrary(ctx)
	require.ErrorIs(t, err, library.ErrFailedToGetGames)

	_, err = lib.Game(ctx, "g1")
	require.ErrorIs(t, err, library.ErrFailedToGetGame)

	assert.Nil(t, lib.GameStations(ctx, "g1"))
	_, ok := lib.SourceID(ctx, "s1", "g1")
	assert.False(t, ok)
	assert.Zero(t, lib.StationGameCount(ctx, "s1"))
}
