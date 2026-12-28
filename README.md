<div align="center">

# PixelCloud

**Let your friends play the games on your PC, right in their browser.**

Self-hosted cloud gaming: the games run on your own Linux gaming PC and stream over WebRTC to any
browser or to Android TV, for you and the people you invite.

[![CI](https://github.com/FurmanovVitaliy/pixel-cloud/actions/workflows/ci.yml/badge.svg)](https://github.com/FurmanovVitaliy/pixel-cloud/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/FurmanovVitaliy/pixel-cloud?include_prereleases&sort=semver)](https://github.com/FurmanovVitaliy/pixel-cloud/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/FurmanovVitaliy/pixel-cloud?filename=services%2Fhub%2Fgo.mod)](go.work)
[![Discussions](https://img.shields.io/github/discussions/FurmanovVitaliy/pixel-cloud)](https://github.com/FurmanovVitaliy/pixel-cloud/discussions)

[**▶ Try the live demo, no account needed**](https://pixcl.dev/demo)

[Deploy it](docs/deploy/vps.md) ·
[How it compares](#how-it-compares) ·
[How it works](#how-it-fits-together) ·
[Contribute](CONTRIBUTING.md)

<img src=".github/assets/hero.webp" alt="The PixelCloud library in a desktop browser, on a tablet and on a phone" width="900">

**~50 ms median frame delay at 1080p on clean Wi-Fi** ·
H.265 / H.264 / AV1 on AMD and Intel GPUs ·
browser and Android TV clients

</div>

## What it takes

- **A Linux gaming PC** with an AMD or Intel GPU. The games stay installed there, and it renders and
  encodes them. NVIDIA is not supported yet
  ([#5](https://github.com/FurmanovVitaliy/pixel-cloud/issues/5), help wanted).
- **A small VPS and a domain** for the site, the accounts and the signaling
  ([guide](docs/deploy/vps.md)), or [everything on one machine](docs/deploy/self-hosted.md).
- **A browser** on the player's side: desktop, laptop, tablet or phone. Android TV has its own app.

The full list is in [What you need](#what-you-need).

## A look around

<div align="center">

<img src=".github/assets/game.webp" alt="A game's page: its logo, screenshots, the time to beat, achievements and a journal" width="900">

*A game's page: how long it takes to beat and how far you are, Steam achievements, and a journal for
where you stopped.*

<br>

<img src=".github/assets/split.webp" alt="The Split view of the library: covers beside the selected game's details" width="900">

*The library has three views. This is Split; the first picture shows Reel, and there is a plain Grid.*

<br>

<img src=".github/assets/devices.webp" alt="The library and a game's page on two phones and a tablet" width="900">

*The same site on a phone and a tablet.*

<br>

<a href="https://youtu.be/hCejbBg6_PY"><img src=".github/assets/play.gif" alt="Forza Horizon 4 streamed to a browser; click to watch the video on YouTube" width="720"></a>

*Forza Horizon 4 streamed to a browser at 1440p, with the stream's numbers on screen.
[Watch the video](https://youtu.be/hCejbBg6_PY).*

</div>

> [!TIP]
> The [live demo](https://pixcl.dev/demo) streams a DRM-free game for a few minutes, no account
> needed. It serves one visitor at a time from a CPU-encoded station, so it shows the flow rather
> than the best picture a GPU station gives.

## For players

- **Nothing to install.** A browser with WebRTC is enough. The Android TV app signs in with a short
  code shown on the screen.
- **A gamepad, a keyboard or a touch screen.** The whole site can be driven with a gamepad. On a
  touch screen without one, an on-screen gamepad appears over the game; its layout is yours to edit
  and follows your account to every device.
- **Your saves follow you** between sessions and stations. They are encrypted under your devices'
  keys, so the server stores them without being able to read them.
- **A dropped connection does not end the game.** The session waits on the station for you to come
  back.
- **Your own Steam library** in Steam mode: sign in with Steam and play the games you own that are
  installed on the station.

## For hosts

- **Your hardware, your games.** Nothing is uploaded to a third party, and no game store account is
  shared between players.
- **Invite-only by default.** Players register with an invitation code; email confirmation and
  password reset are built in.
- **Latency first.** The stream gives up frame rate before picture quality, and picture quality
  before delay. Bitrate control was tuned against clean and noisy Wi-Fi, 4G, long-RTT and
  bufferbloat profiles ([methodology and numbers](.agents/engineering/performance.md)).
- **Modern games, not only retro.** At 1440p over H.265 a station has run Stalker 2 for over half
  an hour without a capture error. Compiled shaders are cached per station.
- **One clean container per session**, removed when the session ends. In circle mode it has no
  network at all.
- **The VPS is not trusted with your players.** Browsers check each station against a certificate
  signed by the owner's key, which never leaves the owner's PC, so a compromised VPS cannot swap in
  a rogue station.
- **Operator tooling included.** A local owner panel enrolls and revokes stations, publishes
  signed station releases, manages WireGuard peers and backups, and shows service status and logs.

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
