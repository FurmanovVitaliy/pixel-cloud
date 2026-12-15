#!/usr/bin/env bash
# Build the owner and station binaries to the canonical owner-directory targets, so their
# outputs never scatter across the home directory. The signing key and owner files live in the owner directory.
#
#   PIXEL_CLOUD_SITE=https://<domain> ./deploy/vps/owner/build.sh           # owner + signed station
#   PIXEL_CLOUD_SITE=https://<domain> ./deploy/vps/owner/build.sh station   # signed station only
#
# The station binary is versioned by the git short hash, and its .sig is written next to it.
# The owner binary and the stations' peer files stay in the owner directory.
set -euo pipefail

# Owner directory: secrets + built tools. It defaults to the directory the pixel-cloud-owner
# binary itself uses (owner.DefaultDir()). PIXEL_CLOUD_OWNER_DIR overrides it for this script
# only (the binary does not read it), so the script passes it to `sign` with -dir.
owner_dir="${PIXEL_CLOUD_OWNER_DIR:-$HOME/.config/pixel-cloud-owner}"
out_dir="$owner_dir/out"
mkdir -p "$out_dir"

# Build tag: git short hash of the current commit (e.g. a12f223f5bf1).
repo_dir="$(git rev-parse --show-toplevel)"
tag="$(git rev-parse --short=12 HEAD)"

# 1) Owner binary — the panel + CLI tool; not with "station": publish.sh runs from the panel.
[[ ${1:-} == station ]] || ( cd "$repo_dir" && go build -o "$owner_dir/pixel-cloud-owner" ./owner/cmd/pixel-cloud-owner )

# 2) Station binary, signed with the owner key, to a versioned target. It enrolls through the
# site: PIXEL_CLOUD_SITE, e.g. https://example.com; the site's certificate names the
# domain, not the VPS's address.
owner_pub="$(cat "$owner_dir/owner.pub")"
site="${PIXEL_CLOUD_SITE:?set PIXEL_CLOUD_SITE to the site, e.g. https://example.com}"
pkg=github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/install
(
	cd "$repo_dir"
	go build -trimpath \
		-ldflags "-s -w -X $pkg.ownerKey=$owner_pub -X $pkg.siteURL=$site" \
		-o "$out_dir/pixel-cloud-station-$tag" ./station-node/cmd
)

# 3) Signature next to the binary (signed by owner.key, in the owner directory).
"$owner_dir/pixel-cloud-owner" sign -dir "$owner_dir" "$out_dir/pixel-cloud-station-$tag"

echo "station: $out_dir/pixel-cloud-station-$tag (+ .sig), enrolls through $site"
[[ ${1:-} == station ]] || echo "owner:   $owner_dir/pixel-cloud-owner"
