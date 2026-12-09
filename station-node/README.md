# Station node

> **Security notice:** A station holds player data during a session (and Steam sign-in in Steam mode). Run it only on hardware you own; rented or third-party PCs are unsupported.

The station is the program on a gaming PC that runs players' games and streams them. It registers
with the hub, takes the hub's commands over gRPC, runs each play session in a container of the
session image, and streams the game's picture and sound to the player's browser over WebRTC; the
player's input comes back the same way.

## How it fits

```mermaid
flowchart LR
  hub[hub] <-- "gRPC: register, commands, signaling" --> station
  station -- "docker run" --> session[session container]
  session -- "RTP over unix sockets" --> station
  station <-- "WebRTC: picture, sound, input" --> browser[player's browser]
```

- The hub chooses the station, asks it to create, start, pause and stop sessions, and relays the
  WebRTC signaling between the station and the player.
- The station reports its load every 30 s and its library of games every hour.
- A session runs in its own container: no network in the circle mode, the station's GPU, a
  virtual gamepad and the player's own data directory.

## Layout

```
cmd/                      main: the station, and the installer's commands (install, update, …)
config/                   the example config, gamepad layouts, the RTP ports, seccomp profiles
docker/session/           the session image: capture, encoder, the game's launcher
internal/
  app/                    builds the station from its config; the drivers' registry
  config/                 the config: Default() with the file over it
  transport/hub/          the link with the hub: registration, commands, reports, signaling
  transport/debug/        a local HTTP API for development (local and dev only, 127.0.0.1)
  domain/sessions/        play sessions: create, launch, stream, wait for the player, stop
  domain/library/         the library of games: catalogs (circle mode), Steam libraries (steam mode)
  domain/saves/           the players' data, kept in step with the hub's copy
  domain/monitoring/      the station's load
  domain/streaming/       WebRTC of a session
  drivers/                the platform, one package per axis: sandbox/docker, input/gamepad,
                          input/steamproxy, media/vaapi
  adapters/               rtp (the ports a session's media comes in on), hubsaves and hubreports
                          (the players' data and the reports of failed sessions, to the hub)
  install/                the installer: enrollment, WireGuard, systemd, self-update
pkg/wrtc/                 the station's WebRTC peer
```

## Run it in development

From the repository root, with a hub running (see `scripts/smoke`, which starts the whole system):

```bash
cp station-node/config/local.example.yaml station-node/config/local.yaml
# edit hub_client.target, scanner_search.catalogs, session.users_dir
go run ./station-node/cmd -config station-node/config/local.yaml
```

The config refuses keys it does not know and names every problem at once. `session.drivers`
chooses the platform: `docker`, `uinput` and `vaapi`. What is not ready reaches the owner's panel
through the hub.

With `debug_api.enabled` in the local or dev environment, the station answers on
`127.0.0.1:<port>` (see [docs/DEBUG_API.md](docs/DEBUG_API.md)).

## Install it on a gaming PC

The owner builds the station binary with the site's address and the owner's key, and a player
installs it with a code from their account page:

```bash
sudo ./pixel-cloud-station install -code <install code>
```

The installer enrolls the station over HTTPS, waits for the owner to accept it, then sets up the
WireGuard tunnel to the hub, the systemd service, the session network and image, and self-update.

## Test

```bash
scripts/test-go.sh station-node   # unit tests with -race and the coverage floors
scripts/smoke/smoke.sh all        # the whole system with a station; needs a GPU and /dev/uinput
```

`internal/transport/hub/station_test.go` holds the station to its contract with the hub.
