# Persistence contracts

> Purpose: document the PostgreSQL schema, Redis keyspaces, and on-disk archive formats owned by `auth` and `hub`.
> Scope: storage schemas and key formats; state ownership rules belong in `../architecture/state-ownership.md`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `services/auth/migrations/**`
>   - `services/auth/internal/adapters/redis/**`
>   - `services/hub/internal/adapters/redis/**`
>   - `common/trust/playerdata.go`
> Related docs:
>   - `../architecture/state-ownership.md`
>   - `../services/auth.md`
>   - `../services/hub.md`
> Update triggers:
>   - `services/auth/migrations/**`
>   - `services/auth/internal/adapters/redis/**`
>   - `services/hub/internal/adapters/redis/**`
>   - `common/trust/playerdata.go`

## Scope

Covers persistent and TTL-bound schemas in PostgreSQL (`sso`), `redis-auth` (`6379`), `redis-hub` (`6380`), and VPS save/report directories.

## PostgreSQL (`sso`, owned by `auth`)

Managed by `services/auth/cmd/migrator` (`services/auth/migrations/1..14`). Runtime role `auth` has row-level read/write privileges only.

| Table | Purpose | Key columns / notes |
|---|---|---|
| `users` | Player and admin accounts | `email_hmac` (indexed), `email_enc` (sealed), `steam_id_hmac` / `steam_id_enc`, `email_verified_at`, `password_derived` |
| `apps` | Registered client applications | App metadata (`secret` dropped in migration 5) |
| `invites` | Registration invite codes | Invite tokens and usage state (`used_by`/`used_at` dropped in migration 8) |
| `email_tokens` | Email verification and password reset codes | Bcrypt-hashed short-lived codes |

## Redis (`redis-auth`, port `6379`, owned by `auth`)

| Key pattern | Purpose | Notes |
|---|---|---|
| `server_session:app_id:<app>:user_id:<uid>:session_id:<sid>` | Active user session | TTL-bound; revocable individually or per user/app |
| `server_session_index:user_id:<uid>` | Index of a user's active sessions | Avoids keyspace scans on revocation/listing |
| `oauth_session:<provider>:<state>` | Short-lived OAuth CSRF state | Deleted on callback |
| Login limit & TV login keys | Failed login throttling and 5m TV login codes | Managed by `login_limit.go` and `tv_login.go` |

## Redis (`redis-hub`, port `6380`, owned by `hub`)

| Key / channel pattern | Purpose | Notes |
|---|---|---|
| `stations:known` & station keys | Station registry, enrollment, and heartbeats | Managed by `stations.go` / `station_registry.go` |
| `games:<id>:details`, `genres`, `trailers`, `screenshots` | Aggregated game catalog | Managed by `library.go` |
| `library:game:<id>:stations` (set), `library:station:<id>:games` (hash: game → source ID) | Which stations have which games | Managed by `library_links.go`; the legacy `games:<id>:stations` key is only deleted |
| `hub:cmd:station:<id>`, `hub:cmd:reply:<cmdID>` | Pub/sub command dispatch (`CommandBus`) | Managed by `command_bus.go` |
| Play session keys & `SignalingBus` channels | Active play session routing and WebRTC signaling | Managed by `signaling_bus.go` / `play_session_router.go` |
| Save grants, distributed locks, rate limits | Short-lived save transfer grants and per-player limits | Managed by `saves_grants.go`, `locks.go`, `limits.go` |

## Disk archives (`/data/saves`, `/data/reports`, owned by `hub`)

- **Saves (`/srv/pixel-cloud/saves`):** Chunked `PCA1` archives (`common/trust/playerdata.go`: `"PCA1"` + 8-byte archive ID + 4-byte length + `AES-256-GCM` 64 KiB chunks). Capped at `saves.max_bytes` (`2 GiB`) and `saves.keep_versions` (`5`).
- **Touch layouts (`/srv/pixel-cloud/saves/touch-layouts`):** one `user_<id>.json` per player, a JSON object of at most 32 KiB written by a single rename (`services/hub/internal/domain/touchlayouts/store.go`); inside the saves directory, so in its backup. A deleted account's `user_<id>.deleted` mark refuses it, and `saves.Store.Delete` removes it.
- **Reports (`/srv/pixel-cloud/reports`):** Failed session diagnostics uploaded via `PutSessionReport`, keeping the newest `reports.keep` (`50`) per station.

## Compatibility and versioning

- SQL changes are additive forward/down migrations in `services/auth/migrations/` tested by `migrations_test.go`.
- `PCA1` archive format is versioned by its 4-byte magic header (`"PCA1"`).

## Code map

- `services/auth/migrations/` — `1_init.up.sql` through `14_drop_recovery_hash.up.sql`
- `services/auth/internal/adapters/redis/` — `redis.go`, `refresh.go`, `login_limit.go`, `tv_login.go`
- `services/hub/internal/adapters/redis/` — `stations.go`, `library.go`, `command_bus.go`, `signaling_bus.go`, `saves_grants.go`, `locks.go`, `limits.go`
- `common/trust/playerdata.go` — `PCA1` save archive format
