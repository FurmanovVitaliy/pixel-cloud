# PixelCloud documentation

This is the entry point for the public documentation. Start with the [project README](../README.md)
if you want to know what PixelCloud is.

## For operators

| Topic | Document | Status |
|---|---|---|
| Deploy the control plane on a VPS and the station on a home PC | [`deploy/vps.md`](deploy/vps.md) | `CURRENT` |
| Deploy everything on one machine | [`deploy/self-hosted.md`](deploy/self-hosted.md) | `CURRENT` |
| Configure services and the station | [`../.agents/operations/configuration.md`](../.agents/operations/configuration.md) | `CURRENT` |
| Upgrade an installation | [`../.agents/operations/update.md`](../.agents/operations/update.md) | `CURRENT` |
| Troubleshoot a running system | [`../.agents/operations/troubleshooting.md`](../.agents/operations/troubleshooting.md) | `CURRENT` |
| Known limitations | [`known-limitations.md`](known-limitations.md) | `CURRENT` |
| Section indexes | [`deploy/README.md`](deploy/README.md), [`operations/README.md`](operations/README.md) | index |

## For contributors

| Topic | Document | Status |
|---|---|---|
| How the system fits together | [`../.agents/architecture/overview.md`](../.agents/architecture/overview.md) | `CURRENT` |
| Runtime topology, processes and ports | [`../.agents/architecture/runtime-topology.md`](../.agents/architecture/runtime-topology.md) | `CURRENT` |
| Services, flows and contracts | [`../.agents/README.md`](../.agents/README.md) | `CURRENT` (all Phase 2–4 docs verified) |
| Why a technical decision was made | [`../.agents/decisions/README.md`](../.agents/decisions/README.md) | `CURRENT` (`ADR-0001`..`ADR-0007`) |
| Streaming pipeline and bitrate control | [`../.agents/engineering/streaming.md`](../.agents/engineering/streaming.md) | `CURRENT` |
| Streaming performance and methodology | [`../.agents/engineering/performance.md`](../.agents/engineering/performance.md) | `CURRENT` |
| Document templates | [`../.agents/templates/README.md`](../.agents/templates/README.md) | ready |
| Station node | [`../station-node/README.md`](../station-node/README.md) | current |
| Smoke test | [`../scripts/smoke/README.md`](../scripts/smoke/README.md) | current |
| Local setup, tests and workflow | [`development/README.md`](development/README.md) | index |
| Contributing | [`../CONTRIBUTING.md`](../CONTRIBUTING.md) | current |
| Security policy | [`../SECURITY.md`](../SECURITY.md) | current |

## Documentation rules

Start with the root [`AGENTS.md`](../AGENTS.md). The full policy is in
[`../.agents/AGENTS.md`](../.agents/AGENTS.md). It defines the public/private boundary, the metadata
block, the source-of-truth hierarchy and the definition of done for a documentation change.

## Status

A document in this index is current when its own metadata says so. Do not add an empty placeholder:
a document appears when its content is verified against the code.
