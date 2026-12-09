# Deploy PixelCloud on one machine

> Purpose: run the full PixelCloud stack (control plane and station) on a single Linux machine.
> Scope: single-machine Docker Compose deployment (`deploy/self-hosted/`) with a native `station-node` on the host, plus `scripts/smoke/smoke.sh` for contributor/CI evaluation.
> Status: CURRENT — verified for local `deploy/self-hosted/` (`mode: steam` with OpenTelemetry) and `scripts/smoke/smoke.sh` (`mode: circle`).
> Verified against: `23d04f7` (2026-12-08)
> Applies to: self-hosted (single Linux machine with GPU, local or public-IP DC)
> Primary code paths:
>   - `deploy/self-hosted/**`
>   - `scripts/smoke/**`
>   - `config/**`
>   - `station-node/config/**`
> Related docs:
>   - [`vps.md`](vps.md)
>   - [`../../deploy/self-hosted/README.md`](../../deploy/self-hosted/README.md)
>   - [`../../scripts/smoke/README.md`](../../scripts/smoke/README.md)
>   - [`../../station-node/README.md`](../../station-node/README.md)
>   - [`../../README.md`](../../README.md)
> Update triggers:
>   - `deploy/self-hosted/**`
>   - `scripts/smoke/**`

> [!CAUTION]
> The station is not a trusted environment. Run it only on hardware you control, and read the
> [security notice](../../README.md#security-notice) before exposing a deployment to players.

## What you need

- A Linux machine with:
  - Docker usable without `sudo`
  - An AMD or Intel GPU with VA-API at `/dev/dri/renderD128`
  - Write access to `/dev/uinput` for your user
  - Go (`1.27.4`), `mkcert`, `openssl`, `envsubst`, and `jq`
  - Internet access (the station queries `ip-api.com` for geolocation before registering, unless configured otherwise)
- For an internet-facing single-host deployment: a public IPv4 address, a domain pointing to it, and the prerequisites in [`vps.md`](vps.md).

## Option A: Single-machine Docker Compose (`deploy/self-hosted/`)

This runs the control plane (`postgres`, `redis-auth`, `redis-hub`, `auth`, `hub`, `gateway`, and `caddy` serving the built `frontend`) in an isolated Docker Compose bridge network (`pixelcloud`), while `station-node` runs natively on the host with direct access to Docker, `/dev/dri/renderD128`, `/dev/uinput`, and WebRTC UDP ports.

### 1. Configure `.env`

```bash
cp deploy/self-hosted/.env.example deploy/self-hosted/.env
```

- **Circle mode:** set `MODE=circle` and `GAMES_DIR=/path/to/your/games`.
- **Steam mode:** set `MODE=steam`, `STEAM_WEB_API_KEY=<your key>`, and `STEAM_LIBRARY_DIR=/path/to/Steam`.
- **Optional IGDB metadata:** set `IGDB_ID` and `IGDB_TOKEN` for game covers and descriptions (otherwise games keep the names reported by `station-node`).
- **Optional GeoIP:** set `GEOIP_DB_PATH=/path/to/GeoLite2-City.mmdb` to enable GeoIP station selection and session location metadata.
- **Optional OpenTelemetry (Jaeger):** set `OTEL_EXPORTER_OTLP_ENDPOINT=http://jaeger:4317` (OTLP gRPC) and pass `--profile telemetry` to `docker compose`.
- **Public domain / DC with public IP:** set `DOMAIN=play.example.com`, `HTTPS_BIND=0.0.0.0`, `HTTPS_PORT=443`, `CADDYFILE=./Caddyfile.public`, `ENVIRONMENT=prod`, `REGISTRATION_OPEN=false`, `RESEND_API_KEY`, `MAIL_FROM`, `STATION_RTP_HOST=<public IP>`, and `TURN_ENABLED=true` (passing `--profile turn` for `coturn`). Optional tuning: `LIBRARY_PUBLIC`, `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`, `VIDEO_BITRATE`, `STATION_GAME_USER`, `STATION_STEAM_NETWORK`, `STATION_DEBUG_API`.
- **Custom TLS/mTLS certificates (optional):** place your own `ca.pem`, `cert.pem`, `key.pem`, `auth.{pem,key}`, `hub.{pem,key}`, and `gateway.{pem,key}` into `deploy/self-hosted/state/tls/` before running `setup.sh` (see [`../../deploy/self-hosted/state/README.md`](../../deploy/self-hosted/state/README.md)); otherwise `setup.sh` generates a local CA and certificates via `mkcert`.

### 2. Generate configs, certificates, and build

```bash
./deploy/self-hosted/setup.sh --build-images
```

`setup.sh` generates persistent secrets and mTLS certificates under `deploy/self-hosted/state/`, builds `frontend/dist`, builds the `auth`/`hub`/`gateway`/`session` Docker images, and compiles `station-node`. (Note: `station-node` requires at least one entry in `scanner_search.catalogs` even in `steam` mode; `setup.sh` creates an empty `state/games` folder when `GAMES_DIR` is unset.)

### 3. Start the stack and station

```bash
docker compose --env-file deploy/self-hosted/.env -f deploy/self-hosted/compose.yaml up -d
./deploy/self-hosted/state/bin/station-node -config ./deploy/self-hosted/state/config/station.yaml
```

Open `https://localhost:8443` (or `https://$DOMAIN`). If you enabled `--profile telemetry`, Jaeger UI is at `http://127.0.0.1:16686`.

## Option B: Contributor / CI loopback stack (`scripts/smoke/smoke.sh`)

This is the fastest way to bring up the entire stack (`postgres`, `redis-auth`, `redis-hub`, `auth`, `hub`, `gateway`, and `station-node`) on `127.0.0.1` for local evaluation or testing without touching `systemd`, `/etc`, or host firewall rules.

### Steps

1. **Bring up the stack with your games directory (circle mode):**

   ```bash
   SMOKE_GAMES_DIR=/path/to/your/games scripts/smoke/smoke.sh up
   ```

   If you omit `SMOKE_GAMES_DIR`, `smoke.sh` puts Wine Notepad in `.smoke/games/notepad` so you can still verify video and input end to end.

2. **Check the running stack:**

   `smoke.sh up` builds the services and session image (`station-node/docker/session`, target `circle`), starts `postgres` and `redis` in Docker, runs `auth`, `hub`, `gateway`, and `station-node` as host processes, and waits until the station registers with `hub`.

   Default loopback ports (overridable via environment variables or `.smoke/env`):

   | Component | Default loopback address |
   |---|---|
   | `gateway` | `127.0.0.1:28000` |
   | `auth` (gRPC) | `127.0.0.1:24044` |
   | `hub` (station / gateway gRPC) | `127.0.0.1:24046` / `127.0.0.1:24047` |
   | `station-node` debug API | `127.0.0.1:28080` |
   | `postgres` / `redis-auth` / `redis-hub` | `127.0.0.1:25432` / `26379` / `26380` |

3. **Stop the stack when done:**

   ```bash
   scripts/smoke/smoke.sh down
   ```

   Pass `down --wipe` to also drop the throwaway database state.

### Verification

Run the automated end-to-end player path (creates an invite, registers, confirms email, logs in, starts a session, checks WebRTC video frames and virtual gamepad input, and stops the session):

```bash
SMOKE_GAMES_DIR=/path/to/your/games SMOKE_GAME="<game name>" scripts/smoke/smoke.sh all
```

Or omit `SMOKE_GAMES_DIR` and `SMOKE_GAME` to test with Wine Notepad:

```bash
scripts/smoke/smoke.sh all
```

### Troubleshooting

| Symptom | Cause | Action |
|---|---|---|
| Station fails VA-API or `/dev/uinput` check | Missing GPU render node or `/dev/uinput` permissions | Verify `/dev/dri/renderD128` and uinput group/udev permissions |
| Smoke run fails mid-test | Service or container startup error | Inspect `.smoke/runs/<UTC time>/` (`last-session-logs/session.log`, service logs, station reports) |
| Port conflict on `127.0.0.1` | Another local instance is bound | Override `SMOKE_*_PORT` in `.smoke/env` (see `scripts/smoke/README.md`) |

## Known notes

- **Non-root container UIDs:** `auth`, `hub`, and `gateway` run as UID `10001`, and `redis` runs as UID `999`. `setup.sh` sets `0644` on mounted config/key files in `deploy/self-hosted/state/` and `0777` on `state/data/saves` and `state/data/reports` so Compose works without `sudo`.
- **Unix socket path length:** Linux `AF_UNIX` paths are limited to 107 bytes; `templates/station.yaml` sets `session.socket_dir: /tmp/pcself-run` so long repository paths do not exceed the limit.
- **Invites and email confirmation:** `/register` in the frontend currently requires an invite code even when `REGISTRATION_OPEN=true` (create one with `docker compose --env-file deploy/self-hosted/.env -f deploy/self-hosted/compose.yaml exec auth /app/invite -admin`). When `mail.resend_api_key` is empty (`ENVIRONMENT=dev`), confirmation codes are printed to `auth` container logs.
- **Telemetry:** `auth`, `hub`, and `gateway` export OTLP over gRPC (`:4317`). `jaegertracing/all-in-one` accepts traces only (not OTLP metrics).
- **Steam mode on `smoke.sh`:** `smoke.sh` targets `circle` mode (`SMOKE_SESSION_IMAGE` defaults to target `circle`); use Option A (`deploy/self-hosted/`) for `steam` mode.

## Next steps

- For a production VPS + home station setup, use [`vps.md`](vps.md).
- For configuration details and strict production checks, see [`../../.agents/operations/configuration.md`](../../.agents/operations/configuration.md).
