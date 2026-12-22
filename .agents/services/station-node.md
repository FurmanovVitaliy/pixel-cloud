# Station node service

> Purpose: explain how `station-node` runs on a gaming PC, its boundaries, drivers, session sandbox, and streaming pipeline.
> Scope: `station-node` only; cross-service sequences belong in `../flows/`.
> Status: CURRENT
> Verified against: `f0d51e2` (2026-12-11), `795084c` (encoders) (2026-12-22)
> Primary code paths:
>   - `station-node/cmd/**`
>   - `station-node/internal/**`
>   - `station-node/pkg/wrtc/**`
>   - `station-node/docker/session/**`
> Related docs:
>   - `../../station-node/README.md`
>   - `../architecture/security.md`
>   - `../flows/station-lifecycle.md`
>   - `../flows/play-session.md`
>   - `../flows/webrtc-signaling.md`
>   - `../flows/game-library.md`
> Update triggers:
>   - `station-node/**`
>   - new station drivers or changes to session sandbox/streaming

## Responsibility

`station-node` runs on a Linux gaming PC (or a CPU-only host for lightweight demo showcase sessions). It enrolls and registers the station with `hub`, scans local or Steam game libraries, executes hub commands, launches one isolated Docker container per play session, captures and encodes video/audio via VA-API or CPU `x264enc` (`media: software`), streams media and receives player input over WebRTC, and syncs sealed player save archives with `hub`.

## Boundaries

- **Owns:** local game scanning, session container lifecycle, virtual gamepad (`/dev/uinput`), RTP-to-WebRTC media pipeline, local save staging during an active session, and station self-update/installation.
- **Does not own:** player accounts, global game catalog, matchmaking, or authoritative save storage.
- **Callers:** `hub` dispatches commands and WebRTC signaling over the station's bidirectional gRPC stream (`StationNodeHub`); local developers can optionally enable `debug_api` on `127.0.0.1` in `local`/`dev` environments.

## Process, ports and configuration

| Item | Value |
|---|---|
| Binary | `station-node/cmd` (`pixel-cloud-station`, also handles `install`, `update`, etc.) |
| Outbound connection | `hub` (`hub_client.target`, default `${VPS_TUNNEL_ADDR}:44046`, TLS over WireGuard, hub verified by `hub_ca`) |
| Local debug API | `127.0.0.1:<port>` (`debug_api.enabled`, `local`/`dev` only; see `station-node/docs/DEBUG_API.md`) |
| Configuration | `station-node/config/local.example.yaml`, strict YAML (unknown keys rejected) |
| Data stores | Local disk (station identity/DTLS/cert keys, WireGuard config, ephemeral session save dir) |

## Dependencies

- **`hub`:** TLS gRPC over WireGuard (no client certificate) (`RegisterStation`, `StreamData`, `StreamSignalingWebRTC`, `GetSaves`, `PutSaves`, `PutSessionReport`).
- **Docker:** runs the session image (`station-node/docker/session/`).
- **Linux kernel/hardware:** AMD or Intel GPU with VA-API (`/dev/dri`), `/dev/uinput` for virtual gamepads, and WireGuard.
- **Player client:** direct or TURN-relayed WebRTC peer connection (`station-node/pkg/wrtc/`).

## State and data

- **Persistent on station:** in `steam` mode, the station's Steam client (`steam/client/<version>`) and its copy of each runtime build of the library (`steam/runtimes/<name>/<buildid>`), which session copies are cloned from; Ed25519 identity key, persistent DTLS certificate, owner-signed `StationCert`, WireGuard configuration, and the shader cache (`shader-cache/` next to `users_dir`): Mesa's compiled shaders for the station's GPU and the session image's Mesa, shared by all sessions, capped at 10 GB (`MESA_SHADER_CACHE_MAX_SIZE`), and in `steam` mode vkd3d-proton's Direct3D 12 translations in `vkd3d/<steam app id>/` (`VKD3D_SHADER_CACHE_PATH`; the game's folder is an overlay discarded with the session). It is mounted at `~/.cache/pixel-cloud-shaders` so it stays out of player data. A game compiles its shaders on the first run on a station; later runs there reuse them ([`ADR-0008`](../decisions/ADR-0008-station-wide-shader-cache.md)).
- **Ephemeral:** per-session Docker container (`--rm`), the session's copies of the Steam client and runtimes (`steam/sessions/<id>`, removed with the session; one more is kept made ahead for the next session, `steam/sessions/.spare`, and removed when the station starts), and unpacked player save directory. Saves are downloaded from `hub` before launch and sealed/uploaded back to `hub` on checkpoint/stop.

## Main flows

- `../flows/station-lifecycle.md`
- `../flows/command-dispatch.md`
- `../flows/play-session.md`
- `../flows/webrtc-signaling.md`
- `../flows/game-library.md`

## Failure modes and limits

- **Platform/driver limits:** `docker` (sandbox), `uinput` (input), and `vaapi` / `software` (media) drivers are implemented; Linux only.
- **Driver readiness:** at startup `station-node` checks driver readiness and reports any unready driver to `hub` (visible in the owner panel).
- **Encoders:** at startup a station that encodes on the GPU asks the session image which codecs it encodes there and offers browsers only those; a failed check, or a GPU without H.264 encoding, is reported to `hub` the same way ([streaming](../engineering/streaming.md)).
- **Failed sessions:** crash/failure diagnostics are packaged and uploaded to `hub` via `PutSessionReport`.

## Code map

- `station-node/cmd/` — station entrypoint and installer/updater subcommands
- `station-node/internal/app/` — wires config, driver registry, domain services, and hub transport
- `station-node/internal/transport/hub/` — hub gRPC client, registration, command loop, signaling
- `station-node/internal/transport/debug/` — local-only HTTP debug API
- `station-node/internal/domain/` — `sessions`, `library`, `saves`, `monitoring`, `streaming`
- `station-node/internal/drivers/` — `sandbox/docker`, `input/gamepad`, `input/steamproxy`, `media/vaapi`, `media/software`
- `station-node/internal/adapters/` — `rtp`, `hubsaves`, `hubreports`
- `station-node/internal/install/` — enrollment, WireGuard, systemd, self-update
- `station-node/pkg/wrtc/` — WebRTC peer implementation
