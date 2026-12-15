# Gateway service

> Purpose: explain what `gateway` does at the HTTP/WebSocket edge, how it proxies to `auth` and `hub`, and what middlewares it enforces.
> Scope: `services/gateway` only; backend gRPC contracts belong in `../contracts/`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `services/gateway/cmd/gateway/**`
>   - `services/gateway/internal/**`
> Related docs:
>   - `../architecture/runtime-topology.md`
>   - `../architecture/security.md`
>   - `../contracts/http-websocket.md`
> Update triggers:
>   - `services/gateway/**`
>   - changes to HTTP routes, cookie handling, or edge middlewares

## Responsibility

`gateway` is PixelCloud's only public HTTP/WebSocket API backend (sitting behind Caddy). It terminates no domain logic of its own: it enforces edge protections (body limits, same-origin checks, rate limits, CORS), converts `HttpOnly` auth cookies to/from gRPC metadata, proxies REST endpoints to `auth` and `hub` via `grpc-gateway`, serves OAuth/Steam callbacks, and bridges the `GET /play` WebRTC signaling WebSocket to `hub`.

## Boundaries

- **Owns:** HTTP/WebSocket routing, CORS, same-origin verification, IP-based rate/connection limiting, `HttpOnly`/`Secure` cookie translation, OAuth/Steam HTML callbacks, `/healthz` and `/readyz`.
- **Does not own:** authentication decisions, token validation, game catalog, or play session state (delegated to `auth` and `hub`).
- **Callers:** Caddy (`127.0.0.1:8000` over HTTPS) on behalf of browsers, `tv-native`, and `station-node` installers.

## Process, ports and configuration

| Item | Value |
|---|---|
| Binary | `services/gateway/cmd/gateway` |
| Listen address | `127.0.0.1:8000` (HTTPS, cert/key from owner CA) |
| Configuration | `config/source-gateway.example.yaml`, `deploy/vps/config/gateway.yaml`, `CONFIG_PATH` |
| Data stores | None (stateless; in-memory per-IP rate/connection limiters) |
| Health | `GET /healthz`, `GET /readyz` |

## Dependencies

- **`auth` (`127.0.0.1:44044`):** mTLS gRPC (`spiffe://pixelcloud/gateway`), default `4s` timeout, mounted at `/auth`.
- **`hub` (`127.0.0.1:44047`):** mTLS gRPC (`spiffe://pixelcloud/gateway`), `130s` per-call timeout applied by a unary client interceptor (covers long unary play calls such as `BindPlayer`; the `StreamSignalingWebRTC` stream is not bounded by it), mounted at `""` (`/games/*`, `/play/*`, `/stations/*`).

## State and data

`gateway` is stateless across restarts. It keeps only in-memory per-client-IP rate limiters and WebSocket connection counters.

## Main flows

- `../flows/authentication.md`
- `../flows/play-session.md`
- `../flows/webrtc-signaling.md`
- `../flows/game-library.md`

## Failure modes and limits

- **Edge rejections:** middlewares short-circuit invalid requests directly with HTTP `403` (same-origin), `413` (body limit), `415` (unsupported media type), or `429` (rate/connection limit).
- **Method restriction:** custom gateway routes only permit `GET` and `POST`; unknown routes return `404` and wrong methods return `405`.
- **WebSocket signaling:** `GET /play` runs three goroutines per connection (client-to-hub, hub-to-client, ping) and closes with custom codes (such as `4404` when a play session is unknown or expired).
- **Metadata isolation:** clients cannot inject arbitrary gRPC metadata; `gateway` strips/controls forwarded headers and derives client IP from `X-Forwarded-For` only when `behind_proxy: true` from loopback.

## Code map

- `services/gateway/cmd/gateway` — main service binary
- `services/gateway/internal/app` — wires backend mTLS connections and HTTP server
- `services/gateway/internal/adapters/backends` — mTLS gRPC clients for `auth` and `hub`
- `services/gateway/internal/transport/httpapi/` — `api.go`, `router.go`, `handlers.go`, `wrtc_signaling_handler.go`, `oauth_github_handler.go`, `steam_callback_handler.go`, `health_handler.go`
- `services/gateway/internal/transport/httpapi/middleware/` — `limit_body.go`, `same_origin.go`, `rate_limit.go`, `conn_limit.go`, `auth_cookie_set.go`, `oauth_state.go`
