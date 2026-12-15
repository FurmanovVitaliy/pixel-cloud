# Self-hosted PixelCloud (single Linux machine)

This directory runs the PixelCloud control plane (`postgres`, `redis-auth`, `redis-hub`, `auth`, `hub`, `gateway`, `caddy`) in Docker Compose and connects a native `station-node` on the same host.

See [`docs/deploy/self-hosted.md`](../../docs/deploy/self-hosted.md) for prerequisites, Steam mode setup, and troubleshooting.

## Quick start

```bash
cp deploy/self-hosted/.env.example deploy/self-hosted/.env
# Edit deploy/self-hosted/.env (set MODE, GAMES_DIR or STEAM_WEB_API_KEY + STEAM_LIBRARY_DIR)
./deploy/self-hosted/setup.sh --build-images
docker compose -f deploy/self-hosted/compose.yaml up -d
./deploy/self-hosted/state/bin/station-node -config ./deploy/self-hosted/state/config/station.yaml
```
