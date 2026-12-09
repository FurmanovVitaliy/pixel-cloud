# <Contract name>

> Purpose: define the contract between components: messages, routes, keys or schemas.
> Scope: the contract only; behavior belongs in `../services/` and `../flows/`.
> Status: DRAFT
> Verified against: <commit> (YYYY-MM-DD)
> Primary code paths:
>   - common/protos/proto/**
> Related docs:
>   - ../services/<service>.md
> Update triggers:
>   - common/protos/proto/**
>   - changes to routes, fields, error codes or storage keys

## Scope

Which components and versions this contract covers.

## Definitions

Terms and identifiers used below.

## Messages, routes or keys

Describe the shape, not the implementation.

| Name | Direction or owner | Fields / parameters | Notes |
|---|---|---|---|
| `Example` | client → gateway | `id`, `value` | ... |

## Errors

| Code | Meaning | Retryable |
|---|---|---|
| ... | ... | yes / no |

## Compatibility and versioning

What can change without breaking callers, and what requires a migration.

## Examples

Request and response examples, or a small schema excerpt.

## Code map

- `common/protos/proto/...` — `file.proto` — `Service.Method`.
- `path/to/package` — `file.go` — `Symbol`.
