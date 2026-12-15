package vps

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/configedit"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/wireguard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const serverConf = `[Interface]
Address = 10.0.0.1/24
PrivateKey = %s

# someone else's peer
[Peer]
PublicKey = AAAA
AllowedIPs = 10.0.0.2/32
`

func publicKey(t *testing.T) string {
	t.Helper()

	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)

	return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
}

func remoteConf(t *testing.T) string {
	t.Helper()
	return strings.Replace(serverConf, "%s", publicKey(t), 1)
}

func vpsPeerFileOf(t *testing.T, p wireguard.Peer) []byte {
	t.Helper()

	data, err := json.Marshal(p)
	require.NoError(t, err)

	return data
}

// The VPS's configuration is read as data, changed on the owner's PC and written back whole;
// then the running interface takes the peer.
func TestRemotePeerAdd_WritesWhatItRead(t *testing.T) {
	t.Parallel()
	conf := remoteConf(t)
	key := publicKey(t)
	fake := &fakeSSH{Answers: map[string]string{readWireGuard: conf}}

	peer, err := RemotePeerAdd(context.Background(), fake, vpsPeerFileOf(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: key}))
	require.NoError(t, err)
	assert.Equal(t, "alice-pc", peer.Name)

	c, err := wireguard.ParseServerConfig(wireguard.DefaultConfig, conf)
	require.NoError(t, err)

	next := c.WithPeer("alice-pc", key, netip.MustParseAddr("10.0.0.3"))
	write := WriteConfigCommand(wireguard.DefaultConfig, configedit.SHA256Hex(conf), configedit.SHA256Hex(next))
	assert.Equal(t, []string{
		readWireGuard,
		write,
		"wg set wg0 peer " + key + " allowed-ips 10.0.0.3/32",
	}, fake.Commands)
	assert.Equal(t, next, string(fake.Stdin[write]))
}

func TestRemotePeerAdd_RefusesBadConfig(t *testing.T) {
	t.Parallel()

	fake := &fakeSSH{Answers: map[string]string{readWireGuard: "[Peer]\nPublicKey = AAAA\n"}}
	_, err := RemotePeerAdd(context.Background(), fake, vpsPeerFileOf(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: publicKey(t)}))
	require.Error(t, err)
	assert.Equal(t, []string{readWireGuard}, fake.Commands, "nothing is written")
}

func TestRemotePeerAdd_TooBig(t *testing.T) {
	t.Parallel()
	fake := &fakeSSH{Answers: map[string]string{readWireGuard: remoteConf(t) + strings.Repeat("#\n", wireguard.MaxConfigSize)}}
	_, err := RemotePeerAdd(context.Background(), fake, vpsPeerFileOf(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: publicKey(t)}))
	require.ErrorContains(t, err, "more than")
	assert.Equal(t, []string{readWireGuard}, fake.Commands)
}

// A peer file that would not pass locally does not reach the VPS either.
func TestRemotePeerAdd_ChecksThePeer(t *testing.T) {
	t.Parallel()
	fake := &fakeSSH{Answers: map[string]string{readWireGuard: remoteConf(t)}}
	_, err := RemotePeerAdd(context.Background(), fake, vpsPeerFileOf(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.2", WireGuard: publicKey(t)}))
	require.ErrorContains(t, err, "taken")
	assert.Equal(t, []string{readWireGuard}, fake.Commands)
}

func TestRemotePeerAdd_NotLive(t *testing.T) {
	t.Parallel()
	key := publicKey(t)
	set := "wg set wg0 peer " + key + " allowed-ips 10.0.0.3/32"
	fake := &fakeSSH{Answers: map[string]string{readWireGuard: remoteConf(t)}, Fail: map[string]error{set: errors.New("exit status 1")}}
	_, err := RemotePeerAdd(context.Background(), fake, vpsPeerFileOf(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: key}))
	assert.ErrorIs(t, err, ErrNotLive)
}

func TestRemotePeerRemove(t *testing.T) {
	t.Parallel()
	key := publicKey(t)
	c, err := wireguard.ParseServerConfig(wireguard.DefaultConfig, remoteConf(t))
	require.NoError(t, err)

	withAlice := c.WithPeer("alice-pc", key, netip.MustParseAddr("10.0.0.3"))
	fake := &fakeSSH{Answers: map[string]string{readWireGuard: withAlice}}

	require.NoError(t, RemotePeerRemove(context.Background(), fake, "alice-pc"))
	require.Len(t, fake.Commands, 3)
	assert.Equal(t, readWireGuard, fake.Commands[0])
	assert.Contains(t, fake.Commands[1], configedit.SHA256Hex(withAlice), "written only over what was read")
	assert.Equal(t, "wg set wg0 peer "+key+" remove", fake.Commands[2])
	assert.NotContains(t, string(fake.Stdin[fake.Commands[1]]), key)

	fake = &fakeSSH{Answers: map[string]string{readWireGuard: withAlice}}
	require.Error(t, RemotePeerRemove(context.Background(), fake, "bob-pc"))
	assert.Equal(t, []string{readWireGuard}, fake.Commands)
	assert.Error(t, RemotePeerRemove(context.Background(), fake, "bob pc; rm"), "a name is checked before anything runs")
}

func TestRemotePeerAdd_BoundsTheComplaint(t *testing.T) {
	t.Parallel()
	conf, key := remoteConf(t), publicKey(t)
	c, err := wireguard.ParseServerConfig(wireguard.DefaultConfig, conf)
	require.NoError(t, err)

	write := WriteConfigCommand(wireguard.DefaultConfig, configedit.SHA256Hex(conf), configedit.SHA256Hex(c.WithPeer("alice-pc", key, netip.MustParseAddr("10.0.0.3"))))
	fake := &fakeSSH{
		Answers: map[string]string{readWireGuard: conf},
		Fail:    map[string]error{write: errors.New("exit status 1")},
		Stderr:  map[string]string{write: strings.Repeat("e", 1<<20)},
	}
	_, err = RemotePeerAdd(context.Background(), fake, vpsPeerFileOf(t, wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: key}))
	require.Error(t, err)
	assert.Less(t, len(err.Error()), 8192)
}
