# Hub service

> Purpose: explain what `hub` owns, its three gRPC listeners, its Redis-backed multi-instance coordination, and its boundaries.
> Scope: `services/hub` only; cross-service sequences belong in `../flows/`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `services/hub/cmd/hub/**`
>   - `services/hub/internal/**`
> Related docs:
>   - `../architecture/runtime-topology.md`
>   - `../architecture/state-ownership.md`
>   - `../flows/station-lifecycle.md`
>   - `../flows/play-session.md`
>   - `../flows/command-dispatch.md`
>   - `../flows/webrtc-signaling.md`
>   - `../flows/game-library.md`
> Update triggers:
>   - `services/hub/**`
>   - changes to `hub.proto`, `admin.proto`, or `hub.yaml`

## Responsibility

`hub` is PixelCloud's central orchestrator. It manages station enrollment and live station registry, aggregates the game library (enriched with IGDB or Steam metadata), schedules and tracks play sessions, relays WebRTC signaling between clients and stations, issues time-limited TURN credentials, stores player device encryption keys and sealed save archives, and retains station failure reports.

## Boundaries

- **Owns:** station registry/enrollment, game library, play session routing/state, command & signaling buses, player device keys, sealed saves, players' touch gamepad layouts, session failure reports, TURN credential generation, and per-player play/key-change rate limits.
- **Does not own:** user passwords/JWT issuance (`auth`), HTTP/WebSocket termination (`gateway`), or game execution/encoding (`station-node`).
- **Callers:**
  - `gateway` (`spiffe://pixelcloud/gateway`) on `gateway_grpc` (`GameLibrary`, `GatewayHub`, `StationEnrollment`).
  - `station-node` (TLS over WireGuard, identified by tunnel address and registered name) on `grpc` (`StationNodeHub`).
  - `owner` (client cert signed by `ca.pem`) on `admin_grpc` (`admin.HubAdmin`).

## Process, ports and configuration

| Item | Value |
|---|---|
| Binary | `services/hub/cmd/hub` |
| Station gRPC listener | `${VPS_TUNNEL_ADDR}:44046` (WireGuard `wg0`, server-only TLS, private-network peers only) |
| Gateway gRPC listener | `127.0.0.1:44047` (mTLS, SPIFFE allowlist via `grpcapp.AllowCallers`) |
| Admin gRPC listener | `127.0.0.1:44048` (`admin_grpc`, loopback + `client_ca`) |
| Configuration | `config/source-hub.example.yaml`, `deploy/vps/config/hub.yaml`, `CONFIG_PATH` |
| Data stores | `redis-hub` (`127.0.0.1:6380`, ACL user `hub`), `/data/saves`, `/data/reports` |
| Health | gRPC Health (`grpc.health.v1.Health`) |

## Dependencies

- **`auth` (`127.0.0.1:44044`):** mTLS gRPC (`spiffe://pixelcloud/hub`, `5s` timeout) to verify player access/sessions, check passwords/recovery, and send account notifications.
- **`redis-hub` (`127.0.0.1:6380`):** stores station registry, game catalog, command bus, signaling bus, play session router, save grants, locks, and rate limits.
- **External (optional):** IGDB (`igdb.id`/`token`), Steam Store/API (game metadata, ownership, and per-game Steam playtime), SteamGridDB (`steamgriddb.api_key`) for transparent game title logos, and MaxMind GeoLite2 (`geoip.path`) for station/player distance estimation.

## State and data

- **`redis-hub`:** all live coordination state (stations, library, buses, session routing, rate limits) so multiple `hub` instances can share state without in-memory single-node affinity.
- **Disk (`/data/saves`, `/data/reports`):** sealed `PCA1` player save archives (`max_bytes: 2 GiB`, `keep_versions: 5`), each player's touch gamepad layouts (`/data/saves/touch-layouts/user_<id>.json`, a JSON object of at most 32 KiB the hub does not read; see `../engineering/touch-controls.md`) and station failure reports (`keep: 50` newest per station).

## Main flows

- `../flows/station-lifecycle.md`
- `../flows/command-dispatch.md`
- `../flows/play-session.md`
- `../flows/webrtc-signaling.md`
- `../flows/game-library.md`

## Failure modes and limits

- **Mode mismatch:** `hub.yaml` sets `mode: circle` or `mode: steam` for the whole deployment; switching modes requires rebuilding/publishing the station session image.
- **Station loss:** if a station stops heartbeating or drops its stream, `hub` marks it offline and cleans up active session routing.
- **Player rate limits:** enforced in Redis across all hub instances (`limits.plays_per_minute: 20`, `limits.key_changes_per_hour: 60`).
- **Unauthorized gRPC caller:** `gateway_grpc` rejects any method not explicitly listed in `services/hub/internal/transport/grpcapi/access.go` with `codes.PermissionDenied`.

## Code map

- `services/hub/cmd/hub` — main service binary
- `services/hub/internal/app` — `app.go` — wires Redis, auth client, domain services, and the three gRPC servers
- `services/hub/internal/transport/grpcapi` — `access.go` and handlers for `GatewayHub`, `GameLibrary`, `StationEnrollment`, `StationNodeHub`, `HubAdmin`
- `services/hub/internal/domain/` — `enroll`, `ice`, `library`, `play`, `playerkeys`, `reports`, `saves`, `stations`, `stats`, `steam`, `touchlayouts`
- `services/hub/internal/adapters/` — `redis`, `auth`, `geoip`, `igdb`, `imagecheck`, `steamapi`, `steamgriddb`, `steamigdb`, `steamstore`
