package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// In production a station checks the hub's certificate and keeps the debug API off.
func TestProdIssues(t *testing.T) {
	t.Parallel()

	var c Config

	c.DebugAPI.Enabled = true

	assert.Equal(t, []string{"hub_client.secure is off", "debug_api is enabled"}, []string(c.prodIssues()))

	c.HubClient.Secure, c.DebugAPI.Enabled = true, false
	assert.Empty(t, c.prodIssues())
}

// A station with game slots keeps the games off the network in production.
func TestProdIssues_GameNetwork(t *testing.T) {
	t.Parallel()

	var c Config

	c.HubClient.Secure = true
	c.Session.MaxSessions = 1
	c.Session.NetworkMode = "host"
	c.Session.Steam.Network = "pixel-cloud-session"
	c.Session.Steam.Seccomp = "/etc/pixel-cloud-station/seccomp/steam.json"

	assert.Equal(t, []string{
		"session.network_mode lets the game reach the network",
		"session.game_user is empty: the game runs as the station's user, who may use docker",
	}, []string(c.prodIssues()))

	c.Session.NetworkMode, c.Session.GameUser = "none", "pixelcloud-game"
	assert.Empty(t, c.prodIssues())
}

// A station with game slots runs the steam mode's sessions only on the network the installer
// closed to the local network.
func TestProdIssues_SteamNetwork(t *testing.T) {
	t.Parallel()

	var c Config

	c.HubClient.Secure = true
	c.Session.MaxSessions = 1
	c.Session.NetworkMode, c.Session.GameUser = "none", "pixelcloud-game"
	c.Session.Steam.Network = "bridge"
	c.Session.Steam.Seccomp = "/etc/pixel-cloud-station/seccomp/steam.json"

	assert.Equal(t, []string{
		"session.steam.network: only pixel-cloud-session keeps the game off the station's local network",
	}, []string(c.prodIssues()))

	c.Session.Steam.Network = "pixel-cloud-session"
	c.Session.Steam.Seccomp = "/etc/pixel-cloud-station/seccomp/steam.json"
	assert.Empty(t, c.prodIssues())
}

// A station with game slots runs the steam mode's sessions under the installer's seccomp profile,
// not without one.
func TestProdIssues_SteamSeccomp(t *testing.T) {
	t.Parallel()

	var c Config

	c.HubClient.Secure = true
	c.Session.MaxSessions = 1
	c.Session.NetworkMode, c.Session.GameUser = "none", "pixelcloud-game"
	c.Session.Steam.Network = "pixel-cloud-session"

	assert.Equal(t, []string{
		"session.steam.seccomp is empty: the steam mode's sessions run without a seccomp profile",
	}, []string(c.prodIssues()))

	c.Session.Steam.Seccomp = "/etc/pixel-cloud-station/seccomp/steam.json"
	assert.Empty(t, c.prodIssues())
}
