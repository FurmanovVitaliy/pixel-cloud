# System overview

> Purpose: explain what PixelCloud's components do, how they are separated, and how calls flow between them.
> Scope: high-level architecture of the control plane, station, clients, and owner tooling. Not covered: detailed gRPC/HTTP schemas, deployment steps, or per-service internals.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `services/gateway/internal/**`
>   - `services/auth/internal/**`
>   - `services/hub/internal/**`
>   - `station-node/internal/**`
>   - `owner/internal/**`
>   - `frontend/src/**`
>   - `tv-native/`
>   - `common/trust/**`
> Related docs:
>   - `runtime-topology.md`
>   - `state-ownership.md`
>   - `security.md`
> Update triggers:
>   - addition or removal of a top-level service or client
>   - change in service boundaries or call directions

## Overview

PixelCloud separates **control plane** responsibilities (authentication, session orchestration, game catalog, WebRTC signaling, TURN relay) from **execution and media** (running the game, capturing video/audio, encoding, and streaming over WebRTC on the station).

The system supports two deployment modes configured on the hub and reflected in the station session image:

- **Circle mode** (default): streams DRM-free games installed in local folders on the station to invited players.
- **Steam mode** (optional): lets players link their Steam account, browse their Steam library, and play games they own on the station.

## Responsibilities and boundaries

| Component | Role | Owns | Does not own |
|---|---|---|---|
| **frontend** (`frontend/`) | Browser client (React/TypeScript) | UI, WebRTC player peer, gamepad/keyboard/mouse capture, player device keys in WebCrypto/IndexedDB | Server-side session state, station trust |
| **tv-native** (`tv-native/`) | Android TV client (Kotlin) | TV UI, QR/code sign-in, WebRTC player, device keys in Android Keystore, signed APK self-update | Server-side session state |
| **gateway** (`services/gateway/`) | Public HTTP/WebSocket edge behind Caddy | HTTP/WS routing, cookie-to-gRPC translation, CORS, origin checks, rate limiting | Accounts, tokens, game library, station state |
| **demo** (`services/demo/`, optional) | Guest showcase | One game slot for visitors without an account, the hub of its own station on the VPS, `/demo/api` | Accounts, players' data, the players' stations and library |
| **auth** (`services/auth/`) | Identity and session service | Accounts, invites, sessions, JWT access/refresh tokens, email verification, password reset, GitHub/Steam OAuth, TV login codes | Game library, station registry, play sessions |
| **hub** (`services/hub/`) | Orchestration and registry | Station registry, game library + IGDB metadata, play session lifecycle, WebRTC signaling relay, player device keys, sealed saves, session reports, TURN credentials | User passwords/tokens, game execution, media encoding |
| **station-node** (`station-node/`) | Gaming PC daemon and installer | Station enrollment/registration, Docker session containers, game library scanning, VA-API encoding, RTP-to-WebRTC streaming, uinput virtual gamepad, local save sync | Multi-player accounts, global catalog |
| **owner** (`owner/`) | Operator's local panel and CLI | Root CA & owner Ed25519 keys, station approval/revocation, service mTLS certs, WireGuard peer config, release signing, VPS SSH control & restic backups | Runtime request handling |

## How it works

```mermaid
flowchart LR
  client[Browser or Android TV] -- "HTTPS + WebSocket" --> caddy[Caddy]
  caddy -- "HTTPS (TLS, owner CA)" --> gateway[gateway]
  gateway -- "gRPC (mTLS)" --> auth[auth]
  gateway -- "gRPC (mTLS)" --> hub[hub]
  hub -- "gRPC (mTLS)" --> auth
  hub <-- "gRPC over WireGuard (TLS)" --> station[station-node]
  station -- "docker run" --> session[Game session container]
  session -- "RTP over Unix sockets" --> station
  client <-- "WebRTC (ICE/DTLS/SRTP)" --> station
  client -. "TURN relay fallback" .-> turn[coturn]
  station -. "TURN relay fallback" .-> turn
  owner[owner CLI/panel] -. "SSH + admin gRPC (mTLS)" .-> vps[VPS control plane]
```

### Call directions

1. **Clients -> Control plane:** Browsers and TV apps only talk to Caddy on `443/tcp`. Caddy serves the static frontend and proxies API/WebSocket routes (`/auth/*`, `/games/*`, `/play/*`, `/stations/*`) to `gateway`.
2. **Gateway -> Auth & Hub:** `gateway` translates HTTP/WebSocket requests into gRPC calls to `auth` and `hub` over mTLS (`spiffe://pixelcloud/gateway`).
3. **Hub -> Auth:** `hub` calls `auth` over mTLS (`spiffe://pixelcloud/hub`) for player/token validation and Steam account checks.
4. **Hub <-> Station:** `station-node` connects to `hub` over a WireGuard tunnel using TLS: it verifies the hub's certificate, and the hub identifies the station by its WireGuard tunnel address and registered name. The hub dispatches commands (create, start, pause, stop sessions; sync saves) and relays WebRTC signaling over Redis-backed buses so multiple hub instances can coordinate.
5. **Client <-> Station (Media):** Once signaling completes, `station-node` initiates the WebRTC peer connection to the client directly or via `coturn` when NAT traversal requires a relay.

## Invariants

- **Single public HTTP entry:** `gateway` (behind Caddy) is the only HTTP/WebSocket entry point for players. `auth`, `hub`, PostgreSQL, and Redis never accept direct public traffic.
- **mTLS between control-plane services:** gRPC between `gateway`, `hub` and `auth` uses certificates issued by the owner's CA with `spiffe://pixelcloud/<service>` URI SANs; `auth`'s main listener and `hub`'s gateway listener also enforce per-method caller allowlists (`common/utils/grpc/grpcapp`). Stations authenticate as WireGuard peers, not with certificates (see `security.md`).
- **Owner's PC is the trust root:** Signing keys (`owner.key`, `ca.key`) never leave the owner's PC. The VPS and stations only hold leaf certificates and public keys.
- **Station runs on trusted hardware only:** While a session runs, `station-node` handles player saves and (in Steam mode) Steam session data.

## Failure modes and limits

- **Hub/Station disconnect:** If a station drops its gRPC stream or stops heartbeating, the hub marks it offline and ends or cleans up active sessions on that station.
- **Direct WebRTC failure:** Players behind symmetric NATs fall back to `coturn` on the control plane; if TURN is unreachable or quota-exhausted, media setup fails.
- **Single media/platform target:** `station-node` currently supports Linux hosts with Docker, `/dev/uinput`, and VA-API GPUs (`amd`/`intel`).

## Code map

- `services/gateway/internal/app` — gateway HTTP server and gRPC client wiring
- `services/auth/internal/app` — auth gRPC server, Postgres, and Redis wiring
- `services/hub/internal/app` — hub gRPC servers, Redis buses, and domain services
- `station-node/internal/app` — station runtime, driver registry, and hub transport
- `owner/internal/app` — owner panel HTTP server and CLI commands
- `common/trust` — `trust.go` / `playerdata.go` — owner signatures, station certs, and save sealing
- `common/utils/grpc/grpcapp` — `callers.go` — SPIFFE-based gRPC method authorization
