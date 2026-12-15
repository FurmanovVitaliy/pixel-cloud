# Changelog

All notable changes to PixelCloud are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [0.1.1] — 2026-12-15

### Fixed

- Self-hosted installs: the first start waits for Postgres over TCP. The image's
  init-time server answered on its socket first, so a migration could hit its restart and fail
  with "connection reset by peer".
- Steam mode: a game launches once Steam has settled its cloud saves, instead of cancelling the
  download and reporting "Unable to Sync"; a launch the player turns down ends the session.
- Android TV: the app's version counts from 1000, above the builds made before the public
  history, so a TV that has one takes updates again.
- `publish.sh tv` refuses to put a version on the site that is not higher than the one already
  there, since no TV would take it.
- `publish.sh tv` keeps the Android SDK path the operator set when the owner panel runs it.
- A game page that does not exist shows "not found" at once instead of retrying the request
  (thanks to @amshivang, #11).
- The `touch:` styles also apply on touch screens that have a mouse or trackpad.

### Changed

- Android TV builds with Gradle 9.9.4, Android Gradle Plugin 9.5.3 and Kotlin 2.5, with
  OkHttp 5 and current WebRTC, coroutines, BouncyCastle and ZXing.
- Updated frontend dependencies (React Query, React Router, Vite, Vitest, oxlint and others), Go
  dependencies, and Alpine 3.25 for the service images.
- CI names the blocks no test ran when a coverage floor fails, and fails when the CSS build
  warns.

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

[0.1.1]: https://github.com/FurmanovVitaliy/pixel-cloud/releases/tag/v0.1.1
[0.1.0]: https://github.com/FurmanovVitaliy/pixel-cloud/releases/tag/v0.1.0
