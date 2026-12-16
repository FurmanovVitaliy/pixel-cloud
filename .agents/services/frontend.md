# Frontend and TV clients

> Purpose: explain what the browser client (`frontend`) and Android TV client (`tv-native`) own, how they talk to the control plane and stations, and where their code lives.
> Scope: `frontend/` and `tv-native/`; server-side APIs belong in `gateway.md` and `../contracts/`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10); page chunks and prefetch — `b518c09` (2026-12-11); touch gamepad — `a5dfbff` (2026-12-16)
> Primary code paths:
>   - `frontend/src/**`
>   - `tv-native/**`
> Related docs:
>   - `tv-native.md`
>   - `../../tv-native/README.md`
>   - `../flows/authentication.md`
>   - `../flows/play-session.md`
>   - `../flows/webrtc-signaling.md`
>   - `../engineering/touch-controls.md`
> Update triggers:
>   - `frontend/src/**`
>   - `tv-native/**`
>   - changes to client routes, key storage, or WebRTC player logic

## Responsibility

PixelCloud provides two player clients:
- **`frontend` (`frontend/`):** React 19 / TypeScript / Vite single-page web app served by Caddy. Handles account management, game library browsing, station enrollment codes, client-side device key generation, WebRTC playback, and gamepad/keyboard/mouse input, including an on-screen gamepad for touch screens with player-edited layouts (`../engineering/touch-controls.md`).
- **`tv-native` (`tv-native/`):** Native Kotlin Android TV app. Handles TV QR/code sign-in, library browsing, hardware-accelerated video decoding directly to the TV video layer, bitrate regulation, Android Keystore device keys, and owner-signed APK self-updates.

## Boundaries

- **Owns:** UI, client-side WebRTC peer, bitrate/delay telemetry & input capture, and device encryption keys (WebCrypto/IndexedDB in browser, Android Keystore on TV).
- **Does not own:** session authorization, token storage in JS (auth cookies are `HttpOnly`), or station trust decisions (`StationCert` is verified against the owner's embedded public key).
- **Calls:** `gateway` over HTTPS/WSS (`443/tcp` via Caddy) and `station-node` directly/via TURN over WebRTC.

## Process, ports and configuration

| Item | Value |
|---|---|
| `frontend` stack | React 19, TypeScript, Vite 8, Tailwind CSS 4, React Router 8, TanStack Query 5 |
| `frontend` build/test | `npm ci && npm run lint && npm run format:check && npm run dead && npx vitest run && npm run build` |
| `tv-native` stack | Kotlin 2.5.0, Gradle 9.9.4, Temurin Java 17 (`PIXEL_CLOUD_SITE` build config) |
| `tv-native` build/test | `gradle ktlintCheck detekt testDebugUnitTest assembleDebug` |

## Dependencies

- **Caddy / `gateway`:** all HTTP/REST calls (`/auth/*`, `/games/*`, `/play/*`, `/stations/*`) and the signaling WebSocket (`GET /play`).
- **`station-node` / `coturn`:** WebRTC media and data channel for input.

## State and data

- **Auth cookies:** managed by the browser/HTTP stack (`HttpOnly`, `Secure`); never readable by frontend JavaScript.
- **Device keys:** generated on-device and persisted in IndexedDB (browser) or Android Keystore (`tv-native`) for unwrapping player save keys (`K_d`) and tracking archive versions.
- **Touch gamepad layouts:** three named layouts per player, kept in `localStorage` (`pixelcloud.touch-layouts`) and, for a logged-in player, on the hub (`GET`/`POST /play/touch-layouts`); see `../engineering/touch-controls.md`.
- **Router routes (`frontend/src/router.tsx`):** `/`, `/demo`, `/demo/game/:id`, `/demo/session/:gameId`, `/login`, `/tv`, `/register`, `/forgot-password`, `/verify-email`, `/library`, `/game/:id`, `/session/:gameId`, `/account`, `/details` (with legacy redirects `/reset`, `/faq`, `/about`, `/legal`, `/downloads`, `/info`). Visitors without an account see the `Demo` tab instead of `Library` while the optional guest showcase (`../services/demo.md`) answers with a game.

## Main flows

- `../flows/authentication.md`
- `../flows/play-session.md`
- `../flows/webrtc-signaling.md`
- `../flows/game-library.md`

## Failure modes and limits

- **Unverified station:** if `StationCert` fails signature or DTLS fingerprint verification against the owner's public key, the client refuses the WebRTC session.
- **Stale SPA bundle:** Caddy sets `Cache-Control: no-cache` on HTML pages so browsers pick up new hashed `/assets/*` bundles after a publish. Every page except the home page and the login form is a separate chunk (`frontend/src/nav/pages.tsx`), fetched on navigation, when the browser is idle, or when a link or game card gets focus or hover. A tab opened before a publish that asks for a chunk the publish removed reloads once onto the new release.

## Code map

- `frontend/src/router.tsx` — SPA route definitions and auth guards (`RequireLogin`)
- `frontend/src/api/` — HTTP client wrappers for `gateway`
- `frontend/src/auth/` — login, registration, email verification, password reset, TV login
- `frontend/src/keys/` — WebCrypto device key management and save key unwrapping
- `frontend/src/play/` — WebRTC player, signaling WebSocket client, input capture
- `frontend/src/play/touch/` — on-screen gamepad: visibility, touch engine, layouts, editor, Clean and Pixel skins, layout sync
- `tv-native/` — native Android TV client (see `tv-native/README.md`)
