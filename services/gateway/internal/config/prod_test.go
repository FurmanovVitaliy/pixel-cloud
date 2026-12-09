package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// In production the gateway talks to auth and the hub only over TLS.
func TestProdIssues(t *testing.T) {
	t.Parallel()

	var c Config

	c.Cors.Debug = true

	assert.Equal(t, []string{
		"clients.auth_client.secure is off",
		"clients.hub_client.secure is off",
		"cors.debug is on",
	}, []string(c.prodIssues()))

	c.Clients.Auth.Secure, c.Clients.Hub.Secure, c.Cors.Debug = true, true, false
	assert.Empty(t, c.prodIssues())
}
