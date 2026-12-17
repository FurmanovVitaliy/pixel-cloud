package sessions

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
)

// runtimeLibrary is a Steam library with one runtime, SteamLinuxRuntime_sniper, of the build and
// state its manifest says, its files group-writable as a library owner's often are, and a var/ of
// what its users wrote.
func runtimeLibrary(t *testing.T, build, flags string) string {
	t.Helper()

	library := t.TempDir()
	runtime := filepath.Join(library, "steamapps", "common", "SteamLinuxRuntime_sniper")
	require.NoError(t, os.MkdirAll(filepath.Join(runtime, "files", "lib"), 0o775))
	require.NoError(t, os.MkdirAll(filepath.Join(runtime, "var", "tmp-1"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(runtime, "files", "lib", "libc.so"), []byte("libc"), 0o664))
	require.NoError(t, os.WriteFile(filepath.Join(runtime, "var", "tmp-1", "x"), []byte("x"), 0o600))
	setRuntimeManifest(t, library, build, flags)

	return library
}

func setRuntimeManifest(t *testing.T, library, build, flags string) {
	t.Helper()

	manifest := "\"AppState\"\n{\n\t\"appid\"\t\t\"1628350\"\n\t\"StateFlags\"\t\t\"" + flags +
		"\"\n\t\"installdir\"\t\t\"SteamLinuxRuntime_sniper\"\n\t\"buildid\"\t\t\"" + build + "\"\n}\n"
	require.NoError(t, os.WriteFile(filepath.Join(library, "steamapps", "appmanifest_1628350.acf"), []byte(manifest), 0o644))
}

var sniper = []string{"SteamLinuxRuntime_sniper"}

// The station keeps a copy of each build of a runtime, closed to writes of anyone but itself and
// without var/; a session's source is that copy, and a new build is a new source.
func TestRuntimeSources_TheStationsCopyOfEachBuild(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.cfg.SteamDir = t.TempDir()
	library := runtimeLibrary(t, "100", "4")
	ctx := context.Background()

	sources, all := s.runtimeSources(ctx, library, sniper, false)
	assert.False(t, all, "no copy yet, and none made")
	assert.Equal(t, filepath.Join(library, "steamapps", "common", "SteamLinuxRuntime_sniper"), sources["SteamLinuxRuntime_sniper"])

	sources, all = s.runtimeSources(ctx, library, sniper, true)
	require.True(t, all)

	first := filepath.Join(s.cfg.SteamDir, "runtimes", "SteamLinuxRuntime_sniper", "100")
	assert.Equal(t, first, sources["SteamLinuxRuntime_sniper"])
	assert.FileExists(t, filepath.Join(first, "files", "lib", "libc.so"))
	assert.NoDirExists(t, filepath.Join(first, "var"), "what the runtime's users wrote stays out")
	require.NoError(t, filepath.WalkDir(first, func(path string, _ fs.DirEntry, err error) error {
		require.NoError(t, err)

		info, err := os.Lstat(path)
		require.NoError(t, err)
		assert.Zero(t, info.Mode().Perm()&0o022, "%s: only the station writes its copy", path)

		return nil
	}))

	// Steam updated the runtime: a new build, a new copy; the one before stays for a session that
	// may still be copying it, older ones go.
	setRuntimeManifest(t, library, "101", "4")
	sources, all = s.runtimeSources(ctx, library, sniper, true)
	require.True(t, all)
	assert.Equal(t, filepath.Join(s.cfg.SteamDir, "runtimes", "SteamLinuxRuntime_sniper", "101"), sources["SteamLinuxRuntime_sniper"])
	assert.DirExists(t, first)

	setRuntimeManifest(t, library, "102", "4")
	_, _ = s.runtimeSources(ctx, library, sniper, true)

	assert.NoDirExists(t, first)
	assert.DirExists(t, filepath.Join(s.cfg.SteamDir, "runtimes", "SteamLinuxRuntime_sniper", "101"))
}

// A runtime Steam is updating is copied from the library as it is, and no copy is kept of it.
func TestRuntimeSources_ARuntimeBeingUpdated(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.cfg.SteamDir = t.TempDir()
	library := runtimeLibrary(t, "100", "6")

	sources, all := s.runtimeSources(context.Background(), library, sniper, true)
	assert.False(t, all)
	assert.Equal(t, filepath.Join(library, "steamapps", "common", "SteamLinuxRuntime_sniper"), sources["SteamLinuxRuntime_sniper"])
	assert.NoDirExists(t, filepath.Join(s.cfg.SteamDir, "runtimes", "SteamLinuxRuntime_sniper"))
}

// A runtime folder that is a link out of the library is not copied for the station.
func TestRuntimeSources_ALinkOutOfTheLibrary(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.cfg.SteamDir = t.TempDir()
	library := runtimeLibrary(t, "100", "4")
	runtime := filepath.Join(library, "steamapps", "common", "SteamLinuxRuntime_sniper")
	require.NoError(t, os.RemoveAll(runtime))
	require.NoError(t, os.Symlink(t.TempDir(), runtime))

	_, all := s.runtimeSources(context.Background(), library, sniper, true)
	assert.False(t, all)
	assert.NoDirExists(t, filepath.Join(s.cfg.SteamDir, "runtimes", "SteamLinuxRuntime_sniper", "100"))
}

// The key of a session's copies changes with the client and with each runtime's source.
func TestSteamKey(t *testing.T) {
	t.Parallel()

	base := steamKey("/lib", "/steam/client/1", map[string]string{"a": "/r/a/1", "b": "/r/b/1"})
	assert.Equal(t, base, steamKey("/lib", "/steam/client/1", map[string]string{"b": "/r/b/1", "a": "/r/a/1"}))
	assert.NotEqual(t, base, steamKey("/lib", "/steam/client/2", map[string]string{"a": "/r/a/1", "b": "/r/b/1"}))
	assert.NotEqual(t, base, steamKey("/lib", "/steam/client/1", map[string]string{"a": "/r/a/2", "b": "/r/b/1"}))
	assert.NotEqual(t, base, steamKey("/lib2", "/steam/client/1", map[string]string{"a": "/r/a/1", "b": "/r/b/1"}))
}

// A library that is gone, or whose manifest cannot be read, gives no build.
func TestRuntimeBuilds_WithoutABuild(t *testing.T) {
	t.Parallel()

	assert.Empty(t, runtimeBuilds(filepath.Join(t.TempDir(), "gone"), sniper))

	if os.Geteuid() == 0 {
		t.Skip("root reads anything")
	}

	library := runtimeLibrary(t, "100", "4")
	manifest := filepath.Join(library, "steamapps", "appmanifest_1628350.acf")
	require.NoError(t, os.Chmod(manifest, 0))
	t.Cleanup(func() { _ = os.Chmod(manifest, 0o644) })

	assert.Empty(t, runtimeBuilds(library, sniper))
}

// The station's copy of a runtime is made once; one it cannot make leaves nothing behind.
func TestCopyRuntime_Fails(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.cfg.SteamDir = t.TempDir()
	library := runtimeLibrary(t, "100", "4")

	require.NoError(t, s.copyRuntime(ctx, library, "SteamLinuxRuntime_sniper", "100"))
	require.NoError(t, s.copyRuntime(ctx, library, "SteamLinuxRuntime_sniper", "100"), "made already")

	require.Error(t, s.copyRuntime(ctx, filepath.Join(t.TempDir(), "gone"), "SteamLinuxRuntime_sniper", "101"), "no library")

	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	s.cfg.SteamDir = file
	require.Error(t, s.copyRuntime(ctx, library, "SteamLinuxRuntime_sniper", "100"), "the Steam folder is a file")

	if os.Geteuid() == 0 {
		t.Skip("root writes and reads anywhere")
	}

	readOnly := t.TempDir()
	runtimes := filepath.Join(readOnly, steamRuntimesDir, "SteamLinuxRuntime_sniper")
	require.NoError(t, os.MkdirAll(runtimes, 0o755))
	require.NoError(t, os.Chmod(runtimes, 0o555))
	t.Cleanup(func() { _ = os.Chmod(runtimes, 0o755) })

	s.cfg.SteamDir = readOnly
	require.Error(t, s.copyRuntime(ctx, library, "SteamLinuxRuntime_sniper", "100"), "no room for the copy")

	s.cfg.SteamDir = t.TempDir()
	lib := filepath.Join(library, "steamapps", "common", "SteamLinuxRuntime_sniper", "files", "lib")
	require.NoError(t, os.Chmod(lib, 0))
	t.Cleanup(func() { _ = os.Chmod(lib, 0o775) })
	require.Error(t, s.copyRuntime(ctx, library, "SteamLinuxRuntime_sniper", "100"), "a folder of the runtime it cannot read")
	assert.NoDirExists(t, filepath.Join(s.cfg.SteamDir, steamRuntimesDir, "SteamLinuxRuntime_sniper", "100"))

	closed := filepath.Join(library, "steamapps", "common", "SteamLinuxRuntime_sniper")
	require.NoError(t, os.Chmod(closed, 0))
	t.Cleanup(func() { _ = os.Chmod(closed, 0o775) })
	require.Error(t, s.copyRuntime(ctx, library, "SteamLinuxRuntime_sniper", "100"), "a runtime it cannot read")
}

// A spare that is gone is not taken, and is no longer counted ready.
func TestTakeSpare_Gone(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.cfg.SteamDir = t.TempDir()
	s.spare.key, s.spare.ready = "k", true

	_, ok := s.takeSpare("s1", "k")
	assert.False(t, ok)
	assert.False(t, s.spare.ready)
}

// A session ID that is not one names no directory: the spare stays where it is, ready.
func TestTakeSpare_NotASessionID(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.cfg.SteamDir = t.TempDir()
	s.spare.key, s.spare.ready = "k", true

	spare := filepath.Join(s.cfg.SteamDir, steamSessionsDir, steamSpare)
	require.NoError(t, os.MkdirAll(spare, 0o750))

	for _, id := range []string{"../out", ".spare", ""} {
		_, ok := s.takeSpare(id, "k")
		assert.False(t, ok, id)
	}

	assert.True(t, s.spare.ready)
	assert.DirExists(t, spare)
	assert.NoDirExists(t, filepath.Join(s.cfg.SteamDir, "out"))
}

// One spare is made at a time, and a stopping service makes none.
func TestMakeSpareLater_OneAtATimeAndNotWhenStopping(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.spare.filling = true
	s.makeSpareLater("/lib")
	assert.Equal(t, "/lib", s.spareLibrary(), "the library of the last session is still known")
	assert.True(t, s.spare.filling)
	assert.True(t, s.spare.again, "made again once the one being made is done")

	s.spare.filling = false
	s.stopped = true
	s.makeSpareLater("/lib")
	assert.False(t, s.spare.filling, "none started")
}

// No spare is made without a client, nor again when the one there is of the same copies; a copy
// that fails leaves none.
func TestMakeSpare(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := &Service{log: slog.New(slog.DiscardHandler), runner: brokenRunner{}}
	s.cfg.SteamDir = t.TempDir()
	library := runtimeLibrary(t, "100", "4")

	s.makeSpare(ctx, library)
	assert.False(t, s.spare.ready, "no client")

	client := filepath.Join(s.cfg.SteamDir, steamClientDir, "1")
	require.NoError(t, os.MkdirAll(client, 0o755))
	require.NoError(t, os.Symlink("1", filepath.Join(s.cfg.SteamDir, steamClientDir, steamCurrent)))

	s.makeSpare(ctx, library)
	assert.False(t, s.spare.ready, "docker is down")
	assert.NoDirExists(t, filepath.Join(s.cfg.SteamDir, steamSessionsDir, steamSpare))

	sources, all := s.runtimeSources(ctx, library, sniper, true)
	require.True(t, all)

	s.spare.key, s.spare.ready = steamKey(library, client, sources), true
	s.makeSpare(ctx, library)
	assert.True(t, s.spare.ready, "the spare there is of the same copies")
}

// copyingRunner runs every container at once: steam-copy.sh leaves its mark.
type copyingRunner struct{ brokenRunner }

func (copyingRunner) Run(_ context.Context, spec ContainerSpec) (string, error) {
	for _, m := range spec.Mounts {
		if m.Target == "/session" {
			_ = os.WriteFile(filepath.Join(m.Source, steamCopiedMark), nil, 0o600)
		}
	}

	return spec.Name, nil
}

// A session whose library cannot be laid out after its copies were made leaves none of them.
func TestPrepareSteamSession_ALibraryItCannotLayOut(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler), runner: copyingRunner{}}
	s.cfg.SteamDir = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(s.cfg.SteamDir, steamClientDir, "1"), 0o755))
	require.NoError(t, os.Symlink("1", filepath.Join(s.cfg.SteamDir, steamClientDir, steamCurrent)))

	// overlayfs takes no comma in a path.
	library := filepath.Join(t.TempDir(), "games,ssd")
	require.NoError(t, os.MkdirAll(filepath.Join(library, "steamapps", "common"), 0o755))

	_, err := s.prepareSteamSession(context.Background(), "s1", library, 620)
	require.Error(t, err)
	assert.NoDirExists(t, filepath.Join(s.cfg.SteamDir, steamSessionsDir, "s1"))
}

// gatedRunner runs every container at once, as copyingRunner, steam-update.sh's too, but holds the
// first steam-copy.sh until gate is closed.
type gatedRunner struct {
	brokenRunner

	gate   chan struct{}
	copies chan string
}

func (r gatedRunner) Run(_ context.Context, spec ContainerSpec) (string, error) {
	for _, m := range spec.Mounts {
		switch m.Target {
		case "/session":
			r.copies <- spec.Name

			<-r.gate

			_ = os.WriteFile(filepath.Join(m.Source, steamCopiedMark), nil, 0o600)
		case "/client":
			_ = os.WriteFile(filepath.Join(m.Source, steamUpdatedMark), nil, 0o600)
		}
	}

	return spec.Name, nil
}

// steamReady is a steam mode service of the library's runtimes, with a client, running.
func steamReady(t *testing.T, runner ContainerRunner) (*Service, string) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{log: slog.New(slog.DiscardHandler), runner: runner, modes: mode.NewSwitch(), ctx: ctx, cancel: cancel}
	s.modes.Set(mode.Steam)
	s.cfg.SteamDir = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(s.cfg.SteamDir, steamClientDir, "1"), 0o755))
	require.NoError(t, os.Symlink("1", filepath.Join(s.cfg.SteamDir, steamClientDir, steamCurrent)))
	t.Cleanup(func() {
		cancel()
		s.wg.Wait()
	})

	return s, runtimeLibrary(t, "100", "4")
}

// received is the next value of ch, or the test fails after 5 s: a wait in a test never hangs.
func received(t *testing.T, ch <-chan string) string {
	t.Helper()

	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("nothing came in 5 s")
		return ""
	}
}

// Asked while one is being made, the spare is made again after it, of the last library: here the
// client changed under the one being made.
func TestMakeSpareLater_AgainAfterTheOneBeingMade(t *testing.T) {
	t.Parallel()

	runner := gatedRunner{gate: make(chan struct{}), copies: make(chan string, 4)}
	s, library := steamReady(t, runner)

	s.makeSpareLater(library)
	received(t, runner.copies) // the first copy is being made

	require.NoError(t, os.MkdirAll(filepath.Join(s.cfg.SteamDir, steamClientDir, "2"), 0o755))
	require.NoError(t, os.Remove(filepath.Join(s.cfg.SteamDir, steamClientDir, steamCurrent)))
	require.NoError(t, os.Symlink("2", filepath.Join(s.cfg.SteamDir, steamClientDir, steamCurrent)))
	s.makeSpareLater(library)

	s.spare.mu.Lock()
	assert.True(t, s.spare.again)
	s.spare.mu.Unlock()

	close(runner.gate)
	received(t, runner.copies) // and made again, of the new client

	require.Eventually(t, func() bool {
		s.spare.mu.Lock()
		defer s.spare.mu.Unlock()

		return !s.spare.filling && s.spare.ready && !s.spare.again
	}, 5*time.Second, 5*time.Millisecond)
}

// An update of the client makes the spare again, of the new client, once a steam session told
// the library; before any, it makes none.
func TestUpdateSteamClient_MakesTheSpareAgain(t *testing.T) {
	t.Parallel()

	for _, told := range []bool{false, true} {
		runner := gatedRunner{gate: make(chan struct{}), copies: make(chan string, 4)}
		close(runner.gate)
		s, library := steamReady(t, runner)

		if told {
			s.spare.mu.Lock()
			s.spare.library = library
			s.spare.mu.Unlock()
		}

		s.updateSteamClient(context.Background())
		require.NotEqual(t, filepath.Join(s.cfg.SteamDir, steamClientDir, "1"), s.steamClient(), "the update made a new client")

		if !told {
			assert.Empty(t, runner.copies, "no session told the library yet")
			continue
		}

		assert.True(t, strings.HasSuffix(received(t, runner.copies), "steam-spare"))
	}
}
