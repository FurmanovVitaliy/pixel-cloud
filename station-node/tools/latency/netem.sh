#!/usr/bin/env bash
# Makes the path from the station to one player worse in a known, repeatable way:
# tc netem on the station's Wi-Fi, for packets to the player's address only, so the
# station's own tunnel to the VPS and everything else stay as they are.
#
#   sudo bash netem.sh on <profile> <player IP>    # e.g. sudo bash netem.sh on mobile 192.0.2.9
#   sudo bash netem.sh off                         # back to the plain network
#   bash netem.sh show                             # what is on now
#
# Profiles (what goes to the player): bandwidth, one-way delay ± jitter, loss.
#   mobile      6 Mbit/s, 40 ± 15 ms, 0.5 %      a usual 4G evening
#   mobile-bad  4 Mbit/s, 60 ± 30 ms, 2 %        4G at the edge of a cell
#   wifi-busy   15 Mbit/s, 10 ± 20 ms, 0.3 %     home Wi-Fi with a neighbour's traffic in the air
#   bursts      50 Mbit/s, 5 ms, 1 % in bursts   losses that come in runs, FlexFEC cannot cover them
#   delay       50 Mbit/s, 50 ms, no loss        only distance: what the buffer and the regulator do
# netem's jitter may reorder packets, as a real network sometimes does.
set -euo pipefail

dev=${PIXEL_NETEM_DEV:-wlan0}

profile_of() {
  case $1 in
    mobile) echo "rate 6mbit delay 40ms 15ms distribution normal loss 0.5%" ;;
    mobile-bad) echo "rate 4mbit delay 60ms 30ms distribution normal loss 2%" ;;
    wifi-busy) echo "rate 15mbit delay 10ms 20ms distribution pareto loss 0.3%" ;;
    bursts) echo "rate 50mbit delay 5ms loss 1% 25%" ;;
    delay) echo "rate 50mbit delay 50ms" ;;
    *) return 1 ;;
  esac
}

off() {
  tc qdisc del dev "$dev" root 2>/dev/null || true
}

case ${1:-} in
  on)
    profile=${2:?a profile: mobile, mobile-bad, wifi-busy, bursts, delay}
    player=${3:?the IP address of the player}
    params=$(profile_of "$profile") || { echo "no such profile: $profile" >&2; exit 2; }
    off
    # Three bands, everything in the first; the third gets netem, and only the player's packets go there.
    tc qdisc add dev "$dev" root handle 1: prio bands 3 priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0
    # shellcheck disable=SC2086 # the profile is words for tc
    tc qdisc add dev "$dev" parent 1:3 handle 30: netem limit 10000 $params
    tc filter add dev "$dev" parent 1: protocol ip prio 1 u32 match ip dst "$player"/32 flowid 1:3
    echo "$profile to $player on $dev: $params"
    ;;
  off)
    off
    echo "plain network on $dev"
    ;;
  show)
    tc qdisc show dev "$dev"
    tc filter show dev "$dev" 2>/dev/null || true
    ;;
  *)
    sed -n '2,18p' "$0"
    exit 2
    ;;
esac
