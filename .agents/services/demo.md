# Demo service (guest showcase)

> Purpose: explain what the optional `demo` service does, how its own station connects to it, and what bounds a visitor.
> Scope: `services/demo` and its station on the VPS; the player's system (`auth`, `hub`, home stations) is out of scope.
> Status: CURRENT
> Verified against: `44ac298` (2026-12-11)
> Primary code paths:
>   - `services/demo/**`
>   - `deploy/vps/demo/**`
>   - `deploy/vps/bin/pixel-cloud-demo-station`
>   - `frontend/src/shared/api/demo.ts`
>   - `frontend/src/pages/demo/ui/DemoPage.tsx`
> Related docs:
>   - `../../docs/deploy/vps.md` (step 10)
>   - `../architecture/security.md`
>   - `../contracts/http-websocket.md`
>   - `station-node.md`
> Update triggers:
>   - `services/demo/**`, `deploy/vps/demo/**`
>   - changes to the station protocol (`hub.StationNodeHub`) or the site's play protocol

## Responsibility

`demo` is the guest showcase: a visitor without an account plays one game for a few minutes on a station of the showcase's own. To that station, a `station-node` with `media: software` on the VPS, `demo` is its hub: it implements the station side of `hub.StationNodeHub`, so `station-node` runs unchanged. To the browser it serves a small HTTP and WebSocket API under `/demo/api`, in the shape the site's play page already speaks.

## Boundaries

- **Owns:** the one session slot, the visitor's token, the session and disconnect limits, the per-address play limit, the catalog cards of its station's games, and the signaling between the visitor and the station.
- **Does not own:** accounts, players' data, the players' library or stations. It connects to no other service: no `auth`, no `hub`, no Redis, no database. `hub` never sees the showcase's station.
- **Callers:** browsers through Caddy (`/demo/api/*`); the showcase's `station-node` on loopback.

## Process, ports and configuration

| Item | Value |
|---|---|
| Binary | `services/demo/cmd/demo` (image `pixel-cloud/demo`, compose profile `demo`) |
| Visitors' API | `127.0.0.1:8090`, plain HTTP behind Caddy |
| Station listener | `127.0.0.1:44050`, TLS with the showcase's own certificate (`/srv/pixel-cloud/demo/station.pem`), which its station has as its hub's CA |
| Configuration | `config/source-demo.example.yaml`, `deploy/vps/demo/demo.yaml`, `CONFIG_PATH` |
| Data stores | None: the session lives in memory; a restart ends it |
| Health | `GET /healthz` |

## Dependencies

- **Its station:** `station-node` from `deploy/vps/demo/station.yaml`, run by `pixel-cloud-station-demo.service`; `hub_client.target` is `127.0.0.1:44050`. The station's WebRTC goes straight to the visitor over `DEMO_ICE_MIN_PORT`–`DEMO_ICE_MAX_PORT` UDP.
- **STUN:** the public servers of `stun_urls`, handed to visitors; never a relay.

## State and data

In memory only: the connected station's link and games, the one session (its id, the SHA-256 of its token, its start, whether the visitor is connected and until when it waits), and the play counts of the last minute per address (an IPv4 address or an IPv6 /64), bounded to 1024 addresses. The station's uploads of a visitor's data are read and thrown away; `GetSaves` always answers `up_to_date`.

## Main flows

1. **Station:** the station registers (`RegisterStation` answers `showcase`, `MODE_CIRCLE`), opens its command and signaling streams and reports its games; the catalog lists them with the config's `games` cards (matched by a part of the name or folder).
2. **Bind:** `POST /demo/api/play` with the game and the browser's screen: the slot must be free and the address within `plays_per_minute`; `demo` sends `CreatePlaySession` (username `demo_guest`) and returns the session id, a random 32-byte token and the expiry.
3. **Connect:** the page opens `GET /demo/api/signaling?token=…` and names the session in its first message; `demo` checks the token (constant time), sends `StartPlaySession` and relays the signaling both ways, always under the visitor's own session id. The page sends the station `{"clean":true}` on the keys channel: the session starts without saves.
4. **End:** `POST /demo/api/end`, the station's `SessionEnded`, `limits.session_duration` after the bind, or `limits.disconnect_timeout` without the visitor (after the bind, or after they left: the station pauses the game meanwhile). `demo` sends `StopPlaySession` and closes the visitor's signaling with `4404`.

## Failure modes and limits

- **No station:** `POST /demo/api/play` answers `503 DEMO-001`; the catalog is empty and the site hides its `Demo` tab.
- **Busy:** a second visitor gets `409 DEMO-002` until the slot frees.
- **Play limit:** `429 DEMO-004` with `Retry-After`.
- **Station failure:** a refused or unanswered command (`Create` waits up to 2 minutes, the others 30 seconds) ends the session: `503 DEMO-005`, or the signaling closes with `4503`.
- **Station gone:** the end of its command stream takes the station and its session out; a station that connects anew replaces the old one.
- **Another tab:** a second signaling connection to a session closes with `4409`.
- **Another site:** a request whose `Origin` is not `site_origin` is refused (`403 DEMO-007`, or the WebSocket upgrade fails).

## Code map

- `services/demo/cmd/demo` — the binary
- `services/demo/internal/config` — the config, its defaults and production checks
- `services/demo/internal/domain/showcase` — the slot, the token, the limits and the sweep
- `services/demo/internal/transport/station` — `hub.StationNodeHub` for the showcase's station; command dispatch, signaling routing, saves thrown away
- `services/demo/internal/transport/web` — `/demo/api/*`: catalog, play, end, ICE servers, signaling
- `services/demo/internal/app` — wiring and the two servers
- `deploy/vps/demo/` — the service's and the station's config templates, the station's unit
- `deploy/vps/bin/pixel-cloud-demo-station` — installs the service's certificate and config, the station, and starts both
