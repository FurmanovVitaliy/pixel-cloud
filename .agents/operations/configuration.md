# Configuration and ports

> Purpose: document configuration files, strict production validation rules, and port assignments across all PixelCloud components.
> Scope: `config/`, `deploy/vps/config/`, `station-node/config/`, and `common/utils/confkit/`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Applies to: VPS + station, development
> Related docs:
>   - `../architecture/runtime-topology.md`
>   - `install.md`
> Update triggers:
>   - `config/**`
>   - `deploy/vps/config/**`
>   - `station-node/config/**`
>   - `common/utils/confkit/**`

## When to use

Configuring `auth`, `gateway`, `hub`, `station-node`, or `coturn` for production or local development.

## Configuration files

| Component | Production path (VPS / host) | Example template |
|---|---|---|
| `auth` | `/srv/pixel-cloud/config/auth.yaml` | `config/source-auth.example.yaml`, `deploy/vps/config/auth.yaml` |
| `gateway` | `/srv/pixel-cloud/config/gateway.yaml` | `config/source-gateway.example.yaml`, `deploy/vps/config/gateway.yaml` |
| `hub` | `/srv/pixel-cloud/config/hub.yaml` | `config/source-hub.example.yaml`, `deploy/vps/config/hub.yaml` |
| `redis-auth` / `redis-hub` | `/srv/pixel-cloud/config/redis-{auth,hub}.conf` | `deploy/vps/config/redis-{auth,hub}.conf` |
| `coturn` | `/srv/pixel-cloud/config/turnserver.conf` | `deploy/vps/config/turnserver.conf` |
| `station-node` | `/etc/pixel-cloud-station/config.yaml` (installed) | `station-node/config/local.example.yaml` |
| `demo` (guest showcase) | `/srv/pixel-cloud/config/demo.yaml` | `config/source-demo.example.yaml`, `deploy/vps/demo/demo.yaml` |
| the showcase's `station-node` | `/srv/pixel-cloud/demo-station/config.yaml` | `deploy/vps/demo/station.yaml` |

## Strict validation and production checks

- **Strict YAML decoding:** `auth`, `hub`, `gateway`, `demo` and `station-node` reject unknown YAML keys at startup.
- **`demo` in production:** refuses to start with `station.tls_enabled: false`, an empty `site_origin` or `behind_proxy: false`.
- **Production safety (`common/utils/confkit/prod.go`):** when `environment: prod` is set, `ProdIssues` refuses to start if secrets are empty, shorter than the minimum length, or equal to known development placeholders (`change_me`, `qwerty`, `secret`, `test`, `test-secret`, `password`, `postgres`, `redis`, `admin`).
- **`debug_api`:** `station-node` refuses to start if `debug_api.enabled: true` is set in `environment: prod`.

## Key configuration settings

- **`hub.yaml` `mode`:** `circle` (local folders) or `steam` (Steam libraries). Applies system-wide; changing it requires republishing the session image (`publish.sh session`).
- **`hub.yaml` `steamgriddb.api_key` & `timeout`:** optional SteamGridDB v2 Bearer token used when importing catalog games to fetch transparent title logos (`GameInfo.logo_url`); empty skips SteamGridDB lookups.
- **`auth.yaml` `email.hmac_key` & `email.enc_key`:** 32-byte base64 keys. Losing `hmac_key` locks out all existing accounts.
- **`auth.yaml` `mail.resend_api_key` & `mail.from`:** required for sending email verification/reset codes in production.
- **`hub.yaml` `ice.turn_secret`:** must match `static-auth-secret` in `turnserver.conf`.
- **`station-node` `session.drivers`:** `sandbox: docker`, `input: uinput`, `media: vaapi` (GPU) or `media: software` (CPU H.264 under Xvfb; no H.265/AV1).
- **`auth.yaml` `registration.open`:** `false` (default) requires an invite for a new account; the site reads the mode from `GET /auth/registration`. The operator chooses it in every environment, `prod` included.
- **`demo.yaml`:** `site_origin` (the site's origin; another is refused), `behind_proxy`, `stun_urls` (STUN only), `limits.session_duration` (5m), `limits.disconnect_timeout` (15s), `limits.plays_per_minute` (5 per client address; 0 is no limit), `limits.signaling_messages_per_second` and `signaling_message_burst`, and `games` (the catalog's cards: `match` is a part of the station's game name or folder). `http_server` (`127.0.0.1:8090`) and `station` (`127.0.0.1:44050`, TLS) must match the Caddyfile and the station's `hub_client.target`.
- **`pixel-cloud.env` `COMPOSE_PROFILES`, `DEMO_ICE_MIN_PORT`, `DEMO_ICE_MAX_PORT`:** `COMPOSE_PROFILES=demo` runs the guest showcase's service; the `DEMO_ICE_*` range is its station's UDP, opened from the internet by `setup-host.sh` (required with the profile). Empty: the showcase is off and the ports stay closed.
- **`hub.yaml` `library`:** retired. The game library (`GET /games`, `GET /games/{id}`) is for logged-in players only. A config written before that still has `library.public` loads, and the hub logs a warning naming the key (`services/hub/internal/config/config.go — Retired`).
- **`hub.yaml` `demo`:** retired. The guest showcase is a service of its own (`services/demo`); a `demo` section of a hub that served it is passed over the same way, with a warning.

For the full port table, see [`../architecture/runtime-topology.md`](../architecture/runtime-topology.md#port-table).

## Verification

- Start services via Compose or `go run` and verify `GET /healthz` / `GET /readyz` on `gateway` and gRPC health checks on `auth` and `hub`.
- Run `scripts/smoke/smoke.sh` to validate local config wiring end to end.
