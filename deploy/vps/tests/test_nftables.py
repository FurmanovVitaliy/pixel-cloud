"""python3 -I -m unittest discover -s deploy/vps/tests

The VPS firewall template: what a station in the tunnel may reach."""
import re
import unittest
from pathlib import Path

KIT = Path(__file__).resolve().parent.parent
TEMPLATE = (KIT / "host" / "nftables.conf").read_text()
SETUP = (KIT / "setup-host.sh").read_text()


def rule_for(demo):
    """DEMO_ICE_RULE as setup-host.sh sets it, with or without the guest showcase's ports."""
    on = re.search(r'export DEMO_ICE_RULE="(iifname[^"]*?(?:\\"[^"]*?)*)"', SETUP)
    off = re.search(r'export DEMO_ICE_RULE="(# [^"]*)"', SETUP)
    if not on or not off:
        raise AssertionError("setup-host.sh does not set DEMO_ICE_RULE both ways")
    if not demo:
        return off.group(1)
    return on.group(1).replace('\\"', '"').replace("$DEMO_ICE_MIN_PORT", "47000").replace("$DEMO_ICE_MAX_PORT", "47019")


def render(demo=False):
    return TEMPLATE.replace("${DEMO_ICE_RULE}", rule_for(demo))


CONF = render()


def chain(name, conf=None):
    m = re.search(r"chain " + name + r" \{(.*?)\n\t\}", conf or CONF, re.S)
    if not m:
        raise AssertionError(f"no chain {name}")
    return [line.strip() for line in m.group(1).splitlines() if line.strip() and not line.strip().startswith("#")]


class Tunnel(unittest.TestCase):
    # A station holds a WireGuard key: from the tunnel it reaches the hub's station port and the
    # registry only, not auth, Redis, PostgreSQL or the gateway; SSH is the owner's PC alone.
    def test_input_drops_by_default(self):
        self.assertIn("type filter hook input priority filter; policy drop;", chain("input"))

    def test_the_tunnel_reaches_only_the_hub_and_the_registry(self):
        rules = [r for r in chain("input") if r.startswith('iifname "wg0"')]
        self.assertEqual(rules, [
            'iifname "wg0" ip saddr $tunnel_net ip daddr $vps tcp dport { ${HUB_PORT}, ${REGISTRY_PORT} } accept',
            'iifname "wg0" ip saddr $owner ip daddr $vps tcp dport 22 accept',
        ])

    def test_no_accept_rule_ignores_the_interface(self):
        for rule in chain("input"):
            if rule.endswith("accept") and "dport" in rule:
                self.assertRegex(rule, r'^iifname (!= )?"wg0" ', rule)

    def test_without_the_showcase_no_other_port_opens(self):
        self.assertFalse([r for r in chain("input") if "47000" in r or "DEMO" in r])

    def test_the_showcase_opens_its_ports_only_from_outside_the_tunnel(self):
        demo = chain("input", render(demo=True))
        self.assertIn('iifname != "wg0" udp dport 47000-47019 accept', demo)
        self.assertEqual([r for r in demo if r.startswith('iifname "wg0"')],
                         [r for r in chain("input") if r.startswith('iifname "wg0"')],
                         "the showcase changes nothing in the tunnel")

    def test_stations_do_not_reach_each_other(self):
        self.assertIn("type filter hook forward priority filter; policy drop;", chain("forward"))
        self.assertEqual(len(chain("forward")), 1, "nothing is forwarded")


if __name__ == "__main__":
    unittest.main()
