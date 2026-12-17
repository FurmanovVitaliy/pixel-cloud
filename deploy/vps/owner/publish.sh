#!/usr/bin/env bash
# Builds on the operator's machine and puts it on the VPS; images go to the VPS's registry
# through an SSH tunnel to its loopback port, the only one that takes pushes.
#
#   deploy/vps/owner/publish.sh session  root@<VPS tunnel address>
#       the session image of the mode the hub runs in; prints its name, pinned by
#       digest, and names it on the site for the stations' self-update. After the hub's
#       mode changes, publish it again; the owner panel does on a save of hub.yaml's mode
#   deploy/vps/owner/publish.sh services root@<VPS tunnel address>
#       auth, hub, gateway, demo and the frontend, then compose restarts on the new tag
#   PIXEL_CLOUD_SITE=https://<domain> deploy/vps/owner/publish.sh station  root@<VPS tunnel address>
#       builds and signs the station with build.sh, for the account page's download and the
#       stations' self-update
#   PIXEL_CLOUD_SITE=https://<domain> deploy/vps/owner/publish.sh demo root@<VPS tunnel address>
#       the guest showcase's station on the VPS itself: its binary, its resources and the
#       session-demo image, installed by pixel-cloud-demo-station (docs/deploy/vps.md, the
#       guest showcase); pixel-cloud.env must have COMPOSE_PROFILES=demo first
#   PIXEL_CLOUD_SITE=https://<domain> ANDROID_SIGNING_PROPERTIES=<file> deploy/vps/owner/publish.sh tv root@<VPS tunnel address>
#       the TV app's APK, signed with the app's key and the owner's (.sig), for the account page's
#       download and the app's own update. Without ANDROID_SIGNING_PROPERTIES the key is
#       tv-signing.properties in the owner directory (make-signing-key.sh).
set -euo pipefail

[[ $# -eq 2 && ($1 == session || $1 == services || $1 == station || $1 == demo || $1 == tv) ]] || { echo "usage: $0 session|services|station|demo|tv root@<VPS tunnel address>" >&2; exit 1; }
what=$1 vps=$2
# Owner directory: keys and built tools (the default of the pixel-cloud-owner binary; build.sh uses the same).
owner_dir="${PIXEL_CLOUD_OWNER_DIR:-$HOME/.config/pixel-cloud-owner}"
# The TV app's signing properties. make-signing-key.sh writes them next to the owner's other
# keys; the panel's Publish button sets no variable.
android_signing="${ANDROID_SIGNING_PROPERTIES:-$owner_dir/tv-signing.properties}"
# Images, the station binary and the TV APK are built on this machine. The site and the owner
# key are baked in here; a GitHub Release cannot carry a binary that belongs to one deployment.
cd "$(git rev-parse --show-toplevel)"
[[ -z $(git status --porcelain) ]] || echo "warning: uncommitted changes go in too; the tag names only the commit" >&2
tag=$(git rev-parse --short=12 HEAD)

if [[ $what == station ]]; then
  bin="$owner_dir/out/pixel-cloud-station-$tag"
  deploy/vps/owner/build.sh station
  ssh "$vps" 'install -d /srv/pixel-cloud/station'
  # The signature goes first: a download between the two files never pairs a new binary with
  # the old signature.
  rsync -a "$bin.sig" "$vps:/srv/pixel-cloud/station/pixel-cloud-station.sig.new"
  rsync -a "$bin" "$vps:/srv/pixel-cloud/station/pixel-cloud-station.new"
  ssh "$vps" 'cd /srv/pixel-cloud/station && chmod 0644 *.new && mv pixel-cloud-station.sig.new pixel-cloud-station.sig && mv pixel-cloud-station.new pixel-cloud-station'
  echo "the station for $tag is on the account page's download"
  exit 0
fi
if [[ $what == tv ]]; then
  [[ -f $android_signing ]] || { echo "no signing key ($android_signing): run tv-native/make-signing-key.sh first" >&2; exit 1; }
  # The app talks to the site it was built with (tv-native/app/build.gradle).
  : "${PIXEL_CLOUD_SITE:?set PIXEL_CLOUD_SITE to the site, e.g. https://example.com}"
  # The Android SDK: the environment's, else the sdk.dir tv-native/README.md has the operator
  # write once, else Android Studio's default. The panel runs as a service without the
  # operator's shell environment, so the sdk.dir already there must not give way to a guess.
  android_sdk="${ANDROID_SDK_ROOT:-${ANDROID_HOME:-}}"
  [[ -n $android_sdk || ! -f tv-native/local.properties ]] || android_sdk=$(sed -n 's/^sdk\.dir=//p' tv-native/local.properties | tail -1)
  android_sdk="${android_sdk:-$HOME/Android/Sdk}"
  [[ -d $android_sdk/build-tools ]] || { echo "no Android SDK at $android_sdk: set ANDROID_SDK_ROOT or sdk.dir in tv-native/local.properties" >&2; exit 1; }
  ANDROID_SIGNING_PROPERTIES=$android_signing
  export ANDROID_SIGNING_PROPERTIES PIXEL_CLOUD_SITE
  # A publish is a one-off build: Gradle's and Kotlin's daemons would idle for hours after it,
  # each holding up to 2 GB.
  (cd tv-native && echo "sdk.dir=$android_sdk" > local.properties \
    && mise exec gradle@9.9.4 java@temurin-17 -- gradle --no-daemon -q -Pkotlin.compiler.execution.strategy=in-process \
      clean testDebugUnitTest assembleRelease)
  code=$(sed -n 's/.*"versionCode": *\([0-9]*\).*/\1/p' tv-native/app/build/outputs/apk/release/output-metadata.json)
  # A TV offers and Android installs only a higher version, and the version counts commits: a
  # branch with fewer commits than the one published would reach no TV, and one with more would
  # hold every TV above main until main caught up. What the VPS says is only compared.
  published=$(ssh "$vps" 'cat /srv/pixel-cloud/station/pixelcloud-tv.json 2>/dev/null || true' | sed -n 's/.*"versionCode": *\([0-9]*\).*/\1/p' | head -1)
  if [[ $published =~ ^[0-9]{1,9}$ ]] && ((code <= published)); then
    echo "the site already offers the TV app $published and this build is $code: no TV would take it; publish a commit with more history than the one published" >&2
    exit 1
  fi
  out="$owner_dir/out"
  apk="$out/pixelcloud-tv-$tag.apk"
  cp tv-native/app/build/outputs/apk/release/app-release.apk "$apk"
  apksigner=$(ls -d "$android_sdk"/build-tools/*/apksigner | tail -1)
  # apksigner runs java. mise's java shim has no global default, so the same
  # explicit java as the gradle line above, or it fails on the operator's PATH.
  mise exec java@temurin-17 -- "$apksigner" verify "$apk"
  cert=$(mise exec java@temurin-17 -- "$apksigner" verify --print-certs "$apk" | sed -n 's/.*certificate SHA-256 digest: //p' | head -1)
  "$owner_dir/pixel-cloud-owner" sign -dir "$owner_dir" "$apk"
  printf '{"versionCode":%s,"versionName":"0.%s","certSha256":"%s"}\n' "$code" "$code" "$cert" > "$apk.json"
  ssh "$vps" 'install -d /srv/pixel-cloud/station'
  # The signature first, the version last: the app never sees a version without its signed APK.
  rsync -a "$apk.sig" "$vps:/srv/pixel-cloud/station/pixelcloud-tv.apk.sig.new"
  rsync -a "$apk" "$vps:/srv/pixel-cloud/station/pixelcloud-tv.apk.new"
  rsync -a "$apk.json" "$vps:/srv/pixel-cloud/station/pixelcloud-tv.json.new"
  ssh "$vps" 'cd /srv/pixel-cloud/station && chmod 0644 pixelcloud-tv*.new && mv pixelcloud-tv.apk.sig.new pixelcloud-tv.apk.sig && mv pixelcloud-tv.apk.new pixelcloud-tv.apk && mv pixelcloud-tv.json.new pixelcloud-tv.json'
  echo "the TV app $code for $tag is on the download; certificate SHA-256 $cert"
  exit 0
fi
# What the VPS says is data, never code: the VPS is not trusted with the operator's machine.
read -r port tunnel_addr < <(ssh "$vps" '. /opt/pixel-cloud/.env && printf "%s %s\n" "$REGISTRY_PORT" "$VPS_TUNNEL_ADDR"')
[[ $port =~ ^[0-9]{1,5}$ ]] || { echo "the VPS named a bad registry port" >&2; exit 1; }
[[ $tunnel_addr =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]] || { echo "the VPS named a bad tunnel address" >&2; exit 1; }
local_port=5001
registry=127.0.0.1:$local_port/pixel-cloud

# The tags of earlier publishes go once this one is pushed; without this they pile up by the GB.
# The latest stays: a station on this PC then pulls its session image from the local layers.
drop_older() {
  docker images --format '{{.Repository}}:{{.Tag}}' "$registry/$1" | grep -Ev ":([a-z]+-)?$tag\$" \
    | xargs -r docker image rm >/dev/null || true
}

control=$(mktemp -u)
ssh -f -N -M -S "$control" -L "$local_port:127.0.0.1:$port" "$vps"
trap 'ssh -S "$control" -O exit "$vps" 2>/dev/null' EXIT

if [[ $what == demo ]]; then
  # The station binary is the one the home stations download; this copy runs on the VPS.
  deploy/vps/owner/build.sh station
  docker build -q --target demo -t "$registry/session-demo:$tag" station-node/docker/session
  docker push -q "$registry/session-demo:$tag"
  drop_older session-demo
  incoming=/srv/pixel-cloud/demo-station/incoming
  ssh "$vps" "rm -rf $incoming && install -d $incoming/resources/inputs $incoming/resources/listeners $incoming/resources/seccomp"
  rsync -a "$owner_dir/out/pixel-cloud-station-$tag" "$vps:$incoming/pixel-cloud-station"
  rsync -a station-node/config/inputs/controllers "$vps:$incoming/resources/inputs/"
  rsync -a station-node/config/listeners/listeners.json "$vps:$incoming/resources/listeners/"
  rsync -a station-node/config/seccomp/steam.json "$vps:$incoming/resources/seccomp/"
  ssh "$vps" "pixel-cloud-demo-station $tag"
  echo "the guest showcase's station runs $tag"
  exit 0
fi

if [[ $what == session ]]; then
  # One image per mode: a station pulls only the one of the mode the system runs in.
  mode=$(ssh "$vps" "sed -n 's/^mode:[[:space:]]*\\([a-z]*\\).*/\\1/p' /srv/pixel-cloud/config/hub.yaml")
  [[ $mode == circle || $mode == steam ]] || { echo "the VPS named a bad mode: '$mode'" >&2; exit 1; }
  echo "the hub runs in the $mode mode"
  docker build -q --target "$mode" -t "$registry/session:$mode-$tag" station-node/docker/session
  docker tag "$registry/session:$mode-$tag" "$registry/session:$tag"
  docker push -q "$registry/session:$tag"
  digest=$(docker inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$registry/session:$tag" \
    | grep "^$registry/session@" | head -1 | cut -d@ -f2)
  image="$tunnel_addr:$port/pixel-cloud/session@$digest"
  echo "the session image for the stations: $image"
  drop_older session
  # The digest is signed with the owner key, here on the operator's machine: the VPS serves
  # it and could name a hostile image, so the station checks this signature before pulling.
  owner_bin="$owner_dir/pixel-cloud-owner"
  tmp=$(mktemp -d)
  printf '%s\n' "$image" >"$tmp/session-image"
  "$owner_bin" sign -dir "$owner_dir" "$tmp/session-image" # writes $tmp/session-image.sig
  # The stations take it from the site within an hour. The signature goes into place
  # first: a station that fetches mid-upload never pairs a new image with the old signature.
  ssh "$vps" 'install -d /srv/pixel-cloud/station'
  rsync -a "$tmp/session-image.sig" "$vps:/srv/pixel-cloud/station/session-image.sig.new"
  rsync -a "$tmp/session-image" "$vps:/srv/pixel-cloud/station/session-image.new"
  ssh "$vps" 'cd /srv/pixel-cloud/station && chmod 0644 session-image.new session-image.sig.new && mv session-image.sig.new session-image.sig && mv session-image.new session-image'
  rm -rf "$tmp"
  # The owner's panel records the image from this file, never from the log.
  [[ -z ${PIXEL_CLOUD_IMAGE_FILE:-} ]] || printf '%s\n' "$image" >"$PIXEL_CLOUD_IMAGE_FILE"
  exit 0
fi

make generate-proto >/dev/null
# demo is the guest showcase's service: compose runs it only with the profile demo.
for svc in auth hub gateway demo; do
  docker build -q -f "services/$svc/Dockerfile" -t "$registry/$svc:$tag" .
  docker push -q "$registry/$svc:$tag"
  drop_older "$svc"
done
# The play page checks the home PCs' certificates with the owner's key.
owner_pub="$(cat "$owner_dir/owner.pub")"
(cd frontend && npm ci --silent && VITE_OWNER_KEY="$owner_pub" npm run build >/dev/null)
rsync -a --delete frontend/dist/ "$vps:/srv/pixel-cloud/frontend/"
ssh "$vps" "sed -i 's/^IMAGE_TAG=.*/IMAGE_TAG=$tag/' /opt/pixel-cloud/.env && pixel-cloud-unlock"
