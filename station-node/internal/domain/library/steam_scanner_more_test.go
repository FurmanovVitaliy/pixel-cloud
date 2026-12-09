package library

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSteamScanner(hash HashProvider, roots ...string) *steamScanner {
	return NewSteamScanner(slog.New(slog.DiscardHandler), SteamScannerParams{Roots: roots}, hash)
}

// The scanner is on only with Steam roots to read.
func TestSteamScanner_NameAndEnabled(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "steam_scanner", newSteamScanner(&memHash{}).Name())
	assert.False(t, newSteamScanner(&memHash{}).IsEnabled())
	assert.True(t, newSteamScanner(&memHash{}, t.TempDir()).IsEnabled())
}

// A library list that cannot be read, is broken or lists nothing leaves the root alone a
// library; the scan still finds the root's games.
func TestSteamScanner_ALibraryListItCannotUse(t *testing.T) {
	t.Parallel()

	for name, list := range map[string]string{
		"too large":     `"libraryfolders" { "0" "` + strings.Repeat("x", maxManifestBytes) + `" }`,
		"broken":        `"libraryfolders" {`,
		"another block": `"something" { }`,
	} {
		root := t.TempDir()
		write(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), list)
		write(t, filepath.Join(root, "steamapps", "appmanifest_620.acf"), manifest("620", "Portal 2", "Portal 2", "4"))
		require.NoError(t, os.MkdirAll(filepath.Join(root, "steamapps", "common", "Portal 2"), 0o755))

		s := newSteamScanner(&memHash{}, root)
		assert.Equal(t, []string{filepath.Clean(root)}, s.libraries(context.Background()), name)

		games, err := s.Scan(context.Background())
		require.NoError(t, err, name)
		assert.Len(t, games, 1, name)
	}
}

// A manifest that cannot be read, is broken, has no app or a bad app id is left out, as is a
// game whose folder is not there or that is a tool by its name; the rest are found.
func TestSteamScanner_ManifestsItLeavesOut(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	apps := filepath.Join(root, "steamapps")
	write(t, filepath.Join(apps, "appmanifest_620.acf"), manifest("620", "Portal 2", "Portal 2", "4"))
	require.NoError(t, os.MkdirAll(filepath.Join(apps, "common", "Portal 2"), 0o755))

	write(t, filepath.Join(apps, "appmanifest_1.acf"), `"AppState" {`)
	write(t, filepath.Join(apps, "appmanifest_2.acf"), `"Other" { }`)
	write(t, filepath.Join(apps, "appmanifest_3.acf"), manifest("not a number", "X", "X", "4"))
	write(t, filepath.Join(apps, "appmanifest_4.acf"), manifest("4", "No Folder", "No Folder", "4"))
	write(t, filepath.Join(apps, "appmanifest_5.acf"), manifest("5", "Proton 9.0", "Proton 9.0", "4"))
	require.NoError(t, os.MkdirAll(filepath.Join(apps, "common", "Proton 9.0"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(root, "gone"), filepath.Join(apps, "appmanifest_6.acf")))

	s := newSteamScanner(&memHash{}, root)

	games, err := s.Scan(context.Background())
	require.NoError(t, err)
	require.Len(t, games, 1)
	assert.Equal(t, uint32(620), games[0].SteamAppID)

	changed, _, err := s.CheckForChanges(context.Background())
	require.NoError(t, err)
	assert.True(t, changed, "a manifest it cannot read does not stop the check")
}

// A scan stops with its context.
func TestSteamScanner_StopsWithItsContext(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, filepath.Join(root, "steamapps", "appmanifest_620.acf"), manifest("620", "Portal 2", "Portal 2", "4"))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := newSteamScanner(&memHash{}, root).Scan(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

// A hash store that fails the check.
func TestSteamScanner_AHashStoreThatFails(t *testing.T) {
	t.Parallel()

	for name, hash := range map[string]*failingHash{
		"read fails":  {get: errors.New("down")},
		"write fails": {put: errors.New("full")},
	} {
		_, _, err := newSteamScanner(hash, t.TempDir()).CheckForChanges(context.Background())
		require.Error(t, err, name)
	}
}

// A library list that is a folder opens but does not read; the root is still a library.
func TestSteamScanner_ALibraryListThatIsAFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "steamapps", "libraryfolders.vdf"), 0o755))

	assert.Equal(t, []string{filepath.Clean(root)}, newSteamScanner(&memHash{}, root).libraries(context.Background()))
}

// A library whose folder's name holds brackets, as an owner may name one, is found whole: its path
// is no pattern.
func TestSteamScanner_ALibraryWithBrackets(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "Games [SSD]")
	write(t, filepath.Join(root, "steamapps", "appmanifest_620.acf"), manifest("620", "Portal 2", "Portal 2", "4"))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "steamapps", "common", "Portal 2"), 0o755))

	games, err := newSteamScanner(&memHash{}, root).Scan(context.Background())
	require.NoError(t, err)
	assert.Len(t, games, 1)
}
