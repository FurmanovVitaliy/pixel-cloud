# Known limitations

> Purpose: list current user-facing and operator-facing limitations of PixelCloud.
> Scope: verified limitations in the current pre-release codebase and deployment setup.
> Status: CURRENT (2026-12-08)
> Verified against: `d394cdd` (2026-12-10); touch gamepad — `a5dfbff` (2026-12-16)
> Primary code paths:
>   - `station-node/internal/drivers/**`
>   - `station-node/internal/app/**`
>   - `deploy/vps/**`
>   - `frontend/src/features/touch-gamepad/**`
> Related docs:
>   - [`../README.md`](../README.md)
>   - [`../SECURITY.md`](../SECURITY.md)
>   - [`deploy/vps.md`](deploy/vps.md)
> Update triggers:
>   - new station drivers (GPU, OS, sandbox)
>   - clean-machine verification of the VPS or self-hosted deployment

## Pre-release status

PixelCloud is pre-release software. There are no stable releases or long-term support branches yet,
and interfaces, protobuf contracts, and configuration schemas may change before `v0.1.0`.

## Station hardware and platform

- **Linux only:** `station-node` targets Linux hosts with Docker, `/dev/uinput`, and WireGuard.
  Windows and macOS stations are not supported.
- **GPU and CPU encoding:** Hardware-accelerated gaming sessions require `vaapi` (AMD or Intel GPU
  with VA-API); NVIDIA NVENC is not implemented yet. A `software` media driver (`Xvfb` + `x264enc`)
  is available for lightweight CPU-rendered 2D/retro titles (such as Freedoom + Chocolate
  Doom at 720p@30fps), not modern 3D games.
- **Trusted hardware only:** Because the station runs the game and handles player data (and, in
  Steam mode, the player's Steam session), running a station on rented hardware or an untrusted PC
  is unsupported. See [`../SECURITY.md`](../SECURITY.md).

## Steam mode

- **Off by default:** Steam mode requires explicit configuration and the operator's own Steam Web
  API key. The operator is responsible for complying with the Steam Subscriber Agreement and Steam
  Web API terms of use.
- **Relaxed container sandbox:** In circle mode, game session containers run with no network, a
  read-only root filesystem, dropped capabilities, and confinement. Steam mode requires a writable
  root filesystem, its own Docker network, and a seccomp profile, with AppArmor and system-path
  confinement disabled so Steam can run.

## Touch gamepad

- **Triggers are digital:** LT and RT press fully; a finger cannot press them part way.
- **Vibration:** Android browsers vibrate on each press and with the game's rumble. Safari on iOS
  has no vibration for web pages; the press tick there relies on a system switch sound of iOS 18
  and later, and the game's rumble does not play.
- **One set of layouts per account:** the three layouts are not tied to a game.
- **Held input:** a button or stick held at the moment the on-screen gamepad goes away (a key is
  pressed, the layout editor opens) stays held in the game until the on-screen gamepad comes back;
  a gamepad that connects meanwhile sends its own state at once.

## Deployment and verification

- **VPS guide is partial:** [`deploy/vps.md`](deploy/vps.md) is verified against the current scripts
  and configurations, but has not yet been run end to end on a clean machine.
- **All-in-one self-hosted deployment:** [`deploy/self-hosted.md`](deploy/self-hosted.md) and
  `deploy/self-hosted/` run everything on one machine; it has not yet been verified on a clean
  machine.
- **Guest showcase:** The optional showcase (`services/demo`) serves one visitor at a time on one
  station on the VPS, CPU-encoded, for a few minutes, with no saves, no Steam and no relay: a
  visitor whose network allows no direct UDP path to the VPS cannot play it.
