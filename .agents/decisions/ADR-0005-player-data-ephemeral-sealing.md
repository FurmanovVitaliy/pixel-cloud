# ADR-0005: Player save data lives on a station only while playing

- Status: accepted
- Date: 2026-12-08
- Related: [`../architecture/security.md`](../architecture/security.md), [`../contracts/persistence.md`](../contracts/persistence.md), [`ADR-0001-untrusted-station-threat-model.md`](ADR-0001-untrusted-station-threat-model.md)
- Supersedes: none

## Context

Players expect their game saves to persist across sessions and across station reconnects, yet stations are gaming hosts outside the control plane and the control-plane VPS itself is treated as untrusted for plaintext player data (`ADR-0001`).

## Decision

Keep player save data on a station **only for the lifetime of an active play session**, and store it at rest only in client-sealed form:

- Before launching a game, `station-node` pulls the player's sealed `PCA1` archive (`common/trust/playerdata.go`) and unwraps the session data key `K_d`.
- During gameplay and at session teardown, saves are chunk-sealed (`64 KiB` AES-256-GCM chunks with nonces and associated data bound to player, version, and chunk index) and uploaded back to `hub`.
- When the session ends, the station removes the local save directory.

## Consequences

- Compromising the VPS or an idle station does not expose plaintext player saves.
- Save archives are bounded in memory during sealing/unsealing because chunks are processed sequentially.
- Stations remain stateless between sessions with respect to player saves.

## Alternatives considered

- **Storing plaintext saves on the VPS/hub:** rejected because VPS compromise would expose all player save data.
- **Pinning saves to a single station's disk:** rejected because stations can go offline, be rebuilt, or be replaced.

## Public/private note

This is a distilled public record for contributors. It is not a copy of the private ADR log.
Do not include internal hostnames, customer data, private plans or links to private notes.
