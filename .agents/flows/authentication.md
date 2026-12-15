# Authentication flow

> Purpose: explain how players sign in, refresh tokens, verify email, reset passwords, and sign in on TVs across `frontend`/`tv-native`, `gateway`, and `auth`.
> Scope: authentication, session cookies, OAuth/Steam callbacks, and TV login; station enrollment belongs in `station-lifecycle.md`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `services/gateway/internal/transport/httpapi/`
>   - `services/gateway/internal/transport/httpapi/middleware/auth_cookie_set.go`
>   - `services/auth/internal/transport/grpcapi/callers.go`
>   - `services/auth/internal/domain/sessions/`
>   - `services/auth/internal/domain/tvlogin/`
> Related docs:
>   - `../services/auth.md`
>   - `../services/gateway.md`
>   - `../services/frontend.md`
> Update triggers:
>   - `services/auth/internal/domain/**`
>   - `services/gateway/internal/transport/httpapi/middleware/**`

## Trigger

A user submits credentials, clicks GitHub/Steam sign-in, starts a TV QR login, verifies an email code, or requests a password reset from `frontend` or `tv-native`.

## Participants

| Participant | Role in the flow |
|---|---|
| `frontend` / `tv-native` | Collects user input and sends HTTPS requests to `/auth/*`; stores `HttpOnly` cookies |
| `gateway` | Enforces edge protections, translates OAuth/Steam callbacks, and sets/clears `HttpOnly` `Secure` cookies from `auth` responses |
| `auth` | Validates credentials/codes, issues JWT access and refresh tokens, stores sessions in `redis-auth` and accounts in PostgreSQL |

## Sequence

### Standard login and cookie bridge

```mermaid
sequenceDiagram
  participant C as Client
  participant G as gateway
  participant A as auth
  C->>G: POST /auth/login (email, password)
  G->>A: gRPC sso.Auth/Login (mTLS)
  A-->>G: access_token + refresh_token + session_id
  G-->>C: 200 OK + Set-Cookie (HttpOnly, Secure)
```

### TV QR / code sign-in

```mermaid
sequenceDiagram
  participant TV as tv-native
  participant P as Phone browser (signed in)
  participant G as gateway
  participant A as auth
  TV->>G: POST /auth/tv-login
  G->>A: StartTvLogin
  A-->>TV: short-lived code (5m TTL) + poll token
  TV->>P: displays QR (/tv?code=...)
  P->>G: POST /auth/tv-login/claim (with session cookies)
  G->>A: ClaimTvLogin
  P->>G: POST /auth/tv-login/finish (after adding the TV's device key, or without saves)
  G->>A: FinishTvLogin
  TV->>G: POST /auth/tv-login/poll
  G->>A: PollTvLogin
  A-->>G: ready -> tokens (pending until finish)
  G-->>TV: Set-Cookie (HttpOnly, Secure)
```

## Success path

- **Password / OAuth login:** `gateway` receives tokens from `auth` and writes them as `HttpOnly`, `Secure` cookies `access_token`, `refresh_token` and `session_id` (`auth_cookie_set.go`); the same three are set on GitHub callback and on a ready TV poll, so JavaScript never reads raw tokens.
- **Registration & verification:** registration is invite-only unless `registration.open: true`; the site reads the mode from `GET /auth/registration` (`invite_required`) and shows the invite field and invite wording only when one is needed. Email confirmation and password reset send short-lived codes via Resend (when configured).
- **Steam linking:** signed-in players link their Steam account via `SteamLink` -> `GET /auth/steam-callback` -> `SteamCallback`.

## Failures and recovery

| Failure | What happens | What the caller sees |
|---|---|---|
| Too many failed logins | `auth` blocks the email for `login_limit.window` (`15m`) after `login_limit.failures` (`10`) | Error response until the window passes |
| Expired/unclaimed TV code | `tvlogin` entry expires after 5 minutes | `PollTvLogin` times out or reports expired; TV starts a new code |
| Cross-site write | `gateway` `same_origin` middleware rejects request before calling `auth` | HTTP `403` |
| Expired access token | Client calls refresh endpoint with refresh cookie; `auth` validates against `redis-auth` | New cookies or `401` if revoked |

## Invariants

- Raw JWT access and refresh tokens are never exposed to browser JavaScript; `gateway` sets and clears them exclusively via `HttpOnly`, `Secure` cookies.
- Every `auth` RPC invoked by `gateway` is explicitly authorized in `services/auth/internal/transport/grpcapi/callers.go`.

## Code map

- `services/gateway/internal/transport/httpapi/middleware/auth_cookie_set.go` — translates gRPC token responses into `HttpOnly` cookies
- `services/gateway/internal/transport/httpapi/oauth_github_handler.go` — GitHub OAuth callback
- `services/gateway/internal/transport/httpapi/steam_callback_handler.go` — Steam OpenID callback
- `services/auth/internal/domain/scenarios/` — login, registration, email verification, password reset
- `services/auth/internal/domain/tvlogin/` — TV login code lifecycle
