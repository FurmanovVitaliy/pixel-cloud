# HTTP and WebSocket contracts

> Purpose: define the public HTTP routes, cookie bridge, edge middlewares, and WebSocket signaling contract exposed by Caddy and `gateway`.
> Scope: `services/gateway` HTTP/WS surface and `deploy/vps/Caddyfile`; backend gRPC definitions belong in `grpc.md`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `common/protos/proto/sso/sso.proto`
>   - `common/protos/proto/hub/hub.proto`
>   - `services/gateway/internal/transport/httpapi/**`
>   - `deploy/vps/Caddyfile`
> Related docs:
>   - `../services/gateway.md`
>   - `grpc.md`
>   - `../flows/webrtc-signaling.md`
> Update triggers:
>   - `services/gateway/internal/transport/httpapi/**`
>   - `google.api.http` annotations in `sso.proto` or `hub.proto`

## Scope

Applies to all public HTTP/HTTPS and WebSocket traffic entering through Caddy (`443/tcp`) and handled by `gateway` (`127.0.0.1:8000`).

## Definitions

- **Auth cookies:** `HttpOnly`, `Secure` cookies (`access_token`, `refresh_token`, `session_id`) set on successful login, GitHub callback and ready TV poll, managed by `services/gateway/internal/transport/httpapi/middleware/auth_cookie_set.go`.
- **Edge middleware chain:** every request passes body limit, same-origin check, client IP extraction, rate limit, and cookie translation before reaching backend gRPC.

## Routes

### Caddy-served paths (`deploy/vps/Caddyfile`)

- `/download/*` — serves station binaries and owner signatures from `/srv/station` (`Cache-Control: no-cache`).
- `/auth`, `/auth/*`, `/games`, `/games/*`, `/play`, `/play/*`, `/stations/*` — proxied to `gateway` (`https://127.0.0.1:8000`).
- All other paths — SPA static files from `/srv/frontend` with `try_files {path} /index.html`.

### Gateway custom routes (`services/gateway/internal/transport/httpapi/handlers.go`)

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/auth/github-callback` | GitHub OAuth callback |
| `GET` | `/auth/steam-callback` | Steam OpenID callback |
| `GET` | `/play` | WebSocket upgrade for WebRTC signaling (`GatewayHub/StreamSignalingWebRTC`) |
| `GET` | `/healthz`, `/readyz` | Liveness and readiness probes |

### Gateway `grpc-gateway` REST routes

- **Auth (`/auth/*` from `sso.proto`):** `POST /auth/register`, `GET /auth/registration`, `POST /auth/login`, `POST /auth/logout`, `POST /auth/refresh-token`, `POST /auth/oauth`, `GET /auth/sessions`, `POST /auth/revoke-session`, `POST /auth/revoke-app-sessions`, `POST /auth/revoke-all-sessions`, `GET /auth/me`, `POST /auth/steam/link`, `POST /auth/steam/unlink`, `POST /auth/change-password`, `POST /auth/verify-email`, `POST /auth/verify-email/resend`, `POST /auth/forgot-password`, `POST /auth/reset-password/code`, `POST /auth/tv-login`, `GET /auth/tv-login`, `POST /auth/tv-login/claim`, `POST /auth/tv-login/finish`, `POST /auth/tv-login/poll`, plus `/auth/admin/*`.
- **Hub (`hub.proto`):** `GET /games`, `GET /games/{id}`, `POST /games/steam/refresh`, `POST /stations/install-code`, `POST /stations/enroll`, `POST /stations/enroll/status`, `POST /play`, `GET /play/current`, `POST /play/end`, `GET /play/stats`, `GET /play/ice-servers`, `GET /play/keys`, `POST /play/keys/devices`, `POST /play/keys/devices/remove`, `POST /play/keys/next`, `POST /play/keys/steam-sign-in`, `POST /play/keys/recovery/challenge`, `POST /play/keys/recovery/reset`, `GET /play/touch-layouts` (`{layouts}`: the logged-in player's touch gamepad layouts as a JSON string, empty when none), `POST /play/touch-layouts` (`{layouts}`: a JSON object of at most 32 KiB; `400` when it is not one, `403` for a deleted account).

### Guest showcase (`demo`, `/demo/api/*`)

Caddy sends `/demo/api/*` to the optional `demo` service (`services/demo/internal/transport/web`),
not to the gateway. There are no cookies: the token from `POST /demo/api/play` is the visitor's
only proof. A request whose `Origin` is not `site_origin` is refused with `403`.

| Method | Path | Body / query | Answer |
|---|---|---|---|
| `GET` | `/demo/api/catalog` | — | `{games: [Game], sessionSeconds}`; empty `games` without a station |
| `POST` | `/demo/api/play` | `{gameId, playerEnv}` | `{sessionId, demoToken, expiresAtMs}` |
| `POST` | `/demo/api/end` | `{sessionId, demoToken}` | `{}` |
| `GET` | `/demo/api/ice-servers` | — | `{iceServers: [{urls}]}`, STUN only |
| `GET` | `/demo/api/signaling` | `?token=` | WebSocket; the first message names the session; then the messages and close codes of `GET /play` |

Errors are `{message, service_code}`: `400 DEMO-000` (not JSON), `503 DEMO-001` (no station),
`409 DEMO-002` (the slot is taken), `404 DEMO-003` (no such game), `429 DEMO-004` (the address's
plays for the minute, with `Retry-After`), `503 DEMO-005` (the station failed), `404 DEMO-006` (no
such session), `403 DEMO-007` (another origin).

## WebSocket close codes (`GET /play`)

Defined in `services/gateway/internal/transport/httpapi/ws_close.go`:

| Close code | Reason | Meaning | Retryable |
|---|---|---|---|
| `1008` | `too_many_messages` | Client exceeded WS message rate limit | No |
| `4400` | `bad_request` | Invalid handshake or JSON signaling payload | No |
| `4401` | `unauthenticated` | Missing/expired/revoked auth session | Yes (after login/refresh) |
| `4403` | `forbidden` | Account is blocked | No |
| `4404` | `session_not_found` | Unknown or expired play session (`POST /play` needed) | No |
| `4409` | `session_busy` | Another WS connection is already attached | Yes (later) |
| `4503` | `station_unavailable` | Station failed to start stream; session gone | No |
| `1011` | `internal_error` | Unexpected backend error | Yes |

## HTTP errors

Edge middlewares return HTTP `403` (same-origin failure), `413` (request body too large), `415` (unsupported media type), or `429` (rate/connection limit). Unknown routes return `404`; wrong methods on gateway routes return `405`.

## Code map

- `services/gateway/internal/transport/httpapi/` — `api.go`, `router.go`, `handlers.go`, `wrtc_signaling_handler.go`, `ws_close.go`
- `services/gateway/internal/transport/httpapi/middleware/` — `auth_cookie_set.go`, `same_origin.go`, `rate_limit.go`, `conn_limit.go`, `limit_body.go`
