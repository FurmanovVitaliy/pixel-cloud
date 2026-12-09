# Command dispatch flow

> Purpose: explain how `hub` sends commands to a connected `station-node` across Redis and correlates responses across multiple `hub` instances.
> Scope: `CommandBus` in `hub` and command handling in `station-node`; session-specific semantics belong in `play-session.md`.
> Status: CURRENT
> Verified against: `765ef27` (2026-12-08)
> Primary code paths:
>   - `services/hub/internal/adapters/redis/command_bus.go`
>   - `services/hub/internal/transport/grpcapi/`
>   - `station-node/internal/transport/hub/commands.go`
> Related docs:
>   - `../services/hub.md`
>   - `../services/station-node.md`
>   - `play-session.md`
> Update triggers:
>   - `services/hub/internal/adapters/redis/command_bus.go`
>   - `station-node/internal/transport/hub/commands.go`

## Trigger

A `hub` instance needs a specific station to execute a command (such as creating, launching, pausing, or stopping a play session), even if the station's active gRPC `StreamData` connection is held by a different `hub` instance.

## Participants

| Participant | Role in the flow |
|---|---|
|Caller `hub` instance | Publishes a command to the station's Redis channel and waits on a per-command reply channel |
| `redis-hub` | Carries pub/sub messages on `station:<id>:commands` and `command:<cmdID>:reply` |
| Stream-owning `hub` instance | Subscribed to the station's command channel; forwards the command over gRPC `StreamData` and publishes the station's reply |
| `station-node` | Executes the command locally and sends a `CommandResponse` with matching `command_id` back on `StreamData` |

## Sequence

```mermaid
sequenceDiagram
  participant H1 as Hub (caller)
  participant R as redis-hub
  participant H2 as Hub (stream owner)
  participant S as station-node
  H1->>R: SUBSCRIBE command:<cmdID>:reply
  H1->>R: PUBLISH station:<id>:commands (cmdID, replyTo, payload)
  R-->>H2: command message
  H2->>S: gRPC StreamData: CommandMessage
  S->>S: execute command
  S-->>H2: gRPC StreamData: CommandResponse (cmdID)
  H2->>R: PUBLISH command:<cmdID>:reply (response)
  R-->>H1: CommandResponse
```

## Success path

1. `CommandBus.SendCommand` subscribes to a unique reply channel for `cmdID`, publishes the encoded `wireCommand` to the station's Redis channel, and blocks until the reply arrives or `ctx` expires.
2. Whichever `hub` instance holds the station's `StreamData` stream receives the command via `SubscribeStation` and writes it to the gRPC stream.
3. `station-node` (`station-node/internal/transport/hub/commands.go`) dispatches the command to `domain/sessions` and returns a `CommandResponse` carrying the same `command_id`.
4. The stream-owning `hub` publishes the response to `replyTo`, waking `SendCommand`.

## Failures and recovery

| Failure | What happens | What the caller sees |
|---|---|---|
| Station disconnected | `StreamData` is closed; no `hub` instance is subscribed or stream send fails | `SendCommand` times out on `ctx` |
| Command timeout | `ctx` deadline expires before `station-node` replies | `SendCommand` unsubscribes and returns context deadline error |
| Station command error | `station-node` returns `CommandResponse` with error status/message | `SendCommand` returns the station's error to the caller |

## Invariants

- Every command carries a unique `command_id` and explicit `replyTo` channel so responses never cross between concurrent callers.
- Multi-instance `hub` deployments do not require sticky routing between `gateway` and `station-node` connections.

## Code map

- `services/hub/internal/adapters/redis/command_bus.go` — `NewCommandBus`, `SendCommand`, `SubscribeStation`
- `station-node/internal/transport/hub/commands.go` — station-side command dispatch and response emission
