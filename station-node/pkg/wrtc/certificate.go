package wrtc

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/pion/webrtc/v4"
)

// certificateLifetime is long on purpose: the owner signs the fingerprint into the station's
// StationCert, and a new certificate would need a new signature.
const certificateLifetime = 10 * 365 * 24 * time.Hour

// NewCertificate makes the station's persistent DTLS certificate and returns it as PEM, the
// certificate and its private key. The key is ECDSA P-256, which every browser takes in DTLS.
func NewCertificate() (string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", err
	}

	now := time.Now()

	cert, err := webrtc.NewCertificate(key, x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "pixel-cloud-station"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(certificateLifetime),
	})
	if err != nil {
		return "", fmt.Errorf("make the DTLS certificate: %w", err)
	}

	return cert.PEM()
}

// LoadCertificate reads a certificate NewCertificate made.
func LoadCertificate(pem string) (*webrtc.Certificate, error) {
	cert, err := webrtc.CertificateFromPEM(pem)
	if err != nil {
		return nil, fmt.Errorf("read the DTLS certificate: %w", err)
	}

	return cert, nil
}

// Fingerprint returns the certificate's fingerprint as the offer's a=fingerprint line carries
// it, "sha-256 AB:CD:...": pion writes the offer in upper case.
func Fingerprint(cert *webrtc.Certificate) (string, error) {
	prints, err := cert.GetFingerprints()
	if err != nil {
		return "", err
	}

	for _, p := range prints {
		if p.Algorithm == "sha-256" {
			return p.Algorithm + " " + strings.ToUpper(p.Value), nil
		}
	}

	return "", errors.New("the DTLS certificate has no sha-256 fingerprint")
}
