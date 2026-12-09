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

// withSecrets puts in what an operator replaces CHANGE_ME with.
func withSecrets(c Config) Config {
	c.App.Secret = "test-secret-0000000000000000000000000000000000"
	c.Postgres.Password, c.Redis.Password = "Zq4vP9xL2mN7bR1t", "Kd8sW3eY6uA0hJ5n"
	c.Email.HMACKey = "ERERERERERERERERERERERERERERERERERERERERERE="
	c.Email.EncKey = "IiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiI="
	c.Mail.ResendAPIKey = "re_key"

	return c
}

// The configs the repository carries hold only keys auth knows and, once the operator has put in
// the secrets they leave as CHANGE_ME, pass validation: a config that falls behind the code fails
// here, not on an operator's machine.
func TestRepositoryConfigsAreValid(t *testing.T) {
	t.Parallel()

	for _, path := range []string{
		"../../../../config/source-auth.example.yaml",
		"../../../../deploy/vps/config/auth.yaml",
	} {
		cfg, err := read(path)
		require.NoError(t, err, path)

		cfg = withSecrets(cfg)
		require.NoError(t, cfg.Validate(), path)
	}
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "auth.yaml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	return path
}

const minimalConfig = `
environment: dev
app: {secret: s}
grpc: {port: 44044}
tls: {cert: c.pem, key: k.pem}
postgres: {host: db, port: 5432, username: auth, password: p, database: sso}
redis: {host: r, port: 6379}
email:
  hmac_key: ERERERERERERERERERERERERERERERERERERERERERE=
  enc_key: IiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiI=
`

// What a file leaves out keeps the default; what it states wins, false and 0 included.
func TestLoad_FileOverDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := Load(writeConfig(t, minimalConfig+"logger: {level: debug, json: false}\nlogin_limit: {failures: 0}\n"))
	require.NoError(t, err)

	assert.Equal(t, "debug", cfg.Logger.Level)
	assert.False(t, cfg.Logger.JSON, "an explicit false must win over the default true")
	assert.Zero(t, cfg.LoginLimit.Failures, "an explicit 0 must win over the default")
	assert.Equal(t, 20*time.Second, cfg.GRPC.Timeout)
	assert.Equal(t, "127.0.0.1", cfg.AdminGRPC.Host)
	assert.Equal(t, "disable", cfg.Postgres.SSLMode)
	assert.Equal(t, 15*time.Minute, cfg.AccessTokenTTL)
	assert.Equal(t, 10*time.Second, cfg.Providers.Steam.Timeout)
}

// A key the configuration does not know is an error, not a default left silently in place.
func TestLoad_RefusesAnUnknownKey(t *testing.T) {
	t.Parallel()

	_, err := Load(writeConfig(t, minimalConfig+"providers: {google: {id: x}}\n"))
	require.ErrorContains(t, err, "google")
}

// Every problem is reported at once.
func TestLoad_ReportsEveryProblem(t *testing.T) {
	t.Parallel()

	_, err := Load(writeConfig(t, "environment: staging\nlogin_limit: {failures: -1}\n"))
	require.Error(t, err)

	for _, want := range []string{
		"environment must be", "app secret", "email.hmac_key", "grpc port", "tls cert", "postgres host",
		"redis host", "login_limit.failures",
	} {
		assert.ErrorContains(t, err, want)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	t.Parallel()

	_, err := Load(filepath.Join(t.TempDir(), "none.yaml"))
	require.ErrorIs(t, err, os.ErrNotExist)

	_, err = Load("")
	require.ErrorContains(t, err, "CONFIG_PATH")

	_, err = Load(writeConfig(t, "environment: [\n"))
	require.ErrorContains(t, err, "parse config")
}

// The rules between fields.
func TestValidate_Rules(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		mutate func(c *Config)
		msg    string
	}{
		{"admin listener without the owner's CA", func(c *Config) { c.AdminGRPC.ClientCA = "" }, "admin_grpc.client_ca is required"},
		{"admin listener on the main port", func(c *Config) { c.AdminGRPC.Port, c.AdminGRPC.ClientCA = 44044, "ca.pem" }, "admin_grpc port must differ"},
		{"callers' CA without TLS", func(c *Config) { c.GRPC.TLSEnabled = false }, "tls.ca needs grpc.tls_enabled"},
		{"a limit without its window", func(c *Config) { c.LoginLimit.Window = 0 }, "login_limit.window is required"},
		{"a mail key without a sender", func(c *Config) { c.Mail.From = "" }, "mail.from is required"},
		{"no token TTLs", func(c *Config) { c.AccessTokenTTL, c.RefreshTokenTTL = 0, 0 }, "refresh token TTL is required"},
		{"no grpc timeout", func(c *Config) { c.GRPC.Timeout = 0 }, "grpc timeout is required"},
		{"a bad log level", func(c *Config) { c.Logger.Level = "loud" }, "logger level"},
		{"a negative redis db", func(c *Config) { c.Redis.DB = -1 }, "redis db"},
		{"no postgres attempts", func(c *Config) { c.Postgres.MaxAttempts = 0 }, "postgres max attempts"},
		{"a bad enc key", func(c *Config) { c.Email.EncKey = "short" }, "email.enc_key"},
		{"prod with the administrator's role", func(c *Config) { c.Postgres.Username = "postgres" }, "postgres.username is the administrator"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c := validProd()
			tc.mutate(&c)
			require.ErrorContains(t, c.Validate(), tc.msg)
		})
	}

	c := validProd()
	require.NoError(t, c.Validate())
}

// validProd is a valid production configuration; tests break one field of it.
func validProd() Config {
	c := withSecrets(Default())
	c.GRPC.Port, c.GRPC.TLSEnabled = 44044, true
	c.AdminGRPC.Port, c.AdminGRPC.ClientCA = 44049, "/tls/owner-ca.pem"
	c.TLS = TLS{CertPath: "/tls/auth.pem", KeyPath: "/tls/auth.key", CA: "/tls/ca.pem"}
	c.Postgres.Host, c.Postgres.Port, c.Postgres.Username, c.Postgres.Database = "db", "5432", "auth", "sso"
	c.Redis.Host, c.Redis.Port = "redis", "6379"
	c.Mail.From = "PixelCloud <no-reply@mail.example.com>"

	return c
}

// The configuration's log line names every group and no secret.
func TestLogValue(t *testing.T) {
	t.Parallel()

	c := validProd()

	var b strings.Builder
	slog.New(slog.NewJSONHandler(&b, nil)).Info("config", slog.Any("config", &c))

	for _, group := range []string{
		"environment", "logger", "app", "grpc", "admin_grpc", "tls", "postgres", "redis", "providers", "geoip",
		"a_token_ttl", "registration", "login_limit", "mail",
	} {
		assert.Contains(t, b.String(), `"`+group+`"`)
	}

	for _, secret := range []string{c.App.Secret, c.Postgres.Password, c.Redis.Password, c.Email.HMACKey, c.Email.EncKey, c.Mail.ResendAPIKey} {
		assert.NotContains(t, b.String(), secret)
	}
}
