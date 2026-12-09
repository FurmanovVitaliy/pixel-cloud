# Auth service

> Purpose: explain what `auth` does, its gRPC listeners, its PostgreSQL/Redis state, and its boundaries.
> Scope: `services/auth` only; cross-service login/reset/TV-login sequences belong in `../flows/authentication.md`.
> Status: CURRENT
> Verified against: `765ef27` (2026-12-08)
> Primary code paths:
>   - `services/auth/cmd/**`
>   - `services/auth/internal/**`
>   - `services/auth/migrations/**`
> Related docs:
>   - `../architecture/runtime-topology.md`
>   - `../architecture/state-ownership.md`
>   - `../architecture/security.md`
>   - `../flows/authentication.md`
> Update triggers:
>   - `services/auth/**`
>   - changes to `sso.proto`, `admin.proto`, or `auth.yaml`

## Responsibility

`auth` is PixelCloud's identity and session service. It manages user accounts, invite-only or open registration, JWT access tokens and refresh tokens, active session tracking and revocation, email confirmation, password reset, GitHub OAuth sign-in, Steam account linking/verification, and TV QR/code sign-in.

## Boundaries

- **Owns:** user accounts, roles, invites, email verification/reset tokens, active sessions, login failure throttling, TV login state, and Steam/GitHub identity links.
- **Does not own:** HTTP cookies or CORS (`gateway`), game library or play sessions (`hub`), or station trust.
- **Callers:**
  - `gateway` (`spiffe://pixelcloud/gateway`) on the main gRPC listener (`sso.Auth`).
  - `hub` (`spiffe://pixelcloud/hub`) on the main gRPC listener for `VerifyAccess`, `SessionAlive`, `RecoveryAccount`, `ResetPasswordByRecovery`, `CheckPassword`, and `NotifyAccount`.
  - `owner` (client cert signed by `ca.pem`) on `admin_grpc` (`admin.AuthAdmin`).

## Process, ports and configuration

| Item | Value |
|---|---|
| Binaries | `services/auth/cmd/auth`, `services/auth/cmd/migrator`, `services/auth/cmd/invite` |
| Main gRPC listener | `127.0.0.1:44044` (mTLS, SPIFFE allowlist via `grpcapp.AllowCallers`) |
| Admin gRPC listener | `127.0.0.1:44049` (`admin_grpc`, loopback + `client_ca`) |
| Configuration | `config/source-auth.example.yaml`, `deploy/vps/config/auth.yaml`, `CONFIG_PATH` |
| Data stores | PostgreSQL (`sso` DB, role `auth`), `redis-auth` (`127.0.0.1:6379`, ACL user `auth`) |
| Health | gRPC Health (`grpc.health.v1.Health`) |

## Dependencies

- **PostgreSQL (`sso`):** migrated ahead of startup by `auth-migrate` (`services/auth/cmd/migrator`). At runtime `auth` connects as role `auth` (row read/write only on its tables).
- **Redis (`redis-auth`):** sessions, refresh token tracking, OAuth state, login failure counters, TV login codes.
- **External (optional):** Resend (`mail.resend_api_key` + `mail.from`) for verification/reset/notification emails, GitHub OAuth (`providers.github`), Steam OpenID/Web API, and MaxMind GeoLite2 (`geoip.path`) for session location labels.

## State and data

- **PostgreSQL (`users`, `apps`, `invites`, `email_tokens`):** persistent account and invite records. Emails are sealed with `email.enc_key` and indexed with `email.hmac_key`; passwords and email codes are stored as bcrypt hashes.
- **Redis (`redis-auth`):** ephemeral/TTL-bound state (`server_session:app_id:...`, `server_session_index:user_id:...`, `oauth_session:...`, login failure windows, TV login sessions). Survives restart via AOF; losing Redis logs users out and clears active TV/OAuth flows.

## Main flows

- `../flows/authentication.md`

## Failure modes and limits

- **Missing `CHANGE_ME` / strict config:** in `environment: prod`, `auth` refuses to start if template placeholders remain or unknown config keys are present.
- **Lost `email.hmac_key`:** breaks email lookup for all existing accounts.
- **Login rate limit:** `login_limit.failures` (default `10`) failed attempts within `login_limit.window` (default `15m`) lock further attempts for that email until the window passes without a failure.
- **Unauthorized gRPC caller:** any method missing from `services/auth/internal/transport/grpcapi/callers.go` is rejected with `codes.PermissionDenied`.

## Code map

- `services/auth/cmd/auth` — main service binary
- `services/auth/cmd/migrator` — schema migrator and `auth` DB role setup
- `services/auth/cmd/invite` — CLI helper to create invites
- `services/auth/internal/app` — `app.go` — wires Postgres, Redis, adapters, domain, and gRPC servers
- `services/auth/internal/transport/grpcapi` — `callers.go` and handlers — `sso.Auth` and `admin.AuthAdmin`
- `services/auth/internal/domain/` — `account`, `accounts`, `admin`, `invites`, `mailing`, `oauth`, `scenarios`, `sessions`, `steam`, `tvlogin`
- `services/auth/internal/adapters/` — `postgres`, `redis`, `mail`, `geo`, `steamopenid`, `steamprofile`
