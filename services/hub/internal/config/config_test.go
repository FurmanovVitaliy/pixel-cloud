package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deployVars are what deploy/vps/install.sh puts in for the ${...} of the VPS's config.
var deployVars = map[string]string{"VPS_TUNNEL_ADDR": "10.8.0.1", "HUB_PORT": "44046", "DOMAIN": "example.com", "TURN_PORT": "3478"}

// The configs the repository carries hold only keys the hub knows and, once the operator has put in
// the secrets they leave as CHANGE_ME, pass validation: a config that falls behind the code fails
// here, not on an operator's machine.
func TestRepositoryConfigsAreValid(t *testing.T) {
	t.Parallel()

	for _, path := range []string{
		"../../../../config/source-hub.example.yaml",
		"../../../../deploy/vps/config/hub.yaml",
	} {
		data, err := os.ReadFile(path)
		require.NoError(t, err)

		expanded := writeConfig(t, os.Expand(string(data), func(name string) string { return deployVars[name] }))
		cfg, err := read(expanded)
		require.NoError(t, err, path)
		assert.Empty(t, cfg.Retired(), "%s names retired settings", path)

		cfg.Redis.Password, cfg.ICE.TurnSecret = "Kd8sW3eY6uA0hJ5n", "f3T9kQ2mV8xB1nR6zL4pW7cY0hJ5dS2a"
		require.NoError(t, cfg.Validate(), path)
	}
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "hub.yaml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	return path
}

const minimalConfig = `
environment: dev
app: {name: hub, version: 1.0.0}
grpc: {port: 44046, timeout: 140s}
gateway_grpc: {port: 44047}
tls: {cert: c.pem, key: k.pem}
redis: {host: localhost, port: 6379}
`

// What a file leaves out keeps the default; what it states wins, false, 0 and an empty list
// included.
func TestLoad_FileOverDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := Load(writeConfig(t, minimalConfig+"auth_client: {secure: false}\nice: {stun_urls: []}\n"))
	require.NoError(t, err)

	assert.Equal(t, "127.0.0.1", cfg.GatewayGRPC.Host)
	assert.Equal(t, 5*time.Second, cfg.Auth.Timeout)
	assert.Equal(t, ModeCircle, cfg.Mode)
	assert.Equal(t, 24*time.Hour, cfg.ICE.TurnTTL)
	assert.False(t, cfg.Auth.Secure, "an explicit false must win over the default true")
	assert.Empty(t, cfg.ICE.StunURLs, "an explicit empty list must win over the default")
	assert.Equal(t, "6379", cfg.Redis.Port, "a number names the port as well")
}

// The retired sections of a config written before are passed over and named: the hub
// starts, and the library stays for logged-in players.
func TestLoad_PassesOverTheRetiredSections(t *testing.T) {
	t.Parallel()

	cfg, err := Load(writeConfig(t, minimalConfig))
	require.NoError(t, err)
	assert.Empty(t, cfg.Retired())

	cfg, err = Load(writeConfig(t, minimalConfig+"library: {public: true}\n"))
	require.NoError(t, err)
	assert.Equal(t, []string{"library.public"}, cfg.Retired())

	// The guest showcase's section of a hub that served it, whatever it holds.
	cfg, err = Load(writeConfig(t, minimalConfig+"library: {public: false}\ndemo:\n  enabled: true\n  station_addresses: ['10.0.0.1']\n  max_sessions: 1\n"))
	require.NoError(t, err)
	assert.Equal(t, []string{"library.public", "demo"}, cfg.Retired())
}

// A key the hub does not know, a file that is not there or not YAML is an error.
func TestLoad_Refuses(t *testing.T) {
	t.Parallel()

	_, err := Load(writeConfig(t, minimalConfig+"grpc_typo: {}\n"))
	require.ErrorContains(t, err, "grpc_typo")

	_, err = Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.Error(t, err)

	_, err = Load(writeConfig(t, "grpc: ["))
	require.Error(t, err)

	_, err = Load("")
	require.ErrorContains(t, err, "CONFIG_PATH")

	_, err = Load(writeConfig(t, "environment: staging\n"))
	require.ErrorContains(t, err, "environment")
}

// Validate names every problem at once, not the first.
func TestValidate_EveryProblem(t *testing.T) {
	t.Parallel()

	c := Default()
	c.Env, c.Logger.Level, c.Mode = "staging", "loud", "gog"
	c.Auth.Address, c.Auth.Timeout = "", 0
	c.Saves = Saves{}
	c.Reports.Keep = 0
	c.Redis.DB = -1
	c.ICE.TurnURLs = []string{"turn:relay"}
	c.Limits.PlaysPerMinute = 0

	err := c.Validate()
	require.Error(t, err)

	for _, want := range []string{
		"app name", "app version", "environment", "logger level", "grpc port", "grpc timeout",
		"gateway_grpc port is required", "tls cert", "tls key", "redis host", "redis port", "redis db",
		"auth_client.address", "auth_client.timeout", "saves.dir", "saves.max_bytes", "saves.keep_versions",
		"reports.keep", "ice.turn_secret", "mode must be", "limits:",
	} {
		assert.Contains(t, err.Error(), want)
	}
}

// valid is a configuration Validate takes.
func valid(t *testing.T) Config {
	t.Helper()

	cfg, err := read(writeConfig(t, minimalConfig))
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())

	return cfg
}

// The admin listener is off without a port; with one it takes only the owner's panel, so it
// needs the owner's CA, and shares no port with the other listeners.
func TestValidate_AdminListener(t *testing.T) {
	t.Parallel()

	c := valid(t)

	c.AdminGRPC.Port = 44048
	require.ErrorContains(t, c.Validate(), "client_ca")
	c.AdminGRPC.ClientCA = "/tls/ca.pem"
	require.NoError(t, c.Validate())

	for _, port := range []int{44046, 44047} {
		c.AdminGRPC.Port = port
		require.Error(t, c.Validate(), "port %d is another listener's", port)
	}

	c = valid(t)
	c.GatewayGRPC.Port = c.GRPC.Port
	assert.ErrorContains(t, c.Validate(), "must differ")
}

// The services' CA needs TLS on both sides: the services are told apart by their certificates.
func TestValidate_ServicesCA(t *testing.T) {
	t.Parallel()

	c := valid(t)
	c.TLS.CA = "/tls/ca.pem"
	require.ErrorContains(t, c.Validate(), "tls.ca needs")

	c.GRPC.TLSEnabled = true
	require.NoError(t, c.Validate())
}

// The mode is circle or steam; the steam mode needs the Web API key, for the hub must tell which
// games a player owns.
func TestValidate_Mode(t *testing.T) {
	t.Parallel()

	c := valid(t)
	c.Mode = ModeSteam
	require.ErrorContains(t, c.Validate(), "steam.web_api_key")

	c.Steam.WebAPIKey = "key"
	require.NoError(t, c.Validate())
}

// In prod the hub refuses what prodIssues names.
func TestValidate_Prod(t *testing.T) {
	t.Parallel()

	c := valid(t)
	c.Env = "prod"
	assert.ErrorContains(t, c.Validate(), "grpc.tls_enabled is off")
}

// The start of the log shows the configuration without its secrets.
func TestLogValue_HoldsNoSecrets(t *testing.T) {
	t.Parallel()

	c := valid(t)
	c.Redis.Password, c.ICE.TurnSecret, c.Steam.WebAPIKey = "redis-secret", "turn-secret", "steam-secret"
	c.IGDB.ClientID, c.IGDB.APIToken = "igdb-id", "igdb-token"
	c.SteamGridDB.APIKey = "sgdb-secret"

	var out strings.Builder

	slog.New(slog.NewTextHandler(&out, nil)).Info("start", slog.Any("config", &c))

	for _, secret := range []string{"redis-secret", "turn-secret", "steam-secret", "igdb-id", "igdb-token", "sgdb-secret"} {
		assert.NotContains(t, out.String(), secret)
	}

	assert.Contains(t, out.String(), "config.igdb=true")
	assert.Contains(t, out.String(), "config.steamgriddb=true")
}
