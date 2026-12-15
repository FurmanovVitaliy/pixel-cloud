package saves

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(data), 0o644))
}

func read(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(data)
}

// A player's directory goes to another station whole, without what a session rebuilds;
// the other station's rebuildable parts stay, its stale data goes.
func TestPackUnpack_RoundTrip(t *testing.T) {
	t.Parallel()
	src := filepath.Join(t.TempDir(), "user_1")
	write(t, filepath.Join(src, "prefixes", "game", "pfx", "drive_c", "users", "steamuser", "AppData", "Roaming", "Game", "save.sl2"), "progress")
	write(t, filepath.Join(src, "prefixes", "game", "pfx", "user.reg"), "settings")
	write(t, filepath.Join(src, "prefixes", "game", "pfx.lock"), "lock")
	// The steam mode's Proton prefix of app 1091500.
	write(t, filepath.Join(src, "steam", "compatdata", "1091500", "pfx", "drive_c", "users", "steamuser", "Saved Games", "save"), "steam progress")
	write(t, filepath.Join(src, "steam", "compatdata", "1091500", "pfx.lock"), "lock")
	write(t, filepath.Join(src, ".config", "game", "options.ini"), "opts")
	write(t, filepath.Join(src, "logs", "game.log"), "log")
	write(t, filepath.Join(src, ".cache", "shaders", "x"), "cache")
	write(t, filepath.Join(src, versionFile), "42")
	require.NoError(t, os.Symlink("../drive_c", filepath.Join(src, "prefixes", "game", "pfx", "dosdevices-c")))

	var archive bytes.Buffer
	require.NoError(t, Pack(src, &archive))

	dst := filepath.Join(t.TempDir(), "user_1")
	write(t, filepath.Join(dst, "prefixes", "old-game", "pfx", "user.reg"), "stale")
	write(t, filepath.Join(dst, ".cache", "shaders", "local"), "local cache")
	write(t, filepath.Join(dst, "logs", "old.log"), "old log")
	write(t, filepath.Join(dst, versionFile), "7")

	require.NoError(t, Unpack(&archive, dst))

	assert.Equal(t, "progress", read(t, filepath.Join(dst, "prefixes", "game", "pfx", "drive_c", "users", "steamuser", "AppData", "Roaming", "Game", "save.sl2")))
	assert.Equal(t, "settings", read(t, filepath.Join(dst, "prefixes", "game", "pfx", "user.reg")))
	assert.Equal(t, "opts", read(t, filepath.Join(dst, ".config", "game", "options.ini")))
	link, err := os.Readlink(filepath.Join(dst, "prefixes", "game", "pfx", "dosdevices-c"))
	require.NoError(t, err)
	assert.Equal(t, "../drive_c", link)

	assert.NoFileExists(t, filepath.Join(dst, "prefixes", "game", "pfx.lock"))
	assert.Equal(t, "steam progress", read(t, filepath.Join(dst, "steam", "compatdata", "1091500", "pfx", "drive_c", "users", "steamuser", "Saved Games", "save")))
	assert.NoFileExists(t, filepath.Join(dst, "steam", "compatdata", "1091500", "pfx.lock"))
	assert.NoDirExists(t, filepath.Join(dst, "prefixes", "old-game"), "stale data of this station goes")
	assert.Equal(t, "local cache", read(t, filepath.Join(dst, ".cache", "shaders", "local")), "the cache of this station stays")
	assert.Equal(t, "old log", read(t, filepath.Join(dst, "logs", "old.log")))
	assert.Equal(t, "7", read(t, filepath.Join(dst, versionFile)), "the marker is the station's own")
}

func archiveOf(t *testing.T, entries ...*tar.Header) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	gz := gzip.NewWriter(&buf)

	tw := tar.NewWriter(gz)
	for _, h := range entries {
		require.NoError(t, tw.WriteHeader(h))

		if h.Typeflag == tar.TypeReg {
			_, err := tw.Write([]byte("evil"))
			require.NoError(t, err)
		}
	}

	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())

	return &buf
}

// A copy from another station cannot write outside the player's directory, and a broken
// copy leaves the directory as it was.
func TestUnpack_RefusesEscapes(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim")
	write(t, victim, "safe")

	cases := map[string][]*tar.Header{
		"dot-dot":       {{Name: "../escape", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4}},
		"absolute":      {{Name: victim, Typeflag: tar.TypeReg, Mode: 0o644, Size: 4}},
		"through a dir": {{Name: "out", Typeflag: tar.TypeSymlink, Linkname: outside}, {Name: "out/victim", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4}},
	}
	for name, entries := range cases {
		dst := filepath.Join(t.TempDir(), "user_1")
		write(t, filepath.Join(dst, "keep"), "mine")

		err := Unpack(archiveOf(t, entries...), dst)

		require.ErrorIs(t, err, ErrUnsafePath, name)
		assert.Equal(t, "mine", read(t, filepath.Join(dst, "keep")), name)
	}

	// A file written over a link the archive made goes in place of the link, not through it.
	dst := filepath.Join(t.TempDir(), "user_1")
	require.NoError(t, Unpack(archiveOf(t,
		&tar.Header{Name: "same", Typeflag: tar.TypeSymlink, Linkname: victim},
		&tar.Header{Name: "same", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
	), dst))
	assert.Equal(t, "safe", read(t, victim))
	assert.Equal(t, "evil", read(t, filepath.Join(dst, "same")))
}

// A copy cannot plant this station's own files: an entry named like the version marker, a
// link above all, is ignored, and the marker is written in place of a link, not through it.
func TestUnpack_IgnoresTheStationsOwnNames(t *testing.T) {
	t.Parallel()
	victim := filepath.Join(t.TempDir(), "victim")
	write(t, victim, "safe")
	dst := filepath.Join(t.TempDir(), "user_1")

	require.NoError(t, Unpack(archiveOf(t,
		&tar.Header{Name: versionFile, Typeflag: tar.TypeSymlink, Linkname: victim},
		&tar.Header{Name: ".cache", Typeflag: tar.TypeSymlink, Linkname: victim},
		&tar.Header{Name: "logs/x", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
	), dst))
	_, err := os.Lstat(filepath.Join(dst, versionFile))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Lstat(filepath.Join(dst, ".cache"))
	assert.True(t, os.IsNotExist(err))
	assert.NoFileExists(t, filepath.Join(dst, "logs", "x"))

	// Even if a link with the marker's name were there, writing the marker replaces it.
	require.NoError(t, os.Symlink(victim, filepath.Join(dst, versionFile)))
	require.NoError(t, writeVersion(dst, 5))
	assert.Equal(t, "safe", read(t, victim))
	assert.Equal(t, "5", read(t, filepath.Join(dst, versionFile)))
}

// A copy that unpacks to more than a player's directory can be is refused and leaves the
// directory as it was.
func TestUnpack_RefusesBombs(t *testing.T) { //nolint:paralleltest // changes the package-level unpack limits
	defer func(b int64, e int) { maxUnpackedBytes, maxUnpackedEntries = b, e }(maxUnpackedBytes, maxUnpackedEntries)

	maxUnpackedBytes, maxUnpackedEntries = 6, 2

	dst := filepath.Join(t.TempDir(), "user_1")
	write(t, filepath.Join(dst, "keep"), "mine")
	big := archiveOf(t,
		&tar.Header{Name: "a", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
		&tar.Header{Name: "b", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
	)
	require.ErrorIs(t, Unpack(big, dst), ErrTooLarge)

	many := archiveOf(t,
		&tar.Header{Name: "d1", Typeflag: tar.TypeDir, Mode: 0o755},
		&tar.Header{Name: "d2", Typeflag: tar.TypeDir, Mode: 0o755},
		&tar.Header{Name: "d3", Typeflag: tar.TypeDir, Mode: 0o755},
	)
	require.ErrorIs(t, Unpack(many, dst), ErrTooLarge)
	assert.Equal(t, "mine", read(t, filepath.Join(dst, "keep")))
}

// What is still the session image's prefix template stays out of the copy; what a game
// changed or added goes in, and so does a list that lies about a file.
func TestPack_LeavesOutTheTemplate(t *testing.T) {
	t.Parallel()
	src, dst := t.TempDir(), t.TempDir()
	pfx := filepath.Join(src, "prefixes", "default", "pfx", "drive_c")
	write(t, filepath.Join(pfx, "windows", "system32", "kernel32.dll"), "system")
	write(t, filepath.Join(pfx, "windows", "system32", "d3dx9_43.dll"), "changed by a game")
	write(t, filepath.Join(pfx, "windows", "system32", "vcruntime140.dll"), "installed by a game")
	write(t, filepath.Join(pfx, "users", "steamuser", "AppData", "save.sl2"), "level 5")

	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	write(t, filepath.Join(src, templateFile), sum("system")+"  ./pfx/drive_c/windows/system32/kernel32.dll\n"+
		sum("original")+"  ./pfx/drive_c/windows/system32/d3dx9_43.dll\n"+
		"not a sum  ./pfx/drive_c/users/steamuser/AppData/save.sl2\n")

	var archive bytes.Buffer
	require.NoError(t, Pack(src, &archive))
	require.NoError(t, Unpack(&archive, dst))
	out := filepath.Join(dst, "prefixes", "default", "pfx", "drive_c")
	_, err := os.Stat(filepath.Join(out, "windows", "system32", "kernel32.dll"))
	require.ErrorIs(t, err, os.ErrNotExist, "the template's file stays out")
	assert.Equal(t, "changed by a game", read(t, filepath.Join(out, "windows", "system32", "d3dx9_43.dll")))
	assert.Equal(t, "installed by a game", read(t, filepath.Join(out, "windows", "system32", "vcruntime140.dll")))
	assert.Equal(t, "level 5", read(t, filepath.Join(out, "users", "steamuser", "AppData", "save.sl2")))
	_, err = os.Stat(filepath.Join(dst, templateFile))
	assert.ErrorIs(t, err, os.ErrNotExist, "the list is the session's to write")
}

// what Steam keeps in Steam Cloud travels through Steam Cloud, not through the hub, and
// the cache of Steam's web helper not at all.
func TestPack_LeavesOutSteamCloud(t *testing.T) {
	t.Parallel()
	src := filepath.Join(t.TempDir(), "user_1")
	app := filepath.Join(src, "steam", "userdata", "1234", "892970")
	write(t, filepath.Join(app, "remote", "worlds", "world.db"), "cloud")
	write(t, filepath.Join(app, "remotecache.vdf"), "cache")
	write(t, filepath.Join(app, "local", "settings"), "local")
	write(t, filepath.Join(src, "steam", "userdata", "1234", "config", "localconfig.vdf"), "config")
	write(t, filepath.Join(src, "steam", "config", "htmlcache", "GrShaderCache", "data_3"), "web cache")
	write(t, filepath.Join(src, "steam", "config", "shortcuts.vdf"), "steam config")
	write(t, filepath.Join(src, "steam", "appcache", "librarycache", "892970", "header.jpg"), "cover")

	var archive bytes.Buffer
	require.NoError(t, Pack(src, &archive))

	dst := filepath.Join(t.TempDir(), "user_1")
	require.NoError(t, Unpack(&archive, dst))

	got := filepath.Join(dst, "steam", "userdata", "1234")
	assert.NoDirExists(t, filepath.Join(got, "892970", "remote"))
	assert.NoFileExists(t, filepath.Join(got, "892970", "remotecache.vdf"), "without its files the cache would tell Steam they were deleted")
	assert.Equal(t, "local", read(t, filepath.Join(got, "892970", "local", "settings")))
	assert.Equal(t, "config", read(t, filepath.Join(got, "config", "localconfig.vdf")))
	assert.NoDirExists(t, filepath.Join(dst, "steam", "config", "htmlcache"), "Steam's web helper makes its cache again")
	assert.Equal(t, "steam config", read(t, filepath.Join(dst, "steam", "config", "shortcuts.vdf")))
	assert.NoDirExists(t, filepath.Join(dst, "steam", "appcache"), "the covers stay on the station")
}

// what Proton puts again in a Steam prefix, Wine's own libraries and Steam's files, stays out of
// the copy, and so does what tells Proton they are there; the player's files, the registry and
// a library a game put in place of Wine's go with it.
func TestPack_LeavesOutWhatProtonPutsBack(t *testing.T) {
	t.Parallel()
	src := filepath.Join(t.TempDir(), "user_1")
	app := filepath.Join(src, "steam", "compatdata", "990080")
	sys := filepath.Join(app, "pfx", "drive_c", "windows", "system32")
	builtin := string(make([]byte, 0x40)) + "Wine builtin DLL\x00\x00\x00\x00 and the rest"

	write(t, filepath.Join(sys, "d3dcompiler_47.dll"), builtin)
	write(t, filepath.Join(sys, "msvcp140.dll"), "installed by the game")
	write(t, filepath.Join(sys, "locale.nls"), "locales")
	write(t, filepath.Join(sys, "game.dll"), builtin)
	require.NoError(t, os.Symlink("/opt/proton/files/lib/wine/x86_64-windows/kernel32.dll", filepath.Join(sys, "kernel32.dll")))
	require.NoError(t, os.Symlink("../../users", filepath.Join(sys, "users")))
	write(t, filepath.Join(app, "pfx", "drive_c", "Program Files (x86)", "Steam", "steam.exe"), "steam")
	write(t, filepath.Join(sys, "d3d11.dll"), "dxvk")
	write(t, filepath.Join(sys, "..", "syswow64", "nvapi.dll"), "nvapi")
	write(t, filepath.Join(app, "pfx", "drive_c", "vrclient", "bin", "vrclient.dll"), "openvr")
	write(t, filepath.Join(sys, "DriverStore", "FileRepository", "igd_faux.inf_1", "igdext64.dll"), "intel")
	write(t, filepath.Join(app, "pfx", "dosdevices", "d3d11.dll"), "not in drive_c")
	write(t, filepath.Join(app, "pfx", "drive_c", "users", "steamuser", "Saved Games", "save"), "level 5")
	write(t, filepath.Join(app, "pfx", "user.reg"), "settings")
	write(t, filepath.Join(app, "config_info"), "built with")
	write(t, filepath.Join(app, "version"), "10.1000-200")
	write(t, filepath.Join(app, protonTracked), "drive_c/\ndrive_c/windows/system32/\n"+
		"drive_c/windows/system32/d3dcompiler_47.dll\ndrive_c/windows/system32/msvcp140.dll\n"+
		"drive_c/windows/system32/locale.nls\ndrive_c/windows/system32/kernel32.dll\n"+
		"drive_c/windows/system32/users\ndrive_c/Program Files (x86)/Steam/steam.exe\nuser.reg\n"+
		"drive_c/windows/system32/d3d11.dll\ndrive_c/windows/syswow64/nvapi.dll\ndrive_c/vrclient/bin/vrclient.dll\n"+
		"drive_c/windows/system32/DriverStore/FileRepository/igd_faux.inf_1/igdext64.dll\n"+
		"dosdevices/d3d11.dll\n")

	var archive bytes.Buffer
	require.NoError(t, Pack(src, &archive))

	dst := filepath.Join(t.TempDir(), "user_1")
	require.NoError(t, Unpack(&archive, dst))

	got := filepath.Join(dst, "steam", "compatdata", "990080")
	gotSys := filepath.Join(got, "pfx", "drive_c", "windows", "system32")
	assert.NoFileExists(t, filepath.Join(gotSys, "d3dcompiler_47.dll"), "a copy of Wine's library")
	_, err := os.Lstat(filepath.Join(gotSys, "kernel32.dll"))
	require.ErrorIs(t, err, os.ErrNotExist, "a link to Wine's library")
	assert.NoFileExists(t, filepath.Join(got, "pfx", "drive_c", "Program Files (x86)", "Steam", "steam.exe"))
	assert.NoFileExists(t, filepath.Join(got, "config_info"), "without it Proton puts its libraries back")
	assert.NoFileExists(t, filepath.Join(gotSys, "d3d11.dll"), "Proton copies DXVK at every start")
	assert.NoFileExists(t, filepath.Join(gotSys, "..", "syswow64", "nvapi.dll"))
	assert.NoFileExists(t, filepath.Join(got, "pfx", "drive_c", "vrclient", "bin", "vrclient.dll"))
	assert.NoFileExists(t, filepath.Join(gotSys, "DriverStore", "FileRepository", "igd_faux.inf_1", "igdext64.dll"))
	assert.Equal(t, "not in drive_c", read(t, filepath.Join(got, "pfx", "dosdevices", "d3d11.dll")))

	assert.Equal(t, "installed by the game", read(t, filepath.Join(gotSys, "msvcp140.dll")))
	assert.Equal(t, "locales", read(t, filepath.Join(gotSys, "locale.nls")), "Proton copies it only into a new prefix")
	assert.Equal(t, builtin, read(t, filepath.Join(gotSys, "game.dll")), "not Proton's")
	link, err := os.Readlink(filepath.Join(gotSys, "users"))
	require.NoError(t, err)
	assert.Equal(t, "../../users", link, "a link that is not to Wine's library")
	assert.Equal(t, "level 5", read(t, filepath.Join(got, "pfx", "drive_c", "users", "steamuser", "Saved Games", "save")))
	assert.Equal(t, "settings", read(t, filepath.Join(got, "pfx", "user.reg")))
	assert.Equal(t, "10.1000-200", read(t, filepath.Join(got, "version")))
	assert.FileExists(t, filepath.Join(got, protonTracked))
}

// an Unreal Engine game's shader and pipeline caches stay out of the copy; its saves and settings
// beside them go.
func TestPack_LeavesOutShaderPrecaches(t *testing.T) {
	t.Parallel()
	src := filepath.Join(t.TempDir(), "user_1")
	game := filepath.Join(src, "steam", "compatdata", "1172620", "pfx", "drive_c", "users", "steamuser", "AppData", "Local", "Athena")
	write(t, filepath.Join(game, "Default_D3DGraphics.upsoprecache"), "pipelines")
	write(t, filepath.Join(game, "D3DDriverByteCodeBlob.ushaderprecache"), "shaders")
	write(t, filepath.Join(game, "Saved", "Config", "GameUserSettings.ini"), "settings")

	var archive bytes.Buffer
	require.NoError(t, Pack(src, &archive))

	dst := filepath.Join(t.TempDir(), "user_1")
	require.NoError(t, Unpack(&archive, dst))

	got := filepath.Join(dst, "steam", "compatdata", "1172620", "pfx", "drive_c", "users", "steamuser", "AppData", "Local", "Athena")
	assert.NoFileExists(t, filepath.Join(got, "Default_D3DGraphics.upsoprecache"))
	assert.NoFileExists(t, filepath.Join(got, "D3DDriverByteCodeBlob.ushaderprecache"))
	assert.Equal(t, "settings", read(t, filepath.Join(got, "Saved", "Config", "GameUserSettings.ini")))
}

// what programs make again at each start, closed to the station by a game that is still
// running while a paused session's copy is packed, stays out instead of failing the copy.
func TestPack_LeavesOutWhatProgramsMakeAgain(t *testing.T) {
	t.Parallel()
	src := filepath.Join(t.TempDir(), "user_1")
	write(t, filepath.Join(src, ".config", "ibus", "bus", "0123-unix-wayland-0"), "address")
	write(t, filepath.Join(src, ".steam", "steam.token"), "token")
	write(t, filepath.Join(src, ".config", "game", "save"), "save")
	require.NoError(t, os.Chmod(filepath.Join(src, ".config", "ibus", "bus"), 0o000))
	require.NoError(t, os.Chmod(filepath.Join(src, ".steam", "steam.token"), 0o000))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(src, ".config", "ibus", "bus"), 0o700) })

	var archive bytes.Buffer
	require.NoError(t, Pack(src, &archive))

	dst := filepath.Join(t.TempDir(), "user_1")
	require.NoError(t, Unpack(&archive, dst))

	assert.NoDirExists(t, filepath.Join(dst, ".config", "ibus"))
	assert.NoFileExists(t, filepath.Join(dst, ".steam", "steam.token"))
	assert.Equal(t, "save", read(t, filepath.Join(dst, ".config", "game", "save")))
}

// a restore keeps the station's own Steam sign-in and never takes one from a copy: a
// station the owner does not trust seals its sessions' copies and could slip its own into one.
func TestUnpack_KeepsTheStationsSignIn(t *testing.T) {
	t.Parallel()
	old := filepath.Join(t.TempDir(), "user_1")
	write(t, filepath.Join(old, "steam", "local.vdf"), "from the copy")
	write(t, filepath.Join(old, "steam", "config", "loginusers.vdf"), "copy users")
	write(t, filepath.Join(old, "steam", "userdata", "1", "config", "localconfig.vdf"), "settings")

	var archive bytes.Buffer
	require.NoError(t, packAll(old, &archive))

	none := filepath.Join(t.TempDir(), "user_1")
	require.NoError(t, Unpack(bytes.NewReader(archive.Bytes()), none))
	assert.NoFileExists(t, filepath.Join(none, "steam", "local.vdf"))
	assert.NoFileExists(t, filepath.Join(none, "steam", "config", "loginusers.vdf"))
	assert.Equal(t, "settings", read(t, filepath.Join(none, "steam", "userdata", "1", "config", "localconfig.vdf")))

	here := filepath.Join(t.TempDir(), "user_1")
	write(t, filepath.Join(here, "steam", "local.vdf"), "the station's")
	write(t, filepath.Join(here, "steam", "config", "config.vdf"), "the station's config")
	require.NoError(t, Unpack(bytes.NewReader(archive.Bytes()), here))
	assert.Equal(t, "the station's", read(t, filepath.Join(here, "steam", "local.vdf")))
	assert.Equal(t, "the station's config", read(t, filepath.Join(here, "steam", "config", "config.vdf")))
	assert.NoFileExists(t, filepath.Join(here, "steam", "config", "loginusers.vdf"), "nothing of the copy's sign-in")
	assert.Equal(t, "settings", read(t, filepath.Join(here, "steam", "userdata", "1", "config", "localconfig.vdf")))
}

// A copy cannot slip a sign-in in through a link it makes in place of steam or steam/config: the
// names it is checked by are the archive's, not where they lead.
func TestUnpack_TakesNoSignInThroughALink(t *testing.T) {
	t.Parallel()

	for name, entries := range map[string][]*tar.Header{
		"steam": {
			{Name: "x", Typeflag: tar.TypeDir, Mode: 0o755},
			{Name: "x/local.vdf", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
			{Name: "steam", Typeflag: tar.TypeSymlink, Linkname: "x"},
		},
		"steam/config": {
			{Name: "steam", Typeflag: tar.TypeDir, Mode: 0o755},
			{Name: "steam/c", Typeflag: tar.TypeDir, Mode: 0o755},
			{Name: "steam/c/loginusers.vdf", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
			{Name: "steam/config", Typeflag: tar.TypeSymlink, Linkname: "c"},
		},
	} {
		dst := filepath.Join(t.TempDir(), "user_1")
		require.NoError(t, Unpack(archiveOf(t, entries...), dst), name)
		assert.NoFileExists(t, filepath.Join(dst, "steam", "local.vdf"), name)
		assert.NoFileExists(t, filepath.Join(dst, "steam", "config", "loginusers.vdf"), name)

		// The station's own sign-in still goes back.
		write(t, filepath.Join(dst, "steam", "local.vdf"), "the station's")
		require.NoError(t, Unpack(archiveOf(t, entries...), dst), name)
		assert.Equal(t, "the station's", read(t, filepath.Join(dst, "steam", "local.vdf")), name)

		info, err := os.Lstat(filepath.Join(dst, "steam"))
		require.NoError(t, err)
		assert.True(t, info.IsDir(), name)
	}
}

// the Steam sign-in travels apart from the player's data, to trusted stations only.
func TestPack_LeavesOutTheSteamSignIn(t *testing.T) {
	t.Parallel()
	src := filepath.Join(t.TempDir(), "user_1")
	write(t, filepath.Join(src, "steam", "local.vdf"), "token")
	write(t, filepath.Join(src, "steam", "local.vdf.tmp"), "token")
	write(t, filepath.Join(src, "steam", "config", "loginusers.vdf"), "users")
	write(t, filepath.Join(src, "steam", "config", "config.vdf"), "steam config")
	write(t, filepath.Join(src, "steam", "userdata", "1234", "config", "localconfig.vdf"), "config")

	var archive bytes.Buffer
	require.NoError(t, Pack(src, &archive))

	dst := filepath.Join(t.TempDir(), "user_1")
	require.NoError(t, Unpack(&archive, dst))

	for _, name := range []string{"local.vdf", "local.vdf.tmp", "config/loginusers.vdf", "config/config.vdf"} {
		assert.NoFileExists(t, filepath.Join(dst, "steam", name))
	}

	assert.Equal(t, "config", read(t, filepath.Join(dst, "steam", "userdata", "1234", "config", "localconfig.vdf")), "the player's settings stay")
}

// packAll packs dir whole, as an older station did with the Steam sign-in in it.
func packAll(dir string, w io.Writer) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}

		rel, _ := filepath.Rel(dir, path)
		hdr.Name = filepath.ToSlash(rel)

		if writeErr := tw.WriteHeader(hdr); writeErr != nil {
			return writeErr
		}

		if d.IsDir() {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		_, err = tw.Write(data)

		return err
	})
	if err != nil {
		return err
	}

	if err := tw.Close(); err != nil {
		return err
	}

	return gz.Close()
}
