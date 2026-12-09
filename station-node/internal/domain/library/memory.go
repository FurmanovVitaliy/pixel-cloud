package library

import (
	"context"
	"errors"
	"strconv"
	"sync"
)

// ErrGameNotFound means no game with that ID in the last scan.
var ErrGameNotFound = errors.New("game not found")

// Games implements the scanner's GameProvider. A game created without an ID gets a new one;
// one with an ID replaces the game stored under it, which keeps a rescanned game's ID.
type Games struct {
	mu    sync.RWMutex
	games map[string]Game
	next  int
}

// NewGames creates a games.
func NewGames() *Games {
	return &Games{games: map[string]Game{}}
}

// Create stores the game and returns its id.
func (s *Games) Create(_ context.Context, game Game) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if game.ID == "" {
		s.next++
		game.ID = strconv.Itoa(s.next)
	}

	s.games[game.ID] = game

	return game.ID, nil
}

// FindAll returns all stored games.
func (s *Games) FindAll(context.Context) ([]Game, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	games := make([]Game, 0, len(s.games))
	//nolint:gocritic // rangeValCopy: map values are not addressable, and the copy is what is collected
	for _, game := range s.games {
		games = append(games, game)
	}

	return games, nil
}

// FindOne returns the game with the id.
func (s *Games) FindOne(_ context.Context, id string) (Game, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	game, ok := s.games[id]
	if !ok {
		return Game{}, ErrGameNotFound
	}

	return game, nil
}

// Delete removes the game with the id.
func (s *Games) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.games, id)

	return nil
}

// Hash implements the scanner's HashProvider: the catalogs' hash of the last scan.
type Hash struct {
	mu   sync.Mutex
	hash *HashRecord
}

// NewHash creates a hash.
func NewHash() *Hash {
	return &Hash{}
}

// GetGlobalHash returns the stored global hash.
func (h *Hash) GetGlobalHash(context.Context) (HashRecord, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.hash == nil {
		return HashRecord{}, ErrHashNotFound
	}

	return *h.hash, nil
}

// UpsertGlobalHash stores the global hash.
func (h *Hash) UpsertGlobalHash(_ context.Context, hash HashRecord) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.hash = &hash

	return nil
}
