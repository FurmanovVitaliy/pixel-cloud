# Android TV client (`tv-native`)

> Purpose: explain what the Android TV app owns, how it talks to the control plane and stations, and where its packages live.
> Scope: `tv-native/`; browser client details live in [`frontend.md`](frontend.md), server APIs in [`gateway.md`](gateway.md) and [`../contracts/`](../contracts/README.md).
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10)
> Primary code paths:
>   - `tv-native/app/build.gradle`
>   - `tv-native/app/src/main/AndroidManifest.xml`
>   - `tv-native/app/src/main/java/org/pixelcloud/tv/**`
> Related docs:
>   - `../../tv-native/README.md`
>   - `frontend.md`
>   - `../flows/authentication.md`
>   - `../flows/play-session.md`
>   - `../flows/webrtc-signaling.md`
> Update triggers:
>   - `tv-native/**`
>   - changes to TV auth flow, WebRTC decoding, bitrate regulation, or self-update

## Responsibility

`tv-native` is the native Kotlin Android TV client (`applicationId` and `namespace` `org.pixelcloud.tv`, `minSdk 26`, `targetSdk 34`). It provides a leanback/DPAD-first experience for signing in, browsing the library, playing games via hardware-accelerated WebRTC video decoding, and self-updating from owner-signed APK releases.

## Boundaries

- **Owns:** TV activities (`LoginActivity`, `LibraryActivity`, `GameActivity`, `AccountActivity`, `PlayActivity`), HTTP/WebSocket client (`Api.kt`), Android Keystore device keys (`keys/`), hardware `MediaCodec` surface decoding (`SurfaceDecoder.kt`), adaptive bitrate/delay regulation (`rate/`), gamepad/rumble handling (`Gamepad.kt`), and APK self-update verification (`Updater.kt`).
- **Does not own:** server-side session state, game catalog authority, or station trust decisions (`StationTrust` verifies station certificates against the embedded `OWNER_KEY`).
- **Calls:** `gateway` over HTTPS/WSS (`443/tcp`, cleartext traffic disabled in `AndroidManifest.xml`) and `station-node` directly/via TURN over WebRTC.

## Process, configuration and checks

| Item | Value |
|---|---|
| Package / `applicationId` | `org.pixelcloud.tv` |
| Stack | Kotlin 2.5.0 (built into the Android Gradle Plugin), Android Gradle Plugin 9.5.3, Gradle 9.9.4, Java 17 (`temurin-17`) |
| Build-time config | `PIXEL_CLOUD_SITE` (default `https://example.com`), `OWNER_KEY` (`~/.config/pixel-cloud-owner/owner.pub`), `ANDROID_SIGNING_PROPERTIES` (default `tv-signing.properties` in the owner directory) |
| Checks (`scripts/ci.sh tv`) | `gradle ktlintCheck detekt testDebugUnitTest assembleDebug` (`allWarningsAsErrors = true`) |

## Dependencies

- **Caddy / `gateway`:** `/auth/*` (including `/auth/tv-login` QR/code polling), `/games/*`, `/play/*`, and signaling WebSocket (`GET /play`).
- **`station-node` / `coturn`:** WebRTC media (`io.github.webrtc-sdk:android`) and input data channel.

## Package layout (`tv-native/app/src/main/java/org/pixelcloud/tv/`)

| Path | Role |
|---|---|
| `LoginActivity.kt`, `LibraryActivity.kt`, `GameActivity.kt`, `AccountActivity.kt`, `PlayActivity.kt` | TV screens and playback lifecycle |
| `Api.kt` | OkHttp client, cookie jar, and gateway REST calls |
| `PlaySession.kt`, `Session.kt`, `SurfaceDecoder.kt`, `Gamepad.kt` | WebRTC signaling, hardware `MediaCodec` video rendering, gamepad input & rumble |
| `keys/` (`Crypto.kt`, `Keys.kt`, `StationTrust.kt`) | Android Keystore device keys, save key unwrapping, station certificate verification |
| `rate/` (`Bitrate.kt`, `FrameDelay.kt`, `Latency.kt`, `Regulator.kt`) | Frame delay tracking and adaptive bitrate/fps regulation |
| `lib/`, `model/`, `ui/` | Shared domain helpers, JSON models, and leanback UI components |
| `Updater.kt` | Owner-signed APK update check and installation |
