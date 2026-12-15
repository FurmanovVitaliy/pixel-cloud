package backends

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
)

func TestDial_InsecureConnectsLazily(t *testing.T) {
	t.Parallel()

	conns, err := Dial(config.Clients{
		Auth: config.Client{Address: "127.0.0.1:1"},
		Hub:  config.Client{Address: "127.0.0.1:2"},
	}, "")
	require.NoError(t, err)

	assert.Equal(t, "127.0.0.1:1", conns.Auth.Target())
	assert.Equal(t, "127.0.0.1:2", conns.Hub.Target())
	require.NoError(t, conns.Close())
}

// A secure service needs a readable certificate: Dial says which service has none.
func TestDial_SecureWithoutACertificate(t *testing.T) {
	t.Parallel()

	_, err := Dial(config.Clients{
		Auth: config.Client{Address: "127.0.0.1:1"},
		Hub:  config.Client{Address: "127.0.0.1:2", Secure: true},
	}, "/nonexistent/cert.pem")
	require.ErrorContains(t, err, "hub: TLS")

	_, err = Dial(config.Clients{Auth: config.Client{Address: "127.0.0.1:1", Secure: true}}, "/nonexistent/cert.pem")
	require.ErrorContains(t, err, "auth: TLS")
}
