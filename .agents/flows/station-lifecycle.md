# Station lifecycle flow

> Purpose: explain how a gaming PC enrolls as a station, receives owner approval and `StationCert`, connects over WireGuard, and stays registered with `hub`.
> Scope: enrollment, approval, registration, heartbeats, and revocation/banning; play sessions belong in `play-session.md`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `station-node/internal/install/**`
>   - `station-node/internal/transport/hub/station.go`
>   - `services/hub/internal/domain/enroll/enroll.go`
>   - `services/hub/internal/domain/stations/**`
>   - `owner/internal/domain/registry/**`
> Related docs:
>   - `../services/station-node.md`
>   - `../services/hub.md`
>   - `../services/owner.md`
>   - `../architecture/security.md`
> Update triggers:
>   - `services/hub/internal/domain/enroll/**`
>   - `station-node/internal/install/**`
>   - `station-node/internal/transport/hub/**`

## Trigger

An operator or invited player runs `sudo ./pixel-cloud-station install -code <install code>` on a Linux gaming PC, or an already-installed station boots and connects to `hub`.

## Participants

| Participant | Role in the flow |
|---|---|
| `station-node` | Generates keys, enrolls via HTTPS, configures WireGuard/systemd, registers over TLS gRPC inside the tunnel, and sends heartbeats |
| `gateway` | Proxies `CreateInstallCode`, `Enroll`, and `EnrollStatus` to `hub` |
| `hub` | Validates install codes, tracks pending enrollment, stores live station state in `redis-hub` |
| `owner` | Reviews pending enrollments, allocates a WireGuard tunnel IP, signs `StationCert`, or revokes/bans a station |

## Sequence

```mermaid
sequenceDiagram
  participant P as Player / Operator
  participant G as gateway
  participant H as hub
  participant S as station-node
  participant O as owner
  P->>G: POST /stations/install-code
  G->>H: CreateInstallCode
  H-->>P: install code
  P->>S: pixel-cloud-station install -code ...
  S->>G: Enroll (WG pubkey, Ed25519 identity, DTLS fingerprint)
  G->>H: Enroll
  loop Poll EnrollStatus
    S->>G: EnrollStatus
    G->>H: EnrollStatus
  end
  O->>H: Admin: AcceptStation (tunnel IP, StationCert)
  H-->>S: approved (tunnel config + StationCert)
  S->>H: gRPC over wg0:44046 RegisterStation + StreamData
```

## Success path

1. A signed-in user creates a one-time install code from their account page (`CreateInstallCode`).
2. The station installer generates its WireGuard keypair, Ed25519 identity key, and persistent DTLS certificate, then calls `Enroll` over HTTPS (`gateway` -> `hub`).
3. The owner reviews the pending station in `pixel-cloud-owner`, assigns a WireGuard tunnel address (`10.0.0.2–253`), signs `StationCert` with `owner.key`, and calls `AcceptStation`.
4. `station-node` receives the tunnel config via `EnrollStatus`, brings up `wg0` and its `systemd` unit, pulls the session image from the tunnel registry (`https://${VPS_TUNNEL_ADDR}:5000`), and opens `RegisterStation` + `StreamData` to `hub` (`10.0.0.1:44046`).
5. While running, `station-node` reports load/readiness every 30s and game library updates every hour.

## Failures and recovery

| Failure | What happens | What the caller sees |
|---|---|---|
| Station banned or forgotten | `owner` calls `BanStation` / `ForgetStation` and `revoke` | `hub` rejects registration/streams; WireGuard peer removed |
| Station loses network | Heartbeats/stream drop; `hub` marks station offline in `redis-hub` | Active play sessions on that station are closed |
| Unready driver (e.g. missing `/dev/uinput` or VA-API) | `station-node` reports driver status in registration/monitoring | Station visible in owner panel with driver readiness warning |

## Invariants

- A station never joins the WireGuard tunnel or `hub` registry without explicit owner approval (`AcceptStation`).
- `StationCert` binds the station's name, Ed25519 identity key, DTLS fingerprint, and `trusted` flag under `owner.key`.

## Code map

- `services/hub/internal/domain/enroll/enroll.go` — install codes, enrollment state, `Accept`
- `station-node/internal/install/` — `install`, WireGuard setup, systemd unit, self-update
- `station-node/internal/transport/hub/station.go` — `RegisterStation` and `StreamData` stream loop
- `services/hub/internal/adapters/redis/stations.go` — `redis-hub` station state and `stations:known` index
