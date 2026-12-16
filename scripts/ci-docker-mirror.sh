#!/usr/bin/env bash
# Has the CI runner's Docker pull Docker Hub's images through Google's mirror of it, mirror.gcr.io.
# The runners pull without an account, and Docker Hub limits anonymous pulls by address, an address
# many runners share: a few runs close together failed on 429 Too Many Requests and 401 before any
# check ran. An image the mirror lacks comes from Docker Hub as before. Only the runner's daemon
# changes; the images' names, and builds elsewhere, stay as they are.
#
# Usage (on a CI runner, with sudo): scripts/ci-docker-mirror.sh
set -euo pipefail

mirror=https://mirror.gcr.io
config=/etc/docker/daemon.json

current='{}'
if sudo test -s "$config"; then
  current=$(sudo cat "$config")
fi

jq --arg m "$mirror" '.["registry-mirrors"] = ((.["registry-mirrors"] // []) + [$m] | unique)' <<<"$current" |
  sudo tee "$config" >/dev/null
sudo systemctl restart docker

for _ in $(seq 1 30); do
  if docker info --format '{{json .RegistryConfig.Mirrors}}' 2>/dev/null | grep -q 'mirror.gcr.io'; then
    echo "docker pulls Docker Hub's images through $mirror"
    exit 0
  fi
  sleep 1
done

echo "docker did not take $mirror as a mirror" >&2
exit 1
