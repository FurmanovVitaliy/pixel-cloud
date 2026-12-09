# Known limitations

> Purpose: list current user-facing and operator-facing limitations of PixelCloud.
> Scope: verified limitations in the current pre-release codebase and deployment setup.
> Status: CURRENT (2026-12-08)
> Verified against: `765ef27` (2026-12-08)
> Primary code paths:
>   - `station-node/internal/drivers/**`
>   - `station-node/internal/app/**`
>   - `deploy/vps/**`
> Related docs:
>   - [`../README.md`](../README.md)
>   - [`../SECURITY.md`](../SECURITY.md)
>   - [`deploy/vps.md`](deploy/vps.md)
> Update triggers:
>   - new station drivers (GPU, OS, sandbox)
>   - completion of self-hosted deployment guide or clean-machine verification

## Pre-release status

PixelCloud is pre-release software. There are no stable releases or long-term support branches yet,
and interfaces, protobuf contracts, and configuration schemas may change before `v0.1.0`.

## Station hardware and platform

- **Linux only:** `station-node` targets Linux hosts with Docker, `/dev/uinput`, and WireGuard.
  Windows and macOS stations are not supported.
- **VA-API GPU required:** The only implemented media driver is `vaapi` (AMD or Intel GPU with
  VA-API). NVIDIA NVENC and software-only CPU encoding (such as ARM hosts without a GPU) are not
  implemented yet.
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

## Deployment and verification

- **VPS guide is partial:** [`deploy/vps.md`](deploy/vps.md) is verified against the current scripts
  and configurations, but has not yet been run end to end on a clean machine.
- **All-in-one self-hosted guide:** A dedicated single-machine deployment guide
  (`docs/deploy/self-hosted.md`) is planned and not yet written.
- **No unauthenticated demo mode:** Accounts are invite-only by default; there is no built-in
  time-limited guest demo mode yet.
