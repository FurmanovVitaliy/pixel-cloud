# Owner service and CLI

> Purpose: explain what `owner` (`pixel-cloud-owner`) does on the operator's PC, its trust root role, and how it manages the VPS and stations.
> Scope: `owner/` only; VPS host scripts belong in `../../deploy/vps/`.
> Status: CURRENT
> Verified against: `765ef27` (2026-12-08)
> Primary code paths:
>   - `owner/cmd/pixel-cloud-owner/**`
>   - `owner/internal/**`
> Related docs:
>   - `../architecture/overview.md`
>   - `../architecture/security.md`
>   - `../../docs/deploy/vps.md`
> Update triggers:
>   - `owner/**`
>   - new CLI subcommands or admin gRPC operations

## Responsibility

`owner` (`pixel-cloud-owner`) is the operator's local administration tool and web panel running on the owner's PC — the only trusted machine in PixelCloud's threat model. It initializes and holds the root CA (`ca.key`) and owner Ed25519 signing key (`owner.key`), issues service mTLS certificates, approves/certifies/revokes/bans stations, signs station binaries and session image digests, manages WireGuard peers, inspects VPS logs/configs/sessions over SSH + admin gRPC, and pulls encrypted `restic` backups from the VPS.

## Boundaries

- **Owns:** root CA and owner signing keys, station enrollment approval and `StationCert` issuance, WireGuard peer allocation, service mTLS certificate issuance, VPS `restic` backups, and local owner panel UI.
- **Does not own:** runtime player traffic or game streaming.
- **Callers:** local operator via CLI or browser (`127.0.0.1` web panel with `Host`/`Origin` checks and a one-time login link).

## Process, ports and configuration

| Item | Value |
|---|---|
| Binary | `owner/cmd/pixel-cloud-owner` |
| Panel listen address | `127.0.0.1` (local only, one-time login link) |
| CLI subcommands | `owner-init`, `revoke`, `sign`, `service-certs`, `peer-add`, `peer-remove`, `unlock`, `backup`, `backup-timer`, `install-service`, `open` |
| Data stores | Local owner directory (keys, certs, WG peers, service config copies, `restic` repo) |

## Dependencies

- **VPS over SSH (`${OWNER_TUNNEL_ADDR}` -> `wg0:22`):** unlocks the LUKS volume (`unlock`), edits/pushes configs, reads `systemd`/Docker logs, manages WireGuard peers, and pulls `restic` backups.
- **`auth` (`127.0.0.1:44049`) & `hub` (`127.0.0.1:44048`) via SSH tunnel:** mTLS admin gRPC (`AuthAdmin`, `HubAdmin`) using a client certificate signed by `ca.pem`.

## State and data

All root cryptographic material (`ca.key`, `owner.key`), issued certificates, WireGuard peer tables, service configuration backups, and `restic` backups live on the owner's PC.

## Main flows

- `../flows/station-lifecycle.md`

## Failure modes and limits

- **Lost `owner.key` or `ca.key`:** breaks trust for all stations, service certificates, and future signed updates.
- **SSH/tunnel unavailable:** panel operations against the VPS (`unlock`, `hubadmin`, `authadmin`, `backup`) fail until WireGuard and SSH are reachable.

## Code map

- `owner/cmd/pixel-cloud-owner/` — CLI/panel entrypoint
- `owner/internal/app/` — wires domain services, SSH/admin adapters, and transports
- `owner/internal/domain/` — `pki`, `registry`, `wireguard`, `backup`, `configedit`, `logs`, `overview`
- `owner/internal/adapters/` — `ownerdir`, `ssh`, `vps`, `systemd`, `hubadmin`, `authadmin`
- `owner/internal/transport/` — `cli` and `panel` (local web UI)
