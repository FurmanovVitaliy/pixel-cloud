# Contributing to PixelCloud

Thank you for your interest in PixelCloud. This guide explains how to set up a development
environment, run the project's checks, and submit changes.

> **Security issues:** Do not open a public issue or pull request for a suspected vulnerability.
> Follow [`SECURITY.md`](SECURITY.md) instead.

## Before you start

- Read [`README.md`](README.md) for an overview of the components.
- Read [`AGENTS.md`](AGENTS.md) and [`.agents/AGENTS.md`](.agents/AGENTS.md) if your change touches
  documentation or if you are using an AI coding agent.
- Use [`.agents/README.md`](.agents/README.md) to find the technical documents and code paths for a
  subsystem.

## Repository layout

PixelCloud is a multi-module Go workspace (`go.work`) alongside a React/TypeScript browser client
and a Kotlin Android TV client:

- `common/` — shared protobuf contracts (`protos`), mTLS/trust helpers (`trust`), and utilities (`utils`)
- `services/` — control-plane services: `auth`, `gateway`, `hub`
- `station-node/` — gaming PC agent, installer, and session container stack
- `owner/` — operator's local panel and CLI
- `frontend/` — browser client (Vite, React, TypeScript)
- `tv-native/` — Android TV client (Kotlin, Gradle)
- `deploy/` — deployment assets (`deploy/vps/`)
- `scripts/` — CI, test, coverage, and smoke-test scripts

## Development setup

The CI script (`scripts/ci.sh`) and `.github/workflows/ci.yml` are the source of truth for
supported tool versions:

- **Go:** `1.27.4` (workspace `go.work`, `go 1.26.0`)
- **Docker:** required for `scripts/test-go.sh` (runs throwaway `postgres:17` and `redis:7.4`
  containers), building service images, and running `scripts/smoke/smoke.sh`
- **Node.js (LTS) + npm:** for `frontend/`
- **Java 17 (Temurin) + Gradle 8.10.2:** for `tv-native/` (optional if you do not touch the TV app)

If you modify `.proto` files in `common/protos/proto/`, regenerate the Go bindings before running Go
tests:

```bash
make install-deps generate-proto
```

## Running checks

Run the full CI suite locally with [`scripts/ci.sh`](scripts/ci.sh), or pass specific stages:

```bash
# Run individual stages
scripts/ci.sh proto
scripts/ci.sh go-lint go-dead go-test go-vuln
scripts/ci.sh images
scripts/ci.sh frontend
scripts/ci.sh tv
scripts/ci.sh shell secrets
scripts/ci.sh smoke
```

Key details about the test suite:

- `scripts/test-go.sh [module...]` starts throwaway `postgres:17` and `redis:7.4` Docker containers
  on `127.0.0.1:55432` and `127.0.0.1:56379`, runs `go test -race -count=1`, fails on unexpected
  skipped tests, and enforces per-module coverage floors defined in `scripts/coverage.txt`.
- `scripts/ci.sh smoke` runs `SMOKE_STATION=0 scripts/smoke/smoke.sh all` (control-plane smoke
  without a GPU station). A full end-to-end play smoke requires a GPU and is run manually with
  `scripts/smoke/smoke.sh all` (see [`scripts/smoke/README.md`](scripts/smoke/README.md)).

## Pull request checklist

1. Keep changes focused and well-scoped. Avoid mixing unrelated refactors with feature or bug-fix
   changes.
2. Ensure all relevant `scripts/ci.sh` stages pass (`proto`, `go-lint`, `go-dead`, `go-test`,
   `frontend`, `tv`, `shell`, `secrets`, `smoke` as applicable).
3. Update the canonical documentation if your change affects behavior, contracts, configuration,
   deployment, or security (see [`.agents/AGENTS.md`](.agents/AGENTS.md)).
4. Include a `Documentation impact` block in your pull request description:

```text
Documentation impact:
- Updated: <paths>
- Not needed: <reason>
- Follow-up: <issue or "none">
```

5. Never include secrets, private keys, internal hostnames, or personal file paths in code,
   configurations, or documentation.
