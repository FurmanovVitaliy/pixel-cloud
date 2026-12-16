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

<a href="https://youtu.be/hCejbBg6_PY"><img src=".github/assets/play.gif" alt="Forza Horizon 4 streamed to a browser; click to watch the video on YouTube" width="900"></a>

**~50 ms median frame delay at 1080p on clean Wi-Fi** ·
H.265 / H.264 / AV1 on AMD and Intel GPUs ·
browser and Android TV clients

</div>

## For players

- **Nothing to install.** A browser with WebRTC is enough: desktop, laptop, tablet or phone.
  Android TV has its own app and signs in with a short code shown on the screen.
- **Play with a gamepad, a keyboard or a touch screen.** The whole site can be driven with a
  gamepad; on a phone, a tablet or a laptop's touch screen without one, an on-screen gamepad
  appears over the game. Drag, resize and hide its buttons, pick a clean or a pixel look, and keep
  three named layouts that follow your account to every device.
- **Your saves follow you.** Saves are kept between sessions and on every station of the
  deployment. They are encrypted under your devices' keys, so the server stores them without being
  able to read them.
- **A dropped connection does not end the game.** If the network drops, the session pauses on the
  station and you can come back to it.
- **Your own Steam library** in Steam mode: sign in with your Steam account and play the games you
  own that are installed on the station.

## For hosts

- **Your hardware, your games.** Games stay installed on your own Linux PC. Nothing is uploaded to
  a third party, and no game store account is shared between players.
- **Latency first.** The stream gives up frame rate before picture quality, and picture quality
  before delay. Bitrate control was tuned against clean and noisy Wi-Fi, 4G, long-RTT and
  bufferbloat profiles ([methodology and numbers](.agents/engineering/performance.md)).
- **Modern games, not only retro.** At 1440p over H.265 a station has run Stalker 2 for over half
  an hour without a capture error. Compiled shaders are cached per station, so a game's second
  launch on that station does not compile them again.
- **One clean container per session.** Each session runs in its own Docker container, which is
  removed when the session ends. In circle mode the container has no network at all.
- **Invite-only by default.** Players register with an invitation code; email confirmation and
  password reset are built in.
- **A cheap VPS is enough for the control plane.** The heavy work happens on the station; the VPS
  runs the site, accounts, signaling and a TURN relay for players with no direct path.
- **The VPS is not trusted with your players.** Browsers check each station against a certificate
  signed by the owner's key, which never leaves the owner's PC, so a compromised VPS cannot swap in
  a rogue station.
- **Operator tooling included.** A local owner panel enrolls and revokes stations, publishes
  signed station releases, manages WireGuard peers and backups, and shows service status and logs.

## Two ways to share games

| | Circle mode (default) | Steam mode (optional) |
|---|---|---|
| Games | DRM-free games in folders on the station, such as GOG titles | Steam games installed on the station |
| Who can play a game | every invited player | a player whose Steam account owns it; the hub checks ownership through the Steam Web API |
| Player's store account | none | the player's own, linked with Steam sign-in |
| Session container | no network, read-only root filesystem | own Docker network and a writable root, so Steam can run |
| Operator needs | nothing beyond the deployment | an own Steam Web API key and compliance with Steam's terms |

In Steam mode the player signs in to Steam inside the stream once. On a station the owner marks as
trusted, the sign-in is kept for the next session: the browser encrypts it under the player's
device keys, so the control plane stores it without being able to read it. A deployment runs in
one mode at a time.

## How it compares

PixelCloud is not the only way to stream games from your own PC. This is where it differs:

| | PixelCloud | Sunshine + Moonlight | Wolf (Games on Whales) | Steam Remote Play |
|---|---|---|---|---|
| Player installs | nothing (browser); an app on Android TV | Moonlight app | Moonlight app | Steam or Steam Link app |
| Accounts and invitations for other people | built in | no | no | Steam friends |
| Container per session | yes | no, streams the host's desktop | yes | no |
| Works outside the home network out of the box | yes, through the VPS and a TURN relay | needs port forwarding or a VPN | needs port forwarding or a VPN | through Steam's relay |
| NVIDIA GPUs | not yet ([#5](https://github.com/FurmanovVitaliy/pixel-cloud/issues/5)) | yes | yes | yes |
| Station OS | Linux | Windows, Linux, macOS | Linux | Windows, Linux, macOS |

If you want to stream your own desktop to yourself on a LAN, Sunshine + Moonlight is the simpler
choice. PixelCloud is for sharing a gaming PC with a small circle of people over the internet,
from a browser.

## A look around

<div align="center">

<img src=".github/assets/library.webp" alt="The game library" width="900">

<br><br>

<img src=".github/assets/game.webp" alt="A game's page with its screenshots" width="900">

<br><br>

<img src=".github/assets/devices.webp" alt="The library and a game's page on a phone and a tablet" width="900">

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
| Station | A Linux gaming PC with Docker, an AMD or Intel GPU with VA-API, access to `/dev/uinput`, and WireGuard. The games are installed locally. NVIDIA (NVENC) is not supported yet: [#5](https://github.com/FurmanovVitaliy/pixel-cloud/issues/5), help wanted. |
| Control plane | An always-on Linux host with Docker, a public IPv4 address and a domain. The deployment template targets Debian and terminates TLS with Caddy. |
| Player | A browser with WebRTC and a gamepad, or an Android TV device. |

### Deploy

| Setup | Guide |
|---|---|
| Control plane on a VPS, station on your home PC (recommended) | [`docs/deploy/vps.md`](docs/deploy/vps.md) |
| Everything on one machine | [`docs/deploy/self-hosted.md`](docs/deploy/self-hosted.md) |
| Configure, upgrade, troubleshoot | [`docs/README.md`](docs/README.md) |
| Build the Android TV app | [`tv-native/README.md`](tv-native/README.md) |

<!-- DRAFT: how long a first install takes, once measured on a clean machine (#6, #7). -->

Known limitations are listed in [`docs/known-limitations.md`](docs/known-limitations.md).

### Security notice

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

Technical documents by task are in [`.agents/README.md`](.agents/README.md); the reasons behind
the design are in the [public decision records](.agents/decisions/README.md).

<details>
<summary>Repository layout</summary>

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

</details>

## License

MIT. See [`LICENSE`](LICENSE).
