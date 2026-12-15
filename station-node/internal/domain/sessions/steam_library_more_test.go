package sessions

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Manifests that name no app, no folder or one that is no folder's name are left out; one the
// station cannot read fails the library.
func TestLibraryApps_WhatItLeavesOut(t *testing.T) {
	t.Parallel()

	lib, _ := library(t)
	steamapps := filepath.Join(lib, "steamapps")
	require.NoError(t, os.WriteFile(filepath.Join(steamapps, "appmanifest_x.acf"), nil, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(steamapps, "appmanifest_20.acf"), []byte(`"AppState" { }`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(steamapps, "appmanifest_30.acf"), []byte("\"installdir\"\t\"a,b\"\n"), 0o644))

	apps, err := libraryApps(lib, lib)
	require.NoError(t, err)
	assert.Len(t, apps, 2, "the game and the runtime")

	if os.Geteuid() != 0 {
		require.NoError(t, os.Chmod(filepath.Join(steamapps, "appmanifest_10.acf"), 0))

		_, err = libraryApps(lib, lib)
		require.Error(t, err)
	}
}

// A session's library is not made of a library whose path an overlay cannot take, that is not
// there, whose manifests the station cannot read, or in a folder the station cannot write.
func TestSessionLibrary_Fails(t *testing.T) {
	t.Parallel()

	s := &Service{}

	_, err := s.sessionLibrary(t.TempDir(), filepath.Join(t.TempDir(), "a,b"), 10, nil)
	require.ErrorContains(t, err, "comma")

	_, err = s.sessionLibrary(t.TempDir(), filepath.Join(t.TempDir(), "none"), 10, nil)
	require.Error(t, err)

	if os.Geteuid() == 0 {
		return
	}

	lib, _ := library(t)
	require.NoError(t, os.Chmod(filepath.Join(lib, "steamapps", "appmanifest_10.acf"), 0))
	_, err = s.sessionLibrary(t.TempDir(), lib, 10, nil)
	require.Error(t, err)

	lib, _ = library(t)
	readOnly := t.TempDir()
	require.NoError(t, os.Chmod(readOnly, 0o500))
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o700) })

	_, err = s.sessionLibrary(readOnly, lib, 10, nil)
	require.Error(t, err)
}

// A game whose folder is not installed yet gets no overlay; its cache, when the library has one,
// does. A cache that is a link is refused.
func TestSessionLibrary_FolderAndCache(t *testing.T) {
	t.Parallel()

	s := &Service{}

	lib, outside := library(t)
	require.NoError(t, os.RemoveAll(filepath.Join(lib, "steamapps", "common", "Game")))
	require.NoError(t, os.MkdirAll(filepath.Join(lib, "steamapps", "shadercache", "10"), 0o755))

	mounts, err := s.sessionLibrary(t.TempDir(), lib, 10, nil)
	require.NoError(t, err)
	assert.Len(t, mounts, 3, "the library, the runtime, the cache")

	replaceWithLink(t, filepath.Join(lib, "steamapps", "shadercache", "10"), outside)
	_, err = s.sessionLibrary(t.TempDir(), lib, 10, nil)
	require.ErrorIs(t, err, errOutsideLibrary)
}

// The parts of a session's library fail where their folders cannot be made or shared, and where
// a copy is there already or its source is no file.
func TestSessionLibrary_PartsFail(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}

	lib, _ := library(t)
	app := libraryApp{id: 10, installDir: "Game", manifest: filepath.Join(lib, "steamapps", "appmanifest_10.acf")}
	s := &Service{}

	// The manifest's copy is there already.
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "library", "steamapps"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "library", "steamapps", "appmanifest_10.acf"), nil, 0o600))
	_, err := s.appMount(dir, lib, lib, app, "app-0", false)
	require.Error(t, err)

	// No folder for the game's.
	dir = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "library", "steamapps"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "library", "steamapps", "common"), 0o500))
	_, err = s.appMount(dir, lib, lib, app, "app-0", false)
	require.Error(t, err)

	// No folder for the overlay.
	dir = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "library", "steamapps", "common"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "overlay"), nil, 0o600))
	_, err = s.appMount(dir, lib, lib, app, "app-0", false)
	require.Error(t, err)

	// The cache's folders.
	require.NoError(t, os.MkdirAll(filepath.Join(lib, "steamapps", "shadercache", "10"), 0o755))
	dir = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "library", "steamapps"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "library", "steamapps", "shadercache"), nil, 0o600))
	_, err = s.shaderCache(dir, lib, lib, 10)
	require.Error(t, err)

	dir = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "library", "steamapps"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "overlay"), nil, 0o600))
	_, err = s.shaderCache(dir, lib, lib, 10)
	require.Error(t, err)

	// A group the station is not in.
	other := &Service{}
	other.cfg.GameUID, other.cfg.GameGID = os.Getuid()+1, 0
	require.Error(t, other.makeSessionDirs(filepath.Join(t.TempDir(), "d")))

	shared := &Service{}
	shared.cfg.GameUID, shared.cfg.GameGID = os.Getuid()+1, os.Getgid()
	require.NoError(t, shared.makeSessionDirs(filepath.Join(t.TempDir(), "d")))
}

// Only a regular file is copied or read: not a folder, not what is not there, not a link.
func TestCopyShared_OnlyARegularFile(t *testing.T) {
	t.Parallel()

	s := &Service{}
	dir := t.TempDir()

	require.ErrorIs(t, s.copyShared(dir, filepath.Join(t.TempDir(), "x")), errOutsideLibrary)
	require.Error(t, s.copyShared(filepath.Join(dir, "none"), filepath.Join(t.TempDir(), "x")))

	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink("/etc/hostname", link))
	_, err := readNoFollow(link)
	require.ErrorIs(t, err, syscall.ELOOP)
}
