package library

import (
	"context"
	"sync"
)

// StationGame is a game a station has: the library's id of the game and the station's own.
type StationGame struct {
	GameID   string
	SourceID string
}

// LinksStore keeps which stations have which games, shared across hub instances when backed by Redis.
type LinksStore interface {
	Set(ctx context.Context, stationID string, games []StationGame, keepUnreported bool) error
	Drop(ctx context.Context, stationID string) (int, error)
	Stations(ctx context.Context, gameID string) ([]string, error)
	Has(ctx context.Context, gameID string) (bool, error)
	HasAny(ctx context.Context, gameIDs []string) (map[string]bool, error)
	SourceID(ctx context.Context, stationID, gameID string) (string, bool, error)
	Count(ctx context.Context, stationID string) (int, error)
}

// links are which stations have which games in memory, used as the default LinksStore for tests.
type links struct {
	mu sync.RWMutex
	// byStation: station -> game id -> the station's id of the game.
	byStation map[string]map[string]string
	// byGame: game id -> stations that have it.
	byGame map[string]map[string]struct{}
}

func newLinks() *links {
	return &links{byStation: map[string]map[string]string{}, byGame: map[string]map[string]struct{}{}}
}

// set makes games the station's games. With keepUnreported the station keeps the games it had
// that are not among them.
func (l *links) set(stationID string, games []StationGame, keepUnreported bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !keepUnreported {
		l.dropLocked(stationID)
	}

	held := l.byStation[stationID]
	if held == nil {
		held = map[string]string{}
		l.byStation[stationID] = held
	}

	for _, game := range games {
		held[game.GameID] = game.SourceID

		if l.byGame[game.GameID] == nil {
			l.byGame[game.GameID] = map[string]struct{}{}
		}

		l.byGame[game.GameID][stationID] = struct{}{}
	}

	if len(held) == 0 {
		delete(l.byStation, stationID)
	}
}

// drop forgets the station's games and returns how many it had.
func (l *links) drop(stationID string) int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.dropLocked(stationID)
}

func (l *links) dropLocked(stationID string) int {
	held := l.byStation[stationID]
	for gameID := range held {
		delete(l.byGame[gameID], stationID)

		if len(l.byGame[gameID]) == 0 {
			delete(l.byGame, gameID)
		}
	}

	delete(l.byStation, stationID)

	return len(held)
}

func (l *links) stations(gameID string) []string {
	l.mu.RLock()
	defer l.mu.RUnlock()

	stations := make([]string, 0, len(l.byGame[gameID]))
	for stationID := range l.byGame[gameID] {
		stations = append(stations, stationID)
	}

	return stations
}

func (l *links) has(gameID string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()

	return len(l.byGame[gameID]) > 0
}

func (l *links) sourceID(stationID, gameID string) (string, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	sourceID, ok := l.byStation[stationID][gameID]

	return sourceID, ok
}

func (l *links) count(stationID string) int {
	l.mu.RLock()
	defer l.mu.RUnlock()

	return len(l.byStation[stationID])
}

func (l *links) Set(_ context.Context, stationID string, games []StationGame, keepUnreported bool) error {
	l.set(stationID, games, keepUnreported)
	return nil
}

func (l *links) Drop(_ context.Context, stationID string) (int, error) {
	return l.drop(stationID), nil
}

func (l *links) Stations(_ context.Context, gameID string) ([]string, error) {
	return l.stations(gameID), nil
}

func (l *links) Has(_ context.Context, gameID string) (bool, error) {
	return l.has(gameID), nil
}

func (l *links) HasAny(_ context.Context, gameIDs []string) (map[string]bool, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	out := make(map[string]bool, len(gameIDs))
	for _, id := range gameIDs {
		if len(l.byGame[id]) > 0 {
			out[id] = true
		}
	}

	return out, nil
}

func (l *links) SourceID(_ context.Context, stationID, gameID string) (string, bool, error) {
	src, ok := l.sourceID(stationID, gameID)
	return src, ok, nil
}

func (l *links) Count(_ context.Context, stationID string) (int, error) {
	return l.count(stationID), nil
}
