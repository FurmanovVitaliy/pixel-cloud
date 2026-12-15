#!/usr/bin/env bash
# Prepares an empty Debian VPS for PixelCloud (docs/deploy/vps.md, steps 2–4). Run as root from this
# directory: ./setup-host.sh <owner's WireGuard public key>. Safe to run again: it only
# rewrites its own files, leaves the running services and the published image tag alone, and
# the encrypted volume is made once.
set -euo pipefail

[[ $EUID -eq 0 ]] || { echo "run it as root" >&2; exit 1; }
[[ $# -eq 1 ]] || { echo "usage: $0 <owner's WireGuard public key>" >&2; exit 1; }
here=$(cd "$(dirname "$0")" && pwd)
[[ -f $here/pixel-cloud.env ]] || { echo "copy pixel-cloud.env.example to pixel-cloud.env and fill it in" >&2; exit 1; }
set -a; source "$here/pixel-cloud.env"; set +a
# A pixel-cloud.env from before the relay has no ports for it.
export TURN_PORT=${TURN_PORT:-3478} TURN_MIN_PORT=${TURN_MIN_PORT:-49160} TURN_MAX_PORT=${TURN_MAX_PORT:-49259}
# The guest showcase's ports, when it is on: its station's WebRTC, open from the internet.
export DEMO_ICE_MIN_PORT=${DEMO_ICE_MIN_PORT:-} DEMO_ICE_MAX_PORT=${DEMO_ICE_MAX_PORT:-}
if [[ ,${COMPOSE_PROFILES:-}, == *,demo,* && -z $DEMO_ICE_MIN_PORT ]]; then
  echo "COMPOSE_PROFILES has demo: set DEMO_ICE_MIN_PORT and DEMO_ICE_MAX_PORT for its station" >&2
  exit 1
fi
if [[ -n $DEMO_ICE_MIN_PORT || -n $DEMO_ICE_MAX_PORT ]]; then
  [[ $DEMO_ICE_MIN_PORT =~ ^[0-9]+$ && $DEMO_ICE_MAX_PORT =~ ^[0-9]+$ && $DEMO_ICE_MIN_PORT -le $DEMO_ICE_MAX_PORT ]] ||
    { echo "DEMO_ICE_MIN_PORT and DEMO_ICE_MAX_PORT: both set, a range of ports" >&2; exit 1; }
  export DEMO_ICE_RULE="iifname != \"wg0\" udp dport $DEMO_ICE_MIN_PORT-$DEMO_ICE_MAX_PORT accept"
else
  export DEMO_ICE_RULE="# no guest showcase: DEMO_ICE_MIN_PORT is not set"
fi
# The address the VPS reaches the internet from is the one the relay listens on.
VPS_PUBLIC_ADDR=${VPS_PUBLIC_ADDR:-$(ip -4 route get 1.1.1.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p')}
[[ $VPS_PUBLIC_ADDR =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]] || { echo "the VPS's public address is not found: set VPS_PUBLIC_ADDR in pixel-cloud.env" >&2; exit 1; }
export VPS_PUBLIC_ADDR
export OWNER_WG_PUBLIC_KEY=$1
[[ -s /root/.ssh/authorized_keys ]] || { echo "put the owner's SSH public key in /root/.ssh/authorized_keys first: passwords stop working" >&2; exit 1; }
vars='${DOMAIN} ${TUNNEL_NET} ${VPS_TUNNEL_ADDR} ${OWNER_TUNNEL_ADDR} ${WG_PORT} ${HUB_PORT} ${REGISTRY_PORT} ${TURN_PORT} ${TURN_MIN_PORT} ${TURN_MAX_PORT} ${VPS_PUBLIC_ADDR} ${WG_PRIVATE_KEY} ${OWNER_WG_PUBLIC_KEY} ${DEMO_ICE_MIN_PORT} ${DEMO_ICE_MAX_PORT} ${DEMO_ICE_RULE}'
render() { envsubst "$vars" <"$1" >"$2"; chmod "$3" "$2"; }

# Before the package: Docker must never start on the plain disk, not even once.
echo "- Docker on the encrypted volume only"
install -m 0644 -D "$here/host/daemon.json" /etc/docker/daemon.json
install -m 0644 -D "$here/host/docker-luks.conf" /etc/systemd/system/docker.service.d/90-pixel-cloud.conf
systemctl daemon-reload

echo "- packages"
apt-get update -q
apt-get install -y -q ca-certificates curl gettext-base nftables wireguard-tools cryptsetup rsync unattended-upgrades
if ! command -v docker >/dev/null; then
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/debian/gpg -o /etc/apt/keyrings/docker.asc
  echo "deb [signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/debian $(. /etc/os-release && echo "$VERSION_CODENAME") stable" \
    >/etc/apt/sources.list.d/docker.list
  apt-get update -q
  apt-get install -y -q docker-ce docker-ce-cli containerd.io docker-compose-plugin
  # The package starts Docker on the plain disk; whatever it made there goes.
  systemctl disable --now docker.service docker.socket >/dev/null 2>&1 || true
  rm -rf /var/lib/docker
fi
# Only pixel-cloud-unlock starts Docker; one already running on the volume keeps running.
systemctl disable docker.service docker.socket >/dev/null 2>&1 || true

echo "- no swap, no core dumps, the journal in memory"
swapoff -a
sed -i -E '/^[^#].*\sswap\s/s/^/# pixel-cloud: no swap # /' /etc/fstab
systemctl mask --now swap.target >/dev/null
install -m 0644 "$here/host/90-pixel-cloud.sysctl.conf" /etc/sysctl.d/90-pixel-cloud.conf
sysctl -q --system
install -m 0644 -D "$here/host/limits.conf" /etc/security/limits.d/90-pixel-cloud.conf
install -m 0644 -D "$here/host/coredump.conf" /etc/systemd/coredump.conf.d/90-pixel-cloud.conf
install -m 0644 -D "$here/host/journald.conf" /etc/systemd/journald.conf.d/90-pixel-cloud.conf
rm -rf /var/log/journal
systemctl restart systemd-journald

install -m 0755 -d /opt/pixel-cloud

echo "- WireGuard"
if [[ ! -f /etc/wireguard/wg0.key ]]; then
  (umask 077; wg genkey >/etc/wireguard/wg0.key)
fi
WG_PRIVATE_KEY=$(cat /etc/wireguard/wg0.key)
export WG_PRIVATE_KEY
if [[ -f /etc/wireguard/wg0.conf ]] && grep -q "pixel-cloud station" /etc/wireguard/wg0.conf; then
  echo "  wg0.conf already has stations: left as it is"
else
  render "$here/host/wg0.conf" /etc/wireguard/wg0.conf 0600
fi
systemctl enable --now wg-quick@wg0
systemctl restart wg-quick@wg0

echo "- firewall (not on yet: pixel-cloud-close, once SSH works through the tunnel)"
render "$here/host/nftables.conf" /opt/pixel-cloud/nftables.conf 0644
nft -c -f /opt/pixel-cloud/nftables.conf

echo "- SSH by key only"
install -m 0644 -D "$here/host/sshd.conf" /etc/ssh/sshd_config.d/90-pixel-cloud.conf
systemctl reload ssh

echo "- the kit in /opt/pixel-cloud"
install -m 0644 "$here/compose.yaml" "$here/Caddyfile" /opt/pixel-cloud/
# publish.sh keeps the tag of the published images in .env; the kit's copy has none.
tag=$(sed -n 's/^IMAGE_TAG=//p' /opt/pixel-cloud/.env 2>/dev/null || true)
install -m 0644 "$here/pixel-cloud.env" /opt/pixel-cloud/.env
if [[ -n $tag && $tag != unset ]]; then
  sed -i "s/^IMAGE_TAG=.*/IMAGE_TAG=$tag/" /opt/pixel-cloud/.env
fi
install -m 0755 "$here/bin/pixel-cloud-unlock" "$here/bin/pixel-cloud-backup" "$here/bin/pixel-cloud-close" "$here/bin/pixel-cloud-prune" \
  "$here/bin/pixel-cloud-split-redis" "$here/bin/pixel-cloud-demo-station" /usr/local/sbin/
# The guest showcase's station kit; pixel-cloud-demo-station installs it when publish.sh demo runs.
install -m 0755 -d /opt/pixel-cloud/demo
install -m 0644 "$here/demo/pixel-cloud-station-demo.service" /opt/pixel-cloud/demo/
install -m 0755 "$here/demo/freedoom.x86_64" /opt/pixel-cloud/demo/
# Old image versions go once a week (pixel-cloud-prune).
install -m 0644 "$here/host/pixel-cloud-prune.service" "$here/host/pixel-cloud-prune.timer" /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now pixel-cloud-prune.timer
install -m 0755 -d /opt/pixel-cloud/templates
for f in auth.yaml hub.yaml gateway.yaml redis-auth.conf redis-hub.conf turnserver.conf; do
  render "$here/config/$f" "/opt/pixel-cloud/templates/$f" 0644
done
render "$here/demo/station.yaml" /opt/pixel-cloud/templates/demo-station.yaml 0644
render "$here/demo/demo.yaml" /opt/pixel-cloud/templates/demo.yaml 0644

echo "- the encrypted volume"
if [[ ! -e $LUKS_FILE ]]; then
  echo "  making $LUKS_FILE ($LUKS_SIZE); choose its passphrase and keep it with the owner only"
  fallocate -l "$LUKS_SIZE" "$LUKS_FILE"
  chmod 0600 "$LUKS_FILE"
  cryptsetup luksFormat --type luks2 --batch-mode --verify-passphrase "$LUKS_FILE"
  cryptsetup open "$LUKS_FILE" pixel-cloud
  mkfs.ext4 -q -L pixel-cloud /dev/mapper/pixel-cloud
  install -d /srv/pixel-cloud
  mount /dev/mapper/pixel-cloud /srv/pixel-cloud
  install -d -m 0700 /srv/pixel-cloud/config
  # Mounted whole into auth, hub and gateway, which run as 10001.
  install -d -m 0700 -o 10001 -g 10001 /srv/pixel-cloud/tls
  install -d /srv/pixel-cloud/{docker,postgres,redis,redis-hub,registry,frontend,station,geoip,caddy/data,caddy/config}
  install -d -o 10001 -g 10001 /srv/pixel-cloud/saves /srv/pixel-cloud/reports
  for f in auth.yaml hub.yaml gateway.yaml redis-auth.conf redis-hub.conf turnserver.conf; do
    install -m 0644 "/opt/pixel-cloud/templates/$f" "/srv/pixel-cloud/config/$f"
  done
  echo "  mounted at /srv/pixel-cloud: fill in its config/ and tls/ (docs/deploy/vps.md, step 5)"
else
  echo "  $LUKS_FILE exists: left as it is"
  # A config the kit got later goes in once; the ones there keep the owner's values.
  if [[ -d /srv/pixel-cloud/config && ! -e /srv/pixel-cloud/config/turnserver.conf ]]; then
    install -m 0644 /opt/pixel-cloud/templates/turnserver.conf /srv/pixel-cloud/config/turnserver.conf
    echo "  new: /srv/pixel-cloud/config/turnserver.conf, and the ice section of templates/hub.yaml for config/hub.yaml (docs/deploy/vps.md, the relay)"
  fi
fi
# The relay never runs on the template's secret: anyone could make a password from it.
if grep -qx 'static-auth-secret=CHANGE_ME' /srv/pixel-cloud/config/turnserver.conf 2>/dev/null; then
  sed -i "s/^static-auth-secret=CHANGE_ME$/static-auth-secret=$(openssl rand -hex 32)/" /srv/pixel-cloud/config/turnserver.conf
fi

echo
echo "the VPS's WireGuard public key: $(wg pubkey </etc/wireguard/wg0.key)"
echo "next: the operator's peer on your machine, ssh root@$VPS_TUNNEL_ADDR through it, then pixel-cloud-close (docs/deploy/vps.md)"
