# Security architecture

> Purpose: document PixelCloud's trust boundaries, cryptographic identity, mTLS authorization, save sealing, and session sandboxing.
> Scope: technical security mechanisms across control plane, stations, clients, and owner tooling. For vulnerability reporting and operator responsibilities, see `../../SECURITY.md`.
> Status: CURRENT
> Verified against: `765ef27` (2026-12-08)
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
  owner[Owner PC: ca.key + owner.key] -- "signs certs & binaries" --> vps[VPS: leaf certs, LUKS, mTLS]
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

Inter-service gRPC uses mutual TLS with certificates issued by the owner's CA (`owner/internal/domain/pki/pki.go`). Each service certificate carries a single `spiffe://pixelcloud/<service>` URI SAN:

- `spiffe://pixelcloud/gateway`
- `spiffe://pixelcloud/hub`
- `spiffe://pixelcloud/auth`

`grpcapp.AllowCallers` (`common/utils/grpc/grpcapp/callers.go`) enforces per-method authorization on every gRPC call:

1. Extracts the verified client certificate chain from the TLS peer context.
2. Rejects certificates with zero or multiple `spiffe://pixelcloud/` URI SANs.
3. Allows `/grpc.health.v1.Health/` and reflection (when enabled) to any verified service certificate.
4. For all application RPCs, checks the caller's service name against an explicit per-method allowlist (`services/auth/internal/transport/grpcapi/callers.go` and `services/hub/internal/transport/grpcapi/access.go`). Any method omitted from the allowlist is denied with `codes.PermissionDenied`.

Admin gRPC listeners (`auth` on `44049`, `hub` on `44048`) bind only to `127.0.0.1` and require a client certificate signed by the owner's CA (`client_ca: /tls/ca.pem`), reached by the owner over SSH.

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

## Edge, network, and TURN protections

- **Firewall (`deploy/vps/host/nftables.conf`):** Default-drop input and forward chains. Public ingress is limited to `443/tcp` (Caddy), `51820/udp` (WireGuard), `3478` TCP/UDP and `49160–49259/udp` (coturn). SSH (`22/tcp`) is accepted only from `${OWNER_TUNNEL_ADDR}` over `wg0`.
- **Caddy (`deploy/vps/Caddyfile`):** Sends HSTS (`max-age=31536000`), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, and a strict `Content-Security-Policy` (`script-src 'self'`, `object-src 'none'`, `frame-ancestors 'none'`).
- **TURN (`deploy/vps/config/turnserver.conf`):** Uses time-limited HMAC credentials (`use-auth-secret`, 24h TTL), enforces bandwidth/connection quotas (`max-bps=2500000`, `user-quota=12`, `total-quota=200`), and blocks relaying to loopback, link-local, RFC1918/CGNAT, IPv6 ULA/link-local, and `${VPS_PUBLIC_ADDR}`.

## Code map

- `common/trust/trust.go` — `SignDocument`, `OpenDocument`, `StationCert`
- `common/trust/playerdata.go` — `PCA1` chunked `AES-256-GCM` sealing and key wrapping
- `common/utils/grpc/grpcapp/callers.go` — `AllowCallers`, `callerAllowed` SPIFFE enforcement
- `services/auth/internal/transport/grpcapi/callers.go` — auth RPC caller allowlist
- `services/hub/internal/transport/grpcapi/access.go` — hub RPC caller allowlist
- `station-node/internal/drivers/sandbox/docker/runner.go` — `runArgs` container sandbox flags
- `deploy/vps/host/nftables.conf` — VPS firewall rules
- `deploy/vps/config/turnserver.conf` — coturn ACLs and quotas
