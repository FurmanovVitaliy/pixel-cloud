# Documentation templates

> Purpose: provide a stable starting point for every public document.
> Scope: templates only; documents are created by copying a template and filling it in.
> Status: CURRENT (2026-12-08)

Copy the template; do not edit it in place. Keep the metadata block and remove sections that do not
apply.

| Template | Use for |
|---|---|
| [`document.md`](document.md) | general architecture or reference document |
| [`service.md`](service.md) | one service: responsibilities, boundaries, config |
| [`flow.md`](flow.md) | cross-service sequence and failure modes |
| [`contract.md`](contract.md) | gRPC, HTTP/WebSocket, persistence |
| [`runbook.md`](runbook.md) | operator procedure |
| [`guide.md`](guide.md) | deployment or development guide |
| [`adr.md`](adr.md) | distilled public decision record |

The full documentation policy is in [`../AGENTS.md`](../AGENTS.md).
Public ADRs are indexed in [`../decisions/README.md`](../decisions/README.md).
