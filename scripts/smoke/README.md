# Smoke run

One command brings the whole system up from this tree on this machine and walks a player's path
through it, as a browser would, without one:

invite → register → confirm the e-mail → log in → the station's game in the library → `POST /play`
→ WebRTC connection → the game starts in its container → video frames reach the player → a pad
button reaches the game → `POST /play/end` → the container is gone.

```sh
scripts/smoke/smoke.sh all
```

The game is Wine's Notepad from the session image's Proton: a Windows program that opens a window,
so frames and input go the whole way, and needs no game files. A real game can be played instead:

```sh
SMOKE_GAMES_DIR=/path/to/games SMOKE_GAME="name" scripts/smoke/smoke.sh all
```

The path itself is a Go test, `tests/e2e` (`go test -tags e2e`); it is not part of `go test ./...`.

## What it needs

- Linux with Docker usable without `sudo`.
- A GPU with VA-API at `/dev/dri/renderD128` (the session image encodes with it).
- Write access to `/dev/uinput` for your user (the station makes a virtual pad there).
- `mkcert`, `openssl`, `envsubst`, Go (the version of `go.work`).
- Internet for the session image and games. The station asks a geolocation service before it registers only when `location.lookup_url` is set; the smoke templates leave it unset.
- With `SMOKE_GAMES_DIR`: games the station can run in the `circle` mode (Windows games run
  through the session image's Proton).

## Commands

| Command | What it does |
|---|---|
| `smoke.sh up` | Postgres and Redis in Docker (compose project `pcsmoke`); builds and starts auth, hub, gateway and a station as processes on the host; builds the session image; waits until the station registered with the hub. |
| `smoke.sh test` | Runs the player's path against the running stack. |
| `smoke.sh down` | Stops the processes, removes the station's `pcsmoke-station-*` containers and the databases' containers. `down --wipe` also drops the database. |
| `smoke.sh all` | `up`, `test`, `down`; the stack goes down even when a step fails. |

## Parameters

From the environment, or from `.smoke/env` as `KEY=value` lines (the environment wins):

| Variable | |
|---|---|
| `SMOKE_GAMES_DIR` | A directory of games the station scans. Without it, the one game is Notepad, put in `.smoke/games/notepad`. |
| `SMOKE_GAME` | The name of the game to play, or a part of it, as the library shows it. Required with `SMOKE_GAMES_DIR`; `notepad` without it. |
| `SMOKE_SESSION_IMAGE` | A session image to use instead of building `station-node/docker/session` (target `circle`). |
| `SMOKE_KEEP=1` | `all` leaves the stack up after the test. |

Ports (all on `127.0.0.1`) can be moved with `SMOKE_POSTGRES_PORT` (25432), `SMOKE_REDIS_PORT` (26379, auth's Redis), `SMOKE_REDIS_HUB_PORT` (26380, the hub's),
`SMOKE_AUTH_PORT` (24044), `SMOKE_HUB_STATIONS_PORT` (24046), `SMOKE_HUB_GATEWAY_PORT` (24047),
`SMOKE_GATEWAY_PORT` (28000), `SMOKE_STATION_DEBUG_PORT` (28080) and the station's WebRTC ports
`SMOKE_ICE_PORT_MIN`/`SMOKE_ICE_PORT_MAX` (47400–47499).

## What it touches

Everything it makes is in `.smoke/` (ignored by git): binaries, configs, logs, a certificate
authority of its own, the passwords it generates (`.smoke/secrets.env`, never printed).

It can run beside a station already installed on the same machine. It never uses `sudo`, never
touches systemd, `/etc`, udev or the firewall, and never runs `mkcert -install`: nothing is added
to the system's trust. Its station names its session containers `pcsmoke-station-*` and removes only
those; it has its own ports, socket and player directories. The games directory is mounted into
the session container read-only.

## When it fails

`all` and `test` copy what the run left into `.smoke/runs/<UTC time>/`: the logs of every process,
the last session's log (`last-session-logs/session.log`), the station's failure reports, and the
configs with their secrets masked. The test names the step that failed and what did not arrive.

## Limits

- The player plays without saves (the page's "Play without saves"): the station is not checked by
  the player and the player's data keys are not sent.
- The station registers with the hub directly by its config; the install-code path of the
  installer and the owner's panel are not part of the run.
- The hub runs in the `circle` mode; the `steam` mode is not checked.
- The test client takes H.264 and Opus only.
