# Runtime topology

> Purpose: document the runtime processes, network boundaries, ports, TLS/mTLS setup, and WireGuard layout of a PixelCloud deployment.
> Scope: the production VPS + home station topology defined in `deploy/vps/`. Not covered: local development overrides and the single-machine deployment in `deploy/self-hosted/` (see `../../docs/deploy/self-hosted.md`).
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `deploy/vps/compose.yaml`
>   - `deploy/vps/Caddyfile`
>   - `deploy/vps/host/nftables.conf`
>   - `deploy/vps/config/**`
>   - `deploy/vps/pixel-cloud.env.example`
> Related docs:
>   - `overview.md`
>   - `security.md`
>   - `../../docs/deploy/vps.md`
> Update triggers:
>   - `deploy/vps/compose.yaml`
>   - `deploy/vps/Caddyfile`
>   - `deploy/vps/host/nftables.conf`
>   - `deploy/vps/config/**`

## Overview

In the standard deployment, the control plane runs on a Debian VPS using Docker Compose with `network_mode: host`, while `nftables` enforces strict ingress filtering between the public internet, the WireGuard tunnel (`wg0`), and loopback (`lo`). All persistent VPS state, service configurations, and Docker data reside on an encrypted LUKS volume (`/srv/pixel-cloud`).

## Network zones and ports

```mermaid
flowchart TB
  subgraph Internet
    player[Player Browser / TV]
    station_ext[Station WireGuard]
  end

  subgraph VPS["VPS (host network + nftables)"]
    caddy["Caddy (443/tcp, tunnel:5000)"]
    turn["coturn (3478 tcp/udp, 49160-49259/udp)"]
    wg["WireGuard wg0 (51820/udp, 10.0.0.1)"]
    subgraph Loopback["Loopback 127.0.0.1"]
      gw["gateway (8000/tcp)"]
      auth["auth (44044, admin 44049)"]
      hub_gw["hub gateway_grpc (44047, admin 44048)"]
      pg["postgres:17 (5432)"]
      ra["redis-auth (6379)"]
      rh["redis-hub (6380)"]
      reg["registry:2.8.3 (5000)"]
    end
    hub_st["hub station gRPC (10.0.0.1:44046)"]
  end

  player -- "443/tcp HTTPS/WSS" --> caddy
  caddy -- "127.0.0.1:8000 HTTPS" --> gw
  gw -- "mTLS gRPC" --> auth
  gw -- "mTLS gRPC" --> hub_gw
  hub_gw -- "mTLS gRPC" --> auth
  station_ext -- "51820/udp" --> wg
  wg -- "10.0.0.1:44046 TLS gRPC" --> hub_st
  wg -- "10.0.0.1:5000 HTTPS GET/HEAD" --> caddy
  caddy -- "127.0.0.1:5000" --> reg
  player -. "3478 + 49160-49259/udp" .-> turn
```

### Port table

| Port | Protocol | Bind / Interface | Exposed to | Service | Purpose |
|---|---|---|---|---|---|
| `443` | TCP | Public | Internet | `caddy` | Public HTTPS site, `/download/*`, API/WS reverse proxy, ACME TLS-ALPN |
| `51820` | UDP | Public (`${WG_PORT}`) | Internet | WireGuard (`wg0`) | Encrypted tunnel for stations and owner PC |
| `3478` | TCP/UDP | `${VPS_PUBLIC_ADDR}` (`${TURN_PORT}`) | Internet | `coturn` | TURN control/relay endpoint |
| `49160–49259` | UDP | `${VPS_PUBLIC_ADDR}` | Internet | `coturn` | TURN media relay port range |
| `44046` | TCP | `${VPS_TUNNEL_ADDR}` (`10.0.0.1`) | WireGuard (`wg0`) | `hub` (`grpc`) | Station registration, commands, reports, signaling |
| `DEMO_ICE_MIN_PORT`–`DEMO_ICE_MAX_PORT` | UDP | Public (only when set) | Internet | the guest showcase's `station-node` | Visitors' WebRTC; no TURN for visitors |
| `5000` | TCP | `${VPS_TUNNEL_ADDR}` (`10.0.0.1`) | WireGuard (`wg0`) | `caddy` -> `registry` | Read-only (`GET`/`HEAD` `/v2/*`) session image pulls for stations |
| `22` | TCP | `wg0` (`${OWNER_TUNNEL_ADDR}` only) | Owner PC | `sshd` | Owner administration and restic backup pulls |
| `8000` | TCP | `127.0.0.1` | Loopback | `gateway` | HTTPS backend for Caddy |
| `8090` | TCP | `127.0.0.1` | Loopback | `demo` (profile `demo`) | The guest showcase's API for Caddy (`/demo/api/*`), plain HTTP |
| `44050` | TCP | `127.0.0.1` | Loopback | `demo` (profile `demo`) | TLS gRPC for the showcase's own `station-node` |
| `44044` | TCP | `127.0.0.1` | Loopback | `auth` (`grpc`) | mTLS gRPC for `gateway` and `hub` |
| `44049` | TCP | `127.0.0.1` | Loopback | `auth` (`admin_grpc`) | mTLS admin gRPC for `owner` (via SSH tunnel) |
| `44047` | TCP | `127.0.0.1` | Loopback | `hub` (`gateway_grpc`) | mTLS gRPC for `gateway` |
| `44048` | TCP | `127.0.0.1` | Loopback | `hub` (`admin_grpc`) | mTLS admin gRPC for `owner` (via SSH tunnel) |
| `5000` | TCP | `127.0.0.1` | Loopback | `registry` | Push endpoint for `owner` (via SSH tunnel) |
| `5432` | TCP | `127.0.0.1` | Loopback | `postgres` | Auth database (`sso`) |
| `6379` | TCP | `127.0.0.1` | Loopback | `redis-auth` | Auth sessions, refresh tokens, login limits, TV login |
| `6380` | TCP | `127.0.0.1` | Loopback | `redis-hub` | Hub stations, library, command/signaling buses, limits |

## WireGuard tunnel layout

- **Subnet:** `10.0.0.0/24` (`TUNNEL_NET`)
- **VPS:** `10.0.0.1` (`VPS_TUNNEL_ADDR`)
- **Owner's PC:** `10.0.0.254` (`OWNER_TUNNEL_ADDR`)
- **Stations:** addresses between `10.0.0.2` and `10.0.0.253`
- **Forwarding:** `nftables` `forward` chain has `policy drop` — stations cannot reach each other through the VPS.

## TLS and mTLS topology

- **Public edge (`443/tcp`):** Caddy obtains an ACME certificate via TLS-ALPN on port `443` (port `80` remains closed).
- **Internal CA:** The owner's PC issues `ca.pem` and service certificates (`gateway.pem`, `auth.pem`, `hub.pem`) with `spiffe://pixelcloud/<service>` URI SANs.
- **Caddy -> Gateway:** HTTPS on `127.0.0.1:8000`, trusting `/tls/ca.pem`.
- **Gateway <-> Auth / Hub, Hub <-> Auth:** Mutual TLS over loopback, verified against `/tls/ca.pem`; `auth`'s `grpc` and `hub`'s `gateway_grpc` listeners also apply per-method SPIFFE caller rules.
- **Station -> Hub:** TLS over WireGuard; the station verifies the hub's certificate against the enrolled `hub_ca` and presents no client certificate. The hub authenticates the station by its tunnel address and registered name.
- **Caddy -> Registry (for stations):** Caddy listens on `https://${VPS_TUNNEL_ADDR}:5000` using `/tls/hub.pem` and `/tls/hub.key`, allowing `GET`/`HEAD` on `/v2/*`.
- **Admin listeners (`44048`, `44049`):** Bind to `127.0.0.1` and require a client certificate signed by `/tls/ca.pem`; no per-method caller rules.

## Station runtime topology

On the gaming PC:

- `station-node` runs as a `systemd` service, maintaining a WireGuard link to the VPS and a TLS gRPC stream to `hub` (`10.0.0.1:44046`).
- Each play session launches a Docker container from the session image (`docker/session/`).
- Audio/video RTP streams flow from the session container to `station-node` over Unix sockets, and `station-node` forwards them to the player over WebRTC (direct ICE or via `coturn`).

## Guest showcase (optional)

With `COMPOSE_PROFILES=demo`, compose runs the `demo` service (`services/demo`) and a second
`station-node` runs on the VPS itself as `pixel-cloud-station-demo.service` (`deploy/vps/demo/`,
installed by `deploy/vps/bin/pixel-cloud-demo-station`). The station's hub is `demo` on
`127.0.0.1:44050`, never `hub`: it is no part of the players' system. It uses `media: software`
(CPU `x264enc` under Xvfb), the `pixel-cloud/session-demo` image from the VPS's registry and its
own container prefix `pc-demo-`. `pixel-cloud-unlock` starts both after the volume opens. See
[`../services/demo.md`](../services/demo.md).

## Invariants

- **LUKS-gated startup:** `/srv/pixel-cloud` (including Docker's data root) lives on a LUKS volume; services do not start after reboot until unlocked.
- **Isolated Redis instances:** `auth` and `hub` run separate Redis processes (`6379` and `6380`) with separate ACL users and passwords.
- **Loopback-only data stores and admin endpoints:** `postgres`, `redis-auth`, `redis-hub`, `registry` push, and `admin_grpc` ports never bind to public or tunnel interfaces.

## Code map

- `deploy/vps/compose.yaml` — container definitions, host networking, and volume mounts
- `deploy/vps/Caddyfile` — public HTTPS edge, CSP headers, `/download/*`, and tunnel registry proxy
- `deploy/vps/host/nftables.conf` — VPS firewall rules
- `deploy/vps/config/*.yaml` — production service configs (`auth.yaml`, `gateway.yaml`, `hub.yaml`)
- `deploy/vps/config/turnserver.conf` — `coturn` relay configuration and denied peer IP ranges
