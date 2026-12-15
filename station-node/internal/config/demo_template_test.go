package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The guest showcase's station config in the VPS kit, as setup-host.sh renders it, is one the
// station takes: a key it does not know, or a value Validate refuses, would stop the station on
// the VPS only after a publish.
func TestDemoStationTemplate_Loads(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "vps", "demo", "station.yaml"))
	require.NoError(t, err)

	rendered := strings.NewReplacer(
		"${REGISTRY_PORT}", "5000",
		"${DEMO_ICE_MIN_PORT}", "47000",
		"${DEMO_ICE_MAX_PORT}", "47019",
	).Replace(string(text))
	require.NotContains(t, rendered, "${", "a variable setup-host.sh does not render")

	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(rendered), 0o600))

	cfg, retired, err := Load(path)
	require.NoError(t, err)
	assert.Empty(t, retired)
	assert.Equal(t, "software", cfg.Session.Drivers.Media)
	assert.Equal(t, "127.0.0.1:44050", cfg.HubClient.Target, "the showcase's service, never the hub")
	assert.Equal(t, uint16(47019), cfg.Session.ICEPortMax, "the default is not what the template set")
	assert.Equal(t, 1, cfg.Session.MaxSessions)
}
