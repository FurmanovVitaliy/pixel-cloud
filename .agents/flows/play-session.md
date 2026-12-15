# Play session flow

> Purpose: explain the end-to-end lifecycle of a play session from `POST /play` through station selection, save restore, container launch, streaming, and teardown.
> Scope: session creation, station selection, save sync, and teardown; WebRTC SDP/ICE exchange belongs in `webrtc-signaling.md`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `services/hub/internal/domain/play/play_usecase.go`
>   - `services/hub/internal/adapters/redis/signaling_bus.go`
>   - `station-node/internal/domain/sessions/create.go`
>   - `station-node/internal/domain/sessions/launch.go`
>   - `station-node/internal/domain/sessions/stop.go`
> Related docs:
>   - `../services/hub.md`
>   - `../services/station-node.md`
>   - `command-dispatch.md`
>   - `webrtc-signaling.md`
> Update triggers:
>   - `services/hub/internal/domain/play/**`
>   - `station-node/internal/domain/sessions/**`

## Trigger

An authenticated player selects a game and triggers `POST /play` (via `frontend` or `tv-native`).

## Participants

| Participant | Role in the flow |
|---|---|
| `frontend` / `tv-native` | Requests a play session, opens signaling WebSocket (`GET /play`), plays WebRTC stream |
| `gateway` | Proxies `POST /play` (`GatewayHub/BindPlayer`), `GET /play` (WS), and `EndPlay` |
| `auth` | Verifies the player's access/session (`VerifyAccess`, `SessionAlive`) |
| `hub` | Enforces rate limits (`plays_per_minute`), picks a station, records session in `redis-hub`, dispatches commands |
| `station-node` | Pulls sealed saves, launches the Docker session container, streams media, uploads saves on stop |

## Sequence

```mermaid
sequenceDiagram
  participant C as Client
  participant G as gateway
  participant H as hub
  participant S as station-node
  C->>G: POST /play (game_id)
  G->>H: BindPlayer (with auth cookies)
  H->>H: verify player, rate limit, pick station
  H->>S: Command: CreateSession + Launch (via CommandBus)
  S->>H: GetSaves (fetch sealed save archive)
  S->>S: unpack saves, docker run session container
  S-->>H: session ready
  H-->>C: success + session_id
  Note over C,S: WebRTC signaling (GET /play): hub attaches StationCert to the station's SDP offer
  C--xG: WebSocket drops
  H->>S: Command: pause_play_session (session stays, client may return)
  C->>G: EndPlay (or idle timeout)
  G->>H: EndPlay
  H->>S: Command: StopSession
  S->>H: PutSaves (sealed PCA1 archive)
  S->>S: remove container & local user dir
```

## Success path

1. `hub` verifies the player with `auth`, enforces `limits.plays_per_minute`, and selects an available online station that has the requested game (preferring proximity when GeoIP is available).
2. `hub` creates a `PlaySessionRecord` in `redis-hub` (`PlaySessionStore`) and dispatches session creation/launch to the chosen station via `CommandBus`.
3. `station-node` fetches the player's sealed save archive from `hub` (`GetSaves` using a save grant), unpacks it into the session directory, and starts the Docker container (`docker run`).
4. The client opens `GET /play` WebSocket and connects over WebRTC (see `webrtc-signaling.md`).
5. If the signaling WebSocket drops, `hub` detaches the client and sends `pause_play_session`; the container keeps running and the client can reconnect.
6. When the player ends the session (or idle timeout / station disconnect occurs), `station-node` stops the container, seals and uploads saves via `PutSaves`, and removes local player data.

## Failures and recovery

| Failure | What happens | What the caller sees |
|---|---|---|
| No eligible station online | Station selection finds no capacity/game match | `BindPlayer` returns unavailable error |
| Session container fails to start | `station-node` collects logs/diagnostics and calls `PutSessionReport` | Session creation fails; report visible in owner panel |
| Client disconnects temporarily | `PlaySessionStore.DetachClient` sets an idle timeout and the station pauses the session (`pause_play_session`) | Client can reconnect within the idle window; otherwise session closes |
| Unknown/expired session on WS | `gateway` `GET /play` receives not-found from `hub` | WebSocket closes with custom code `4404` |

## Guest showcase variant

A visitor without an account plays on the optional guest showcase instead: a service of its own
(`services/demo`) with a station of its own that `hub` never sees. Its bind, connect and end follow
the same station commands (`CreatePlaySession`, `StartPlaySession`, `PausePlaySession`,
`StopPlaySession`) under `/demo/api`, without saves or Steam. See
[`../services/demo.md`](../services/demo.md).

## Invariants

- Player save data on `station-node` exists only for the duration of the active play session.
- `StationCert` reaches the client on the station's SDP offer (`station_cert` in `signaling.proto`), not in `BindPlayerResponse`, so it verifies the station's identity and DTLS fingerprint before streaming.

## Code map

- `services/hub/internal/domain/play/play_usecase.go` — `BindPlayer`, `EndPlay`, session orchestration
- `services/hub/internal/adapters/redis/signaling_bus.go` — `PlaySessionStore` (`CreateSession`, `AttachClient`, `DetachClient`, `CloseSession`)
- `station-node/internal/domain/sessions/` — `create.go`, `launch.go`, `stop.go`, `report.go`
