package showcase_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/domain/showcase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeStation records the commands and fails the kinds it is told to.
type fakeStation struct {
	mu   sync.Mutex
	cmds []showcase.Command
	fail map[showcase.CommandKind]bool
}

func (f *fakeStation) Command(_ context.Context, cmd showcase.Command) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.cmds = append(f.cmds, cmd)
	if f.fail[cmd.Kind] {
		return errors.New("refused")
	}

	return nil
}

func (f *fakeStation) kinds() []showcase.CommandKind {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make([]showcase.CommandKind, 0, len(f.cmds))
	for _, c := range f.cmds {
		out = append(out, c.Kind)
	}

	return out
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

var limits = showcase.Limits{SessionDuration: 5 * time.Minute, DisconnectTimeout: 15 * time.Second, PlaysPerMinute: 2}

var freedoom = showcase.Game{ID: "6f1b2c3d-0000-4000-8000-000000000001", Name: "freedoom", Folder: "Freedoom"}

// newShowcase is a showcase with a connected station that has Freedoom, and the ended sessions it
// reported.
func newShowcase(t *testing.T) (*showcase.Service, *fakeStation, *clock, func() []string) {
	t.Helper()

	clk := &clock{now: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)}
	sc := showcase.New(slog.New(slog.DiscardHandler), limits, []showcase.Card{{Match: "FREEDOOM", Name: "Freedoom + Chocolate Doom", Rating: 84}}).
		WithClock(clk.Now)

	var (
		mu    sync.Mutex
		ended []string
	)

	sc.OnEnded(func(id string) {
		mu.Lock()
		defer mu.Unlock()

		ended = append(ended, id)
	})

	st := &fakeStation{fail: map[showcase.CommandKind]bool{}}
	sc.StationConnected(st)
	sc.StationGames([]showcase.Game{freedoom})

	return sc, st, clk, func() []string {
		mu.Lock()
		defer mu.Unlock()

		return append([]string(nil), ended...)
	}
}

func TestCatalog_CardsByNameOrFolder(t *testing.T) {
	t.Parallel()

	sc, _, _, _ := newShowcase(t)
	sc.StationGames([]showcase.Game{freedoom, {ID: "g2", Name: "Hexen", Folder: "hexen"}})

	got := sc.Catalog()
	require.Len(t, got, 2)
	assert.Equal(t, "Freedoom + Chocolate Doom", got[0].Card.Name)
	assert.Equal(t, freedoom, got[0].Game)
	assert.Equal(t, showcase.Card{Name: "Hexen"}, got[1].Card, "a game without a card shows the station's name")
	assert.Equal(t, 5*time.Minute, sc.SessionDuration())
}

// A visitor binds, connects, leaves and comes back; the station gets the commands in order.
func TestSession_Lifecycle(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	sc, st, clk, ended := newShowcase(t)

	bound, err := sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{DisplayWidth: 1280, DisplayHeight: 720})
	require.NoError(t, err)
	assert.NotEmpty(t, bound.SessionID)
	assert.Len(t, bound.Token, 64)
	assert.Equal(t, clk.Now().Add(5*time.Minute), bound.ExpiresAt)

	create := st.cmds[0]
	assert.Equal(t, showcase.Command{
		Kind: showcase.CommandCreate, SessionID: bound.SessionID, GameID: freedoom.ID, GameName: "freedoom",
		Username: "demo_guest", Env: showcase.PlayerEnv{DisplayWidth: 1280, DisplayHeight: 720},
	}, create)

	_, err = sc.Bind(ctx, "198.51.100.7", freedoom.ID, showcase.PlayerEnv{})
	require.ErrorIs(t, err, showcase.ErrBusy, "one session at a time")

	require.ErrorIs(t, sc.Connect(ctx, bound.SessionID, "wrong"), showcase.ErrNotFound)
	require.ErrorIs(t, sc.Connect(ctx, "other", bound.Token), showcase.ErrNotFound)
	require.NoError(t, sc.Connect(ctx, bound.SessionID, bound.Token))
	require.ErrorIs(t, sc.Connect(ctx, bound.SessionID, bound.Token), showcase.ErrAttached, "another tab")

	sc.Disconnect(ctx, bound.SessionID)
	sc.Disconnect(ctx, bound.SessionID) // a second leave changes nothing
	sc.Disconnect(ctx, "other")

	clk.Add(10 * time.Second)
	sc.Sweep(ctx)
	require.NoError(t, sc.Connect(ctx, bound.SessionID, bound.Token), "back within the disconnect limit")

	require.ErrorIs(t, sc.End(ctx, bound.SessionID, "wrong"), showcase.ErrNotFound)
	require.NoError(t, sc.End(ctx, bound.SessionID, bound.Token))
	require.ErrorIs(t, sc.End(ctx, bound.SessionID, bound.Token), showcase.ErrNotFound, "ended already")

	assert.Equal(t, []showcase.CommandKind{
		showcase.CommandCreate, showcase.CommandStart, showcase.CommandPause, showcase.CommandStart, showcase.CommandStop,
	}, st.kinds())
	assert.Equal(t, []string{bound.SessionID}, ended())

	_, err = sc.Bind(ctx, "198.51.100.7", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err, "the slot is free again")
}

// A visitor who never connects, or leaves for longer than the disconnect limit, frees the slot.
func TestSession_DisconnectLimit(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	sc, st, clk, ended := newShowcase(t)

	bound, err := sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)

	clk.Add(15 * time.Second)
	require.ErrorIs(t, sc.Connect(ctx, bound.SessionID, bound.Token), showcase.ErrNotFound, "too late to connect")
	assert.Equal(t, []string{bound.SessionID}, ended())

	bound, err = sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)
	require.NoError(t, sc.Connect(ctx, bound.SessionID, bound.Token))
	sc.Disconnect(ctx, bound.SessionID)

	clk.Add(14 * time.Second)
	sc.Sweep(ctx)
	assert.Len(t, ended(), 1, "within the limit")

	clk.Add(time.Second)
	sc.Sweep(ctx)
	assert.Equal(t, bound.SessionID, ended()[1])
	assert.Equal(t, showcase.CommandStop, st.kinds()[len(st.kinds())-1])
}

// A connected session ends at its hard limit.
func TestSession_DurationLimit(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	sc, _, clk, ended := newShowcase(t)

	bound, err := sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)
	require.NoError(t, sc.Connect(ctx, bound.SessionID, bound.Token))

	clk.Add(5 * time.Minute)

	done := make(chan struct{})

	go func() {
		sc.Run(ctx, time.Millisecond)
		close(done)
	}()

	assert.Eventually(t, func() bool { return len(ended()) == 1 }, time.Second, time.Millisecond)
	cancel()
	<-done
}

func TestBind_Refusals(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	sc, st, _, _ := newShowcase(t)

	_, err := sc.Bind(ctx, "203.0.113.5", "no-such-game", showcase.PlayerEnv{})
	require.ErrorIs(t, err, showcase.ErrUnknownGame)

	st.fail[showcase.CommandCreate] = true
	_, err = sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})
	require.ErrorIs(t, err, showcase.ErrStation)
	assert.Equal(t, []showcase.CommandKind{showcase.CommandCreate, showcase.CommandStop}, st.kinds(), "the station drops what it prepared")

	// Two plays a minute from an address: the refused one above counted.
	st.fail[showcase.CommandCreate] = false
	bound, err := sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)
	require.NoError(t, sc.End(ctx, bound.SessionID, bound.Token))

	_, err = sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})

	var tooMany *showcase.TooManyPlaysError
	require.ErrorAs(t, err, &tooMany)
	assert.Equal(t, time.Minute, tooMany.RetryAfter)
	assert.Contains(t, tooMany.Error(), "retry after 1m0s")

	sc.StationGone(&fakeStation{}) // another station's end changes nothing
	sc.StationGone(st)
	_, err = sc.Bind(ctx, "198.51.100.7", freedoom.ID, showcase.PlayerEnv{})
	require.ErrorIs(t, err, showcase.ErrNoStation)
	assert.Empty(t, sc.Catalog())
}

// The play limit forgets the minute that passed, and the addresses that stopped playing.
func TestBind_PlayLimitWindow(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	sc, _, clk, _ := newShowcase(t)

	play := func(address string) error {
		bound, err := sc.Bind(ctx, address, freedoom.ID, showcase.PlayerEnv{})
		if err == nil {
			_ = sc.End(ctx, bound.SessionID, bound.Token)
		}

		return err
	}

	require.NoError(t, play("203.0.113.5"))
	clk.Add(30 * time.Second)
	require.NoError(t, play("203.0.113.5"))

	var tooMany *showcase.TooManyPlaysError
	require.ErrorAs(t, play("203.0.113.5"), &tooMany)
	assert.Equal(t, 30*time.Second, tooMany.RetryAfter)

	clk.Add(30 * time.Second)
	require.NoError(t, play("203.0.113.5"), "the first play is a minute old")

	for i := range 1100 {
		require.NoError(t, play("10.0.0."+string(rune('a'+i%26))+string(rune('a'+i/26))))
	}

	clk.Add(time.Minute)
	require.NoError(t, play("198.51.100.7"), "the old addresses are forgotten")
}

func TestBind_NoPlayLimit(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	sc := showcase.New(slog.New(slog.DiscardHandler), showcase.Limits{SessionDuration: time.Minute, DisconnectTimeout: time.Second}, nil)
	sc.StationConnected(&fakeStation{})
	sc.StationGames([]showcase.Game{freedoom})

	for range 10 {
		bound, err := sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})
		require.NoError(t, err)
		require.NoError(t, sc.End(ctx, bound.SessionID, bound.Token))
	}
}

// A station that fails to start the game, or goes, takes the session with it.
func TestSession_StationFailures(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	sc, st, _, ended := newShowcase(t)

	bound, err := sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)

	st.fail[showcase.CommandStart] = true

	require.ErrorIs(t, sc.Connect(ctx, bound.SessionID, bound.Token), showcase.ErrStation)
	assert.Equal(t, []string{bound.SessionID}, ended())

	st.fail[showcase.CommandStart] = false
	st.fail[showcase.CommandPause] = true
	st.fail[showcase.CommandStop] = true
	bound, err = sc.Bind(ctx, "198.51.100.7", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)
	require.NoError(t, sc.Connect(ctx, bound.SessionID, bound.Token))
	sc.Disconnect(ctx, bound.SessionID) // a pause that fails keeps the session
	require.NoError(t, sc.Connect(ctx, bound.SessionID, bound.Token))

	sc.Disconnect(ctx, bound.SessionID)
	require.NoError(t, sc.Connect(ctx, bound.SessionID, bound.Token))

	sc.SessionEnded("other")
	sc.SessionEnded(bound.SessionID) // the game exited
	assert.Equal(t, bound.SessionID, ended()[1])

	bound, err = sc.Bind(ctx, "192.0.2.1", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)
	sc.StationConnected(&fakeStation{}) // the station came back: its old session is gone
	assert.Equal(t, bound.SessionID, ended()[2])

	require.ErrorIs(t, sc.End(ctx, bound.SessionID, bound.Token), showcase.ErrNotFound)
}

// A stop the station fails still frees the slot.
func TestEnd_StationFailsTheStop(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	sc, st, _, ended := newShowcase(t)
	st.fail[showcase.CommandStop] = true

	bound, err := sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)
	require.NoError(t, sc.End(ctx, bound.SessionID, bound.Token))
	assert.Equal(t, []string{bound.SessionID}, ended())

	_, err = sc.Bind(ctx, "198.51.100.7", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)
}

// Without OnEnded nothing is told; the session still ends.
func TestSession_NobodyToTell(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	sc := showcase.New(slog.New(slog.DiscardHandler), limits, nil)
	st := &fakeStation{}
	sc.StationConnected(st)
	sc.StationGames([]showcase.Game{freedoom})

	bound, err := sc.Bind(ctx, "203.0.113.5", freedoom.ID, showcase.PlayerEnv{})
	require.NoError(t, err)
	sc.StationGone(st)
	require.ErrorIs(t, sc.End(ctx, bound.SessionID, bound.Token), showcase.ErrNotFound)
}
