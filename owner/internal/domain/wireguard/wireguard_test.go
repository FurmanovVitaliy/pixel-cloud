package wireguard

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func genWGKey(t *testing.T) string {
	t.Helper()

	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)

	return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
}

func TestReadPeer(t *testing.T) {
	t.Parallel()

	k := genWGKey(t)
	raw, err := json.Marshal(Peer{Name: "alice-pc", Address: "10.0.0.2", WireGuard: k})
	require.NoError(t, err)

	p, addr, err := ReadPeer(raw)
	require.NoError(t, err)
	assert.Equal(t, "alice-pc", p.Name)
	assert.Equal(t, "10.0.0.2", addr.String())

	for _, bad := range [][]byte{
		[]byte("not json"),
		[]byte(`{"name":"BAD","address":"10.0.0.2","wireguard":"` + k + `"}`),
		[]byte(`{"name":"alice-pc","address":"10.0.0.2","wireguard":"short"}`),
		[]byte(`{"name":"alice-pc","address":"bad","wireguard":"` + k + `"}`),
	} {
		_, _, err := ReadPeer(bad)
		require.Error(t, err)
	}
}

func TestServerConfigAndPeers(t *testing.T) {
	t.Parallel()

	k1, k2 := genWGKey(t), genWGKey(t)
	conf := "[Interface]\nAddress = 10.0.0.1/24\nPrivateKey = priv\n\n# other\n[Peer]\nPublicKey = " + k1 + "\nAllowedIPs = 10.0.0.2/32\n"

	c, err := ParseServerConfig(DefaultConfig, conf)
	require.NoError(t, err)
	assert.Equal(t, "wg0", c.Iface())
	assert.Equal(t, []string{k1}, c.PublicKeys())

	_, err = ParseServerConfig(DefaultConfig, "[Interface]\n")
	require.Error(t, err)

	// AddPeer validations
	_, err = AddPeer(c, Peer{Name: "bob", WireGuard: k2}, netip.MustParseAddr("198.51.100.2"))
	require.Error(t, err)
	_, err = AddPeer(c, Peer{Name: "bob", WireGuard: k2}, netip.MustParseAddr("10.0.0.2"))
	require.Error(t, err)
	_, err = AddPeer(c, Peer{Name: "bob", WireGuard: k1}, netip.MustParseAddr("10.0.0.3"))
	require.Error(t, err)

	next, err := AddPeer(c, Peer{Name: "bob", WireGuard: k2}, netip.MustParseAddr("10.0.0.3"))
	require.NoError(t, err)

	c2, err := ParseServerConfig(DefaultConfig, next)
	require.NoError(t, err)
	assert.True(t, c2.HasPeer("bob"))

	_, err = AddPeer(c2, Peer{Name: "bob", WireGuard: genWGKey(t)}, netip.MustParseAddr("10.0.0.4"))
	require.Error(t, err)

	// RemovePeer validations and success
	_, _, err = RemovePeer(c2, "BAD NAME")
	require.Error(t, err)
	_, _, err = RemovePeer(c2, "missing")
	require.Error(t, err)

	removedText, pub, err := RemovePeer(c2, "bob")
	require.NoError(t, err)
	assert.Equal(t, k2, pub)
	assert.NotContains(t, removedText, k2)

	// RemovePeer before another section
	cTwo := &ServerConfig{Path: DefaultConfig, Text: conf + "\n# pixel-cloud station: bob\n[Peer]\nPublicKey = " + k2 + "\nAllowedIPs = 10.0.0.3/32\n\n[Peer]\nPublicKey = " + k1 + "\n"}
	removedTwo, pubTwo, err := RemovePeer(cTwo, "bob")
	require.NoError(t, err)
	assert.Equal(t, k2, pubTwo)
	assert.Contains(t, removedTwo, "[Peer]\nPublicKey = "+k1)

	// Corrupted public key in config
	cBad, err := ParseServerConfig(DefaultConfig, conf+"\n# pixel-cloud station: evil\n[Peer]\nPublicKey = bad\nAllowedIPs = 10.0.0.9/32\n")
	require.NoError(t, err)
	_, _, err = RemovePeer(cBad, "evil")
	require.Error(t, err)
}
