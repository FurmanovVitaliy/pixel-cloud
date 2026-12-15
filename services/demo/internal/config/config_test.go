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

func writeConfig(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "demo.yaml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	return path
}

// The configs the repository carries load and pass validation, the VPS's as setup-host.sh
// renders it: a config that falls behind the code fails here, not on the VPS.
func TestRepositoryConfigsAreValid(t *testing.T) {
	t.Parallel()

	cfg, err := Load("../../../../config/source-demo.example.yaml")
	require.NoError(t, err)
	assert.Len(t, cfg.Games, 1)

	data, err := os.ReadFile("../../../../deploy/vps/demo/demo.yaml")
	require.NoError(t, err)

	rendered := strings.ReplaceAll(string(data), "${DOMAIN}", "play.example.com")
	require.NotContains(t, rendered, "${", "a variable setup-host.sh does not render")

	cfg, err = Load(writeConfig(t, rendered))
	require.NoError(t, err)
	assert.Equal(t, "prod", cfg.Env)
	assert.Equal(t, "https://play.example.com", cfg.SiteOrigin)
	assert.Equal(t, 44050, cfg.Station.Port, "the station's template names this port")
	assert.Equal(t, 8090, cfg.HTTP.Port, "the Caddyfile names this port")
}

// What a file leaves out keeps the default; what it states wins, false and 0 included.
func TestLoad_FileOverDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := Load(writeConfig(t, "environment: dev\nstation: {tls_enabled: false}\nlimits: {plays_per_minute: 0}\n"))
	require.NoError(t, err)

	assert.Equal(t, "demo", cfg.App.Name)
	assert.Equal(t, 5*time.Minute, cfg.Limits.SessionDuration)
	assert.Equal(t, 15*time.Second, cfg.Limits.DisconnectTimeout)
	assert.Equal(t, 0, cfg.Limits.PlaysPerMinute, "an explicit 0 wins over the default")
	assert.False(t, cfg.Station.TLSEnabled, "an explicit false wins over the default true")
}

func TestLoad_Refuses(t *testing.T) {
	t.Parallel()

	_, err := Load("")
	require.ErrorContains(t, err, "no config")

	_, err = Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.ErrorContains(t, err, "read config")

	_, err = Load(writeConfig(t, "environment: dev\nstation_typo: {}\n"))
	require.ErrorContains(t, err, "station_typo")

	_, err = Load(writeConfig(t, "environment: staging\n"))
	require.ErrorContains(t, err, "environment must be one of")
}

func TestValidate_EveryProblem(t *testing.T) {
	t.Parallel()

	c := Default()
	c.Env = "dev"
	c.App.Name = ""
	c.Logger.Level = "loud"
	c.HTTP.Port = 0
	c.HTTP.ReadTimeout = 0
	c.Station.Port = 70000
	c.Station.Cert = ""
	c.SiteOrigin = "play.example.com"
	c.Limits.SessionDuration = 0
	c.Limits.PlaysPerMinute = -1
	c.Limits.SignalingMessageBurst = 0
	c.Games = []Game{{Name: "no match"}}

	err := c.Validate()
	require.Error(t, err)

	for _, want := range []string{
		"app name and version", "logger level", "http_server: host and a port", "http_server: the timeouts",
		"station: host and a port", "station: tls_enabled needs cert and key", "site_origin must be",
		"limits: session_duration", "plays_per_minute", "signaling messages", "games[0]: match and name",
	} {
		require.ErrorContains(t, err, want)
	}

	for _, origin := range []string{"https://play.example.com", "http://localhost:3000"} {
		c := Default()
		c.Env, c.Station.TLSEnabled, c.SiteOrigin = "dev", false, origin
		require.NoError(t, c.Validate(), origin)
	}

	for _, origin := range []string{"https://play.example.com/", "ftp://x", "https://x?a=1", "%"} {
		c := Default()
		c.Env, c.Station.TLSEnabled, c.SiteOrigin = "dev", false, origin
		require.Error(t, c.Validate(), origin)
	}
}

// In production the showcase refuses a station listener without TLS, no site origin and no proxy.
func TestProdIssues(t *testing.T) {
	t.Parallel()

	c := Default()
	c.Station.TLSEnabled = false

	assert.Equal(t, []string{
		"station.tls_enabled is off",
		"site_origin is not set: any site's page may use the showcase",
		"behind_proxy is off: every visitor would share the proxy's address and its limit",
	}, []string(c.prodIssues()))

	c.Station.TLSEnabled, c.Station.Cert, c.Station.Key = true, "c.pem", "k.pem"
	c.SiteOrigin, c.BehindProxy = "https://play.example.com", true
	assert.Empty(t, c.prodIssues())
	require.NoError(t, c.Validate())
}

func TestLogValue(t *testing.T) {
	t.Parallel()

	c := Default()
	c.Station.Key = "/demo/secret.key"

	var out strings.Builder
	slog.New(slog.NewTextHandler(&out, nil)).Info("config", slog.Any("config", &c))
	assert.Contains(t, out.String(), "config.station.port=44050")
	assert.NotContains(t, out.String(), "secret.key", "the key's path is not logged")
}
