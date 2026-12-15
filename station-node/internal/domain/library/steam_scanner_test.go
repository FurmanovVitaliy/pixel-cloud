package library

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// memHash keeps the scanner's hash in memory.
type memHash struct{ rec *HashRecord }

func (m *memHash) GetGlobalHash(context.Context) (HashRecord, error) {
	if m.rec == nil {
		return HashRecord{}, ErrHashNotFound
	}

	return *m.rec, nil
}

func (m *memHash) UpsertGlobalHash(_ context.Context, rec HashRecord) error {
	m.rec = &rec
	return nil
}

func write(t *testing.T, path, text string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
}

func manifest(appID, name, dir, flags string) string {
	return `"AppState"
{
	"appid"		"` + appID + `"
	"universe"		"1"
	"name"		"` + name + `"
	"StateFlags"		"` + flags + `"
	"installdir"		"` + dir + `"
	"UserConfig"
	{
		"language"		"english"
	}
}
`
}

// A Steam root lists its other libraries; the scanner takes the installed games of all of
// them, each with its app id and library, and leaves out tools, unfinished installs and
// manifests that point outside the library.
func TestSteamScannerFindsInstalledGames(t *testing.T) {
	t.Parallel()
	root, second := t.TempDir(), t.TempDir()
	write(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0"
	{
		"path"		"`+root+`"
		"apps" { "367520" "123" }
	}
	"1"
	{
		"path"		"`+second+`"
	}
}`)
	write(t, filepath.Join(root, "steamapps", "appmanifest_367520.acf"), manifest("367520", "Hollow Knight", "Hollow Knight", "4"))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "steamapps", "common", "Hollow Knight"), 0o755))
	write(t, filepath.Join(root, "steamapps", "appmanifest_1493710.acf"), manifest("1493710", "Proton Experimental", "Proton - Experimental", "4"))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "steamapps", "common", "Proton - Experimental"), 0o755))
	write(t, filepath.Join(root, "steamapps", "appmanifest_70.acf"), manifest("70", "Half-Life", "Half-Life", "1026"))
	write(t, filepath.Join(second, "steamapps", "appmanifest_620.acf"), manifest("620", "Portal 2", "Portal 2", "4"))
	require.NoError(t, os.MkdirAll(filepath.Join(second, "steamapps", "common", "Portal 2"), 0o755))
	write(t, filepath.Join(second, "steamapps", "appmanifest_666.acf"), manifest("666", "Escape", "..", "4"))

	scanner := NewSteamScanner(slog.New(slog.DiscardHandler), SteamScannerParams{Roots: []string{root}}, &memHash{})
	games, err := scanner.Scan(context.Background())

	require.NoError(t, err)

	byID := map[uint32]*Game{}
	for _, g := range games {
		byID[g.SteamAppID] = g
	}

	require.Len(t, byID, 2)
	assert.Equal(t, "Hollow Knight", byID[367520].Name)
	assert.Equal(t, root, byID[367520].Library)
	assert.Equal(t, filepath.Join(root, "steamapps", "common", "Hollow Knight"), byID[367520].Path)
	assert.Equal(t, SteamPlatform, byID[367520].Platform)
	assert.Equal(t, second, byID[620].Library)
}

// A rewritten manifest is a change; an untouched library is not.
func TestSteamScannerSeesChanges(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, filepath.Join(root, "steamapps", "appmanifest_620.acf"), manifest("620", "Portal 2", "Portal 2", "4"))
	scanner := NewSteamScanner(slog.New(slog.DiscardHandler), SteamScannerParams{Roots: []string{root}}, &memHash{})
	ctx := context.Background()

	changed, _, err := scanner.CheckForChanges(ctx)
	require.NoError(t, err)
	assert.True(t, changed, "the first check")
	changed, _, err = scanner.CheckForChanges(ctx)
	require.NoError(t, err)
	assert.False(t, changed)

	write(t, filepath.Join(root, "steamapps", "appmanifest_70.acf"), manifest("70", "Half-Life", "Half-Life", "4"))

	changed, _, err = scanner.CheckForChanges(ctx)
	require.NoError(t, err)
	assert.True(t, changed)
}

func TestParseVDF(t *testing.T) {
	t.Parallel()

	root, err := parseVDF(`// a comment
"A"
{
	"Key"	"va\"lue"
	"Inner" { "x" "1" }
}`)
	require.NoError(t, err)
	assert.Equal(t, `va"lue`, root.child("a").str("key"))
	assert.Equal(t, "1", root.child("A").child("inner").str("x"))

	for _, bad := range []string{`"A" {`, `"A"`, `}`, `"A" { "b" }`, `"unclosed`} {
		_, err := parseVDF(bad)
		assert.Error(t, err, bad)
	}
}
