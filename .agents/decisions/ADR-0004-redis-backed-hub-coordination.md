# ADR-0004: Redis-backed hub coordination for multi-instance support

- Status: accepted
- Date: 2026-12-08
- Related: [`../services/hub.md`](../services/hub.md), [`../flows/command-dispatch.md`](../flows/command-dispatch.md), [`../flows/webrtc-signaling.md`](../flows/webrtc-signaling.md)
- Supersedes: none

## Context

`gateway` calls `hub` for player requests, while `station-node` maintains long-lived `StreamData` and `StreamSignalingWebRTC` gRPC streams to `hub`. Keeping station registries, play session routing, and signaling channels only in process memory ties each station to a single `hub` process and prevents horizontal scaling or rolling restarts.

## Decision

Move `hub`'s live coordination state into its dedicated Redis instance (`redis-hub`, port `6380`):

- Station registry, game catalog, play session routing, distributed locks, and per-player rate limits live in `redis-hub` using explicit index sets (e.g. `stations:known`) with no keyspace scans.
- `CommandBus` (`command_bus.go`) and `SignalingBus` (`signaling_bus.go`) use `redis-hub` pub/sub channels so any `hub` instance can dispatch commands or relay WebRTC signaling to whichever `hub` instance holds the station's active stream.

## Consequences

- Multiple `hub` instances can run behind `gateway` without sticky session routing.
- `auth` and `hub` keep separate Redis instances (`redis-auth` and `redis-hub`) with separate ACLs so neither service shares a keyspace.

## Alternatives considered

- **In-memory maps with sticky routing:** rejected because it breaks multi-instance `hub` deployments and drops routing state on restart.

## Public/private note

This is a distilled public record for contributors. It is not a copy of the private ADR log.
Do not include internal hostnames, customer data, private plans or links to private notes.
