# <Service name>

> Purpose: explain what this service does, where its boundaries are, and how to work on it.
> Scope: this service only; cross-service sequences belong in `../flows/`.
> Status: DRAFT
> Verified against: <commit> (YYYY-MM-DD)
> Primary code paths:
>   - services/<service>/**
> Related docs:
>   - ../architecture/runtime-topology.md
>   - ../flows/<flow>.md
> Update triggers:
>   - services/<service>/**
>   - changes to ports, configuration or external contracts

## Responsibility

One paragraph: what the service exists for.

## Boundaries

What the service owns, what it explicitly does not do, and which components call it.

## Process, ports and configuration

| Item | Value |
|---|---|
| Binary | `services/<service>/cmd/<service>` |
| Listen address | `<host>:<port>` |
| Configuration | `config/<service>.yaml`, environment variables |
| Data stores | PostgreSQL / Redis / files / none |
| Health and metrics | endpoint or none |

## Dependencies

Who this service calls, and in which direction. Include timeouts and retries when they matter.

## State and data

What is kept in memory, what is persisted, what survives a restart, and what is lost.

## Main flows

List the flows that touch this service and link to them:

- `../flows/<flow>.md`

## Failure modes and limits

What can fail, what the caller sees, and what is deliberately unsupported.

## Code map

- `services/<service>/internal/...` — responsibility.
- `services/<service>/pkg/...` — responsibility.
