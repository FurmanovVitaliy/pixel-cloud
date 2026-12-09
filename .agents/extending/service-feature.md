# Add a service feature or protocol change

> Purpose: guide contributors through adding or modifying an RPC, HTTP route, or domain feature across `common/protos`, `auth`, `hub`, and `gateway`.
> Scope: cross-service protocol and feature changes in Go services.
> Status: CURRENT
> Verified against: `765ef27` (2026-12-08)
> Applies to: development
> Related docs:
>   - `../contracts/grpc.md`
>   - `../contracts/http-websocket.md`
>   - `../architecture/security.md`

## What you need

- Go `1.27.4`, Docker, and `buf` (`make install-deps generate-proto`).
- Read [`../contracts/grpc.md`](../contracts/grpc.md) and [`../architecture/security.md`](../architecture/security.md).

## Steps

1. **Update protobuf contracts (if needed):** edit `.proto` files in `common/protos/proto/`, then regenerate Go and `grpc-gateway` bindings:
   ```bash
   make install-deps generate-proto
   scripts/ci.sh proto
   ```
   `buf breaking` ensures existing stations and clients are not broken.
2. **Implement domain and adapter changes** in the owning service (`services/auth/internal/domain/` or `services/hub/internal/domain/`), keeping persistence in `adapters/` and schemas in `services/auth/migrations/` if SQL changes are needed.
3. **Authorize the RPC caller:** add the new method to the mTLS caller allowlist in `services/auth/internal/transport/grpcapi/callers.go` or `services/hub/internal/transport/grpcapi/access.go`. Any RPC omitted from the allowlist is denied with `codes.PermissionDenied`.
4. **Expose via `gateway` (if public HTTP):** add `google.api.http` annotations in the `.proto` file (or a custom `GET`/`POST` handler in `services/gateway/internal/transport/httpapi/` if cookies/WebSocket/callbacks are involved).
5. **Add tests** for domain, transport, and `access`/`callers` rules.

## Verification

```bash
scripts/ci.sh proto go-lint go-dead go-test
SMOKE_STATION=0 scripts/smoke/smoke.sh all
```

## Next steps

- Update the affected documents in `.agents/contracts/`, `.agents/services/`, and `.agents/flows/`, and include the `Documentation impact` block in your PR.
