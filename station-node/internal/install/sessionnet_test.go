package install

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sessionNetHost is a dry-run host whose checks answer exists: true makes the network and every
// rule already there.
func sessionNetHost(t *testing.T, exists bool) (*Host, *bytes.Buffer) {
	t.Helper()

	var out bytes.Buffer

	host := &Host{Root: t.TempDir(), DryRun: true, In: bufio.NewReader(strings.NewReader("")), Out: &out}
	host.checkFunc = func(string, ...string) bool { return exists }

	return host, &out
}

// The steam session reaches no private, link-local, shared or multicast address and nothing on
// the station itself.
func TestSessionNetRules(t *testing.T) {
	t.Parallel()

	var lines []string
	for _, rule := range sessionNetRules() {
		lines = append(lines, strings.Join(rule, " "))
	}

	for _, cidr := range []string{
		"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16",
		"100.64.0.0/10", "224.0.0.0/4", "255.255.255.255/32",
	} {
		assert.Contains(t, lines, "DOCKER-USER -i pxc-session -d "+cidr+" -j DROP")
	}

	assert.Contains(t, lines, "INPUT -i pxc-session -j DROP")
}

func TestSessionNet_UpIsIdempotent(t *testing.T) {
	t.Parallel()

	host, out := sessionNetHost(t, false)
	require.NoError(t, SessionNet(host, []string{"up"}))
	assert.Contains(t, out.String(), "[dry-run] docker network create --driver bridge --ipv6=false --subnet 172.30.250.0/24 -o com.docker.network.bridge.name=pxc-session pixel-cloud-session")
	assert.Equal(t, len(sessionNetRules()), strings.Count(out.String(), "[dry-run] iptables -w -I "))

	host, out = sessionNetHost(t, true)
	require.NoError(t, SessionNet(host, []string{"up"}))
	assert.NotContains(t, out.String(), "network create")
	assert.NotContains(t, out.String(), "iptables -I")
}

func TestSessionNet_DownRemovesOnlyOurs(t *testing.T) {
	t.Parallel()

	host, out := sessionNetHost(t, true)
	require.NoError(t, SessionNet(host, []string{"down"}))

	var removed []string

	for line := range strings.SplitSeq(out.String(), "\n") {
		if rule, ok := strings.CutPrefix(line, "[dry-run] iptables -w -D "); ok {
			removed = append(removed, rule)
		}
	}

	var ours []string
	for _, rule := range sessionNetRules() {
		ours = append(ours, strings.Join(rule, " "))
	}

	assert.Equal(t, ours, removed)
	assert.Contains(t, out.String(), "[dry-run] docker network rm pixel-cloud-session")
}

func TestSessionNet_RefusesOtherArgs(t *testing.T) {
	t.Parallel()

	host, _ := sessionNetHost(t, true)
	require.Error(t, SessionNet(host, nil))
	require.Error(t, SessionNet(host, []string{"sideways"}))
}

// Install and update set the session network up through its unit, which docker's restarts
// start again.
func TestEnableSessionNet(t *testing.T) {
	t.Parallel()

	host, out := sessionNetHost(t, true)
	require.NoError(t, host.enableSessionNet())
	assert.FileExists(t, host.path(netUnitPath))
	assert.Contains(t, out.String(), "[dry-run] systemctl enable "+netUnitName+".service")
	// A running unit takes the rules of a new version only when it runs again.
	assert.Contains(t, out.String(), "[dry-run] systemctl restart "+netUnitName+".service")
}

// Uninstall removes the network and its rules, and says so when a container still holds it.
func TestUninstall_WarnsOfANetworkInUse(t *testing.T) {
	t.Parallel()

	host, out := sessionNetHost(t, true)
	host.runFunc = func(name string, args ...string) error {
		if name == "docker" {
			return errors.New("network has active endpoints")
		}

		return nil
	}

	require.NoError(t, Uninstall(host, []string{"-yes"}))
	assert.Contains(t, out.String(), "warning: the session network")
}

// The rules come before the network: a network that exists is a network with its rules, and a
// session never starts on one without them.
func TestSessionNet_RulesBeforeNetwork(t *testing.T) {
	t.Parallel()

	host, out := sessionNetHost(t, false)
	require.NoError(t, SessionNet(host, []string{"up"}))

	log := out.String()
	assert.Less(t, strings.LastIndex(log, "iptables -I"), strings.Index(log, "docker network create"))
}

// A network of that name the rules do not cover, its bridge another, is refused.
func TestSessionNet_RefusesANetworkOnAnotherBridge(t *testing.T) {
	t.Parallel()

	host, _ := sessionNetHost(t, true)
	host.checkFunc = func(name string, args ...string) bool { return name != "ip" }
	require.ErrorContains(t, SessionNet(host, []string{"up"}), sessionBridge)
}

// A network of that name with IPv6 reaches the local network past the IPv4 rules: refused.
func TestSessionNet_RefusesANetworkWithIPv6(t *testing.T) {
	t.Parallel()

	host, _ := sessionNetHost(t, true)
	host.checkFunc = func(name string, args ...string) bool { return name != "sh" }
	require.ErrorContains(t, SessionNet(host, []string{"up"}), "IPv6")
}

// A network left from before a crash, its rules gone with the reboot, goes when a rule fails:
// no session starts on it.
func TestSessionNet_UpRemovesTheNetworkWhenARuleFails(t *testing.T) {
	t.Parallel()

	host, out := sessionNetHost(t, true)
	host.checkFunc = func(name string, args ...string) bool { return name != "iptables" }
	host.runFunc = func(name string, args ...string) error {
		if name == "iptables" {
			return errors.New("xtables lock")
		}

		return nil
	}

	require.Error(t, SessionNet(host, []string{"up"}))
	assert.Contains(t, out.String(), "[dry-run] docker network rm pixel-cloud-session")
}

// The unit only sets up: its stop, on each restart of docker, leaves the rules, which never
// harm a bridge that is gone; uninstall removes them.
func TestNetUnit_StopsWithoutRemovingTheRules(t *testing.T) {
	t.Parallel()

	unit, err := files.ReadFile("files/" + netUnitName + ".service")
	require.NoError(t, err)
	assert.NotContains(t, string(unit), "ExecStop")
}

// While a container keeps the network, its rules stay.
func TestSessionNet_DownKeepsTheRulesOfANetworkInUse(t *testing.T) {
	t.Parallel()

	host, out := sessionNetHost(t, true)
	host.runFunc = func(name string, args ...string) error {
		if name == "docker" {
			return errors.New("network has active endpoints")
		}

		return nil
	}

	require.Error(t, SessionNet(host, []string{"down"}))
	assert.NotContains(t, out.String(), "iptables -D")
}

// A station without the session network still installs and updates: the circle mode needs no
// network, and a steam session finds none and does not start.
func TestSetUpSessionNet_WarnsAndGoesOn(t *testing.T) {
	t.Parallel()

	host, out := sessionNetHost(t, true)
	host.runFunc = func(name string, args ...string) error {
		if name == "systemctl" && args[0] == "restart" {
			return errors.New("iptables: No chain/target/match by that name")
		}

		return nil
	}

	require.NoError(t, host.setUpSessionNet())
	assert.Contains(t, out.String(), "warning: the steam mode's session network")
}
