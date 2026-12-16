package sessions_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

// testBuiltSteamGameID is the test game in a library whose runtime's manifest gives its build:
// the station keeps a copy of it, and makes the next session's copies ahead.
const testBuiltSteamGameID = "steam-game-built"

// testBuiltSteamLibrary is testSteamLibrary with SteamLinuxRuntime_sniper of build 100, fully
// installed, made once for the package's tests, which only read it.
var testBuiltSteamLibrary = sync.OnceValue(func() string {
	dir, err := os.MkdirTemp("", "pc-steam-library-built-")
	if err != nil {
		panic(err)
	}

	for id, folder := range map[string]string{"620": "Portal 2", "1628350": "SteamLinuxRuntime_sniper"} {
		if err := os.MkdirAll(filepath.Join(dir, "steamapps", "common", folder), 0o755); err != nil {
			panic(err)
		}

		manifest := "\"AppState\"\n{\n\t\"appid\"\t\t\"" + id + "\"\n\t\"StateFlags\"\t\t\"4\"\n\t\"installdir\"\t\t\"" + folder +
			"\"\n\t\"buildid\"\t\t\"100\"\n}\n"
		if err := os.WriteFile(filepath.Join(dir, "steamapps", "appmanifest_"+id+".acf"), []byte(manifest), 0o644); err != nil {
			panic(err)
		}
	}

	_ = os.WriteFile(filepath.Join(dir, "steamapps", "common", "SteamLinuxRuntime_sniper", "toolmanifest.vdf"), []byte("x"), 0o644)

	return dir
})

// copiers are the steam-copy.sh containers the station ran, by name.
func copiers(runner *fakeRunner) map[string]sessions.ContainerSpec {
	runner.mu.Lock()
	defer runner.mu.Unlock()

	found := map[string]sessions.ContainerSpec{}

	for i := range runner.openers {
		if runner.openers[i].Entrypoint == "/opt/pixel-cloud/steam-copy.sh" {
			found[strings.TrimPrefix(runner.openers[i].Name, "pixel-cloud-open-")] = runner.openers[i]
		}
	}

	return found
}

func spareReady(steamDir string) func() bool {
	return func() bool {
		_, err := os.Stat(filepath.Join(steamDir, "sessions", ".spare", ".copied"))
		return err == nil
	}
}

// Once a session has its copies, the next session's are made ahead, of the station's copy of the
// runtime: the next session takes them whole and copies nothing, and another spare follows.
func TestSteamSpare_TheNextSessionTakesIt(t *testing.T) {
	t.Parallel()

	steamDir, runner := newSteamDir(t), newFakeRunner()
	runner.onOpener = copySteam
	svc, _ := steamService(t, steamDir, runner)
	ctx := context.Background()

	_, err := svc.CreateSession(ctx, sessions.CreateParams{SessionID: "s1", Username: "alice", GameID: testBuiltSteamGameID})
	require.NoError(t, err)
	require.Eventually(t, spareReady(steamDir), 5*time.Second, 5*time.Millisecond)

	library := testBuiltSteamLibrary()
	cached := filepath.Join(steamDir, "runtimes", "SteamLinuxRuntime_sniper", "100")
	assert.FileExists(t, filepath.Join(cached, "toolmanifest.vdf"), "the station's copy of the runtime")

	s1 := copiers(runner)["steam-s1"]
	assert.Contains(t, s1.Mounts, sessions.Mount{
		Source: filepath.Join(library, "steamapps", "common", "SteamLinuxRuntime_sniper"), Target: "/library/SteamLinuxRuntime_sniper", ReadOnly: true,
	}, "the first session copies the library's runtime: the station's copy is not made yet")

	spare := copiers(runner)["steam-spare"]
	assert.Contains(t, spare.Mounts, sessions.Mount{Source: cached, Target: "/library/SteamLinuxRuntime_sniper", ReadOnly: true})
	assert.Contains(t, spare.Mounts, sessions.Mount{Source: filepath.Join(steamDir, "client", "1"), Target: "/ref", ReadOnly: true})

	_, err = svc.CreateSession(ctx, sessions.CreateParams{SessionID: "s2", Username: "bob", GameID: testBuiltSteamGameID})
	require.NoError(t, err)

	assert.NotContains(t, copiers(runner), "steam-s2", "the spare is the second session's")
	assert.FileExists(t, filepath.Join(steamDir, "sessions", "s2", ".copied"))
	assert.DirExists(t, filepath.Join(steamDir, "sessions", "s2", "client"))
	require.Eventually(t, spareReady(steamDir), 5*time.Second, 5*time.Millisecond, "another spare follows")

	// The copies go with each session, the spare stays for the next.
	require.NoError(t, svc.StopSession(ctx, "s2"))
	assert.NoDirExists(t, filepath.Join(steamDir, "sessions", "s2"))
	assert.DirExists(t, filepath.Join(steamDir, "sessions", ".spare"))
}

// A spare of the client before is not taken: the session copies the current client.
func TestSteamSpare_OfAnOlderClient(t *testing.T) {
	t.Parallel()

	steamDir, runner := newSteamDir(t), newFakeRunner()
	runner.onOpener = copySteam
	svc, _ := steamService(t, steamDir, runner)
	ctx := context.Background()

	_, err := svc.CreateSession(ctx, sessions.CreateParams{SessionID: "s1", Username: "alice", GameID: testBuiltSteamGameID})
	require.NoError(t, err)
	require.Eventually(t, spareReady(steamDir), 5*time.Second, 5*time.Millisecond)

	client2 := filepath.Join(steamDir, "client", "2")
	require.NoError(t, os.MkdirAll(client2, 0o755))
	require.NoError(t, os.Remove(filepath.Join(steamDir, "client", "current")))
	require.NoError(t, os.Symlink("2", filepath.Join(steamDir, "client", "current")))

	_, err = svc.CreateSession(ctx, sessions.CreateParams{SessionID: "s2", Username: "bob", GameID: testBuiltSteamGameID})
	require.NoError(t, err)

	s2, ok := copiers(runner)["steam-s2"]
	require.True(t, ok, "the second session copies its own")
	assert.Contains(t, s2.Mounts, sessions.Mount{Source: client2, Target: "/ref", ReadOnly: true})
}

// Without the station's copy of every runtime no spare is made: the library's own folders change
// unseen. Each session copies its own, as before.
func TestSteamSpare_NotOfTheLibrarysFolders(t *testing.T) {
	t.Parallel()

	steamDir, runner := newSteamDir(t), newFakeRunner()
	runner.onOpener = copySteam
	svc, _ := steamService(t, steamDir, runner)
	ctx := context.Background()

	for id, user := range map[string]string{"s1": "alice", "s2": "bob"} {
		_, err := svc.CreateSession(ctx, sessions.CreateParams{SessionID: id, Username: user, GameID: testSteamGameID})
		require.NoError(t, err)
		time.Sleep(20 * time.Millisecond) // time for a spare, if one were made
	}

	assert.Contains(t, copiers(runner), "steam-s1")
	assert.Contains(t, copiers(runner), "steam-s2")
	assert.NotContains(t, copiers(runner), "steam-spare")
	assert.NoDirExists(t, filepath.Join(steamDir, "sessions", ".spare"))
}

// A starting station removes the spare a stopped one left, and keeps its copies of the runtimes.
func TestSteamSpare_LeftAtAStop(t *testing.T) {
	t.Parallel()

	steamDir := newSteamDir(t)
	require.NoError(t, os.MkdirAll(filepath.Join(steamDir, "sessions", ".spare", "client"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(steamDir, "runtimes", "SteamLinuxRuntime_sniper", "100"), 0o755))

	steamService(t, steamDir, newFakeRunner())
	assert.NoDirExists(t, filepath.Join(steamDir, "sessions", ".spare"))
	assert.DirExists(t, filepath.Join(steamDir, "runtimes", "SteamLinuxRuntime_sniper", "100"))
}

// An update of the station's client makes the spare again, of the new client.
func TestSteamSpare_AfterAnUpdateOfTheClient(t *testing.T) {
	t.Parallel()

	steamDir, runner := newSteamDir(t), newFakeRunner()
	runner.onOpener = func(spec sessions.ContainerSpec) {
		copySteam(spec)
		updateSteam(nil)(spec)
	}
	svc, _ := steamService(t, steamDir, runner)

	_, err := svc.CreateSession(context.Background(), sessions.CreateParams{SessionID: "s1", Username: "alice", GameID: testBuiltSteamGameID})
	require.NoError(t, err)
	require.Eventually(t, spareReady(steamDir), 5*time.Second, 5*time.Millisecond)

	svc.WantSteam()
	require.Eventually(t, func() bool { return current(t, steamDir) != "1" }, 5*time.Second, 5*time.Millisecond)

	client := filepath.Join(steamDir, "client", current(t, steamDir))
	require.Eventually(t, func() bool {
		spare := copiers(runner)["steam-spare"]
		return slices.Contains(spare.Mounts, sessions.Mount{Source: client, Target: "/ref", ReadOnly: true}) && spareReady(steamDir)()
	}, 5*time.Second, 5*time.Millisecond)
}
