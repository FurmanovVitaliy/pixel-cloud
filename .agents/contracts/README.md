# Contract documents

> Purpose: define gRPC, HTTP/WebSocket and persistence contracts between components.
> Template: [`../templates/contract.md`](../templates/contract.md)
> Status: CURRENT (2026-12-08)

Documents:

- [`grpc.md`](grpc.md) — services, RPCs, message envelopes, error codes.
- [`http-websocket.md`](http-websocket.md) — HTTP routes, cookies, CORS, WebSocket protocol.
- [`persistence.md`](persistence.md) — PostgreSQL schemas, Redis keys, player data, TTLs.

Behavior belongs in [`../services/`](../services/README.md) and [`../flows/`](../flows/README.md).
