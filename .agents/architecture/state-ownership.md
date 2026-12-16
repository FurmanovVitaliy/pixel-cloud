# State ownership

> Purpose: define which component owns each piece of persistent and ephemeral state, where it lives, and what happens on restart or failure.
> Scope: PostgreSQL, Redis instances, VPS filesystem, station local state, client storage, and owner backups. Not covered: detailed SQL schemas or Redis payload formats (see `../contracts/persistence.md`).
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `services/auth/migrations/**`
>   - `services/auth/internal/adapters/postgres/**`
>   - `services/auth/internal/adapters/redis/**`
>   - `services/hub/internal/adapters/redis/**`
>   - `services/hub/internal/domain/saves/**`
>   - `services/hub/internal/domain/reports/**`
>   - `station-node/internal/domain/saves/**`
>   - `owner/internal/adapters/ownerdir/**`
> Related docs:
>   - `overview.md`
>   - `runtime-topology.md`
>   - `security.md`
> Update triggers:
>   - `services/auth/migrations/**`
>   - `services/hub/internal/adapters/redis/**`
>   - new persistent store or Redis keyspace

## Overview

PixelCloud splits state across isolated stores by service boundary. No two services share a database or a Redis instance: `auth` owns PostgreSQL and `redis-auth`, `hub` owns `redis-hub` and the sealed saves/reports directories, `station-node` holds only ephemeral session state, and `owner` holds the root keys and encrypted backups on the operator's PC.

## Ownership matrix

| State | Owner | Store / Location | Lifetime | Multi-instance safe |
|---|---|---|---|---|
| Accounts, apps, invites, email tokens | `auth` | PostgreSQL (`sso` DB) | Persistent | Yes (single writer role `auth`) |
| Auth sessions, refresh tokens, OAuth state, login limits, TV login codes | `auth` | `redis-auth` (`6379`) | TTL-bound / revocable | Yes |
| Station registry, enrollment state, heartbeats | `hub` | `redis-hub` (`6380`) | Ephemeral + TTL | Yes (Redis-backed) |
| Aggregated game library & IGDB/Steam links | `hub` | `redis-hub` (`6380`) | Rebuilt from station reports | Yes |
| Play session routing, command bus, signaling bus, locks, rate limits | `hub` | `redis-hub` (`6380`) | Ephemeral / per-session | Yes (enables multi-instance hub) |
| Sealed player save archives | `hub` | VPS disk (`/srv/pixel-cloud/saves`) | Persistent (`keep_versions: 5`) | Single shared volume |
| Touch gamepad layouts | `hub` (copy in the browser's `localStorage`) | VPS disk (`/srv/pixel-cloud/saves/touch-layouts`) | Persistent, one copy per player | Single shared volume |
| Station failure reports | `hub` | VPS disk (`/srv/pixel-cloud/reports`) | Persistent (`keep: 50` / station) | Single shared volume |
| Session container & active player save dir | `station-node` | Station local disk | **Ephemeral** (duration of play session) | Per-station |
| Station identity key, DTLS cert, `StationCert`, WireGuard key | `station-node` | Station local disk | Persistent until re-enroll/revoke | Per-station |
| Auth cookies (`HttpOnly`, `Secure`) | `gateway` / client | Browser / TV HTTP stack | Session / refresh TTL | N/A |
| Player device encryption keys | `frontend` / `tv-native` | Browser IndexedDB (WebCrypto) / Android Keystore | Persistent on device | Per-device |
| Root CA (`ca.key`), `owner.key`, service configs, restic backups | `owner` | Owner's PC | Persistent (offline-capable) | Single operator root |

## Service-by-service details

### Auth (`services/auth`)

- **PostgreSQL (`sso`):** Schema managed by `auth-migrate` (`services/auth/migrations/`). Tables: `users`, `apps`, `invites`, `email_tokens`. Emails are stored sealed (`enc_key`) and indexed via HMAC (`hmac_key`); passwords and email codes are bcrypt-hashed. At runtime `auth` connects as the `auth` role, which only has row-level read/write access on its tables.
- **Redis (`redis-auth`):** Dedicated Redis 7.4 instance with ACL user `auth` and AOF persistence. Stores active user sessions (`server_session:app_id:<app>:user_id:<uid>:session_id:<sid>`, `server_session_index:user_id:<uid>`), refresh token state, OAuth CSRF states (`oauth_session:<provider>:<state>`), failed login counters, and short-lived TV login codes.

### Hub (`services/hub`)

- **Redis (`redis-hub`):** Dedicated Redis 7.4 instance with ACL user `hub`. Stores:
  - Station registry and enrollment state (`stations:*`, `stations:known` index so nothing walks the keyspace).
  - Game catalog (`games:<id>:details`, `games:<id>:genres`, `games:<id>:trailers`, `games:<id>:screenshots`) and the game–station index (`library:game:<id>:stations`, `library:station:<id>:games`).
  - Cross-instance coordination: `play_session_router`, `command_bus`, `signaling_bus`, distributed `locks`, `saves_grants`, and per-player rate `limits`.
- **Filesystem (`/data/saves`, `/data/reports`):**
  - **Saves:** Player save archives sealed in `PCA1` format (`common/trust/playerdata.go`), capped by `saves.max_bytes` (default `2 GiB`) with up to `saves.keep_versions` (default `5`) retained per player.
  - **Reports:** Station failure reports (`keep: 50` newest per station), viewable in the owner panel.

### Station (`station-node`)

- **Ephemeral player data:** Before a session starts, `station-node` fetches the player's save archive from `hub` (if present), unpacks it into the session's user directory, and syncs/seals changes back to `hub` when the session ends or checkpoints. Local player data does not survive session teardown.
- **Station credentials:** Holds its own Ed25519 identity key, persistent DTLS certificate, and the owner-signed `StationCert`.

### Owner (`owner`)

- **Owner directory:** Holds `ca.key`, `owner.key`, issued certificates, WireGuard peer configurations, and copies of `auth.yaml` / `hub.yaml` / `gateway.yaml`.
- **Backups:** Pulled over SSH from the VPS and encrypted locally with `restic`. Service configs and private keys on the VPS are excluded from the VPS-side backup because the owner's PC already holds them.

## Invariants

- **No shared Redis or DB:** `auth` and `hub` never read or write each other's Redis or PostgreSQL. Cross-service queries go over mTLS gRPC.
- **No keyspace scans:** `hub` maintains explicit index sets (such as `stations:known`) in `redis-hub` instead of `KEYS`/`SCAN` over arbitrary keys.
- **Player saves are sealed at rest on the VPS:** Once a player registers at least one device key, `hub` only stores sealed `PCA1` archives wrapped for the player's devices.
- **Station has no authoritative state:** Losing a gaming PC loses no accounts, no player saves (outside an active unsynced session), and no global catalog.

## Code map

- `services/auth/migrations/` — SQL migrations for `users`, `apps`, `invites`, `email_tokens`
- `services/auth/internal/adapters/redis/` — `redis.go`, `refresh.go`, `login_limit.go`, `tv_login.go` — auth Redis state
- `services/hub/internal/adapters/redis/` — `stations.go`, `library.go`, `command_bus.go`, `signaling_bus.go`, `play_session_router.go`, `saves_grants.go`, `locks.go`, `limits.go`
- `services/hub/internal/domain/saves/` — `store.go`, `grants.go` — save archive storage and grants
- `common/trust/playerdata.go` — `PCA1` chunked AES-256-GCM save sealing
