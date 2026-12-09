package library

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
)

type gameProcessor struct {
	log  *slog.Logger
	name string
}

// NewGameProcessor creates the game processor.
func NewGameProcessor(log *slog.Logger) *gameProcessor { //nolint:revive // unexported-return: CreateGameProcessor hands it out as a GameProcessor
	return &gameProcessor{
		log:  log,
		name: "game_processor",
	}
}

func (p *gameProcessor) Name() string {
	return p.name
}

func (p *gameProcessor) Process(ctx context.Context, game *Game) error {
	op := "gameProcessor.Process"
	log := p.log.With(
		slog.String("op", op),
		slog.String("game", game.Name),
	)

	// Validate and clean game data
	if err := p.validateGame(game); err != nil {
		log.ErrorContext(ctx, "game validation failed", slog.Any("error", err))
		return err
	}

	// Normalize game fields
	p.normalizeGame(game)

	log.DebugContext(ctx, "game processed successfully")

	return nil
}

func (p *gameProcessor) validateGame(game *Game) error {
	if game.Name == "" {
		return errors.New("game name is required")
	}

	if game.Path == "" {
		return errors.New("game path is required")
	}

	return nil
}

func (p *gameProcessor) normalizeGame(game *Game) {
	// Normalize name using utils
	game.Name = strings.TrimSpace(game.Name)
	game.Name = NamePrettifier(game.Name)

	// Normalize path
	game.Path = filepath.Clean(game.Path)

	// Ensure platform is set using utils
	if game.Platform == "" {
		game.Platform = PlatformByExtantion(filepath.Ext(game.Path))
	}
}
