# Security architecture

> Purpose: document PixelCloud's trust boundaries, cryptographic identity, service and station authentication, save sealing, and session sandboxing.
> Scope: technical security mechanisms across control plane, stations, clients, and owner tooling. For vulnerability reporting and operator responsibilities, see `../../SECURITY.md`.
> Status: CURRENT
> Verified against: `f0d51e2` (2026-12-11)
> Primary code paths:
>   - `common/trust/**`
>   - `common/utils/grpc/grpcapp/callers.go`
>   - `services/auth/internal/transport/grpcapi/callers.go`
>   - `services/hub/internal/transport/grpcapi/access.go`
>   - `station-node/internal/drivers/sandbox/docker/runner.go`
>   - `deploy/vps/host/nftables.conf`
>   - `deploy/vps/config/turnserver.conf`
> Related docs:
>   - `overview.md`
>   - `runtime-topology.md`
>   - `../../SECURITY.md`
> Update triggers:
>   - `common/trust/**`
>   - `common/utils/grpc/grpcapp/**`
>   - `station-node/internal/drivers/sandbox/**`
>   - `deploy/vps/host/nftables.conf`

## Overview

PixelCloud's security model assumes that **the browser/TV, the VPS, the station, and the game container do not trust each other**. The **owner's PC** is the only trusted machine.

## Trust boundaries

```mermaid
flowchart LR
  owner[Owner PC: ca.key + owner.key] -- "signs certs & binaries" --> vps[VPS: leaf certs, LUKS, service mTLS]
  owner -- "approves & signs StationCert" --> station[Station: untrusted PC]
  client[Browser / TV: device keys] <-- "WebRTC verified by StationCert" --> station
  client -- "HTTPS + Same-Origin" --> vps
  station -- "docker run (sandbox)" --> game[Game container: untrusted]
```

| Component | Trust assumption | Enforcement |
|---|---|---|
| **Owner's PC** | Trusted root | Holds `ca.key` and `owner.key`; never uploaded to VPS or stations. |
| **VPS** | May be compromised (root on VPS is an accepted risk) | Encrypted with LUKS (`/srv/pixel-cloud`); swap and core dumps disabled; volatile journal; no `owner.key`/`ca.key`; player saves sealed under device keys. |
| **Station** | **Not trusted** | Only runs on operator-controlled hardware; sees active session data and (in Steam mode) Steam session while playing; cannot impersonate another station or access other players' saves. |
| **Game container** | **Not trusted** | Runs unprivileged with dropped capabilities, `no-new-privileges`, PID/memory limits, and network isolation (circle mode). |
| **Browser / TV** | Untrusted input | Server-side validation, `HttpOnly` + `Secure` cookies, same-origin checks, strict CSP in Caddy. |

## Service-to-service mTLS and method authorization

The control-plane services (`gateway`, `hub`, `auth`) call each other over mutual TLS with certificates issued by the owner's CA (`owner/internal/domain/pki/pki.go`) when `tls.ca` is set, as it is in the VPS deployment. Each service certificate carries a single `spiffe://pixelcloud/<service>` URI SAN:

- `spiffe://pixelcloud/gateway`
- `spiffe://pixelcloud/hub`
- `spiffe://pixelcloud/auth`

`grpcapp.AllowCallers` (`common/utils/grpc/grpcapp/callers.go`) enforces per-method authorization on two listeners: `auth`'s main `grpc` listener and `hub`'s `gateway_grpc` listener. On each call it:

1. Extracts the verified client certificate chain from the TLS peer context.
2. Rejects certificates with zero or multiple `spiffe://pixelcloud/` URI SANs.
3. Allows `/grpc.health.v1.Health/` and reflection (when enabled) to any verified service certificate.
4. For all application RPCs, checks the caller's service name against an explicit per-method allowlist (`services/auth/internal/transport/grpcapi/callers.go` and `services/hub/internal/transport/grpcapi/access.go`). Any method omitted from the allowlist is denied with `codes.PermissionDenied`.

Admin gRPC listeners (`auth` on `44049`, `hub` on `44048`) bind only to `127.0.0.1` and require a client certificate signed by the owner's CA (`client_ca: /tls/ca.pem`), reached by the owner over SSH. They do not apply a caller allowlist: any certificate from that CA reaches every admin RPC.

## Station-to-hub authentication

Stations do not present a client certificate. `station-node` opens a TLS connection to `hub`'s `grpc` listener (`${VPS_TUNNEL_ADDR}:44046`) and verifies the hub's certificate against `hub_ca` received at enrollment (`station-node/internal/app/app.go`). The listener is built with `grpcapp.New`, not `NewMutualTLS`, and has no `AllowCallers` rules (`services/hub/internal/app/app.go`). A station is authenticated by the network and by its registration:

1. The listener accepts only loopback and private-network peers (`PrivateNetworkOnly`); stations reach it only as WireGuard peers that the owner added on acceptance.
2. The hub refuses a caller whose tunnel address is banned (`WithBanned`).
3. A station is known by the name it registered with and the tunnel address it registered from; calls naming a station from another address are refused (`CheckStationCaller` in `services/hub/internal/domain/stations/lifecycle.go`, `savesAllowed` in `services/hub/internal/transport/grpcapi/station.go`).

The WireGuard peer key is therefore the station's transport credential. The owner-signed `StationCert` (below) is what clients use to authenticate a station end to end.

## Owner signatures and station identity

`common/trust/trust.go` defines `Signed` documents (base64 body + Ed25519 signature by `owner.key`):

- **`StationCert`:** Binds a station's `name`, Ed25519 `identity` public key, persistent WebRTC DTLS `fingerprint` (`sha-256 ...`), and `trusted` flag (whether the station may retain a player's Steam sign-in across sessions). The browser verifies `StationCert` against the owner's public key before trusting a station's WebRTC offer, preventing a compromised VPS from substituting a rogue station or DTLS fingerprint.
- **Binary & APK signatures:** Station binaries, session image digests, and Android TV APKs are signed with `owner.key` and verified before self-update.

## Player data sealing (`PCA1`)

`common/trust/playerdata.go` seals player save archives in chunks before they are stored on the hub:

- **Format:** `PCA1` header + 8-byte random archive ID, followed by 64 KiB chunks sealed with `AES-256-GCM`.
- **Integrity binding:** Each chunk's nonce combines the archive ID and chunk index; AAD binds the player ID, archive version, chunk index, and last-chunk flag to prevent reordering, truncation, or cross-player/rollback substitution.
- **Key wrapping:** Once a player registers at least one device key (browser WebCrypto / Android Keystore), the session data key `K_d` is wrapped for the player's device keys so the VPS cannot read save contents at rest.

## Game session container sandbox

`station-node/internal/drivers/sandbox/docker/runner.go` runs each play session in an ephemeral Docker container (`--rm`):

- **Common controls:** `--cap-drop ALL`, `--security-opt no-new-privileges`, dedicated UID (`--user`), `--pids-limit`, and `--memory` limits.
- **Circle mode (locked):** `--read-only` root filesystem with `--tmpfs /tmp` and no network access.
- **Steam mode:** Requires a writable root filesystem and its own Docker network with a seccomp profile; AppArmor and system-path confinement are disabled because Steam requires them.
- **Shared shader cache:** every session of a station, of any player and any game, mounts the station's `shader-cache` directory (next to `users_dir`) read-write at `~/.cache/pixel-cloud-shaders` and points Mesa at it (`MESA_SHADER_CACHE_DIR`) and, in `steam` mode, vkd3d-proton at a folder per Steam app in it (`VKD3D_SHADER_CACHE_PATH`). See [`ADR-0008`](../decisions/ADR-0008-station-wide-shader-cache.md). It is the only directory sessions of different players write in common: code running in one session can put compiled shader code there that a later session's game loads. The cache is never archived with player data and never leaves the station.

## Edge, network, and TURN protections

- **Firewall (`deploy/vps/host/nftables.conf`):** Default-drop input and forward chains. Public ingress is limited to `443/tcp` (Caddy), `51820/udp` (WireGuard), `3478` TCP/UDP and `49160–49259/udp` (coturn), and with the guest showcase its station's `DEMO_ICE_MIN_PORT`–`DEMO_ICE_MAX_PORT/udp`. SSH (`22/tcp`) is accepted only from `${OWNER_TUNNEL_ADDR}` over `wg0`.
- **Caddy (`deploy/vps/Caddyfile`):** Sends HSTS (`max-age=31536000`), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, and a strict `Content-Security-Policy` (`script-src 'self'`, `object-src 'none'`, `frame-ancestors 'none'`).
- **TURN (`deploy/vps/config/turnserver.conf`):** Uses time-limited HMAC credentials (`use-auth-secret`, 24h TTL), enforces bandwidth/connection quotas (`max-bps=2500000`, `user-quota=12`, `total-quota=200`), and blocks relaying to loopback, link-local, RFC1918/CGNAT, IPv6 ULA/link-local, and `${VPS_PUBLIC_ADDR}`.

## Guest showcase

The optional guest showcase (`services/demo`, compose profile `demo`, off by default) is the only
path that plays without an account. It is a service of its own, so a visitor reaches nothing of the
players' system:

- **Separate from the players:** `demo` connects to no other service: no `auth`, no `hub`, no Redis,
  no database. Its station connects to `demo` on loopback, never to `hub`, and is not in the
  owner's register; the home stations never see a visitor.
- **The visitor's token:** `POST /demo/api/play` returns a random 32-byte token; `demo` keeps only
  its SHA-256 and compares it in constant time (`services/demo/internal/domain/showcase`). The page
  passes it in the `GET /demo/api/signaling?token=` query, since a browser sets no headers on a
  WebSocket. A visitor's signaling always carries their own session id.
- **No player data:** the station's uploads of a visitor's data are thrown away, and it never gets
  any back; the station registers in `circle` mode, so no Steam sign-in is involved.
- **Limits:** one session at a time, ended `limits.session_duration` (5 minutes) after the bind and
  `limits.disconnect_timeout` (15 s) without its visitor; `limits.plays_per_minute` (5) starts per
  client address (an IPv4 address or an IPv6 /64, from Caddy's `X-Forwarded-For` only from
  loopback); a request from another `Origin` than `site_origin` is refused.
- **The station's listener:** TLS on loopback with the showcase's own certificate
  (`/srv/pixel-cloud/demo/station.pem`), made on the VPS and trusted by the showcase's station
  alone; it is not signed by the owner's CA, so it opens nothing of the players' system.
- **No relay:** visitors get the STUN servers of `stun_urls` only, never TURN credentials; the
  station's own UDP range (`DEMO_ICE_MIN_PORT`–`DEMO_ICE_MAX_PORT`) is opened in nftables, outside
  the tunnel only.
- **The sandbox:** the station runs the same locked container as circle mode (`network_mode: none`,
  read-only root, all capabilities dropped, its own unprivileged user `pixelcloud-demo-game`, PID and
  memory limits) under its own container prefix.
- **No `StationCert`:** the demo page does not verify the station (`frontend/src/features/play/model/usePlaySession.ts`).
  The showcase's station runs on the VPS, which serves the page itself, so a check would add no
  protection against the VPS; a visitor has no saves or account for a substituted station to read.

## Code map

- `common/trust/trust.go` — `SignDocument`, `OpenDocument`, `StationCert`
- `common/trust/playerdata.go` — `PCA1` chunked `AES-256-GCM` sealing and key wrapping
- `common/utils/grpc/grpcapp/callers.go` — `AllowCallers`, `callerAllowed` SPIFFE enforcement
- `services/auth/internal/transport/grpcapi/callers.go` — auth RPC caller allowlist
- `services/hub/internal/transport/grpcapi/access.go` — hub RPC caller allowlist
- `station-node/internal/drivers/sandbox/docker/runner.go` — `runArgs` container sandbox flags
- `deploy/vps/host/nftables.conf` — VPS firewall rules
- `deploy/vps/config/turnserver.conf` — coturn ACLs and quotas
- `services/demo/internal/domain/showcase` — the guest showcase's slot, token and limits
