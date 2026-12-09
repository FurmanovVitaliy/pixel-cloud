package install

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The station's WireGuard public key is derived from its private key as wg derives it.
func TestKeyPair(t *testing.T) {
	t.Parallel()

	private, public, err := newKeyPair()
	require.NoError(t, err)
	derived, err := publicKeyOf(private)
	require.NoError(t, err)
	assert.Equal(t, public, derived)
}

// The configuration an install writes loads and passes the station's validation.
func TestRenderConfig_LoadsAsTheStationsConfig(t *testing.T) {
	t.Parallel()

	data, err := renderConfig(configValues{
		HubTarget: "192.0.2.1:44046", HubCA: caPath, Image: "pixel-cloud/session:1",
		UsersDir: "/var/lib/pixel-cloud-station/users", RenderNode: "/dev/dri/renderD128",
		ControllersDir: etcDir + "/inputs/controllers", ListenersFile: etcDir + "/listeners/listeners.json",
		Catalogs: []string{"/srv/games", `/data/a "quoted": dir`}, MaxSessions: 2,
		SteamLibraries: []string{"/data/games/steam"},
	})
	require.NoError(t, err)
	p := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(p, data, 0o644))

	cfg, passed, err := config.Load(p)
	require.NoError(t, err)
	assert.Empty(t, passed)
	assert.Equal(t, "prod", cfg.Env)
	assert.Equal(t, "192.0.2.1:44046", cfg.HubClient.Target)
	assert.Equal(t, caPath, cfg.HubClient.CA)
	assert.Equal(t, []string{"/srv/games", `/data/a "quoted": dir`}, cfg.ScannerSearch.Catalogs)
	assert.Equal(t, []string{"/data/games/steam"}, cfg.ScannerSearch.SteamLibraries)
	assert.Equal(t, 2, cfg.Session.MaxSessions)
	assert.False(t, cfg.DebugAPI.Enabled)
	assert.Equal(t, "none", cfg.Session.NetworkMode)
	assert.Equal(t, uint16(icePortMin), cfg.Session.ICEPortMin, "the firewall is opened for the station's ports")
	assert.Equal(t, uint16(icePortMax), cfg.Session.ICEPortMax)
	assert.Equal(t, "pixelcloud-game", cfg.Session.GameUser)
}

// A station installed before the steam section existed keeps its configuration on update: without a steam section
// it still starts, its steam sessions on the closed network under the installer's profile.
func TestRenderConfig_WithoutSteamSectionTakesTheDefaults(t *testing.T) {
	t.Parallel()

	data, err := renderConfig(configValues{
		HubTarget: "192.0.2.1:44046", HubCA: caPath, Image: "pixel-cloud/session:1",
		UsersDir: "/var/lib/pixel-cloud-station/users", RenderNode: "/dev/dri/renderD128",
		ControllersDir: etcDir + "/inputs/controllers", ListenersFile: etcDir + "/listeners/listeners.json",
		Catalogs: []string{"/srv/games"}, MaxSessions: 1,
	})
	require.NoError(t, err)

	var kept []string

	skip := false

	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(line, "  steam:") {
			skip = true
			continue
		}

		if skip && strings.HasPrefix(line, "    ") {
			continue
		}

		skip = false

		kept = append(kept, line)
	}

	old := strings.Join(kept, "\n")
	require.NotContains(t, old, "seccomp")

	p := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(p, []byte(old), 0o644))

	cfg, passed, err := config.Load(p)
	require.NoError(t, err)
	assert.Empty(t, passed)
	assert.Equal(t, "pixel-cloud-session", cfg.Session.Steam.Network)
	assert.Equal(t, []string{"1.1.1.1", "9.9.9.9"}, cfg.Session.Steam.DNS)
	assert.Equal(t, etcDir+"/seccomp/steam.json", cfg.Session.Steam.Seccomp)
}

// A dry run under a temporary root lays the station out from a ticket without touching the
// host: the owner issues it for this PC's request, and only then does install go through.
func assertMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, mode, info.Mode().Perm(), path)
}

const testImage = "registry.local/pixel-cloud/session@sha256:0000000000000000000000000000000000000000000000000000000000000000"

// A tunnel whose fields could add lines to the wg-quick configuration is refused.
func TestTunnelCheck_RefusesLines(t *testing.T) {
	t.Parallel()

	good := tunnel{
		Address: "192.0.2.2", Endpoint: "vps.example:51820", ServerKey: base64.StdEncoding.EncodeToString(make([]byte, 32)),
		HubTarget: "192.0.2.1:5300", Image: testImage,
	}
	require.NoError(t, good.check())

	for name, bad := range map[string]func(*tunnel){
		"endpoint line": func(t *tunnel) { t.Endpoint = "vps.example:51820\nPostUp = id" },
		"key line":      func(t *tunnel) { t.ServerKey = t.ServerKey[:20] + "\n" + t.ServerKey[20:] },
		"endpoint path": func(t *tunnel) { t.Endpoint = "vps/x:1" },
	} {
		tun := good
		bad(&tun)
		require.Error(t, tun.check(), name)
	}
}

// fakeSite is the site's enrollment: it takes code "good" once and accepts the station on the
// second status call.
func fakeSite(t *testing.T) (*httptest.Server, *[]map[string]string) {
	t.Helper()

	var (
		mu       sync.Mutex
		enrolled []map[string]string
		asked    int
	)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		var body map[string]string

		_ = json.NewDecoder(r.Body).Decode(&body)

		switch r.URL.Path {
		case "/stations/enroll":
			if body["code"] != "good" || len(enrolled) > 0 {
				http.Error(w, "bad code", http.StatusForbidden)
				return
			}

			enrolled = append(enrolled, body)
			_, _ = w.Write([]byte("{}"))
		case "/stations/enroll/status":
			asked++
			if asked < 2 {
				_, _ = w.Write([]byte(`{"state":"ENROLL_STATE_PENDING"}`))
				return
			}

			_ = json.NewEncoder(w).Encode(map[string]any{"state": "ENROLL_STATE_ACCEPTED", "tunnel": map[string]string{
				"address": "192.0.2.2", "endpoint": "vps.example:51820", "serverKey": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
				"hubTarget": "192.0.2.1:5300", "hubCa": "ca", "image": testImage,
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	return srv, &enrolled
}

// It changes the package's pollInterval and ownerKey, so it does not run in parallel.
func TestInstall_DryRunLayout(t *testing.T) { //nolint:paralleltest // sets package variables
	root, games := t.TempDir(), t.TempDir()
	host := &Host{Root: root, DryRun: true, In: bufio.NewReader(strings.NewReader("")), Out: io.Discard}
	site, enrolled := fakeSite(t)
	host.client = site.Client()
	pollInterval = time.Millisecond

	_, err := host.enroll(t.Context(), "", site.URL, "alice-pc", nil)
	require.ErrorContains(t, err, "-code")

	_, err = host.enroll(t.Context(), "bad", site.URL, "alice-pc", nil)
	require.ErrorContains(t, err, "did not take the code")

	tun, err := host.enroll(t.Context(), "good", site.URL, "alice-pc", &answers{Catalogs: []string{"/srv/games"}, MaxSessions: 2, UsersDir: defaultUsers})
	require.NoError(t, err)
	assert.Equal(t, "alice-pc", tun.Name)
	assert.Equal(t, "192.0.2.2", tun.Address)

	public, err := host.stationPublicKey()
	require.NoError(t, err)
	assert.Equal(t, public, (*enrolled)[0]["wireguardKey"], "the site gets the public half of the key made here")

	identity, err := host.identityPublicKey()
	require.NoError(t, err)
	assert.Equal(t, identity, (*enrolled)[0]["identityKey"], "the site gets the identity key the owner certifies")

	fingerprint, err := host.dtlsFingerprint()
	require.NoError(t, err)
	assert.Equal(t, fingerprint, (*enrolled)[0]["dtlsFingerprint"], "and the DTLS fingerprint its offers carry")
	// The service user reads its configuration there; only the keys are root's alone.
	assertMode(t, filepath.Join(root, etcDir), 0o755)
	assertMode(t, filepath.Join(root, keysDir), 0o700)
	assertMode(t, filepath.Join(root, stationKeysDir), 0o700)

	// An interrupted wait picks up where it was, without a new code, and keeps the answers.
	again, err := host.enroll(t.Context(), "", "", "", nil)
	require.NoError(t, err)
	assert.Equal(t, tun, again)

	saved, err := host.readEnrollment()
	require.NoError(t, err)
	require.NotNil(t, saved.Answers)

	var resumed configValues
	saved.Answers.apply(&resumed)
	assert.Equal(t, []string{"/srv/games"}, resumed.Catalogs)
	assert.Equal(t, 2, resumed.MaxSessions)

	ownerKey = base64.StdEncoding.EncodeToString(make([]byte, 32))

	exe, err := os.Executable()
	require.NoError(t, err)

	values := configValues{HubTarget: tun.HubTarget, HubCA: caPath, UsersDir: defaultUsers, Catalogs: []string{games}, MaxSessions: 1}
	require.NoError(t, host.writeStation(exe, tun, values))
	require.NoError(t, host.trustRegistry(tun.Image))
	require.NoError(t, host.ownedDir(defaultUsers))

	for _, p := range []string{
		binaryPath, configPath, statePath, caPath, unitPath, ownerPubPath,
		etcDir + "/listeners/listeners.json", etcDir + "/inputs/controllers/dualsense.json",
		etcDir + "/seccomp/steam.json",
		"/etc/docker/certs.d/registry.local/ca.crt",
	} {
		assert.FileExists(t, filepath.Join(root, p))
	}

	assert.DirExists(t, filepath.Join(root, defaultUsers))
	assert.DirExists(t, filepath.Join(root, varDir))
	assertMode(t, filepath.Join(root, etcDir), 0o755)

	st, err := host.readState()
	require.NoError(t, err)
	assert.Equal(t, "alice-pc", st.Name)
	assert.Equal(t, testImage, st.Image)
}

// The players' data directory becomes a tmpfs ordered before the station, named as systemd
// names it.
func TestUsersInMemory(t *testing.T) {
	t.Parallel()
	assert.Equal(t, `var-lib-pixel\x2dcloud\x2dstation-users.mount`, mountUnit(defaultUsers))
	assert.Equal(t, `srv-pc-my\x20games.mount`, mountUnit("/srv/pc/my games/"))

	for _, ok := range []string{"25%", "4G", "512M", "off"} {
		require.NoError(t, checkMemory(ok), ok)
	}

	for _, bad := range []string{"", "0", "4GB", "-1", "25%,uid=0"} {
		require.Error(t, checkMemory(bad), bad)
	}

	root := t.TempDir()
	host := &Host{Root: root, DryRun: true, Out: io.Discard}
	require.NoError(t, host.usersInMemory(defaultUsers, "4G"))
	unit, err := os.ReadFile(filepath.Join(root, "etc", "systemd", "system", mountUnit(defaultUsers)))
	require.NoError(t, err)
	assert.Contains(t, string(unit), "Where="+defaultUsers)
	assert.Contains(t, string(unit), "size=4G,nosuid,nodev")
	assert.True(t, noSwap("6.4.0-1-amd64"))
	assert.True(t, noSwap("7.2.8-9-arch"))
	assert.False(t, noSwap("6.1.0-27-amd64"), "Debian 12")
	assert.False(t, noSwap("5.15.0"))
	assert.False(t, noSwap("garbage"))
	assert.Contains(t, string(unit), "Before=pixel-cloud-station.service")
	assert.Contains(t, string(unit), "RequiredBy=pixel-cloud-station.service")

	require.NoError(t, host.usersOnDiskAgain(defaultUsers))
	assert.NoFileExists(t, filepath.Join(root, "etc", "systemd", "system", mountUnit(defaultUsers)))

	require.NoError(t, host.usersInMemory(defaultUsers, "off"))
	assert.NoFileExists(t, filepath.Join(root, "etc", "systemd", "system", mountUnit(defaultUsers)))
}

// Players' data already on disk would only be hidden under the volume: install refuses.
func TestUsersInMemory_RefusesDataOnDisk(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, defaultUsers, "user_1"), 0o750))
	host := &Host{Root: root, Out: io.Discard}
	err := host.usersInMemory(defaultUsers, "4G")
	require.ErrorContains(t, err, "move or delete it")
	assert.NoFileExists(t, filepath.Join(root, "etc", "systemd", "system", mountUnit(defaultUsers)))
}

// The steam mode's libraries are asked for apart from circle's games; each must hold steamapps/
// or be it, and "none" leaves the station without Steam games.
func TestAskSteamLibraries(t *testing.T) {
	t.Parallel()

	library, plain := t.TempDir(), t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(library, "steamapps"), 0o755))

	host := &Host{In: bufio.NewReader(strings.NewReader("\n")), Out: io.Discard}

	none, err := host.askSteamLibraries("")
	require.NoError(t, err)
	assert.Empty(t, none, "the default answer is none")

	got, err := host.askSteamLibraries(library)
	require.NoError(t, err)
	assert.Equal(t, []string{library}, got)

	got, err = host.askSteamLibraries(filepath.Join(library, "steamapps"))
	require.NoError(t, err)
	assert.Equal(t, []string{library}, got, "steamapps/ itself stands for its library")

	_, err = host.askSteamLibraries(plain)
	require.ErrorContains(t, err, "not a Steam library")
}

// A station enrolls only over TLS: the site gives it the hub's CA, the session image and the
// tunnel's keys.
func TestEnroll_OnlyThroughAnHTTPSSite(t *testing.T) {
	t.Parallel()

	for _, site := range []string{"", "http://site.example", "site.example", "https://", "ftp://site.example"} {
		host := &Host{Root: t.TempDir(), DryRun: true, In: bufio.NewReader(strings.NewReader("")), Out: io.Discard}

		_, err := host.enroll(t.Context(), "good", site, "alice-pc", nil)
		require.ErrorContains(t, err, "https", site)

		_, statErr := os.Stat(filepath.Join(host.Root, enrollPath))
		require.ErrorIs(t, statErr, os.ErrNotExist, "%s: nothing is kept of a refused site", site)
	}
}
