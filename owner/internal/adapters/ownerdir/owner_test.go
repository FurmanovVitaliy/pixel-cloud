package ownerdir

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/vps"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/pki"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/wireguard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testImage = "registry.local/pixel-cloud/session@sha256:" +
	"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func newDir(t *testing.T) *Dir {
	t.Helper()
	path := filepath.Join(t.TempDir(), "owner")
	_, err := Init(path, registry.InitParams{
		Endpoint: "vps.example:51820", ServerKey: base64.StdEncoding.EncodeToString(make([]byte, 32)),
		Network: "10.0.0.1/24", HubPort: 44046, Image: testImage,
	})
	require.NoError(t, err)

	return Open(path)
}

func publicKey(t *testing.T) string {
	t.Helper()

	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)

	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

// files collects what an operation delivers.
type files map[string][]byte

func (f files) deliver(name string, data []byte) error {
	f[name] = data
	return nil
}

// A station that spent an install code gets the next address and a peer file; accepting it
// again after a failure on the way keeps the address.
func TestAdmit(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	got := files{}
	key := publicKey(t)

	a, err := d.Admit("alice-pc", key, got.deliver)
	require.NoError(t, err)
	assert.Equal(t, "10.0.0.2", a.Address)
	assert.Equal(t, "10.0.0.1:44046", a.HubTarget)
	assert.Contains(t, a.HubCA, "BEGIN CERTIFICATE")
	assert.Contains(t, string(got["alice-pc.peer"]), key)

	again, err := d.Admit("alice-pc", key, got.deliver)
	require.NoError(t, err)
	assert.Equal(t, a, again)

	_, err = d.Admit("alice-pc", publicKey(t), got.deliver)
	require.ErrorContains(t, err, "already in the register")

	require.NoError(t, d.Revoke("alice-pc"))
	_, err = d.Admit("alice-pc", key, got.deliver)
	require.ErrorContains(t, err, "banned")
}

// A revoked station removed from the register leaves its address taken; only a revoked one goes.
func TestForget(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	got := files{}

	a, err := d.Admit("alice-pc", publicKey(t), got.deliver)
	require.NoError(t, err)
	require.ErrorContains(t, d.Forget("alice-pc"), "no revoked station")

	require.NoError(t, d.Revoke("alice-pc"))
	require.NoError(t, d.Forget("alice-pc"))

	reg, err := d.Registry()
	require.NoError(t, err)
	assert.Empty(t, reg.Stations)
	assert.Equal(t, []string{a.Address}, reg.Retired)

	b, err := d.Admit("bob-pc", publicKey(t), got.deliver)
	require.NoError(t, err)
	assert.NotEqual(t, a.Address, b.Address, "the address is not given again")
}

// A peer file the owner did not get leaves no station in the register.
func TestAdmit_UndeliveredIsNotRecorded(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	_, err := d.Admit("alice-pc", publicKey(t), func(string, []byte) error { return errors.New("disk full") })
	require.ErrorContains(t, err, "disk full")
	reg, err := d.Registry()
	require.NoError(t, err)
	assert.Empty(t, reg.Stations)
}

func TestAdmit_RefusesBadKeys(t *testing.T) {
	t.Parallel()
	d := newDir(t)

	good := publicKey(t)
	for label, tc := range map[string]struct{ name, wg string }{
		"name":                 {"Alice PC", good},
		"wireguard":            {"alice-pc", "short"},
		"wireguard line break": {"alice-pc", good[:20] + "\n" + good[20:]},
	} {
		_, err := d.Admit(tc.name, tc.wg, files{}.deliver)
		require.Error(t, err, label)
	}
}

// The last address of the tunnel is the owner's PC, which alone may SSH into the VPS: no
// station gets it.
func TestNextAddress_SkipsTheOwnersPC(t *testing.T) {
	t.Parallel()

	reg := registry.Registry{Network: "10.0.0.1/29"} // .1 the VPS, .2–.5 stations, .6 the owner, .7 broadcast
	owner, err := reg.OwnerAddress()
	require.NoError(t, err)
	assert.Equal(t, "10.0.0.6", owner.String())

	for range 4 {
		addr, addrErr := reg.NextAddress()
		require.NoError(t, addrErr)
		assert.NotEqual(t, owner, addr)
		reg.Stations = append(reg.Stations, registry.Station{Address: addr.String()})
	}

	_, err = reg.NextAddress()
	assert.Error(t, err, "the network is full")
}

const serverConf = `[Interface]
Address = 10.0.0.1/24
ListenPort = 51820
PrivateKey = %s

# someone else's peer
[Peer]
PublicKey = AAAA
AllowedIPs = 10.0.0.2/32
`

func newServerConf(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "wg0.conf")
	require.NoError(t, os.WriteFile(p, []byte(strings.Replace(serverConf, "%s", publicKey(t), 1)), 0o600))

	return p
}

func TestServerConfig_PeersAddAndGo(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(newServerConf(t))
	require.NoError(t, err)
	c, err := wireguard.ParseServerConfig(wireguard.DefaultConfig, string(raw))
	require.NoError(t, err)
	assert.Equal(t, "wg0", c.Iface())
	assert.Equal(t, []string{"AAAA"}, c.PublicKeys())

	addr := netip.MustParseAddr("10.0.0.3")
	public := publicKey(t)

	c.Text = c.WithPeer("alice-pc", public, addr)
	assert.True(t, c.HasPeer("alice-pc"))
	assert.False(t, c.HasPeer("alice"))

	text, removed, found := c.WithoutPeer("alice-pc")
	require.True(t, found)
	assert.Equal(t, public, removed)
	assert.Contains(t, text, "# someone else's peer\n[Peer]\nPublicKey = AAAA")
	assert.NotContains(t, text, public)
}

// The VPS takes a station's public key on its address, and lets it go again.
func TestPeerAddAndRemove(t *testing.T) {
	t.Parallel()
	conf := newServerConf(t)

	var ran []string

	run := func(name string, args ...string) error {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return nil
	}
	public := publicKey(t)
	peer := func(p wireguard.Peer) []byte {
		data, err := json.Marshal(p)
		require.NoError(t, err)

		return data
	}

	_, err := vps.PeerAdd(conf, peer(wireguard.Peer{Name: "alice-pc", Address: "10.0.0.2", WireGuard: public}), run)
	require.ErrorContains(t, err, "taken")
	_, err = vps.PeerAdd(conf, peer(wireguard.Peer{Name: "alice-pc", Address: "192.0.2.5", WireGuard: public}), run)
	require.ErrorContains(t, err, "not a station address")
	// A key carrying lines of its own never reaches the configuration.
	before, err := os.ReadFile(conf)
	require.NoError(t, err)

	for _, key := range []string{public + "\nPostUp = touch /tmp/owned", public[:20] + "\n" + public[20:]} {
		_, err = vps.PeerAdd(conf, peer(wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: key}), run)
		require.ErrorContains(t, err, "key", "%q", key)
	}

	after, err := os.ReadFile(conf)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
	assert.Empty(t, ran)

	added, err := vps.PeerAdd(conf, peer(wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: public}), run)
	require.NoError(t, err)
	assert.Equal(t, "alice-pc", added.Name)

	text, err := os.ReadFile(conf)
	require.NoError(t, err)
	assert.Contains(t, string(text), "PublicKey = "+public+"\nAllowedIPs = 10.0.0.3/32")
	_, err = vps.PeerAdd(conf, peer(wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: public}), run)
	require.Error(t, err, "twice")

	require.NoError(t, vps.PeerRemove(conf, "alice-pc", run))
	text, err = os.ReadFile(conf)
	require.NoError(t, err)
	assert.NotContains(t, string(text), public)
	assert.Equal(t, []string{
		"wg set wg0 peer " + public + " allowed-ips 10.0.0.3/32",
		"wg set wg0 peer " + public + " remove",
	}, ran)

	// The configuration keeps a change the running interface did not take.
	_, err = vps.PeerAdd(conf, peer(wireguard.Peer{Name: "alice-pc", Address: "10.0.0.3", WireGuard: public}), func(string, ...string) error {
		return errors.New("no wg0")
	})
	require.ErrorIs(t, err, vps.ErrNotLive)
	text, err = os.ReadFile(conf)
	require.NoError(t, err)
	assert.Contains(t, string(text), public)
}

// The owner signs what the station enrolled with, and the signature opens with the owner's
// public key.
func TestCertifyStation(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	name, identity, fp := "alice-pc", publicKey(t), "sha-256 "+strings.Repeat("AB:", 31)+"CD"

	data, err := d.CertifyStation(name, identity, fp, false)
	require.NoError(t, err)

	pubText, err := os.ReadFile(filepath.Join(d.path, ownerPubFile))
	require.NoError(t, err)
	pub, err := trust.ParsePublicKey(string(pubText))
	require.NoError(t, err)

	var got trust.StationCert
	require.NoError(t, trust.OpenDocument(data, pub, &got))
	assert.Equal(t, trust.StationCert{Name: name, Identity: identity, Fingerprint: fp}, got)

	trusted, err := d.StationTrusted(data, name, identity, fp)
	require.NoError(t, err)
	assert.False(t, trusted)

	data, err = d.CertifyStation(name, identity, fp, true)
	require.NoError(t, err)
	trusted, err = d.StationTrusted(data, name, identity, fp)
	require.NoError(t, err)
	assert.True(t, trusted)

	// The hub's word is checked: another station's certificate, or another owner's, is not taken.
	_, err = d.StationTrusted(data, "bob-pc", identity, fp)
	require.Error(t, err)
	_, err = newDir(t).StationTrusted(data, name, identity, fp)
	require.Error(t, err)

	_, err = d.CertifyStation(name, identity, "", true)
	require.Error(t, err)
}

// Each service's certificate is from the owner's CA, names the service by its URI SAN, and serves
// as both a server's and a client's; the hub's names its address in the tunnel too.
func TestServiceCerts(t *testing.T) {
	t.Parallel()

	caKey, caCert, err := pki.NewCA()
	require.NoError(t, err)

	files, err := pki.ServiceCerts(caKey, caCert, netip.MustParseAddr("10.0.0.1"))
	require.NoError(t, err)

	block, _ := pem.Decode(caCert)
	ca, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)

	roots := x509.NewCertPool()
	roots.AddCert(ca)
	assertP384(t, ca)

	for _, service := range []string{"auth", "hub", "gateway"} {
		certBlock, _ := pem.Decode(files[service+".pem"])
		cert, parseErr := x509.ParseCertificate(certBlock.Bytes)
		require.NoError(t, parseErr)

		assertP384(t, cert)
		require.Len(t, cert.URIs, 1, service)
		assert.Equal(t, "spiffe://pixelcloud/"+service, cert.URIs[0].String())
		assert.ElementsMatch(t, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}, cert.ExtKeyUsage, service)

		for _, usage := range []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth} {
			_, verifyErr := cert.Verify(x509.VerifyOptions{Roots: roots, DNSName: "127.0.0.1", KeyUsages: []x509.ExtKeyUsage{usage}})
			require.NoError(t, verifyErr, service)
		}

		_, keyErr := tls.X509KeyPair(files[service+".pem"], files[service+".key"])
		require.NoError(t, keyErr, service)
	}

	block, _ = pem.Decode(files["hub.pem"])
	hub, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	assert.NoError(t, hub.VerifyHostname("10.0.0.1"), "the stations reach the hub in the tunnel")
}

func TestServiceCerts_DamagedCA(t *testing.T) {
	t.Parallel()

	_, _, err := pki.NewServiceCert([]byte("not a pem"), []byte("not a pem"), "hub", nil)
	require.Error(t, err)
}
