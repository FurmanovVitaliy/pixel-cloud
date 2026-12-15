package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// In production the hub refuses to run without TLS or with the repository's Redis password.
func TestProdIssues(t *testing.T) {
	t.Parallel()

	var c Config

	c.Redis.Password = "qwerty"

	assert.Equal(t, []string{
		"grpc.tls_enabled is off",
		"auth_client.secure is off",
		"tls.ca is not set: gateway_grpc serves any process that reaches it, and auth refuses the hub",
		"admin_grpc.port is not set: the owner's panel cannot reach the hub",
		"redis.password is a development value",
	}, []string(c.prodIssues()))

	c.GRPC.TLSEnabled, c.Auth.Secure = true, true
	c.TLS.CA = "/tls/services-ca.pem"
	c.AdminGRPC.Port, c.AdminGRPC.ClientCA = 44048, "/tls/ca.pem"
	c.Redis.Password = "test-redis-password"
	assert.Empty(t, c.prodIssues())

	// The relay's secret and the Steam key are checked only where they are used.
	c.ICE.TurnURLs, c.ICE.TurnSecret = []string{"turn:relay"}, "short"
	c.Mode, c.Steam.WebAPIKey = ModeSteam, "short"
	assert.Len(t, c.prodIssues(), 2)
}
