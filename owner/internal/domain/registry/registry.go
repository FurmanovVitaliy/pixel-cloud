// Package registry manages the owner's station register, tunnel address allocation, and settings validation.
//
// Boundaries: pure domain rules for stations, tunnel IP allocation, and settings; disk I/O lives in adapters/ownerdir.
// Invariants: retired and revoked station addresses are never reused; the last usable host address is reserved for the owner.
// Errors: returns descriptive validation or state errors on duplicate names, banned keys, or exhausted address space.
// Concurrency: pure functions and value/pointer mutations; callers synchronize concurrent access.
package registry

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
)

// Registry is what the owner knows about the tunnel and the stations issued.
type Registry struct {
	// Endpoint and ServerKey are the VPS's public WireGuard address and key.
	Endpoint  string `json:"endpoint"`
	ServerKey string `json:"server_key"`
	// Network is the VPS's address in the tunnel with the tunnel's prefix, e.g. 10.0.0.1/24.
	Network string `json:"network"`
	HubPort int    `json:"hub_port"`
	// Image is the session image, pinned by digest.
	Image    string    `json:"image"`
	Stations []Station `json:"stations"`
	// Retired are the tunnel addresses of the revoked stations the owner removed: not given again,
	// as a revoked station's address is not.
	Retired []string `json:"retired,omitempty"`
}

// Station is a registered station in the owner's register.
type Station struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	WireGuard string `json:"wireguard"`
	Issued    string `json:"issued"`
	Revoked   bool   `json:"revoked,omitempty"`
}

// InitParams are the parameters for initializing a new owner directory.
type InitParams struct {
	Endpoint  string
	ServerKey string
	Network   string
	HubPort   int
	Image     string
}

// InitResult is what Init created.
type InitResult struct {
	OwnerAddress   netip.Addr
	OwnerPublicKey string
}

// CheckInit validates InitParams and returns the parsed tunnel prefix.
func CheckInit(p InitParams) (netip.Prefix, error) {
	if _, _, err := net.SplitHostPort(p.Endpoint); err != nil {
		return netip.Prefix{}, fmt.Errorf("the endpoint: %w", err)
	}

	if _, err := base64.StdEncoding.DecodeString(p.ServerKey); err != nil || p.ServerKey == "" {
		return netip.Prefix{}, errors.New("the server key: the VPS's WireGuard public key, as wg shows it")
	}

	prefix, err := netip.ParsePrefix(p.Network)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("the network: %w", err)
	}

	if err := trust.CheckPinned(p.Image); err != nil {
		return netip.Prefix{}, fmt.Errorf("the image: %w", err)
	}

	return prefix, nil
}

// NextAddress allocates the next unused station IPv4 address in the tunnel network.
func (r Registry) NextAddress() (netip.Addr, error) {
	prefix, err := netip.ParsePrefix(r.Network)
	if err != nil {
		return netip.Addr{}, err
	}

	owner, err := r.OwnerAddress()
	if err != nil {
		return netip.Addr{}, err
	}

	used := map[netip.Addr]bool{prefix.Addr(): true, owner: true}

	for _, s := range r.Stations {
		if a, err := netip.ParseAddr(s.Address); err == nil {
			used[a] = true
		}
	}

	for _, retired := range r.Retired {
		if a, err := netip.ParseAddr(retired); err == nil {
			used[a] = true
		}
	}

	for a := prefix.Masked().Addr().Next(); prefix.Contains(a); a = a.Next() {
		if !used[a] && a.Next().IsValid() && prefix.Contains(a.Next()) {
			return a, nil
		}
	}

	return netip.Addr{}, errors.New("no free address left in the tunnel")
}

// OwnerAddress returns the owner PC's address in the tunnel: the last usable address.
func (r Registry) OwnerAddress() (netip.Addr, error) {
	prefix, err := netip.ParsePrefix(r.Network)
	if err != nil {
		return netip.Addr{}, err
	}

	last := prefix.Masked().Addr()
	for a := last; prefix.Contains(a); a = a.Next() {
		last = a
	}

	owner := last.Prev()
	if !owner.IsValid() || owner == prefix.Addr() || !prefix.Contains(owner) {
		return netip.Addr{}, errors.New("the tunnel network is too small")
	}

	return owner, nil
}

// Revoke marks an active station as revoked in r.
func (r *Registry) Revoke(name string) error {
	i := slices.IndexFunc(r.Stations, func(s Station) bool { return s.Name == name && !s.Revoked })
	if i < 0 {
		return fmt.Errorf("no station named %q is issued", name)
	}

	r.Stations[i].Revoked = true

	return nil
}

// Forget removes a revoked station from r and retires its tunnel address.
func (r *Registry) Forget(name string) error {
	i := slices.IndexFunc(r.Stations, func(s Station) bool { return s.Name == name && s.Revoked })
	if i < 0 {
		return fmt.Errorf("no revoked station named %q is in the register", name)
	}

	r.Retired = append(r.Retired, r.Stations[i].Address)
	r.Stations = slices.Delete(r.Stations, i, i+1)

	return nil
}

// AdmitStation resolves or allocates the tunnel address for an enrolled station,
// appending it to r if new. added is true when r was modified.
func (r *Registry) AdmitStation(name, wireGuard string, now time.Time) (addr netip.Addr, added bool, err error) {
	if !trust.StationName.MatchString(name) {
		return netip.Addr{}, false, errors.New("the station's name: lowercase letters, digits and dashes, up to 32")
	}

	if wgErr := trust.CheckWireGuardKey(wireGuard); wgErr != nil {
		return netip.Addr{}, false, fmt.Errorf("the station's WireGuard key: %w", wgErr)
	}

	i := slices.IndexFunc(r.Stations, func(s Station) bool { return s.WireGuard == wireGuard })

	switch {
	case i >= 0 && r.Stations[i].Revoked:
		return netip.Addr{}, false, errors.New("a station with this WireGuard key was banned")
	case i >= 0:
		addr, err = netip.ParseAddr(r.Stations[i].Address)
		return addr, false, err
	default:
		if slices.ContainsFunc(r.Stations, func(s Station) bool { return !s.Revoked && s.Name == name }) {
			return netip.Addr{}, false, fmt.Errorf("a station named %q is already in the register; ban it first", name)
		}

		addr, err = r.NextAddress()
		if err != nil {
			return netip.Addr{}, false, err
		}

		r.Stations = append(r.Stations, Station{
			Name: name, Address: addr.String(), WireGuard: wireGuard, Issued: now.UTC().Format(time.RFC3339),
		})

		return addr, true, nil
	}
}

// Settings are how the owner's tool reaches the VPS and keeps its backups.
type Settings struct {
	VPS         string `json:"vps"`
	Repo        string `json:"repo"`
	Site        string `json:"site,omitempty"`
	Restic      string `json:"restic"`
	KeepDaily   int    `json:"keep_daily"`
	KeepWeekly  int    `json:"keep_weekly"`
	KeepMonthly int    `json:"keep_monthly"`
	BackupKey   string `json:"backup_key,omitempty"`
	HubAdmin    string `json:"hub_admin,omitempty"`
	AuthAdmin   string `json:"auth_admin,omitempty"`
}

// DefaultSettings returns Settings with default retention counts.
func DefaultSettings() Settings {
	return Settings{KeepDaily: 14, KeepWeekly: 8, KeepMonthly: 12}
}

var (
	localAddress   = regexp.MustCompile(`^(127\.0\.0\.1|localhost):\d{1,5}$`)
	siteURL        = regexp.MustCompile(`^https://[A-Za-z0-9][A-Za-z0-9.-]*(:\d{1,5})?$`)
	resticBackend  = regexp.MustCompile(`^[a-z][a-z0-9]*:`)
	sshDestination = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}@[A-Za-z0-9][A-Za-z0-9.-]*$`)
)

// ValidSSHDestination reports whether dest is a safe user@host SSH destination.
func ValidSSHDestination(dest string) bool {
	return sshDestination.MatchString(dest)
}

// Check validates every settings field against shell/CLI injection and path rules.
func (s Settings) Check() error { //nolint:gocyclo // check validates each settings field against the protocol
	if s.VPS != "" && !sshDestination.MatchString(s.VPS) {
		return errors.New("the VPS: user@address, e.g. root@203.0.113.1")
	}

	if s.Repo != "" {
		if !filepath.IsAbs(s.Repo) {
			return errors.New("the repository: its full path")
		}

		if _, err := os.Stat(filepath.Join(s.Repo, "deploy", "vps", "owner", "publish.sh")); err != nil {
			return errors.New("the repository: no deploy/vps/owner/publish.sh in it")
		}
	}

	if s.Site != "" && !siteURL.MatchString(s.Site) {
		return errors.New("the site: https://<domain>, nothing after it")
	}

	if s.Restic != "" && !filepath.IsAbs(s.Restic) && !resticBackend.MatchString(s.Restic) {
		return errors.New("the restic repository: its full path, or a restic URL such as sftp:user@host:/path")
	}

	if s.HubAdmin != "" && !localAddress.MatchString(s.HubAdmin) {
		return errors.New("the local hub's admin listener: 127.0.0.1:<port>")
	}

	if s.AuthAdmin != "" && !localAddress.MatchString(s.AuthAdmin) {
		return errors.New("the local auth's admin listener: 127.0.0.1:<port>")
	}

	if s.BackupKey != "" && !filepath.IsAbs(s.BackupKey) {
		return errors.New("the backup key: its full path")
	}

	if s.KeepDaily < 0 || s.KeepWeekly < 0 || s.KeepMonthly < 0 {
		return errors.New("the snapshots kept: no negative numbers")
	}

	if s.KeepDaily+s.KeepWeekly+s.KeepMonthly == 0 {
		return errors.New("the snapshots kept: keep at least one")
	}

	return nil
}
