package library

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

// The scanners exist before Start: the station may register, and scan in the hub's mode, while
// the scanner service has not started yet; without them the hub got an empty library.
func TestNewScannerService_HasItsScannersBeforeStart(t *testing.T) {
	t.Parallel()

	games, library := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(library, "steamapps"), 0o755); err != nil {
		t.Fatal(err)
	}

	s, err := New(
		slog.New(slog.DiscardHandler),
		&Config{EnableLocalScanner: true, ParallelWorkers: 1},
		&SearchConfig{Catalogs: []string{games}, TargetExtensions: []string{".exe"}, SteamLibraries: []string{library}},
		nil, NewGames(),
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(s.scanners) != 2 {
		t.Fatalf("scanners before Start: %d, want the folders' and Steam's", len(s.scanners))
	}
}
