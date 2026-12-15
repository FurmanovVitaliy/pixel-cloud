package library

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProcess_RequiresNameAndPath(t *testing.T) {
	t.Parallel()

	p := NewGameProcessor(slog.New(slog.DiscardHandler))
	ctx := context.Background()

	noName := Game{Path: "/games/a"}
	err := p.Process(ctx, &noName)
	require.ErrorContains(t, err, "name")

	noPath := Game{Name: "a"}
	err = p.Process(ctx, &noPath)
	assert.ErrorContains(t, err, "path")
}

func TestProcess_NormalizesTheGame(t *testing.T) {
	t.Parallel()

	p := NewGameProcessor(slog.New(slog.DiscardHandler))
	game := Game{
		Name: "  Cyberpunk2077 [Crack] ",
		Path: "/games//Cyberpunk2077/game.exe",
	}
	require.NoError(t, p.Process(context.Background(), &game))

	assert.Equal(t, "cyberpunk", game.Name)
	assert.Equal(t, "/games/Cyberpunk2077/game.exe", game.Path)
	assert.Equal(t, "Windows", game.Platform)
}

func TestProcess_KeepsTheKnownPlatform(t *testing.T) {
	t.Parallel()

	p := NewGameProcessor(slog.New(slog.DiscardHandler))
	game := Game{
		Name:     "a",
		Path:     "/games/a/game.exe",
		Platform: "Linux",
	}
	require.NoError(t, p.Process(context.Background(), &game))
	assert.Equal(t, "Linux", game.Platform)
}

func TestName(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "game_processor", NewGameProcessor(slog.New(slog.DiscardHandler)).Name())
}
