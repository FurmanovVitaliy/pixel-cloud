// Package trust is what the owner's PC and a station both know: the documents the owner signs
// and the checks of a file the owner signed.
package trust

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// StationName keeps a name usable as a label and a file name.
var StationName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Signed is a document and the owner's signature of its exact bytes.
type Signed struct {
	Body      string `json:"body"`
	Signature string `json:"signature"`
}

// StationCert is the owner's certificate of a station: it binds the station's name,
// its Ed25519 identity public key (base64, for the session handshake) and the fingerprint of its
// persistent DTLS certificate (as it appears in the WebRTC offer). The owner signs it with
// SignDocument; the player's browser opens it with the owner's key before trusting the station,
// so a compromised VPS or hub cannot pass off a different station or DTLS fingerprint.
type StationCert struct {
	Name        string `json:"name"`
	Identity    string `json:"identity"`
	Fingerprint string `json:"fingerprint"`
	// Trusted is the owner's word that the station may keep the player's Steam sign-in;
	// a station without it is signed in for one session and signed out at its end. Left out
	// when false, so a certificate from before keeps its exact body and reads as not trusted.
	Trusted bool `json:"trusted,omitempty"`
}

// dtlsFingerprint is a DTLS fingerprint as a pion offer carries it.
var dtlsFingerprint = regexp.MustCompile(`^sha-256 ([0-9A-F]{2}:){31}[0-9A-F]{2}$`)

// Check tells whether the certificate is one the owner may sign: a station name, an Ed25519 key
// and a fingerprint of the offer's form.
func (c StationCert) Check() error {
	if !StationName.MatchString(c.Name) {
		return errors.New("the station's name: lowercase letters, digits and dashes, up to 32")
	}

	if _, err := ParsePublicKey(c.Identity); err != nil || strings.TrimSpace(c.Identity) != c.Identity {
		return errors.New("the station's identity key is not an Ed25519 public key")
	}

	if !dtlsFingerprint.MatchString(c.Fingerprint) {
		return errors.New("the station's DTLS fingerprint is not of the offer's form, sha-256 AB:CD and so on")
	}

	return nil
}

// SignDocument wraps v with the owner's signature.
func SignDocument(key ed25519.PrivateKey, v any) ([]byte, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}

	return json.MarshalIndent(Signed{
		Body:      base64.StdEncoding.EncodeToString(body),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, body)),
	}, "", "  ")
}

// OpenDocument checks the owner's signature and decodes the document into v.
func OpenDocument(data []byte, owner ed25519.PublicKey, v any) error {
	var doc Signed
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("not a signed document: %w", err)
	}

	body, err := base64.StdEncoding.DecodeString(doc.Body)
	if err != nil {
		return fmt.Errorf("not a signed document: %w", err)
	}

	sig, err := base64.StdEncoding.DecodeString(doc.Signature)
	if err != nil || !ed25519.Verify(owner, body, sig) {
		return errors.New("the owner's signature does not match: the document is not from the owner or was changed")
	}

	return json.Unmarshal(body, v)
}

// ParsePublicKey decodes a base64 ed25519 public key.
func ParsePublicKey(text string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("bad owner public key")
	}

	return ed25519.PublicKey(raw), nil
}

// CheckWireGuardKey accepts a WireGuard public key only as wg prints it. The key goes into the
// VPS's wg-quick configuration as a line of its own.
func CheckWireGuardKey(text string) error {
	if _, err := decodeKey(text, 32); err != nil {
		return errors.New("not a WireGuard public key")
	}

	return nil
}

// decodeKey decodes a base64 key of size bytes written exactly in canonical form: the decoder
// skips line breaks, so a key that only decodes could carry them into a configuration.
func decodeKey(text string, size int) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(raw) != size || base64.StdEncoding.EncodeToString(raw) != text {
		return nil, errors.New("not a base64 key")
	}

	return raw, nil
}

// CheckPinned refuses an image not pinned by digest: the station takes exactly that image.
func CheckPinned(image string) error {
	if !pinnedImage.MatchString(image) {
		return errors.New("the image must be pinned by digest: [registry/]name@sha256:<64 hex>")
	}

	return nil
}

// pinnedImage is a registry host that starts with a letter or digit, an optional port, path
// segments and a digest: nothing that could leave the directory the registry names on the
// station (/etc/docker/certs.d/<registry>) or reach a configuration as a line.
var pinnedImage = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(:\d{1,5})?(/[a-z0-9][a-z0-9._-]*)*@sha256:[0-9a-f]{64}$`)

// FileMessage is what the owner signs for a file: its SHA-256 under a label.
func FileMessage(digest []byte) []byte {
	return []byte("pixel-cloud file v1 " + hex.EncodeToString(digest))
}

// FileDigest computes the SHA-256 digest of a file.
func FileDigest(path string) ([]byte, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: path is an internal parameter, not user input
	if err != nil {
		return nil, err
	}

	sum := sha256.Sum256(data)

	return sum[:], nil
}

// VerifyFile checks path against path.sig with the owner's key.
func VerifyFile(path string, owner ed25519.PublicKey) error {
	sigText, err := os.ReadFile(path + ".sig") //nolint:gosec // G304: path is an internal parameter, not user input
	if err != nil {
		return fmt.Errorf("the owner's signature %s.sig is missing: %w", filepath.Base(path), err)
	}

	data, err := os.ReadFile(path) //nolint:gosec // G304: path is an internal parameter, not user input
	if err != nil {
		return err
	}

	if err := VerifySignature(data, string(sigText), owner); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}

	return nil
}

// VerifySignature checks the owner's detached signature (base64, as `sign` writes a .sig) over
// data in memory — for a file fetched over the network and not written to disk, such as the
// session-image the station verifies before pulling the image.
func VerifySignature(data []byte, sigText string, owner ed25519.PublicKey) error {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigText))
	if err != nil {
		return errors.New("the owner's signature is damaged")
	}

	sum := sha256.Sum256(data)
	if !ed25519.Verify(owner, FileMessage(sum[:]), sig) {
		return errors.New("not signed by the owner")
	}

	return nil
}
