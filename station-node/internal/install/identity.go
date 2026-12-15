package install

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
)

// identityKeyPath holds the station's Ed25519 identity private key; it never leaves this PC. The
// owner signs the matching public key into a StationCert; the station signs each session's
// handshake with it, so the player's browser can tell a genuine, owner-approved station from one a
// compromised VPS or hub puts in its place.
const identityKeyPath = stationKeysDir + "/identity.key"

// newIdentityKey returns an Ed25519 private key and its public key, both base64.
func newIdentityKey() (private, public string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}

	return base64.StdEncoding.EncodeToString(priv), base64.StdEncoding.EncodeToString(pub), nil
}

// identityPublicKey derives the base64 public key of the station's stored identity private key.
func (h *Host) identityPublicKey() (string, error) {
	text, err := readSecretText(h.path(identityKeyPath))
	if err != nil {
		return "", fmt.Errorf("this PC has no station identity key: install first (%w)", err)
	}

	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return "", errors.New("the station identity key is damaged")
	}

	pub, ok := ed25519.PrivateKey(raw).Public().(ed25519.PublicKey)
	if !ok {
		return "", errors.New("the station identity key is damaged")
	}

	return base64.StdEncoding.EncodeToString(pub), nil
}

// dtlsFingerprint reads the fingerprint of the station's persistent DTLS certificate, the one
// its offers carry and the owner signs into the StationCert.
func (h *Host) dtlsFingerprint() (string, error) {
	text, err := os.ReadFile(h.path(dtlsCertPath))
	if err != nil {
		return "", fmt.Errorf("this PC has no DTLS certificate: install first (%w)", err)
	}

	cert, err := wrtc.LoadCertificate(string(text))
	if err != nil {
		return "", err
	}

	return wrtc.Fingerprint(cert)
}
