package saves

import (
	"context"
	"sync"
	"time"
)

// GrantsStore persists which stations may exchange a player's data and which players are
// forgotten. In-memory by default; backed by Redis in multi-instance hub.
type GrantsStore interface {
	Grant(ctx context.Context, user, station string, d time.Duration) (time.Time, error)
	Undo(ctx context.Context, user, station string, before time.Time) error
	Revoke(ctx context.Context, user string) error
	Forget(ctx context.Context, user string) error
	Forgotten(ctx context.Context, user string) (bool, error)
	Granted(ctx context.Context, user, station string) (bool, error)
}

// Grants tells which stations may exchange a player's data with the hub, and until when: the one
// running the player's session, or one the hub has just handed the player to or taken them from.
// Each station has its own grant, so a new session on another station leaves the last one its
// final upload. A player whose copy the owner deleted is forgotten: no station exchanges their
// data again. Players go by their directory name.
type Grants struct {
	store GrantsStore
}

// NewGrants creates a Grants backed by an in-memory store.
func NewGrants() *Grants {
	return &Grants{store: newMemGrants()}
}

// NewGrantsWithStore creates a Grants backed by the given store.
func NewGrantsWithStore(store GrantsStore) *Grants {
	if store == nil {
		return NewGrants()
	}

	return &Grants{store: store}
}

// Grant lets the station exchange the player's data for d and gives the grant it had before
// (zero: none). A forgotten player gets none.
func (g *Grants) Grant(ctx context.Context, user, station string, d time.Duration) time.Time {
	before, err := g.store.Grant(ctx, user, station, d)
	if err != nil {
		return time.Time{}
	}

	return before
}

// Undo gives a station that did not take the player's session back the grant it had before
// (before, from Grant): none, or the one its last session's final upload still needs.
func (g *Grants) Undo(ctx context.Context, user, station string, before time.Time) {
	_ = g.store.Undo(ctx, user, station, before)
}

// Revoke takes every grant of the player away.
func (g *Grants) Revoke(ctx context.Context, user string) {
	_ = g.store.Revoke(ctx, user)
}

// Forget revokes the player's grants and refuses them any again.
func (g *Grants) Forget(ctx context.Context, user string) {
	_ = g.store.Forget(ctx, user)
}

// Forgotten reports whether the player is forgotten.
func (g *Grants) Forgotten(ctx context.Context, user string) bool {
	forgotten, err := g.store.Forgotten(ctx, user)
	if err != nil {
		return false
	}

	return forgotten
}

// Granted reports whether the station holds a grant of the player now.
func (g *Grants) Granted(ctx context.Context, user, station string) bool {
	granted, err := g.store.Granted(ctx, user, station)
	if err != nil {
		return false
	}

	return granted
}

type memGrants struct {
	mu        sync.Mutex
	until     map[string]map[string]time.Time
	forgotten map[string]bool
}

func newMemGrants() *memGrants {
	return &memGrants{until: map[string]map[string]time.Time{}, forgotten: map[string]bool{}}
}

func (g *memGrants) Grant(_ context.Context, user, station string, d time.Duration) (time.Time, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now()

	for u, stations := range g.until {
		for s, until := range stations {
			if now.After(until) {
				delete(stations, s)
			}
		}

		if len(stations) == 0 {
			delete(g.until, u)
		}
	}

	if g.forgotten[user] {
		return time.Time{}, nil
	}

	if g.until[user] == nil {
		g.until[user] = map[string]time.Time{}
	}

	before := g.until[user][station]
	g.until[user][station] = now.Add(d)

	return before, nil
}

func (g *memGrants) Undo(_ context.Context, user, station string, before time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !before.IsZero() && time.Now().Before(before) && !g.forgotten[user] {
		if g.until[user] == nil {
			g.until[user] = map[string]time.Time{}
		}

		g.until[user][station] = before

		return nil
	}

	delete(g.until[user], station)

	if len(g.until[user]) == 0 {
		delete(g.until, user)
	}

	return nil
}

func (g *memGrants) Revoke(_ context.Context, user string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	delete(g.until, user)

	return nil
}

func (g *memGrants) Forget(_ context.Context, user string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.forgotten[user] = true
	delete(g.until, user)

	return nil
}

func (g *memGrants) Forgotten(_ context.Context, user string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.forgotten[user], nil
}

func (g *memGrants) Granted(_ context.Context, user, station string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	until, ok := g.until[user][station]

	return ok && time.Now().Before(until), nil
}
