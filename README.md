<div align="center">

# PixelCloud

**Your games, on any screen — streamed from your own PC.**

A self-hosted cloud gaming system: the games run on your gaming PC and play in any browser or on
Android TV, for you and the people you invite.

[![CI](https://github.com/FurmanovVitaliy/pixel-cloud/actions/workflows/ci.yml/badge.svg)](https://github.com/FurmanovVitaliy/pixel-cloud/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/FurmanovVitaliy/pixel-cloud?include_prereleases&sort=semver)](https://github.com/FurmanovVitaliy/pixel-cloud/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/FurmanovVitaliy/pixel-cloud?filename=services%2Fhub%2Fgo.mod)](go.work)
[![Discussions](https://img.shields.io/github/discussions/FurmanovVitaliy/pixel-cloud)](https://github.com/FurmanovVitaliy/pixel-cloud/discussions)

[**Try the live demo**](https://pixcl.dev/demo) ·
[Deploy it](docs/deploy/vps.md) ·
[How it works](#how-it-fits-together) ·
[Contribute](CONTRIBUTING.md)

<img src=".github/assets/home.webp" alt="The PixelCloud home page" width="900">

</div>

## Why PixelCloud

- **Nothing to install for players.** A browser with WebRTC is enough: desktop, laptop, tablet or
  phone. Android TV has its own app and signs in with a short code.
- **Your hardware, your games.** The games stay installed on your own PC. The default **circle
  mode** streams DRM-free games, such as GOG titles, to a small circle of people you invite.
- **Built for latency first.** The stream trades frame rate before picture quality and picture
  quality before delay. On a clean 1080p Wi-Fi path the measured frame delay is about 50 ms at the
  median ([methodology and numbers](.agents/engineering/performance.md)).
- **One clean container per session.** Each play session runs in its own container on the station,
  with the player's saves kept between sessions.
- **Gamepad-first, touch-friendly.** The whole site can be driven with a gamepad; without one, a
  phone or tablet shows an on-screen gamepad over the game.
- **Optional Steam mode.** Each player signs in with their own Steam account and plays the games
  they own.
- **Operator tooling included.** A local owner panel enrolls and revokes stations, signs station
  releases, manages WireGuard peers and backups, and shows the services' status and logs.

## A look around

<div align="center">

<img src=".github/assets/library.webp" alt="The game library" width="900">

<br><br>

<img src=".github/assets/game.webp" alt="A game's page with its screenshots" width="900">

<br><br>

<img src=".github/assets/devices.webp" alt="The library and a game's page on a phone and a tablet" width="900">

<br><br>

<img src=".github/assets/filters.webp" alt="Library filters" width="440">
&nbsp;
<img src=".github/assets/demo.webp" alt="The guest showcase" width="440">

</div>

> [!TIP]
> The [live demo](https://pixcl.dev/demo) streams a DRM-free game for a few minutes, no account
> needed. It serves one visitor at a time from a CPU-encoded station, so it shows the flow rather
> than the best picture a GPU station gives.

## How it fits together

```mermaid
flowchart LR
  client[player's browser or Android TV] -- "HTTPS + WebSocket" --> gateway
  gateway -- "gRPC" --> auth
  gateway -- "gRPC" --> hub
  hub -- "gRPC over WireGuard: register, commands, signaling" --> station[station-node]
  station -- "docker run" --> session[game session container]
  session -- "RTP over unix sockets" --> station
  client <-- "WebRTC: video, audio, input" --> station
  client -. "relay fallback" .-> turn[TURN relay on the control plane]
  station -. "relay fallback" .-> turn
```

- **gateway** is the only public HTTP/WebSocket API entry point; Caddy terminates TLS and serves the
  site.
- **auth** manages accounts, invitations, sessions and tokens, including email confirmation,
  password reset and optional Steam sign-in.
- **hub** keeps the station registry, the game library, play sessions, player saves and stats, and
  relays WebRTC signaling.
- **station-node** runs on the gaming PC: it registers with the hub, starts one container per play
  session, captures and encodes the game, and streams it to the player.
- **frontend** is the browser client; **tv-native** is the Android TV client.
- **owner** is the operator's local panel and CLI on the owner's PC.
- WebRTC connects the player to the station directly when possible and falls back to the TURN relay
  on the control plane.

## Get started

### What you need

| Part | Requirements |
|---|---|
| Station | A Linux gaming PC with Docker, an AMD or Intel GPU with VA-API, access to `/dev/uinput`, and WireGuard. The games are installed locally. |
| Control plane | An always-on Linux host with Docker, a public IPv4 address and a domain. The deployment template targets Debian and terminates TLS with Caddy. |
| Player | A browser with WebRTC and a gamepad, or an Android TV device. |

### Deploy

| Setup | Guide |
|---|---|
| Control plane on a VPS, station on your home PC (recommended) | [`docs/deploy/vps.md`](docs/deploy/vps.md) |
| Everything on one machine | [`docs/deploy/self-hosted.md`](docs/deploy/self-hosted.md) |
| Configure, upgrade, troubleshoot | [`docs/README.md`](docs/README.md) |
| Build the Android TV app | [`tv-native/README.md`](tv-native/README.md) |

Known limitations are listed in [`docs/known-limitations.md`](docs/known-limitations.md).

> [!CAUTION]
> **The station is not a trusted environment. Run it only on hardware you control.** During a
> session the station holds the player's data and, in Steam mode, the player's Steam session.
> Renting a station or running it on someone else's PC is an unsupported configuration.
>
> **Steam mode** is optional and off by default. The operator of a deployment is responsible for
> complying with the Steam Subscriber Agreement and the Steam Web API terms of use; every
> deployment needs its own Steam Web API key. See [`SECURITY.md`](SECURITY.md).

## Project status

PixelCloud is **alpha**. It powers a live deployment, but interfaces and configuration may still
change between releases. See the [changelog](CHANGELOG.md) for what each release brings.

## Contributing

Contributions are welcome — code, documentation, testing on new hardware, or ideas.

- Start with [`CONTRIBUTING.md`](CONTRIBUTING.md): setup, checks (`scripts/ci.sh`) and the pull
  request flow.
- Look for issues labelled
  [`good first issue`](https://github.com/FurmanovVitaliy/pixel-cloud/labels/good%20first%20issue)
  or [`help wanted`](https://github.com/FurmanovVitaliy/pixel-cloud/labels/help%20wanted).
- Ask questions and share ideas in
  [Discussions](https://github.com/FurmanovVitaliy/pixel-cloud/discussions).
- Report vulnerabilities privately as described in [`SECURITY.md`](SECURITY.md).

| I want to… | Read |
|---|---|
| Find technical documents by task | [`.agents/README.md`](.agents/README.md) |
| Understand the station | [`station-node/README.md`](station-node/README.md) |
| See the public decision records | [`.agents/decisions/README.md`](.agents/decisions/README.md) |
| Read the documentation rules | [`AGENTS.md`](AGENTS.md), then [`.agents/AGENTS.md`](.agents/AGENTS.md) |
| Run the smoke test | [`scripts/smoke/README.md`](scripts/smoke/README.md) |

### Repository layout

| Path | What it contains |
|---|---|
| `services/` | control-plane services: `auth`, `gateway`, `hub` and the guest showcase `demo` |
| `station-node/` | the station agent, installer, session image and streaming stack |
| `frontend/` | the browser client |
| `tv-native/` | the Android TV client |
| `owner/` | the operator's local panel and CLI |
| `common/` | shared protobuf contracts, trust and utilities |
| `config/` | example service configurations |
| `deploy/` | deployment assets |
| `scripts/` | build, test and smoke-run helpers |
| `docs/` | operator and contributor documentation |
| `.agents/` | agent map, documentation policy, public ADRs and templates |

## License

MIT. See [`LICENSE`](LICENSE).
