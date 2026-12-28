# PixelCloud agent documentation map

> Purpose: answer "which documents should I read for this task?" without loading the whole tree.
> Scope: navigation and status of the public technical documentation.
> Status: CURRENT (2026-12-09) — core architecture, services, flows, contracts, operations, engineering, extending and public ADRs are written.
> Read first: [`../AGENTS.md`](../AGENTS.md) and [`AGENTS.md`](AGENTS.md)

## How to use this map

1. Read the root [`AGENTS.md`](../AGENTS.md) for the mandatory rules.
2. Find the task in the table below.
3. Read the first document, then only the documents it names.
4. Read the code paths listed in the document, not the whole repository.

If a document is missing, use the code paths as the source of truth and write the document before
closing the task. Do not invent behavior. Paths in `backticks` are planned documents; Markdown links
are existing ones.

## Folder structure

```text
.agents/
  AGENTS.md              full documentation policy
  README.md              this map
  architecture/          system overview, runtime topology, state ownership
  services/              one document per service
  flows/                 cross-service sequences and failure modes
  contracts/             gRPC, HTTP/WebSocket, persistence
  engineering/           latency, streaming, performance, measurements
  operations/            install, update, configuration, debugging
  extending/             station drivers, service features, protocol changes
  decisions/             distilled public ADRs
  templates/             document templates
docs/
  README.md              human documentation index
  deploy/                VPS + home station, self-hosted
  operations/            operator procedures
  development/           local setup, tests, workflow
```

## Task map

| Task | Read first | Then | Main code paths |
|---|---|---|---|
| Understand the system as a whole | [`architecture/overview.md`](architecture/overview.md) | [`architecture/runtime-topology.md`](architecture/runtime-topology.md) | `services/`, `station-node/`, `frontend/` |
| Authentication, sessions, tokens | [`services/auth.md`](services/auth.md) | [`flows/authentication.md`](flows/authentication.md), [`contracts/persistence.md`](contracts/persistence.md) | `services/auth/internal/`, `services/auth/pkg/` |
| Gateway routing, HTTP, cookies, WebSocket | [`services/gateway.md`](services/gateway.md) | [`contracts/http-websocket.md`](contracts/http-websocket.md) | `services/gateway/internal/` |
| Station registry, command dispatch, signaling | [`services/hub.md`](services/hub.md) | [`flows/station-lifecycle.md`](flows/station-lifecycle.md), [`flows/command-dispatch.md`](flows/command-dispatch.md) | `services/hub/internal/domain/` |
| Guest showcase (play without an account) | [`services/demo.md`](services/demo.md) | [`../docs/deploy/vps.md`](../docs/deploy/vps.md) (step 10), [`architecture/security.md`](architecture/security.md) | `services/demo/`, `deploy/vps/demo/`, `frontend/src/pages/demo/ui/DemoPage.tsx` |
| Play session lifecycle | [`flows/play-session.md`](flows/play-session.md) | [`services/hub.md`](services/hub.md), [`services/station-node.md`](services/station-node.md) | `services/hub/internal/domain/`, `station-node/internal/` |
| WebRTC signaling and media | [`flows/webrtc-signaling.md`](flows/webrtc-signaling.md) | [`contracts/http-websocket.md`](contracts/http-websocket.md), [`engineering/streaming.md`](engineering/streaming.md), [`engineering/performance.md`](engineering/performance.md) | `station-node/internal/domain/streaming/`, `frontend/src/features/play/` |
| Station runtime, sessions, library, saves | [`../station-node/README.md`](../station-node/README.md) (current) | [`services/station-node.md`](services/station-node.md) | `station-node/internal/`, `station-node/pkg/wrtc/` |
| Touch gamepad, its layouts and editor | [`engineering/touch-controls.md`](engineering/touch-controls.md) | [`services/frontend.md`](services/frontend.md), [`contracts/persistence.md`](contracts/persistence.md) | `frontend/src/features/touch-gamepad/`, `services/hub/internal/domain/touchlayouts/` |
| Browser and TV clients | [`services/frontend.md`](services/frontend.md), [`services/tv-native.md`](services/tv-native.md) | [`../tv-native/README.md`](../tv-native/README.md) | `frontend/src/`, `tv-native/` |
| Owner panel and CLI | [`services/owner.md`](services/owner.md) | [`architecture/security.md`](architecture/security.md) | `owner/internal/` |
| gRPC and protobuf contracts | [`contracts/grpc.md`](contracts/grpc.md) | affected flow and service documents | `common/protos/proto/` |
| HTTP and WebSocket contracts | [`contracts/http-websocket.md`](contracts/http-websocket.md) | [`services/gateway.md`](services/gateway.md) | `services/gateway/internal/transport/httpapi/` |
| Persistence: PostgreSQL, Redis, player data | [`contracts/persistence.md`](contracts/persistence.md) | [`architecture/state-ownership.md`](architecture/state-ownership.md) | `services/auth/migrations/`, `services/*/internal/adapters/redis/` |
| Configuration and ports | [`operations/configuration.md`](operations/configuration.md) | [`architecture/runtime-topology.md`](architecture/runtime-topology.md) | `config/`, `station-node/config/`, `common/utils/confkit/` |
| Deploy VPS + home station | [`../docs/deploy/vps.md`](../docs/deploy/vps.md) | [`../deploy/vps/README.md`](../deploy/vps/README.md) (current notes), [`operations/install.md`](operations/install.md) | `deploy/vps/`, `services/*/Dockerfile` |
| Deploy everything on one machine | [`../docs/deploy/self-hosted.md`](../docs/deploy/self-hosted.md) | [`operations/configuration.md`](operations/configuration.md) | `deploy/self-hosted/`, `scripts/smoke/`, `config/`, `station-node/config/` |
| Upgrade | [`operations/update.md`](operations/update.md) | [`../docs/deploy/vps.md`](../docs/deploy/vps.md) | `station-node/cmd/`, `deploy/vps/` |
| Debug a running system | [`operations/troubleshooting.md`](operations/troubleshooting.md) | [`../scripts/smoke/README.md`](../scripts/smoke/README.md) (current), `../station-node/docs/DEBUG_API.md` | `scripts/smoke/`, service logs, debug endpoints |
| Add a station driver | [`extending/station-driver.md`](extending/station-driver.md) | [`services/station-node.md`](services/station-node.md) | `station-node/internal/drivers/` |
| Add a service feature or protocol change | [`extending/service-feature.md`](extending/service-feature.md) | affected service, flow and contract documents | `services/`, `common/protos/` |
| Security model and trust boundaries | [`../SECURITY.md`](../SECURITY.md) (current) | [`architecture/security.md`](architecture/security.md) | `common/trust/`, `services/gateway/internal/middleware/`, `station-node/internal/infrastructure/docker/` |
| Why a public decision was made | [`decisions/README.md`](decisions/README.md) | the specific ADR | — |
| Known limitations | [`../docs/known-limitations.md`](../docs/known-limitations.md) (current) | [`../README.md`](../README.md) | — |

## Section indexes

Each folder has an index of its documents: [`architecture/`](architecture/README.md),
[`services/`](services/README.md), [`flows/`](flows/README.md), [`contracts/`](contracts/README.md),
[`engineering/`](engineering/README.md), [`operations/`](operations/README.md),
[`extending/`](extending/README.md), [`decisions/`](decisions/README.md),
[`templates/`](templates/README.md).

## Reading rules

- Code and tests are the source of truth for current behavior.
- `CURRENT` and `PARTIAL` documents describe behavior at the commit in `Verified against`.
- `DRAFT` documents are not linked from the public index until reviewed.
- Old repository documents are historical input, not current implementation.
- Never read audit snapshots or benchmark journals as a daily reference.
