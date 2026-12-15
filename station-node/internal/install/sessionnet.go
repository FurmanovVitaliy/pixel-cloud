package install

import (
	"errors"
	"flag"
	"fmt"
	"slices"
)

// The docker network of the steam mode's sessions: it reaches the internet, not the station's
// local network, the station itself or the tunnel to the VPS.
const (
	sessionNetwork = "pixel-cloud-session"
	sessionBridge  = "pxc-session"
	sessionSubnet  = "172.30.250.0/24"
	// netUnitName sets the network and its rules up after docker, and again after each of its
	// restarts.
	netUnitName = serviceName + "-net"
	netUnitPath = "/etc/systemd/system/" + netUnitName + ".service"
)

// closedToSessions are the addresses a session never reaches: private, shared, link-local,
// multicast and broadcast.
var closedToSessions = []string{
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16",
	"100.64.0.0/10", "224.0.0.0/4", "255.255.255.255/32",
}

// sessionNetRules are the iptables rules of the session network, each its chain and match
// without the action (-C, -I or -D).
func sessionNetRules() [][]string {
	rules := make([][]string, 0, len(closedToSessions)+1)
	for _, cidr := range closedToSessions {
		rules = append(rules, []string{"DOCKER-USER", "-i", sessionBridge, "-d", cidr, "-j", "DROP"})
	}

	return append(rules, []string{"INPUT", "-i", sessionBridge, "-j", "DROP"})
}

// SessionNet sets the session network and its rules up or removes them: "session-net up|down",
// run as root; the unit netUnitName runs up, uninstall down.
func SessionNet(host *Host, args []string) error {
	flags := flag.NewFlagSet("session-net", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return err
	}

	if err := host.requireRoot(); err != nil {
		return err
	}

	switch flags.Arg(0) {
	case "up":
		return host.sessionNetUp()
	case "down":
		return host.sessionNetDown()
	default:
		return errors.New("usage: session-net up|down")
	}
}

// iptables waits for the xtables lock other firewall tools hold instead of failing.
func (h *Host) iptables(action string, rule []string) error {
	return h.run("iptables", slices.Concat([]string{"-w", action}, rule)...)
}

func (h *Host) hasRule(rule []string) bool {
	return h.check("iptables", slices.Concat([]string{"-w", "-C"}, rule)...)
}

// sessionNetUp adds only what is missing, so a second run changes nothing. The rules come
// first: a network that exists is one its rules cover, never one without them. A network left
// from before a crash, whose rules went with the reboot, is removed when a rule fails.
func (h *Host) sessionNetUp() error {
	for _, rule := range sessionNetRules() {
		if h.hasRule(rule) {
			continue
		}

		if err := h.iptables("-I", rule); err != nil {
			if h.check("docker", "network", "inspect", sessionNetwork) {
				_ = h.run("docker", "network", "rm", sessionNetwork)
			}

			return err
		}
	}

	if h.check("docker", "network", "inspect", sessionNetwork) {
		// The rules name the bridge and are IPv4's: a network of that name on another bridge
		// or with IPv6 has none.
		if !h.check("ip", "link", "show", sessionBridge) {
			return fmt.Errorf("docker network %s is not on bridge %s: remove it, its rules do not cover it", sessionNetwork, sessionBridge)
		}

		if !h.check("sh", "-c", `[ "$(docker network inspect -f '{{.EnableIPv6}}' `+sessionNetwork+`)" = false ]`) {
			return fmt.Errorf("docker network %s has IPv6, which its rules do not cover: remove it", sessionNetwork)
		}

		return nil
	}

	return h.run("docker", "network", "create", "--driver", "bridge", "--ipv6=false", "--subnet", sessionSubnet,
		"-o", "com.docker.network.bridge.name="+sessionBridge, sessionNetwork)
}

// sessionNetDown removes the network, then its rules; the other rules of the chains stay. While
// a container holds the network, its rules stay too.
func (h *Host) sessionNetDown() error {
	if h.check("docker", "network", "inspect", sessionNetwork) {
		if err := h.run("docker", "network", "rm", sessionNetwork); err != nil {
			return err
		}
	}

	for _, rule := range sessionNetRules() {
		if h.hasRule(rule) {
			_ = h.iptables("-D", rule)
		}
	}

	return nil
}

// enableSessionNet writes the unit and runs it again: the network is there before the station,
// with the rules of this version.
func (h *Host) enableSessionNet() error {
	return firstError(
		func() error { return h.writeEmbedded("files/"+netUnitName+".service", netUnitPath, 0o644) },
		func() error { return h.run("systemctl", "daemon-reload") },
		func() error { return h.run("systemctl", "enable", netUnitName+".service") },
		func() error { return h.run("systemctl", "restart", netUnitName+".service") },
	)
}

// removeSessionNet stops the unit and removes the network and its rules; a network a container
// still holds stays, and the owner is told.
func (h *Host) removeSessionNet() {
	_ = h.run("systemctl", "disable", "--now", netUnitName+".service")

	if err := h.sessionNetDown(); err != nil {
		h.say("warning: the session network stays (%v); remove it with docker network rm %s once its containers are gone, then its iptables rules on %s",
			err, sessionNetwork, sessionBridge)
	}
}

// setUpSessionNet is install's and update's step: without the network the circle mode works on,
// and a steam session finds no network and does not start, so its failure only warns.
func (h *Host) setUpSessionNet() error {
	if err := h.enableSessionNet(); err != nil {
		h.say("warning: the steam mode's session network is not set up (%v); the circle mode works, "+
			"steam sessions do not start until it is: systemctl status %s.service", err, netUnitName)
	}

	return nil
}
