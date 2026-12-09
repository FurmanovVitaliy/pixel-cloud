package cli

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/wireguard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testImage = "registry.local/pixel-cloud/session@sha256:" +
		"abababababababababababababababababababababababababababababababab"
	testNetwork = "10.0.0.1/24"
)

// publicKey is a WireGuard public key in the canonical base64 form.
func publicKey(t *testing.T) string {
	t.Helper()

	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)

	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

// newOwnerDir makes a fresh owner's directory.
func newOwnerDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "owner")
	_, err := ownerdir.Init(dir, registry.InitParams{
		Endpoint:  "vps.example:51820",
		ServerKey: publicKey(t),
		Network:   testNetwork,
		HubPort:   44046,
		Image:     testImage,
	})
	require.NoError(t, err)

	return dir
}

// runCommand runs a CLI command and returns what it printed.
func runCommand(t *testing.T, fn func(io.Writer, []string) error, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	err := fn(&out, args)

	return out.String(), err
}

func TestOwnerInit(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join(t.TempDir(), "owner")

	out, err := runCommand(t, OwnerInit,
		"-dir", dir,
		"-endpoint", "vps.example:51820",
		"-server-key", publicKey(t),
		"-network", testNetwork,
		"-hub-port", "44046",
		"-image", testImage,
	)
	require.NoError(t, err)
	assert.Contains(t, out, "10.0.0.254", "the owner takes the last address of the network")
	assert.Contains(t, out, dir)

	names := []string{
		"owner.key", "owner.pub", "ca.key", "ca.pem", "registry.json",
		"auth.key", "auth.pem", "hub.key", "hub.pem", "gateway.key", "gateway.pem",
	}
	for _, name := range names {
		_, statErr := os.Stat(filepath.Join(dir, name))
		require.NoError(t, statErr, name)
	}

	// An owner directory issues the services' certificates again.
	out, err = runCommand(t, ServiceCerts, "-dir", dir)
	require.NoError(t, err)
	assert.Contains(t, out, "auth.key, auth.pem, gateway.key, gateway.pem, hub.key, hub.pem")

	// The directory is not re-initialized over itself.
	_, err = runCommand(t, OwnerInit,
		"-dir", dir,
		"-endpoint", "vps.example:51820",
		"-server-key", publicKey(t),
		"-network", testNetwork,
		"-hub-port", "44046",
		"-image", testImage,
	)
	require.ErrorContains(t, err, "already holds an owner key")

	// A bad flag is reported.
	_, err = runCommand(t, OwnerInit, "-nope")
	assert.Error(t, err)
}

func TestRevoke(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := newOwnerDir(t)
	_, err := ownerdir.Open(dir).Admit("alice-pc", publicKey(t), func(string, []byte) error { return nil })
	require.NoError(t, err)

	out, err := runCommand(t, Revoke, "-dir", dir, "-name", "alice-pc")
	require.NoError(t, err)
	assert.Contains(t, out, "revoked alice-pc")

	// A station that was never issued is not revoked.
	_, err = runCommand(t, Revoke, "-dir", dir, "-name", "bob-pc")
	assert.Error(t, err)
}

func TestSign(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := newOwnerDir(t)
	file := "notes.txt"
	require.NoError(t, os.WriteFile(file, []byte("hello"), 0o600))

	out, err := runCommand(t, Sign, "-dir", dir, file)
	require.NoError(t, err)
	assert.Contains(t, out, "signed "+file)
	assert.FileExists(t, file+".sig")

	// Without a file the command is a usage error.
	_, err = runCommand(t, Sign, "-dir", dir)
	assert.ErrorContains(t, err, "usage")
}

const serverConf = `[Interface]
Address = 10.0.0.1/24
ListenPort = 51820
PrivateKey = %s
`

// newServerConf writes a wg-quick server configuration.
func newServerConf(t *testing.T) string {
	t.Helper()
	conf := filepath.Join(t.TempDir(), "wg0.conf")
	require.NoError(t, os.WriteFile(conf, []byte(strings.Replace(serverConf, "%s", publicKey(t), 1)), 0o600))

	return conf
}

func newPeerFile(t *testing.T, p wireguard.Peer) string {
	t.Helper()

	data, err := json.Marshal(p)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), p.Name+".peer")
	require.NoError(t, os.WriteFile(path, data, 0o600))

	return path
}

func TestPeerAdd_WgConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := newOwnerDir(t)
	conf := newServerConf(t)
	key := publicKey(t)
	peerFile := newPeerFile(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: key})

	// Without the wg binary the change is in the configuration, not live: a warning, not an error.
	out, err := runCommand(t, PeerAdd, "-dir", dir, "-wg-config", conf, peerFile)
	require.NoError(t, err)
	assert.Contains(t, out, "warning:")
	assert.Contains(t, out, "added alice-pc at 10.0.0.3")

	text, err := os.ReadFile(conf)
	require.NoError(t, err)
	assert.Contains(t, string(text), "PublicKey = "+key)
	assert.Contains(t, string(text), "AllowedIPs = 10.0.0.3/32")

	// The same station twice is an error.
	_, err = runCommand(t, PeerAdd, "-dir", dir, "-wg-config", conf, peerFile)
	require.Error(t, err)

	// Without the peer file the command is a usage error.
	_, err = runCommand(t, PeerAdd, "-dir", dir, "-wg-config", conf)
	assert.ErrorContains(t, err, "usage")
}

func TestPeerRemove_WgConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := newOwnerDir(t)
	conf := newServerConf(t)
	key := publicKey(t)
	peerFile := newPeerFile(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: key})
	_, err := runCommand(t, PeerAdd, "-dir", dir, "-wg-config", conf, peerFile)
	require.NoError(t, err)

	out, err := runCommand(t, PeerRemove, "-dir", dir, "-name", "alice-pc", "-wg-config", conf)
	require.NoError(t, err)
	assert.Contains(t, out, "removed alice-pc")

	text, err := os.ReadFile(conf)
	require.NoError(t, err)
	assert.NotContains(t, string(text), key)

	// A station that is not a peer is an error.
	_, err = runCommand(t, PeerRemove, "-dir", dir, "-name", "alice-pc", "-wg-config", conf)
	require.Error(t, err)
}
