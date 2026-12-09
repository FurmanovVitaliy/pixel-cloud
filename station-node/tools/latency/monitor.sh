#!/usr/bin/env bash
# Collects the stream's network picture on the station for a while: ping to the iPad and the
# router (5 a second), Wi-Fi and socket counters every 2 s, then the session's encoder and relay
# logs and the station's journal. Every live session container is copied (two players at once);
# a fifth argument pings a remote player's relay too.
set -u
n=0
out=${1:?out dir}; secs=${2:-600}; ipad=${3:-192.0.2.10}; router=${4:-192.0.2.1}; dev=wlan0
mkdir -p "$out"
start=$(date -Is)
ping -D -i 0.2 -w "$secs" "$ipad" >"$out/ping-ipad.log" 2>&1 &
ping -D -i 0.2 -w "$secs" "$router" >"$out/ping-router.log" 2>&1 &
# Wi-Fi events of the station's card (scans, roams, disconnects): did it leave the channel when
# the ping to the router rose (seen as 4-13 s at 160-280 ms with the station's tx flat).
timeout "$secs" iw event -t >"$out/iw-events.log" 2>&1 &
relay=${5:-}
[[ -n $relay ]] && ping -D -i 0.2 -w "$secs" "$relay" >"$out/ping-relay.log" 2>&1 &
copy_logs() {
  for c in $(docker ps -q --filter name=pixel-cloud-session); do
    for f in video relay-video relay-audio session; do
      docker exec "$c" cat "/home/player/logs/$f.log" >"$out/$f-$c.log.tmp" 2>/dev/null && mv "$out/$f-$c.log.tmp" "$out/$f-$c.log"
    done
    # Steam's own: what it downloads in a session (seen: 16-36 Mbit/s for 20-30 s some 15 s
    # into each stream, the regulator down to its least).
    for f in content_log connection_log console-linux; do
      docker exec "$c" cat "/opt/steam/logs/$f.txt" >"$out/steam-$f-$c.log.tmp" 2>/dev/null && mv "$out/steam-$f-$c.log.tmp" "$out/steam-$f-$c.log"
    done
  done
}
c=$(docker ps -q --filter name=pixel-cloud-session | head -1)
end=$((SECONDS + secs))
echo "time tx_bytes rx_bytes tx_retries tx_failed sndbuf_err udp4000_drops tx_mbit" >"$out/counters.log"
while ((SECONDS < end)); do
  st=$(iw dev "$dev" station dump 2>/dev/null)
  retries=$(awk '/tx retries/{print $3}' <<<"$st"); failed=$(awk '/tx failed/{print $3}' <<<"$st")
  rate=$(awk '/tx bitrate/{print $3}' <<<"$st")
  snd=$(nstat -az UdpSndbufErrors 2>/dev/null | awk '/UdpSndbufErrors/{print $2}')
  drops=$([[ -n $c ]] && docker exec "$c" awk '$2=="0100007F:0FA0"{print $NF}' /proc/net/udp 2>/dev/null)
  echo "$(date +%T.%3N) $(cat /sys/class/net/$dev/statistics/tx_bytes) $(cat /sys/class/net/$dev/statistics/rx_bytes) $retries $failed $snd ${drops:--} ${rate:--}" >>"$out/counters.log"
  # The container's logs vanish with the session, so copy them while it lives (every ~10 s);
  # a new session gets its own files, the old ones stay.
  if ((++n % 5 == 0)); then
    c=$(docker ps -q --filter name=pixel-cloud-session | head -1)
    copy_logs
  fi
  sleep 2
done
wait
copy_logs
journalctl -u pixel-cloud-station --since "$start" --no-pager -o cat >"$out/station.log" 2>&1
echo "done"
