package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// validConfig returns a fully valid prod configuration; every other test starts from it
// and breaks exactly one field.
func validConfig() Config {
	return Config{
		Limits: Default().Limits,
		App:    App{Name: "gateway", Version: "1.0.0"},
		Env:    "prod",
		Logger: Logger{Level: "info"},
		HTTP: HTTP{
			Host:            "localhost",
			Port:            "8080",
			IdleTimeout:     60 * time.Second,
			ReadTimeout:     60 * time.Second,
			WriteTimeout:    60 * time.Second,
			ShutdownTimeout: 10 * time.Second,
		},
		TLS:  TLS{CertPath: "/etc/certs/gateway.crt", KeyPath: "/etc/certs/gateway.key"},
		Cors: Cors{AllowedOrigins: []string{"https://example.com"}, AllowedMethods: []string{"GET", "POST"}, AllowedHeaders: []string{"Authorization"}, MaxAge: 300},
		Clients: Clients{
			Auth: Client{Route: "/auth", Address: "auth.internal:9001", Timeout: 30 * time.Second, Secure: true},
			Hub:  Client{Route: "/hub", Address: "hub.internal:9002", Timeout: 60 * time.Second, Secure: true},
		},
	}
}

// TestValidateRequiredFields covers every single-field failure of validate() as a separate subtest.
func TestValidateRequiredFields(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		mutate func(c *Config)
		errMsg string
	}{
		{"app name missing", func(c *Config) { c.App.Name = "" }, "app name is required"},
		{"app version missing", func(c *Config) { c.App.Version = "" }, "app version is required"},
		{"environment missing", func(c *Config) { c.Env = "" }, "environment must be one of local, dev, prod"},
		{"logger level missing", func(c *Config) { c.Logger.Level = "" }, "logger level must be one of debug, info, warn, error"},
		{"http host missing", func(c *Config) { c.HTTP.Host = "" }, "http server host is required"},
		{"http port missing", func(c *Config) { c.HTTP.Port = "" }, "http server port is required"},
		{"idle timeout zero", func(c *Config) { c.HTTP.IdleTimeout = 0 }, "http server idle timeout must be greater than 0"},
		{"read timeout negative", func(c *Config) { c.HTTP.ReadTimeout = -time.Second }, "http server read timeout must be greater than 0"},
		{"write timeout zero", func(c *Config) { c.HTTP.WriteTimeout = 0 }, "http server write timeout must be greater than 0"},
		{"tls cert path missing", func(c *Config) { c.TLS.CertPath = "" }, "tls cert path is required"},
		{"tls key path missing", func(c *Config) { c.TLS.KeyPath = "" }, "tls key path is required"},
		{"cors allowed origins empty", func(c *Config) { c.Cors.AllowedOrigins = nil }, "cors allowed origins is required"},
		{"cors allowed methods empty", func(c *Config) { c.Cors.AllowedMethods = []string{} }, "cors allowed methods is required"},
		{"cors allowed headers empty", func(c *Config) { c.Cors.AllowedHeaders = nil }, "cors allowed headers is required"},
		{"cors max age negative", func(c *Config) { c.Cors.MaxAge = -1 }, "cors max age must be non-negative"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c := validConfig()
			tc.mutate(&c)
			require.EqualError(t, c.Validate(), tc.errMsg)
		})
	}
}

// TestValidateProdOnlyRules covers the three rules that apply only when Env == "prod"
// (the rest of validate() is env-independent). Each rule is broken one at a time.
func TestValidateProdOnlyRules(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		mutate func(c *Config)
		msg    string
	}{
		{"auth client insecure", func(c *Config) { c.Clients.Auth.Secure = false }, "clients.auth_client.secure is off"},
		{"hub client insecure", func(c *Config) { c.Clients.Hub.Secure = false }, "clients.hub_client.secure is off"},
		{"cors debug on", func(c *Config) { c.Cors.Debug = true }, "cors.debug is on"},
		{"dev client ip outside local", func(c *Config) { c.DevClientIP = "192.0.2.10" }, "dev_client_ip must be"},
		{"no writes", func(c *Config) { c.Limits.WritesPerMinute = 0 }, "limits: requests per minute"},
		{"total under per address", func(c *Config) { c.Limits.SignalingTotal = 1 }, "signaling_total at least"},
		{"no signaling messages", func(c *Config) { c.Limits.SignalingMessageBurst = 0 }, "signaling messages must be allowed"},
		{"client cert without key", func(c *Config) { c.Clients.Cert = "gateway.pem" }, "clients.cert and clients.key go together"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c := validConfig() // env == "prod", everything else valid
			tc.mutate(&c)
			err := c.Validate()
			require.Error(t, err)
			require.ErrorContains(t, err, tc.msg)
		})
	}
}

// TestValidateNonProdPassesRelaxedRules: in a non-prod environment the prod-only rules do
// not apply — insecure clients and cors.debug are allowed.
func TestValidateNonProdPassesRelaxedRules(t *testing.T) {
	t.Parallel()

	c := validConfig()
	c.Env = "dev"
	c.Clients.Auth.Secure = false
	c.Clients.Hub.Secure = false
	c.Cors.Debug = true

	require.NoError(t, c.Validate())
}

// TestValidateValidProd passes for a fully valid prod configuration.
func TestValidateValidProd(t *testing.T) {
	t.Parallel()

	c := validConfig()
	require.NoError(t, c.Validate())
}
