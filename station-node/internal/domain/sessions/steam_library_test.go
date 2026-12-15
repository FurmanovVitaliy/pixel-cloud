package sessions

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// library is a station's Steam library with app 10 in "Game" and a runtime; outside is a host
// directory no session may see.
func library(t *testing.T) (lib, outside string) {
	t.Helper()

	lib, outside = t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret"), []byte("the owner's"), 0o600))

	for id, folder := range map[string]string{"10": "Game", "1628350": "SteamLinuxRuntime_sniper"} {
		require.NoError(t, os.MkdirAll(filepath.Join(lib, "steamapps", "common", folder), 0o755))
		manifest := "\"AppState\"\n{\n\t\"appid\"\t\t\"" + id + "\"\n\t\"installdir\"\t\t\"" + folder + "\"\n}\n"
		require.NoError(t, os.WriteFile(filepath.Join(lib, "steamapps", "appmanifest_"+id+".acf"), []byte(manifest), 0o644))
	}

	return lib, outside
}

func replaceWithLink(t *testing.T, path, target string) {
	t.Helper()
	require.NoError(t, os.RemoveAll(path))
	require.NoError(t, os.Symlink(target, path))
}

// A link the game's user left in the station's library never makes the station mount or read a
// host path for a session: sessions before it wrote into the library.
func TestSessionLibrary_RefusesLinks(t *testing.T) {
	t.Parallel()

	s := &Service{}

	clean, _ := library(t)
	mounts, err := s.sessionLibrary(t.TempDir(), clean, 10, nil)
	require.NoError(t, err, "a library without links")
	assert.Len(t, mounts, 3, "the library, the game, the runtime")

	for name, plant := range map[string]func(lib, outside string){
		"the game's folder": func(lib, outside string) {
			replaceWithLink(t, filepath.Join(lib, "steamapps", "common", "Game"), outside)
		},
		"a tool's folder": func(lib, outside string) {
			replaceWithLink(t, filepath.Join(lib, "steamapps", "common", "SteamLinuxRuntime_sniper"), outside)
		},
		"the library's marker": func(lib, outside string) {
			require.NoError(t, os.Symlink(filepath.Join(outside, "secret"), filepath.Join(lib, "libraryfolder.vdf")))
		},
		"the common folder": func(lib, outside string) {
			require.NoError(t, os.MkdirAll(filepath.Join(outside, "Game"), 0o755))
			replaceWithLink(t, filepath.Join(lib, "steamapps", "common"), outside)
		},
	} {
		lib, outside := library(t)

		plant(lib, outside)

		planted, plantedErr := s.sessionLibrary(t.TempDir(), lib, 10, nil)
		require.ErrorIs(t, plantedErr, errOutsideLibrary, name)
		assert.Nil(t, planted, name)
	}

	// A manifest that is a link does not count: the game is not in the library.
	lib, outside := library(t)
	require.NoError(t, os.WriteFile(filepath.Join(outside, "appmanifest_10.acf"), []byte("\"AppState\"\n{\n\t\"installdir\"\t\t\"Game\"\n}\n"), 0o600))
	replaceWithLink(t, filepath.Join(lib, "steamapps", "appmanifest_10.acf"), filepath.Join(outside, "appmanifest_10.acf"))

	_, err = s.sessionLibrary(t.TempDir(), lib, 10, nil)
	require.ErrorIs(t, err, errNotInLibrary)
}
