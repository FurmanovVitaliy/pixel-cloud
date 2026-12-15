# <Flow name>

> Purpose: explain one cross-service sequence from trigger to completion, including failures.
> Scope: this flow only; service internals belong in `../services/`.
> Status: DRAFT
> Verified against: <commit> (YYYY-MM-DD)
> Primary code paths:
>   - services/<service>/**
> Related docs:
>   - ../services/<service>.md
> Update triggers:
>   - services/<service>/**
>   - changes to the protocol or the order of steps

## Trigger

What starts the flow.

## Participants

| Participant | Role in the flow |
|---|---|
| gateway | ... |
| auth | ... |
| hub | ... |
| station-node | ... |
| browser | ... |

## Sequence

```mermaid
sequenceDiagram
  participant C as client
  participant G as gateway
  participant S as service
  C->>G: request
  G->>S: call
  S-->>G: response
  G-->>C: response
```

## Success path

What the caller observes when everything works.

## Failures and recovery

| Failure | What happens | What the caller sees |
|---|---|---|
| timeout | ... | ... |
| unavailable dependency | ... | ... |
| invalid input | ... | ... |

## Invariants

What must remain true across the flow.

## Code map

- `path/to/package` — `file.go` — `Symbol` — entry point.
- `path/to/package` — `file.go` — `Symbol` — completion or cleanup.
