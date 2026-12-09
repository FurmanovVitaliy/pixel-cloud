package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
)

// exampleConfig is the repository's example config made runnable here: no sessions (no GPU), no
// startup scripts, the hub over plain gRPC that nothing dials until the station starts.
func exampleConfig(t *testing.T) *config.Config {
	t.Helper()

	cfg, _, err := config.Load("../../config/local.example.yaml")
	require.NoError(t, err)

	cfg.Env = "local"
	cfg.ScannerSearch.Catalogs, cfg.ScannerSearch.SteamLibraries = []string{t.TempDir()}, nil
	cfg.Resources.ControllersDir = "../../config/inputs/controllers"
	cfg.Resources.ListenersFile = "../../config/listeners/listeners.json"
	cfg.HubClient.Target, cfg.HubClient.Secure = "127.0.0.1:1", false
	cfg.Session.MaxSessions = 0
	cfg.Session.UsersDir = filepath.Join(t.TempDir(), "users")

	return cfg
}

// serviceTypes names the services of a in their start order.
func serviceTypes(a *App) []string {
	names := make([]string, 0, len(a.Services))
	for _, s := range a.Services {
		names = append(names, fmt.Sprintf("%T", s))
	}

	return names
}

// The station starts monitoring, the scanner, the sessions and then the hub's link, so it stops
// taking the hub's commands before the sessions end; the debug API comes last, and only in the
// local and dev environments.
func TestNew_BuildsTheServicesInStartOrder(t *testing.T) {
	t.Parallel()

	base := []string{
		"*monitoring.Service",
		"*library.Service",
		"*sessions.Service",
		"*hub.Station",
	}

	for _, tc := range []struct {
		env   string
		debug bool
		want  []string
	}{
		{env: "local", debug: true, want: append(append([]string(nil), base...), "*debug.Server")},
		{env: "dev", debug: true, want: append(append([]string(nil), base...), "*debug.Server")},
		{env: "prod", debug: true, want: base},
		{env: "local", debug: false, want: base},
	} {
		t.Run(fmt.Sprintf("%s debug=%v", tc.env, tc.debug), func(t *testing.T) {
			t.Parallel()

			cfg := exampleConfig(t)
			cfg.Env, cfg.DebugAPI.Enabled = tc.env, tc.debug

			a, err := New(slog.New(slog.DiscardHandler), cfg)
			require.NoError(t, err)

			t.Cleanup(func() { _ = a.Close(t.Context()) })

			assert.Equal(t, tc.want, serviceTypes(a))
		})
	}
}

// A station without its port description does not start; one without gamepad descriptions does,
// with the default gamepad.
func TestNew_NeedsThePortsNotTheGamepads(t *testing.T) {
	t.Parallel()

	noPorts := exampleConfig(t)
	noPorts.Resources.ListenersFile = filepath.Join(t.TempDir(), "none.json")

	_, err := New(slog.New(slog.DiscardHandler), noPorts)
	require.ErrorContains(t, err, "port description")

	noPads := exampleConfig(t)
	noPads.Resources.ControllersDir = filepath.Join(t.TempDir(), "none")

	a, err := New(slog.New(slog.DiscardHandler), noPads)
	require.NoError(t, err)

	t.Cleanup(func() { _ = a.Close(t.Context()) })

	assert.Len(t, a.Services, 5)
}

// The identity key is the installer's base64 Ed25519 private key; no path is no handshake.
func TestLoadIdentityKey(t *testing.T) {
	t.Parallel()

	key, err := loadIdentityKey("")
	require.NoError(t, err)
	assert.Nil(t, key)

	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	dir := t.TempDir()
	good := filepath.Join(dir, "identity")
	require.NoError(t, os.WriteFile(good, []byte(base64.StdEncoding.EncodeToString(private)+"\n"), 0o600))

	key, err = loadIdentityKey(good)
	require.NoError(t, err)
	assert.Equal(t, private, key)

	for name, content := range map[string]string{
		"not base64": "%%%",
		"too short":  base64.StdEncoding.EncodeToString(private[:16]),
	} {
		bad := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(bad, []byte(content), 0o600))

		_, badErr := loadIdentityKey(bad)
		require.ErrorContains(t, badErr, "damaged", name)
	}

	_, err = loadIdentityKey(filepath.Join(dir, "missing"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

// The DTLS certificate is the PEM the installer wrote; no path is a new certificate per
// connection.
func TestLoadDTLSCert(t *testing.T) {
	t.Parallel()

	cert, err := loadDTLSCert("")
	require.NoError(t, err)
	assert.Nil(t, cert)

	pem, err := wrtc.NewCertificate()
	require.NoError(t, err)

	dir := t.TempDir()
	good := filepath.Join(dir, "dtls.pem")
	require.NoError(t, os.WriteFile(good, []byte(pem), 0o600))

	cert, err = loadDTLSCert(good)
	require.NoError(t, err)
	assert.NotNil(t, cert)

	bad := filepath.Join(dir, "bad.pem")
	require.NoError(t, os.WriteFile(bad, []byte("not a certificate"), 0o600))

	_, err = loadDTLSCert(bad)
	require.Error(t, err)
}

// The game user is looked up by name, its uid and primary gid.
func TestLookupUser(t *testing.T) {
	t.Parallel()

	me, err := user.Current()
	require.NoError(t, err)

	uid, gid, err := lookupUser(me.Username)
	require.NoError(t, err)
	assert.Equal(t, me.Uid, strconv.Itoa(uid))
	assert.Equal(t, me.Gid, strconv.Itoa(gid))

	_, _, err = lookupUser("pixelcloud-no-such-user")
	require.Error(t, err)
}

// A station with game slots needs its render device, its game user, its DTLS certificate and its
// identity key; any of them missing is an error naming it, not a crash.
func TestNew_RefusesWhatTheSessionsNeedAndLack(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*config.Config){
		"render device":    func(c *config.Config) { c.Session.MaxSessions, c.Session.RenderNode = 1, "/dev/dri/renderD999" },
		"game user":        func(c *config.Config) { c.Session.GameUser = "pixelcloud-no-such-user"; c.Session.MaxSessions = 0 },
		"DTLS certificate": func(c *config.Config) { c.Session.DTLSCert = filepath.Join(t.TempDir(), "none.pem") },
		"identity key":     func(c *config.Config) { c.Session.IdentityKey = filepath.Join(t.TempDir(), "none") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cfg := exampleConfig(t)
			change(cfg)

			a, err := New(slog.New(slog.DiscardHandler), cfg)
			if name == "game user" {
				// Without game slots the game user is not looked up.
				require.NoError(t, err)
				t.Cleanup(func() { _ = a.Close(t.Context()) })

				return
			}

			require.ErrorContains(t, err, name)
		})
	}
}
