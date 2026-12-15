# Architecture documents

> Purpose: explain how the system is put together and which invariants hold across services.
> Template: [`../templates/document.md`](../templates/document.md)
> Status: CURRENT (2026-12-08)

Documents:

- [`overview.md`](overview.md) — components, roles, boundaries and directions of calls.
- [`runtime-topology.md`](runtime-topology.md) — processes, ports, TLS, data stores and deployment topology.
- [`state-ownership.md`](state-ownership.md) — who owns state, what survives a restart, what it means for scaling.
- [`security.md`](security.md) — trust boundaries, authentication, secrets and the station threat model.
