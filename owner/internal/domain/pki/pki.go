// Package pki creates and verifies owner keys, CA certificates, service/panel mTLS certificates,
// and signed station/file documents.
//
// Boundaries: pure cryptographic generation, signing, and verification; disk persistence lives in adapters/ownerdir.
// Invariants: ECDSA P-384 for TLS CA/leaf certificates with SPIFFE URI SANs on services; Ed25519 for owner signatures.
// Errors: returns descriptive errors on damaged PEM/keys or invalid station certificates.
// Concurrency: stateless and safe for concurrent use.
package pki

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"net/url"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
)

const hubService = "hub"

var services = [...]string{"auth", hubService, "gateway"}

// NewCA generates a 10-year ECDSA P-384 owner CA key and certificate in PEM format.
func NewCA() (keyPEM, certPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil { //coverage:ignore // crypto/rand failure
		return nil, nil, err
	}

	template := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "PixelCloud owner CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil { //coverage:ignore // self-signed P-384 CreateCertificate with valid template cannot fail
		return nil, nil, err
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil { //coverage:ignore // P-384 EC key marshaling cannot fail
		return nil, nil, err
	}

	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// ServiceCerts generates key and certificate PEM files for all VPS mTLS services.
func ServiceCerts(caKeyPEM, caCertPEM []byte, hub netip.Addr) (map[string][]byte, error) {
	files := map[string][]byte{}

	for _, service := range services {
		ips := []net.IP{net.IPv4(127, 0, 0, 1)}
		if service == hubService {
			ips = append([]net.IP{net.IP(hub.AsSlice())}, ips...)
		}

		key, cert, err := NewServiceCert(caKeyPEM, caCertPEM, service, ips)
		if err != nil {
			return nil, err
		}

		files[service+".key"], files[service+".pem"] = key, cert
	}

	return files, nil
}

// NewServiceCert issues a 2-year mTLS server+client certificate with a spiffe://pixelcloud/<service> URI SAN.
func NewServiceCert(caKeyPEM, caCertPEM []byte, service string, ips []net.IP) (keyPEM, certPEM []byte, err error) {
	caKey, caCert, err := parseCA(caKeyPEM, caCertPEM)
	if err != nil {
		return nil, nil, err
	}

	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil { //coverage:ignore // crypto/rand failure
		return nil, nil, err
	}

	template := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: "PixelCloud " + service},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(2, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IPAddresses:  ips,
		DNSNames:     []string{"localhost"},
		URIs:         []*url.URL{{Scheme: "spiffe", Host: "pixelcloud", Path: "/" + service}},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, caCert, &key.PublicKey, caKey)
	if err != nil { //coverage:ignore // P-384 CreateCertificate with valid CA and template cannot fail
		return nil, nil, err
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil { //coverage:ignore // P-384 EC key marshaling cannot fail
		return nil, nil, err
	}

	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// NewPanelCert issues a client-auth certificate for pixel-cloud-owner's panel.
func NewPanelCert(caKeyPEM, caCertPEM []byte, validity time.Duration) (keyPEM, certPEM []byte, err error) {
	caKey, caCert, err := parseCA(caKeyPEM, caCertPEM)
	if err != nil {
		return nil, nil, err
	}

	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil { //coverage:ignore // crypto/rand failure
		return nil, nil, err
	}

	template := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: "pixel-cloud-owner panel"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(validity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, caCert, &key.PublicKey, caKey)
	if err != nil { //coverage:ignore // P-384 CreateCertificate with valid CA and template cannot fail
		return nil, nil, err
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil { //coverage:ignore // P-384 EC key marshaling cannot fail
		return nil, nil, err
	}

	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// Expiring reports whether certPEM is invalid or has less than renewBefore remaining.
func Expiring(certPEM []byte, renewBefore time.Duration) bool {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return true
	}

	cert, err := x509.ParseCertificate(block.Bytes)

	return err != nil || time.Until(cert.NotAfter) < renewBefore
}

// CertifyStation signs a trust.StationCert for the named station with the owner's Ed25519 key.
func CertifyStation(owner ed25519.PrivateKey, name, identity, fingerprint string, trusted bool) ([]byte, error) {
	cert := trust.StationCert{Name: name, Identity: identity, Fingerprint: fingerprint, Trusted: trusted}
	if err := cert.Check(); err != nil {
		return nil, fmt.Errorf("%w; a station from an older installer has to be installed again", err)
	}

	return trust.SignDocument(owner, cert)
}

// StationTrusted verifies signedCert against public and checks that it matches the station's identity.
func StationTrusted(public ed25519.PublicKey, signedCert []byte, name, identity, fingerprint string) (bool, error) {
	var cert trust.StationCert
	if err := trust.OpenDocument(signedCert, public, &cert); err != nil {
		return false, err
	}

	if cert.Name != name || cert.Identity != identity || cert.Fingerprint != fingerprint {
		return false, errors.New("the hub's certificate is of another station")
	}

	return cert.Trusted, nil
}

// SignDigest signs a SHA-256 file digest with the owner's Ed25519 private key and returns base64.
func SignDigest(owner ed25519.PrivateKey, digest []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(owner, trust.FileMessage(digest)))
}

func parseCA(caKeyPEM, caCertPEM []byte) (*ecdsa.PrivateKey, *x509.Certificate, error) {
	caKeyBlock, _ := pem.Decode(caKeyPEM)

	caCertBlock, _ := pem.Decode(caCertPEM)
	if caKeyBlock == nil || caCertBlock == nil {
		return nil, nil, errors.New("the owner's CA is damaged")
	}

	caKey, err := x509.ParseECPrivateKey(caKeyBlock.Bytes)
	if err != nil {
		return nil, nil, err
	}

	caCert, err := x509.ParseCertificate(caCertBlock.Bytes)
	if err != nil {
		return nil, nil, err
	}

	return caKey, caCert, nil
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	return n
}
