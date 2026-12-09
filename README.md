# PixelCloud

PixelCloud is a self-hosted cloud gaming system. A game runs on your own gaming PC (the
**station**) and is streamed to a browser or Android TV over WebRTC. The control plane — gateway,
authentication, hub and a TURN relay — runs on a VPS or another always-on machine.

The default **circle mode** streams DRM-free games installed on the station, such as GOG titles, to
a small circle of invited people. The optional **Steam mode** lets each player sign in to their own
Steam account and play games they own.

> **Status: pre-release.** The public documentation and deployment guides are being prepared for the
> first open-source release. Interfaces and configuration may change.

## Security notice

> [!CAUTION]
> **The station is not a trusted environment. Run it only on hardware you control.**
>
> During a session the station holds the player's data and, in Steam mode, the player's Steam
> session. Renting a station or running it on someone else's PC is an unsupported configuration.
>
> **Steam mode** is optional and off by default. The operator of a deployment is responsible for
> complying with the Steam Subscriber Agreement and the Steam Web API terms of use; every
> deployment needs its own Steam Web API key.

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
- **owner** is the operator's local panel and CLI on the owner's PC: station enrollment and
  revocation, signing station binaries and releases, WireGuard peers, backups, and the status,
  logs and configs of the VPS services.
- WebRTC connects the player to the station directly when possible and falls back to the TURN relay
  on the control plane.

## What you need

| Part | Requirements |
|---|---|
| Station | A Linux gaming PC with Docker, an AMD or Intel GPU with VA-API, access to `/dev/uinput`, and WireGuard. The games are installed locally. |
| Control plane | An always-on Linux host with Docker, a public IPv4 address and a domain. The deployment template targets Debian and terminates TLS with Caddy. |
| Player | A browser with WebRTC and a gamepad, or an Android TV device. |

## Start here

| I want to… | Read |
|---|---|
| Understand the documentation layout | [`docs/README.md`](docs/README.md) |
| Find technical documents by task | [`.agents/README.md`](.agents/README.md) |
| Read the documentation rules | [`AGENTS.md`](AGENTS.md), then [`.agents/AGENTS.md`](.agents/AGENTS.md) |
| See public decision records | [`.agents/decisions/README.md`](.agents/decisions/README.md) |
| Use a document template | [`.agents/templates/README.md`](.agents/templates/README.md) |
| Deploy on a VPS and a home PC | [`docs/deploy/vps.md`](docs/deploy/vps.md) |
| Deploy on one machine | [`docs/deploy/self-hosted.md`](docs/deploy/self-hosted.md) |
| Understand the station | [`station-node/README.md`](station-node/README.md) |
| Build the Android TV app | [`tv-native/README.md`](tv-native/README.md) |
| Run the smoke test | [`scripts/smoke/README.md`](scripts/smoke/README.md) |

## Repository layout

| Path | What it contains |
|---|---|
| `services/` | control-plane services: `auth`, `gateway` and `hub` |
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
