package library

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// put writes a file of size bytes at rel under root, with its directories.
func put(t *testing.T, root, rel string, size int) {
	t.Helper()

	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, make([]byte, size), 0o644))
}

func newCatalogScanner(t *testing.T, catalogs ...string) *localScanner {
	t.Helper()

	s, err := NewLocalScanner(slog.New(slog.DiscardHandler), LocalScannerParams{
		Catalogs:         catalogs,
		TargetNames:      []string{"Red Dead Redemption 2"},
		TargetExts:       map[string]bool{".exe": true, ".x86_64": true, ".nsp": true},
		ExcludedDirs:     map[string]bool{"backup": true},
		MaxParallelScans: 2,
	}, NewHash())
	require.NoError(t, err)

	return s
}

// found is a game as the test compares it: its name, folder, file under the catalog and platform.
type found struct{ name, folder, file, platform string }

func scanCatalog(t *testing.T, s *localScanner, root string) []found {
	t.Helper()

	games, err := s.Scan(context.Background())
	require.NoError(t, err)

	out := make([]found, 0, len(games))
	for _, g := range games {
		rel, relErr := filepath.Rel(root, g.Path)
		require.NoError(t, relErr)

		out = append(out, found{g.Name, g.Folder, filepath.ToSlash(rel), g.Platform})
	}

	slices.SortFunc(out, func(a, b found) int { return strings.Compare(a.folder, b.folder) })

	return out
}

// Each folder of a catalog is a game, run by the file that scores best: a launcher above all, then
// a name like the folder's or one of the target names, then size. Folders the config excludes and
// folders without a file of the game's kinds are no games.
func TestLocalScanner_ChoosesEachFoldersGame(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	put(t, root, "The Witcher 2/bin/witcher2.exe", 3000)
	put(t, root, "The Witcher 2/bin/witcher2.exe.pdb", 10)
	put(t, root, "The Witcher 2/Launcher.exe", 500)
	put(t, root, "The Witcher 2/redist/vcredist.exe", 5000)
	put(t, root, "Hollow Knight/hollow_knight.x86_64", 2000)
	put(t, root, "Hollow Knight/UnityCrashHandler64.exe", 100)
	put(t, root, "Celeste/Celeste.exe", 100)
	put(t, root, "Celeste/FNA3D.dll", 9000)
	put(t, root, "rdr2/RDR2.exe", 10)
	put(t, root, "rdr2/PlayRDR2.exe", 20)
	put(t, root, "Mario/mario.nsp", 50)
	put(t, root, "Docs/readme.txt", 10)
	put(t, root, "Backup/old.exe", 10)
	put(t, root, "loose.exe", 10)

	assert.Equal(t, []found{
		{"celeste", "celeste", "Celeste/Celeste.exe", "Windows"},
		{"hollowknight", "hollow knight", "Hollow Knight/hollow_knight.x86_64", "Linux"},
		{"mario", "mario", "Mario/mario.nsp", "Switch"},
		{"red dead redemption 2", "rdr2", "rdr2/RDR2.exe", "Windows"},
		{"the witcher 2", "the witcher 2", "The Witcher 2/Launcher.exe", "Windows"},
	}, scanCatalog(t, newCatalogScanner(t, root), root))
}

// A catalog that is not there is refused at once; an empty one has no games.
func TestLocalScanner_Catalogs(t *testing.T) {
	t.Parallel()

	_, err := NewLocalScanner(slog.New(slog.DiscardHandler), LocalScannerParams{Catalogs: []string{filepath.Join(t.TempDir(), "none")}}, NewHash())
	require.Error(t, err)

	games, err := newCatalogScanner(t, t.TempDir()).Scan(context.Background())
	require.NoError(t, err)
	assert.Empty(t, games)
}

// The catalogs' hash says whether a scan is due: the first look is a change, the same catalogs are
// none, a new file is one.
func TestLocalScanner_CheckForChanges(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	put(t, root, "Celeste/Celeste.exe", 100)

	s := newCatalogScanner(t, root)
	ctx := context.Background()

	changed, first, err := s.CheckForChanges(ctx)
	require.NoError(t, err)
	assert.True(t, changed, "nothing is known at first")
	assert.NotEmpty(t, first)

	changed, same, err := s.CheckForChanges(ctx)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, first, same)

	put(t, root, "Hollow Knight/hollow_knight.x86_64", 2000)

	changed, next, err := s.CheckForChanges(ctx)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.NotEqual(t, first, next)

	stored, err := s.hashProvider.GetGlobalHash(ctx)
	require.NoError(t, err)
	assert.Equal(t, HashRecord{ID: "local_scanner_hash", Hash: next}, stored)
}

// One scan at a time: a second asks again later.
func TestLocalScanner_OneScanAtATime(t *testing.T) {
	t.Parallel()

	s := newCatalogScanner(t, t.TempDir())
	s.scanInProgress.Store(true)

	_, err := s.Scan(context.Background())
	require.ErrorContains(t, err, "already in progress")

	assert.Equal(t, "local_scanner", s.Name())
	assert.True(t, s.IsEnabled())
}
