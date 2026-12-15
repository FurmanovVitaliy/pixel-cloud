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

// The example configs the repository carries load and pass validation: an example that falls
// behind the code fails here, not on an operator's machine.
func TestExampleConfigsAreValid(t *testing.T) {
	t.Parallel()

	for _, path := range []string{
		"../../../../config/source-gateway.example.yaml",
		"../../../../deploy/vps/config/gateway.yaml",
	} {
		_, err := Load(path)
		require.NoError(t, err, path)
	}
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "gateway.yaml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	return path
}

const minimalConfig = `
environment: dev
app: {name: gateway, version: 1.0.0}
tls: {cert: c.pem, key: k.pem}
cors:
  allowed_origins: [https://site]
  allowed_methods: [GET]
  allowed_headers: [Content-Type]
clients:
  auth_client: {address: auth:1}
  hub_client: {address: hub:1}
`

// What a file leaves out keeps the default; what it states wins, false and 0 included.
func TestLoad_FileOverDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := Load(writeConfig(t, minimalConfig+"logger: {level: debug, json: false}\n"))
	require.NoError(t, err)

	assert.Equal(t, "debug", cfg.Logger.Level)
	assert.False(t, cfg.Logger.JSON, "an explicit false must win over the default true")
	assert.Equal(t, 10*time.Second, cfg.HTTP.ShutdownTimeout)
	assert.Equal(t, 300, cfg.Cors.MaxAge)
	assert.Equal(t, "8080", cfg.HTTP.Port)
}

// A local run may name the client's address; it must be an address.
func TestLoad_DevClientIP(t *testing.T) {
	t.Parallel()

	local := strings.Replace(minimalConfig, "environment: dev", "environment: local", 1)

	cfg, err := Load(writeConfig(t, local+"dev_client_ip: 192.0.2.10\n"))
	require.NoError(t, err)
	assert.Equal(t, "192.0.2.10", cfg.DevClientIP)

	_, err = Load(writeConfig(t, local+"dev_client_ip: somewhere\n"))
	require.ErrorContains(t, err, "dev_client_ip")
}

// A key the configuration does not know is an error, not a default left silently in place.
func TestLoad_RefusesAnUnknownKey(t *testing.T) {
	t.Parallel()

	_, err := Load(writeConfig(t, minimalConfig+"behind_proxyy: true\n"))
	require.ErrorContains(t, err, "behind_proxyy")
}

// Every problem is reported at once.
func TestLoad_ReportsEveryProblem(t *testing.T) {
	t.Parallel()

	_, err := Load(writeConfig(t, "environment: staging\n"))
	require.Error(t, err)

	for _, want := range []string{"environment must be", "app name", "tls cert", "cors allowed origins", "auth_client.address"} {
		assert.ErrorContains(t, err, want)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	t.Parallel()

	_, err := Load(filepath.Join(t.TempDir(), "none.yaml"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

// The configuration's log line names every group and no TLS key material, only paths.
func TestLogValue(t *testing.T) {
	t.Parallel()

	c := validConfig()

	var b strings.Builder
	slog.New(slog.NewJSONHandler(&b, nil)).Info("config", slog.Any("config", &c))

	for _, group := range []string{"environment", "logger", "app", "http_server", "tls", "cors", "behind_proxy", "limits", "clients"} {
		assert.Contains(t, b.String(), `"`+group+`"`)
	}
}
