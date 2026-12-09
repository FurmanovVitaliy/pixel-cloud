# ADR-0007: Steam mode is the operator's responsibility

- Status: accepted
- Date: 2026-12-08
- Related: [`../services/station-node.md`](../services/station-node.md), [`../flows/game-library.md`](../flows/game-library.md), [`ADR-0001-untrusted-station-threat-model.md`](ADR-0001-untrusted-station-threat-model.md)
- Supersedes: none

## Context

`station-node` supports two library/session modes (`station-node/internal/domain/mode/mode.go`): `circle` (local game folders on the station) and `steam` (launching games through the Steam client). Running Steam requires authenticated Steam credentials and creates a persistent Steam login state inside the session environment.

## Decision

Keep `steam` mode strictly under **operator and player responsibility**:

- PixelCloud does not bundle, provision, or share platform-owned Steam accounts.
- Operators who enable `steam` mode are responsible for Steam account licensing, compliance with store terms, and isolation of their station hardware.
- The control-plane VPS never stores or handles Steam passwords or session tokens.

## Consequences

- The control plane stays free of third-party store credentials and account-sharing liability.
- Operators can run `circle` mode with zero external store dependencies or opt into `steam` mode on self-hosted hardware they control.

## Alternatives considered

- **Managing a shared pool of platform Steam accounts:** rejected due to store terms of service, licensing limits, and account-ban blast radius.
- **Proxying or storing Steam credentials on the VPS:** rejected because it violates the untrusted-VPS threat model (`ADR-0001`).

## Public/private note

This is a distilled public record for contributors. It is not a copy of the private ADR log.
Do not include internal hostnames, customer data, private plans or links to private notes.
