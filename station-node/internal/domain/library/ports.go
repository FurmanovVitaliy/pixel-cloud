package library

import (
	"context"
)

// GameScanner - interface for scanning games from different sources.
type GameScanner interface {
	// Scan scans for games and returns found games
	Scan(ctx context.Context) ([]*Game, error)
	// CheckForChanges checks if there are changes since last scan
	CheckForChanges(ctx context.Context) (bool, string, error)
	// Name returns the name of the scanner
	Name() string
	// IsEnabled checks if the scanner is enabled
	IsEnabled() bool
}

// GameProcessor - interface for processing games (validation, transformation, etc.)
type GameProcessor interface {
	// Process processes a game (validation, transformation, etc.)
	Process(ctx context.Context, game *Game) error
	// Name returns the name of the processor
	Name() string
}

// HashProvider - interface for hash management.
type HashProvider interface {
	// GetGlobalHash returns the current global hash
	GetGlobalHash(ctx context.Context) (hash HashRecord, err error)
	// UpsertGlobalHash updates or inserts global hash
	UpsertGlobalHash(ctx context.Context, hash HashRecord) (err error)
}

// GameProvider - interface for game persistence.
type GameProvider interface {
	// Create stores the game: under a new ID, or under its own ID when it has one
	Create(ctx context.Context, game Game) (string, error)
	// FindAll returns all games
	FindAll(ctx context.Context) ([]Game, error)
	// FindOne returns game by ID
	FindOne(ctx context.Context, id string) (Game, error)
	// Delete removes the game with the ID
	Delete(ctx context.Context, id string) error
}
