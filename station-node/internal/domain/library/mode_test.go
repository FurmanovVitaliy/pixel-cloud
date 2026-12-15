package library

import (
	"context"
	"log/slog"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
)

// fixedScanner finds the same games every time and never sees a change after the first.
type fixedScanner struct {
	name    string
	games   []string
	checked bool
}

func (f *fixedScanner) Scan(context.Context) ([]*Game, error) {
	var games []*Game
	for _, name := range f.games {
		games = append(games, &Game{Name: name, Path: "/games/" + name})
	}

	return games, nil
}

func (f *fixedScanner) CheckForChanges(context.Context) (bool, string, error) {
	first := !f.checked
	f.checked = true

	return first, f.name, nil
}

func (f *fixedScanner) Name() string    { return f.name }
func (f *fixedScanner) IsEnabled() bool { return true }

func names(t *testing.T, games *Games) []string {
	t.Helper()

	all, err := games.FindAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	var out []string

	for i := range all {
		g := &all[i]
		out = append(out, g.Name)
	}

	return out
}

// The station's games are those of the system's mode only: a change of mode replaces them
// although no library changed, and in a mode without a scanner the station has none.
func TestSetMode_ReplacesTheGames(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	games := NewGames()
	s := &Service{log: slog.New(slog.DiscardHandler), modes: mode.NewSwitch(), gameProvider: games}
	s.scanners = []GameScanner{
		inMode(&fixedScanner{name: "folders", games: []string{"Folder Game"}}, mode.Circle, s.modes),
		inMode(&fixedScanner{name: "steam", games: []string{"Steam Game"}}, mode.Steam, s.modes),
	}

	if err := s.performScan(ctx); err != nil {
		t.Fatal(err)
	}

	if got := names(t, games); len(got) != 1 || got[0] != "Folder Game" {
		t.Fatalf("circle mode games: %v", got)
	}

	if err := s.SetMode(ctx, mode.Steam); err != nil {
		t.Fatal(err)
	}

	if got := names(t, games); len(got) != 1 || got[0] != "Steam Game" {
		t.Fatalf("steam mode games: %v", got)
	}

	// The same mode again changes nothing and scans nothing.
	if err := s.SetMode(ctx, mode.Steam); err != nil {
		t.Fatal(err)
	}

	s.scanners = s.scanners[:1]
	if err := s.SetMode(ctx, mode.Circle); err != nil {
		t.Fatal(err)
	}

	if err := s.SetMode(ctx, mode.Steam); err != nil {
		t.Fatal(err)
	}

	if got := names(t, games); len(got) != 0 {
		t.Fatalf("a mode without a scanner keeps games: %v", got)
	}
}
