# ADR-0003: SPIFFE mTLS and per-method gRPC caller allowlists

- Status: accepted
- Date: 2026-12-08
- Related: [`../architecture/security.md`](../architecture/security.md), [`../contracts/grpc.md`](../contracts/grpc.md)
- Supersedes: none

## Context

`auth` and `hub` expose sensitive internal RPCs (such as token verification, account recovery, and station control). Relying solely on loopback or private-network IP checks does not distinguish which service is calling or prevent lateral calls if one service is compromised.

## Decision

All inter-service gRPC connections use mutual TLS with certificates issued by the owner's CA carrying a single `spiffe://pixelcloud/<service>` URI SAN (`gateway`, `hub`, `auth`). Both `auth` and `hub` wrap their gRPC servers with `grpcapp.AllowCallers` (`common/utils/grpc/grpcapp/callers.go`), which denies any RPC not explicitly mapped to the caller's service identity in `callers.go` / `access.go`.

## Consequences

- Adding a new gRPC method requires explicitly authorizing its caller(s) in `callers.go` or `access.go`; forgetting to do so fails closed with `codes.PermissionDenied`.
- Service certificates must be provisioned via `pixel-cloud-owner service-certs` before services can start in production.

## Alternatives considered

- **Private-network IP allowlisting (`PrivateNetworkOnly`) without mTLS:** rejected because it does not authenticate the calling service on shared host networking.

## Public/private note

This is a distilled public record for contributors. It is not a copy of the private ADR log.
Do not include internal hostnames, customer data, private plans or links to private notes.
