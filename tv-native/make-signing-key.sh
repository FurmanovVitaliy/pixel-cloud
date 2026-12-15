#!/usr/bin/env bash
# Generates an Android TV release keystore and signing properties outside the repository,
# for use with ANDROID_SIGNING_PROPERTIES in deploy/vps/owner/publish.sh tv.
set -euo pipefail

owner_dir="${PIXEL_CLOUD_OWNER_DIR:-$HOME/.config/pixel-cloud-owner}"
mkdir -p "$owner_dir"
chmod 700 "$owner_dir"

keystore="$owner_dir/tv-release.jks"
props="$owner_dir/tv-signing.properties"
alias_name="${TV_KEY_ALIAS:-pixelcloud-tv}"

if [[ -e $keystore || -e $props ]]; then
  echo "already exists: $keystore or $props (refusing to overwrite)" >&2
  exit 1
fi

pass="$(openssl rand -base64 24 | tr -d '=+/')"

keytool -genkeypair \
  -v \
  -keystore "$keystore" \
  -storetype PKCS12 \
  -alias "$alias_name" \
  -keyalg RSA \
  -keysize 2048 \
  -validity 10000 \
  -storepass "$pass" \
  -keypass "$pass" \
  -dname "CN=PixelCloud TV, O=PixelCloud"

umask 077
cat > "$props" <<EOF
storeFile=$keystore
storePassword=$pass
keyAlias=$alias_name
keyPassword=$pass
EOF
chmod 600 "$keystore" "$props"

echo "created:"
echo "  keystore:   $keystore"
echo "  properties: $props"
echo "back them up offline; without them installed TV APKs cannot be updated in place."
