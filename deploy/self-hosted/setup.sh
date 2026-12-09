#!/usr/bin/env bash
set -euo pipefail

# Self-hosted PixelCloud setup: generates secrets and mTLS certificates under state/,
# renders service/station configs, builds the frontend bundle, and optionally builds
# local Docker images and station-node binary.

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
state="$here/state"

build_images=false
while [[ $# -gt 0 ]]; do
  case "$1" in
    --build-images) build_images=true; shift ;;
    -h|--help)
      cat <<'EOF'
Usage: deploy/self-hosted/setup.sh [--build-images]

Options:
  --build-images   Build local Docker images (auth, hub, gateway, session) and station-node binary.
EOF
      exit 0
      ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

for cmd in openssl envsubst mkcert docker; do
  command -v "$cmd" >/dev/null || { echo "missing required command: $cmd" >&2; exit 1; }
done

if [[ -f "$here/.env" ]]; then
  set -a
  # shellcheck source=/dev/null
  . "$here/.env"
  set +a
fi

export MODE="${MODE:-circle}"
export ENVIRONMENT="${ENVIRONMENT:-dev}"
export DOMAIN="${DOMAIN:-localhost}"
export HTTPS_BIND="${HTTPS_BIND:-127.0.0.1}"
export HTTPS_PORT="${HTTPS_PORT:-8443}"
export HUB_BIND="${HUB_BIND:-127.0.0.1}"
export HUB_PORT="${HUB_PORT:-44046}"
export REGISTRATION_OPEN="${REGISTRATION_OPEN:-true}"
export LIBRARY_PUBLIC="${LIBRARY_PUBLIC:-false}"
export GAMES_DIR="${GAMES_DIR:-}"
export STEAM_WEB_API_KEY="${STEAM_WEB_API_KEY:-}"
export STEAM_LIBRARY_DIR="${STEAM_LIBRARY_DIR:-}"
export IGDB_ID="${IGDB_ID:-}"
export IGDB_TOKEN="${IGDB_TOKEN:-}"
export GEOIP_DB_PATH="${GEOIP_DB_PATH:-}"
export RESEND_API_KEY="${RESEND_API_KEY:-}"
export MAIL_FROM="${MAIL_FROM:-PixelCloud <no-reply@localhost>}"
export GITHUB_CLIENT_ID="${GITHUB_CLIENT_ID:-}"
export GITHUB_CLIENT_SECRET="${GITHUB_CLIENT_SECRET:-}"
export TURN_ENABLED="${TURN_ENABLED:-false}"
export TURN_PORT="${TURN_PORT:-3478}"
export VIDEO_BITRATE="${VIDEO_BITRATE:-35000}"
export STATION_RTP_HOST="${STATION_RTP_HOST:-127.0.0.1}"
if [[ "$ENVIRONMENT" == "prod" ]]; then
  export STATION_GAME_USER="${STATION_GAME_USER:-$(id -u):$(id -g)}"
  export STATION_STEAM_NETWORK="${STATION_STEAM_NETWORK:-pixel-cloud-session}"
  export STATION_DEBUG_API="${STATION_DEBUG_API:-false}"
else
  export STATION_GAME_USER="${STATION_GAME_USER:-}"
  export STATION_STEAM_NETWORK="${STATION_STEAM_NETWORK:-bridge}"
  export STATION_DEBUG_API="${STATION_DEBUG_API:-true}"
fi
export AUTH_IMAGE="${AUTH_IMAGE:-pixel-cloud/auth:local}"
export HUB_IMAGE="${HUB_IMAGE:-pixel-cloud/hub:local}"
export GATEWAY_IMAGE="${GATEWAY_IMAGE:-pixel-cloud/gateway:local}"
export SESSION_IMAGE="${SESSION_IMAGE:-pixel-cloud/session:local}"
export TURN_SECRET="${TURN_SECRET:-}"

if [[ "$HTTPS_PORT" == "443" ]]; then
  export SITE_URL="https://${DOMAIN}"
else
  export SITE_URL="https://${DOMAIN}:${HTTPS_PORT}"
fi

if [[ "$MODE" == "steam" ]]; then
  export STEAM_RETURN_TO="${SITE_URL}/auth/steam-callback"
  export STEAM_REALM="${SITE_URL}"
  if [[ -z "$STEAM_LIBRARY_DIR" ]]; then
    echo "warning: MODE=steam without STEAM_LIBRARY_DIR set" >&2
  fi
else
  export STEAM_RETURN_TO=""
  export STEAM_REALM=""
fi

if [[ -n "$STEAM_LIBRARY_DIR" ]]; then
  export STATION_STEAM_LIBRARIES_YAML="['${STEAM_LIBRARY_DIR}']"
else
  export STATION_STEAM_LIBRARIES_YAML="[]"
fi

if [[ -n "$GAMES_DIR" ]]; then
  export STATION_CATALOGS_YAML="['${GAMES_DIR}']"
else
  mkdir -p "$state/games"
  export STATION_CATALOGS_YAML="['${state}/games']"
fi

export REPO_ROOT="$repo"
export STATE_DIR="$state"

mkdir -p "$state"/{ca,tls,config,frontend,bin,geoip,data/{postgres,redis-auth,redis-hub,saves,reports,caddy/data,caddy/config},station/{users,run}} /tmp/pcself-run

if [[ -n "$GEOIP_DB_PATH" ]]; then
  [[ -f "$GEOIP_DB_PATH" ]] || { echo "GEOIP_DB_PATH not found: $GEOIP_DB_PATH" >&2; exit 1; }
  cp "$GEOIP_DB_PATH" "$state/geoip/GeoLite2-City.mmdb"
  chmod 644 "$state/geoip/GeoLite2-City.mmdb"
  export GEOIP_CONTAINER_PATH="/geoip/GeoLite2-City.mmdb"
else
  export GEOIP_CONTAINER_PATH=""
fi

# 1. Persistent random secrets
if [[ ! -f "$state/secrets.env" ]]; then
  cat >"$state/secrets.env" <<EOF
POSTGRES_AUTH_PASSWORD=$(openssl rand -hex 24)
POSTGRES_ADMIN_PASSWORD=$(openssl rand -hex 24)
REDIS_AUTH_PASSWORD=$(openssl rand -hex 24)
REDIS_HUB_PASSWORD=$(openssl rand -hex 24)
APP_SECRET=$(openssl rand -base64 48 | tr -d '\n')
EMAIL_HMAC_KEY=$(openssl rand -base64 32 | tr -d '\n')
EMAIL_ENC_KEY=$(openssl rand -base64 32 | tr -d '\n')
TURN_SECRET=$(openssl rand -hex 24)
EOF
  chmod 600 "$state/secrets.env"
fi

set -a
# shellcheck source=/dev/null
. "$state/secrets.env"
set +a

printf '%s' "$POSTGRES_ADMIN_PASSWORD" >"$state/config/postgres-password"
chmod 600 "$state/config/postgres-password"

# 2. Local CA + mTLS certificates (idempotent)
if [[ ! -f "$state/tls/cert.pem" ]]; then
  CAROOT="$state/ca" mkcert -cert-file "$state/tls/cert.pem" -key-file "$state/tls/key.pem" \
    "$DOMAIN" localhost 127.0.0.1 >/dev/null 2>&1
fi
if [[ ! -f "$state/tls/ca.pem" ]]; then
  cp "$state/ca/rootCA.pem" "$state/tls/ca.pem"
fi

for svc in auth hub gateway; do
  if [[ ! -f "$state/tls/${svc}.pem" ]]; then
    CAROOT="$state/ca" mkcert -client -cert-file "$state/tls/${svc}.pem" -key-file "$state/tls/${svc}.key" \
      "$svc" localhost 127.0.0.1 "spiffe://pixelcloud/$svc" >/dev/null 2>&1
  fi
done
chmod 644 "$state/tls/"*.pem "$state/tls/"*.key

if [[ -n "$GITHUB_CLIENT_ID" ]] && [[ -n "$GITHUB_CLIENT_SECRET" ]]; then
  export GITHUB_CALLBACK="${SITE_URL}/auth/github-callback"
else
  export GITHUB_CALLBACK=""
fi

if [[ "$TURN_ENABLED" == "true" ]]; then
  export HUB_TURN_URLS_YAML="['turn:${DOMAIN}:${TURN_PORT}?transport=udp', 'turn:${DOMAIN}:${TURN_PORT}?transport=tcp']"
  export HUB_TURN_SECRET="$TURN_SECRET"
else
  export HUB_TURN_URLS_YAML="[]"
  export HUB_TURN_SECRET=""
fi

# 3. Render configs
render_template() {
  local src="$here/templates/$1"
  local dst="$state/config/$1"
  envsubst <"$src" >"$dst"
  chmod 644 "$dst"
}

for d in "$state/data/saves" "$state/data/reports"; do
  [[ -O "$d" ]] && chmod 777 "$d" || true
done

for f in auth.yaml hub.yaml gateway.yaml station.yaml redis-auth.conf redis-hub.conf turnserver.conf; do
  render_template "$f"
done

# 4. Build frontend static bundle
if [[ ! -f "$state/frontend/index.html" ]] || [[ "$build_images" == "true" ]]; then
  echo "Building frontend..."
  (cd "$repo/frontend" && npm ci && npm run build)
  rm -rf "${state:?}/frontend/"*
  cp -r "$repo/frontend/dist/"* "$state/frontend/"
fi

# 5. Optional local build of service Docker images, session image, and station-node
if [[ "$build_images" == "true" ]]; then
  if [[ ! -d "$repo/common/protos/gen-go" ]]; then
    echo "Generating protobuf code..."
    (cd "$repo" && make generate-proto)
  fi

  echo "Building auth, hub, gateway Docker images..."
  docker build -f "$repo/services/auth/Dockerfile" -t "$AUTH_IMAGE" "$repo"
  docker build -f "$repo/services/hub/Dockerfile" -t "$HUB_IMAGE" "$repo"
  docker build -f "$repo/services/gateway/Dockerfile" -t "$GATEWAY_IMAGE" "$repo"

  echo "Building session Docker image (target: $MODE)..."
  docker build --target "$MODE" -t "$SESSION_IMAGE" "$repo/station-node/docker/session"

  echo "Building station-node binary..."
  (cd "$repo/station-node" && go build -o "$state/bin/station-node" ./cmd)
fi

echo "Setup complete. Next:"
echo "  1. docker compose -f deploy/self-hosted/compose.yaml up -d"
echo "  2. $state/bin/station-node -config $state/config/station.yaml"
echo "  3. Open $SITE_URL"
