// Package wireguard parses and updates WireGuard wg-quick server configurations.
//
// Boundaries: pure config parsing and peer mutation; file I/O and SSH live in adapters/vps and cli.
// Invariants: station names, WireGuard public keys, and tunnel IPv4 addresses are validated before mutation.
// Errors: returns descriptive validation or lookup errors when a peer or config is invalid.
// Concurrency: stateless and safe for concurrent use.
package wireguard

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
)

// DefaultConfig is the VPS's wg-quick configuration path.
const DefaultConfig = "/etc/wireguard/wg0.conf"

// MaxConfigSize bounds the wg0.conf read from the VPS.
const MaxConfigSize = 256 << 10

// peerLabel marks the peers this tool adds, so they are found by the station's name.
const peerLabel = "# pixel-cloud station: "

// Peer is what the VPS needs to let a station in: public data only.
type Peer struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	WireGuard string `json:"wireguard"`
}

// ServerConfig is the VPS's wg-quick configuration.
type ServerConfig struct {
	Path       string
	Text       string
	Address    netip.Prefix
	PrivateKey string
	Used       map[netip.Addr]bool
}

// Iface returns the WireGuard interface name derived from the config path.
func (c *ServerConfig) Iface() string {
	return strings.TrimSuffix(filepath.Base(c.Path), ".conf")
}

// ReadPeer validates and parses a JSON peer file.
func ReadPeer(data []byte) (Peer, netip.Addr, error) {
	var peer Peer
	if err := json.Unmarshal(data, &peer); err != nil {
		return peer, netip.Addr{}, fmt.Errorf("not a peer file: %w", err)
	}

	if !trust.StationName.MatchString(peer.Name) {
		return peer, netip.Addr{}, errors.New("the station's name: lowercase letters, digits and dashes, up to 32")
	}

	if err := trust.CheckWireGuardKey(peer.WireGuard); err != nil {
		return peer, netip.Addr{}, fmt.Errorf("the peer's key: %w", err)
	}

	addr, err := netip.ParseAddr(peer.Address)
	if err != nil {
		return peer, netip.Addr{}, fmt.Errorf("the peer's address: %w", err)
	}

	return peer, addr, nil
}

// ParseServerConfig parses a wg-quick server configuration from text.
func ParseServerConfig(path, text string) (*ServerConfig, error) { //nolint:gocyclo // parse maps each wg config line to a field
	c := &ServerConfig{Path: path, Text: text, Used: map[netip.Addr]bool{}}
	section := ""

	scanner := bufio.NewScanner(strings.NewReader(c.Text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(line)
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}

		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		switch {
		case section == "[interface]" && key == "privatekey":
			c.PrivateKey = value
		case section == "[interface]" && key == "address":
			for item := range strings.SplitSeq(value, ",") {
				prefix, err := netip.ParsePrefix(strings.TrimSpace(item))
				if err == nil && prefix.Addr().Is4() {
					c.Address = prefix
				}
			}
		case section == "[peer]" && key == "allowedips":
			for item := range strings.SplitSeq(value, ",") {
				if prefix, err := netip.ParsePrefix(strings.TrimSpace(item)); err == nil {
					c.Used[prefix.Addr()] = true
				}
			}
		}
	}

	if c.PrivateKey == "" || !c.Address.IsValid() {
		return nil, fmt.Errorf("%s: no [Interface] PrivateKey or IPv4 Address", path)
	}

	c.Used[c.Address.Addr()] = true

	return c, nil
}

// AddPeer returns the configuration text with peer added, validating address, name, and key uniqueness.
func AddPeer(c *ServerConfig, peer Peer, addr netip.Addr) (string, error) {
	if !c.Address.Contains(addr) || addr == c.Address.Addr() {
		return "", fmt.Errorf("%s is not a station address in the tunnel %s", addr, c.Address)
	}

	if c.HasPeer(peer.Name) {
		return "", fmt.Errorf("a station named %q is already a peer; remove it first", peer.Name)
	}

	if c.Used[addr] {
		return "", fmt.Errorf("the address %s is taken by another peer", addr)
	}

	if slices.Contains(c.PublicKeys(), peer.WireGuard) {
		return "", errors.New("this WireGuard key is already a peer")
	}

	return c.WithPeer(peer.Name, peer.WireGuard, addr), nil
}

// RemovePeer returns the configuration text without the named station's peer, and its public key.
func RemovePeer(c *ServerConfig, name string) (text, public string, err error) {
	if !trust.StationName.MatchString(name) {
		return "", "", errors.New("the station's name: lowercase letters, digits and dashes, up to 32")
	}

	text, public, found := c.WithoutPeer(name)
	if !found {
		return "", "", fmt.Errorf("no station named %q in %s", name, c.Path)
	}

	if public != "" {
		if err := trust.CheckWireGuardKey(public); err != nil {
			return "", "", fmt.Errorf("the peer's key in %s: %w", c.Path, err)
		}
	}

	return text, public, nil
}

// PublicKeys returns the public keys of the configuration's peers.
func (c *ServerConfig) PublicKeys() []string {
	var keys []string

	section := ""

	for line := range strings.SplitSeq(c.Text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(line)
			continue
		}

		if key, value, ok := strings.Cut(line, "="); ok && section == "[peer]" && strings.EqualFold(strings.TrimSpace(key), "publickey") {
			keys = append(keys, strings.TrimSpace(value))
		}
	}

	return keys
}

// HasPeer reports whether a peer for name exists in the configuration.
func (c *ServerConfig) HasPeer(name string) bool {
	_, _, found := c.WithoutPeer(name)
	return found
}

// WithPeer returns the configuration text with the station's peer appended.
func (c *ServerConfig) WithPeer(name, publicKey string, addr netip.Addr) string {
	text := strings.TrimRight(c.Text, "\n")
	return fmt.Sprintf("%s\n\n%s%s\n[Peer]\nPublicKey = %s\nAllowedIPs = %s/32\n", text, peerLabel, name, publicKey, addr)
}

// WithoutPeer removes the peer for name and returns the updated text, its public key, and whether it existed.
func (c *ServerConfig) WithoutPeer(name string) (text, publicKey string, found bool) {
	lines := strings.Split(c.Text, "\n")

	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != peerLabel+name {
			out = append(out, lines[i])
			continue
		}

		found = true

		j := i + 1
		if j < len(lines) && strings.EqualFold(strings.TrimSpace(lines[j]), "[peer]") {
			j++
		}

		for ; j < len(lines); j++ {
			next := strings.TrimSpace(lines[j])
			if strings.HasPrefix(next, "[") || strings.HasPrefix(next, "#") {
				break
			}

			if key, value, ok := strings.Cut(next, "="); ok && strings.EqualFold(strings.TrimSpace(key), "publickey") {
				publicKey = strings.TrimSpace(value)
			}
		}

		i = j - 1
	}

	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n", publicKey, found
}
