# Changelog

All notable changes to PixelCloud are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [0.1.0] — 2026-12-15

The first public release.

### Added

- Control plane: `gateway`, `auth` (accounts, invitations, email confirmation, password reset,
  optional Steam sign-in) and `hub` (station registry, game library, play sessions, saves and
  stats), with a TURN relay and a deployment template for a VPS.
- Station: `station-node` with one container per play session, VA-API capture and encoding,
  WebRTC streaming with bitrate control tuned for latency, and an installer.
- Circle mode for DRM-free games shared with invited players; optional Steam mode for players'
  own Steam libraries.
- Browser client: library with search, filters and sorting, game pages with screenshots and
  trailers, play sessions with gamepad, keyboard and on-screen touch gamepad input, and an account
  page with sessions, stats and badges. Layouts for phones, tablets, desktops and ultrawide
  monitors.
- Android TV client with sign-in by code.
- Owner panel and CLI: station enrollment and revocation, signed station releases, WireGuard peers,
  backups, and service status and logs.
- Optional guest showcase (`services/demo`): a few minutes of play without an account.

[0.1.0]: https://github.com/FurmanovVitaliy/pixel-cloud/releases/tag/v0.1.0
