# Configuration and ports

> Purpose: document configuration files, strict production validation rules, and port assignments across all PixelCloud components.
> Scope: `config/`, `deploy/vps/config/`, `station-node/config/`, and `common/utils/confkit/`.
> Status: CURRENT
> Verified against: `765ef27` (2026-12-08)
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
| `station-node` | `/etc/pixel-cloud/station.yaml` (installed) | `station-node/config/local.example.yaml` |

## Strict validation and production checks

- **Strict YAML decoding:** `auth`, `hub`, `gateway`, and `station-node` reject unknown YAML keys at startup.
- **Production safety (`common/utils/confkit/prod.go`):** when `environment: prod` is set, `ProdIssues` refuses to start if secrets are empty, shorter than the minimum length, or equal to known development placeholders (`change_me`, `qwerty`, `secret`, `test`, `test-secret`, `password`, `postgres`, `redis`, `admin`).
- **`debug_api`:** `station-node` refuses to start if `debug_api.enabled: true` is set in `environment: prod`.

## Key configuration settings

- **`hub.yaml` `mode`:** `circle` (local folders) or `steam` (Steam libraries). Applies system-wide; changing it requires republishing the session image (`publish.sh session`).
- **`auth.yaml` `email.hmac_key` & `email.enc_key`:** 32-byte base64 keys. Losing `hmac_key` locks out all existing accounts.
- **`auth.yaml` `mail.resend_api_key` & `mail.from`:** required for sending email verification/reset codes in production.
- **`hub.yaml` `ice.turn_secret`:** must match `static-auth-secret` in `turnserver.conf`.
- **`station-node` `session.drivers`:** `sandbox: docker`, `input: uinput`, `media: vaapi`.

For the full port table, see [`../architecture/runtime-topology.md`](../architecture/runtime-topology.md#port-table).

## Verification

- Start services via Compose or `go run` and verify `GET /healthz` / `GET /readyz` on `gateway` and gRPC health checks on `auth` and `hub`.
- Run `scripts/smoke/smoke.sh` to validate local config wiring end to end.
