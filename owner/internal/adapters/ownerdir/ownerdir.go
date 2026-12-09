// Package ownerdir stores and manages the owner's local directory: keys, CA, registry, and settings.
//
// Boundaries: local filesystem persistence with 0700/0600 permissions; domain rules live in domain/{pki,registry}.
// Invariants: writes to secrets and registry are atomic via temp file + rename; Dir operations are mutex-serialized.
// Errors: returns ErrNoVPS when settings have no VPS destination, or filesystem/validation errors.
// Concurrency: safe for concurrent use on one Dir instance.
package ownerdir

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ssh"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/systemd"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/pki"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/wireguard"
)

const (
	ownerKeyFile       = "owner.key"
	ownerPubFile       = "owner.pub"
	registryFile       = "registry.json"
	caKeyFile          = "ca.key"
	caCertFile         = "ca.pem"
	panelCertFile      = "panel.pem"
	panelKeyFile       = "panel.key"
	settingsFile       = "settings.json"
	resticPasswordFile = "restic.password"
	backupKeyFile      = "backup_ed25519"
)

var (
	panelValidity    = 2 * 365 * 24 * time.Hour
	panelRenewBefore = 30 * 24 * time.Hour
)

// StationBinary is where the station's installer puts its binary.
const StationBinary = "/opt/pixel-cloud-station/pixel-cloud-station"

// Deliver hands a file an operation made to the owner: a peer file or a release.
type Deliver func(name string, data []byte) error

// ErrNoVPS tells the settings name no VPS yet: what goes to the VPS is done by hand.
var ErrNoVPS = errors.New("no VPS in the settings: set it in the panel's settings")

// Admission is what an accepted station is told: where it is in the tunnel and how to reach the hub.
type Admission struct {
	Address, Endpoint, ServerKey, HubTarget, HubCA, Image string
	StationCert                                           []byte
}

// DefaultDir returns the default owner's directory path.
func DefaultDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "pixel-cloud-owner"
	}

	return filepath.Join(dir, "pixel-cloud-owner")
}

// Dir is an owner's directory. Its changes go one at a time.
type Dir struct {
	path string
	run  systemd.RunFunc
	mu   sync.Mutex
}

// Open opens an owner's directory at path using the default command runner.
func Open(path string) *Dir { return &Dir{path: path, run: systemd.ExecRun} }

// Path returns the directory's path.
func (d *Dir) Path() string { return d.path }

func (d *Dir) file(name string) string { return filepath.Join(d.path, name) }

// Init creates the owner's directory: signing key, CA, service certificates, and registry.
func Init(path string, p registry.InitParams) (registry.InitResult, error) {
	prefix, err := registry.CheckInit(p)
	if err != nil {
		return registry.InitResult{}, err
	}

	if _, statErr := os.Stat(filepath.Join(path, ownerKeyFile)); statErr == nil {
		return registry.InitResult{}, fmt.Errorf("%s already holds an owner key", path)
	}

	if mkErr := os.MkdirAll(path, 0o700); mkErr != nil {
		return registry.InitResult{}, mkErr
	}

	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { //coverage:ignore // crypto/rand failure
		return registry.InitResult{}, err
	}

	caKey, caCert, err := pki.NewCA()
	if err != nil { //coverage:ignore // P-384 CA generation failure
		return registry.InitResult{}, err
	}

	certs, err := pki.ServiceCerts(caKey, caCert, prefix.Addr())
	if err != nil { //coverage:ignore // P-384 service cert generation failure
		return registry.InitResult{}, err
	}

	reg := registry.Registry{Endpoint: p.Endpoint, ServerKey: p.ServerKey, Network: prefix.String(), HubPort: p.HubPort, Image: p.Image}

	ownerAddr, err := reg.OwnerAddress()
	if err != nil {
		return registry.InitResult{}, err
	}

	publicText := base64.StdEncoding.EncodeToString(public)

	files := []struct {
		name string
		data []byte
	}{
		{ownerKeyFile, []byte(base64.StdEncoding.EncodeToString(private.Seed()) + "\n")},
		{ownerPubFile, []byte(publicText + "\n")},
		{caKeyFile, caKey},
		{caCertFile, caCert},
	}
	for name, data := range certs {
		files = append(files, struct {
			name string
			data []byte
		}{name, data})
	}

	for _, f := range files {
		if err := os.WriteFile(filepath.Join(path, f.name), f.data, 0o600); err != nil { //coverage:ignore // write inside newly created 0700 dir
			return registry.InitResult{}, err
		}
	}

	if err := saveRegistry(path, reg); err != nil { //coverage:ignore // write inside newly created 0700 dir
		return registry.InitResult{}, err
	}

	return registry.InitResult{OwnerAddress: ownerAddr, OwnerPublicKey: publicText}, nil
}

// Registry reads the register.
func (d *Dir) Registry() (registry.Registry, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	return loadRegistry(d.path)
}

// Revoke marks a station revoked in the register.
func (d *Dir) Revoke(name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	reg, err := loadRegistry(d.path)
	if err != nil {
		return err
	}

	if err := reg.Revoke(name); err != nil {
		return err
	}

	return saveRegistry(d.path, reg)
}

// Forget removes a revoked station from the register and retires its address.
func (d *Dir) Forget(name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	reg, err := loadRegistry(d.path)
	if err != nil {
		return err
	}

	if err := reg.Forget(name); err != nil {
		return err
	}

	return saveRegistry(d.path, reg)
}

// SetImage sets the session image pinned by digest in the register.
func (d *Dir) SetImage(image string) error {
	if err := trust.CheckPinned(image); err != nil {
		return fmt.Errorf("the image: %w", err)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	reg, err := loadRegistry(d.path)
	if err != nil {
		return err
	}

	reg.Image = image

	return saveRegistry(d.path, reg)
}

// Sign signs a file with the owner's key into path.sig.
func (d *Dir) Sign(path string) error {
	owner, err := readOwnerKey(d.path)
	if err != nil {
		return err
	}

	digest, err := trust.FileDigest(path)
	if err != nil {
		return err
	}

	sig := pki.SignDigest(owner, digest)

	return os.WriteFile(path+".sig", []byte(sig+"\n"), 0o644) //nolint:gosec // file must stay readable by station owners
}

// ServiceCerts re-issues every service's certificate from the owner's CA.
func (d *Dir) ServiceCerts() ([]string, error) {
	caKey, err := os.ReadFile(d.file(caKeyFile))
	if err != nil {
		return nil, err
	}

	caCert, err := os.ReadFile(d.file(caCertFile))
	if err != nil {
		return nil, err
	}

	reg, err := loadRegistry(d.path)
	if err != nil {
		return nil, err
	}

	prefix, err := netip.ParsePrefix(reg.Network)
	if err != nil {
		return nil, fmt.Errorf("the registry's network: %w", err)
	}

	certs, err := pki.ServiceCerts(caKey, caCert, prefix.Addr())
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(certs))

	for name, data := range certs {
		if err := os.WriteFile(d.file(name), data, 0o600); err != nil {
			return nil, err
		}

		names = append(names, name)
	}

	slices.Sort(names)

	return names, nil
}

// PanelCert returns the panel's client certificate, key, and CA, renewing if near expiry.
func (d *Dir) PanelCert() (certPEM, keyPEM, caPEM []byte, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	caPEM, err = os.ReadFile(d.file(caCertFile))
	if err != nil {
		return nil, nil, nil, err
	}

	certPEM, certErr := os.ReadFile(d.file(panelCertFile))

	keyPEM, keyErr := os.ReadFile(d.file(panelKeyFile))
	if certErr == nil && keyErr == nil && !pki.Expiring(certPEM, panelRenewBefore) {
		return certPEM, keyPEM, caPEM, nil
	}

	caKeyPEM, err := os.ReadFile(d.file(caKeyFile))
	if err != nil {
		return nil, nil, nil, err
	}

	keyPEM, certPEM, err = pki.NewPanelCert(caKeyPEM, caPEM, panelValidity)
	if err != nil {
		return nil, nil, nil, err
	}

	if err := writePrivate(d.file(panelKeyFile), keyPEM); err != nil {
		return nil, nil, nil, err
	}

	if err := writePrivate(d.file(panelCertFile), certPEM); err != nil { //coverage:ignore // writePrivate just succeeded for panelKeyFile
		return nil, nil, nil, err
	}

	return certPEM, keyPEM, caPEM, nil
}

// Settings reads settings.json, returning DefaultSettings if absent.
func (d *Dir) Settings() (registry.Settings, error) {
	s := registry.DefaultSettings()

	data, err := os.ReadFile(d.file(settingsFile))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}

	if err != nil {
		return s, err
	}

	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("%s: %w", settingsFile, err)
	}

	return s, nil
}

// SaveSettings validates and writes settings.json.
func (d *Dir) SaveSettings(s registry.Settings) error {
	if err := s.Check(); err != nil {
		return err
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil { //coverage:ignore // marshaling plain Settings struct cannot fail
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	return writePrivate(d.file(settingsFile), data)
}

// ResticPasswordFile returns the path to the restic password file.
func (d *Dir) ResticPasswordFile() string { return d.file(resticPasswordFile) }

// HasResticPassword reports whether the restic password file exists and is non-empty.
func (d *Dir) HasResticPassword() bool {
	info, err := os.Stat(d.ResticPasswordFile())
	return err == nil && info.Size() > 0
}

// SetResticPassword writes the restic password file.
func (d *Dir) SetResticPassword(pw string) error {
	if pw == "" {
		return errors.New("the restic password is empty")
	}

	return writePrivate(d.ResticPasswordFile(), []byte(pw))
}

// VPS returns an SSH client for the VPS configured in settings.
func (d *Dir) VPS() (*ssh.SSH, error) {
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}

	if s.VPS == "" {
		return nil, ErrNoVPS
	}

	if !registry.ValidSSHDestination(s.VPS) {
		return nil, errors.New("the VPS in the settings is not user@address")
	}

	return ssh.New(s.VPS), nil
}

// Admit records an enrolled station in the register, delivers its peer file, and returns Admission.
func (d *Dir) Admit(name, wireGuard string, deliver Deliver) (Admission, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	reg, err := loadRegistry(d.path)
	if err != nil {
		return Admission{}, err
	}

	addr, added, err := reg.AdmitStation(name, wireGuard, time.Now())
	if err != nil {
		return Admission{}, err
	}

	peer, err := json.MarshalIndent(wireguard.Peer{Name: name, Address: addr.String(), WireGuard: wireGuard}, "", "  ")
	if err != nil { //coverage:ignore // marshaling plain Peer struct cannot fail
		return Admission{}, err
	}

	if deliverErr := deliver(name+".peer", peer); deliverErr != nil {
		return Admission{}, deliverErr
	}

	if added {
		if saveErr := saveRegistry(d.path, reg); saveErr != nil { //coverage:ignore // write in dir where registry was just loaded
			return Admission{}, saveErr
		}
	}

	caPEM, err := os.ReadFile(d.file(caCertFile))
	if err != nil {
		return Admission{}, err
	}

	prefix, _ := netip.ParsePrefix(reg.Network)

	return Admission{
		Address: addr.String(), Endpoint: reg.Endpoint, ServerKey: reg.ServerKey,
		HubTarget: netip.AddrPortFrom(prefix.Addr(), uint16(reg.HubPort)).String(), //nolint:gosec // G115: a port fits uint16
		HubCA:     string(caPEM), Image: reg.Image,
	}, nil
}

// CertifyStation signs a StationCert with the owner's key.
func (d *Dir) CertifyStation(name, identity, fingerprint string, trusted bool) ([]byte, error) {
	key, err := readOwnerKey(d.path)
	if err != nil {
		return nil, err
	}

	return pki.CertifyStation(key, name, identity, fingerprint, trusted)
}

// StationTrusted verifies signedCert against the owner's public key and station identity.
func (d *Dir) StationTrusted(signedCert []byte, name, identity, fingerprint string) (bool, error) {
	key, err := readOwnerKey(d.path)
	if err != nil {
		return false, err
	}

	public, _ := key.Public().(ed25519.PublicKey)

	return pki.StationTrusted(public, signedCert, name, identity, fingerprint)
}

// InstallService installs and starts the panel's systemd user service.
func (d *Dir) InstallService(exe string) error {
	return systemd.InstallService(exe, d.path, d.run)
}

// InstallTimer installs and starts the daily backup systemd user timer.
func (d *Dir) InstallTimer(exe string) error {
	return systemd.InstallTimer(exe, d.path, d.run)
}

// TimerActive reports whether the daily backup timer is running.
func (d *Dir) TimerActive() bool {
	return systemd.TimerActive(d.run)
}

func loadRegistry(dir string) (registry.Registry, error) {
	var reg registry.Registry

	data, err := os.ReadFile(filepath.Join(dir, registryFile)) //nolint:gosec // owner/peer config path, not external input
	if err != nil {
		return reg, fmt.Errorf("the owner's register: %w (run owner-init first)", err)
	}

	err = json.Unmarshal(data, &reg)

	return reg, err
}

func saveRegistry(dir string, reg registry.Registry) error {
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil { //coverage:ignore // marshaling plain Registry struct cannot fail
		return err
	}

	tmp := filepath.Join(dir, registryFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, filepath.Join(dir, registryFile))
}

func writePrivate(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil { //nolint:gosec // path derived from the owner registry, not external input
		return err
	}

	return os.Rename(tmp, path)
}

func readOwnerKey(dir string) (ed25519.PrivateKey, error) {
	seed, err := readSecret(filepath.Join(dir, ownerKeyFile))
	if err != nil {
		return nil, err
	}

	if len(seed) != ed25519.SeedSize {
		return nil, errors.New("the owner key is damaged")
	}

	return ed25519.NewKeyFromSeed(seed), nil
}

func readSecret(path string) ([]byte, error) {
	data, err := os.ReadFile(path) //nolint:gosec // owner/peer config path, not external input
	if err != nil {
		return nil, err
	}

	return base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
}
