# Frontend and TV clients

> Purpose: explain what the browser client (`frontend`) and Android TV client (`tv-native`) own, how they talk to the control plane and stations, and where their code lives.
> Scope: `frontend/` and `tv-native/`; server-side APIs belong in `gateway.md` and `../contracts/`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10); page chunks and prefetch — `b518c09` (2026-12-11); touch gamepad — `a5dfbff` (2026-12-16); code layout — `3e46d6e`; account forms and bundling — `frontend/` tree `ae7d70b19597` on top of `532ea42` (2026-12-22)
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
- **Router routes (`frontend/src/app/router.tsx`):** `/`, `/demo`, `/demo/game/:id`, `/demo/session/:gameId`, `/login`, `/tv`, `/register`, `/forgot-password`, `/verify-email`, `/library`, `/game/:id`, `/session/:gameId`, `/account`, `/details` (with legacy redirects `/reset`, `/faq`, `/about`, `/legal`, `/downloads`, `/info`). Visitors without an account see the `Demo` tab instead of `Library` while the optional guest showcase (`../services/demo.md`) answers with a game.

## Main flows

- `../flows/authentication.md`
- `../flows/play-session.md`
- `../flows/webrtc-signaling.md`
- `../flows/game-library.md`

### Browser account forms

The router keeps one [AuthStage](../../frontend/src/widgets/auth-scene/ui/AuthStage.tsx)
mounted across `/login`, `/register` and `/forgot-password`. Each page owns its form and
requests. The [auth-scene widget](../../frontend/src/widgets/auth-scene/) owns the shared
backdrop, heading, fields, action and validation feedback. Its styles and Manrope typeface
are scoped to these screens. Other auth routes, including `/tv` and `/verify-email`, use
their own layouts.

The stage follows the visual viewport as the software keyboard opens. When space runs
out, [FieldPager](../../frontend/src/widgets/auth-scene/ui/FieldPager.tsx) shows the
focused row and keeps the inputs mounted in one form. Check keyboard navigation, validation
and autofill together when changing the order of the fields. Login passes the entered
email to recovery in router state. Registration and the standalone verification page
share [email code handling](../../frontend/src/features/auth/model/useEmailCode.ts).

## Failure modes and limits

- **Unverified station:** if `StationCert` fails signature or DTLS fingerprint verification against the owner's public key, the client refuses the WebRTC session.
- **Stale SPA bundle:** Caddy sets `Cache-Control: no-cache` on HTML pages so browsers pick up new hashed `/assets/*` bundles after a publish. Every page except the home page and the login form is a separate chunk (`frontend/src/app/lazyPages.tsx`), fetched on navigation, when the browser is idle, or when a link or game card gets focus or hover. A tab opened before a publish that asks for a chunk the publish removed reloads once onto the new release.

## Code map

`frontend/src/` follows Feature-Sliced Design: six layers, each importing only the layers below it.
A slice of `pages`, `widgets`, `features` or `entities` is entered only through its `index.ts`;
inside a slice, code is split by purpose (`ui/`, `model/`, `lib/`, or named segments such as
`features/play/rate/`). Imports across units use the `@/` alias (`@/shared/ui`,
`@/entities/game`); relative paths stay inside one unit. No source file is longer than 400 lines
(tests 600). `frontend/src/app/guards/architecture.test.ts` enforces all of this.

| Layer | What lives there | Examples |
|---|---|---|
| `app/` | entry point, router, lazy page chunks, first-page prefetch, global styles, design guards | `main.tsx`, `router.tsx`, `lazyPages.tsx`, `styles/` |
| `pages/` | one slice per route group; a page and the parts only it uses | `pages/play/`, `pages/library/`, `pages/account/` |
| `widgets/` | composite blocks used by several pages | `app-shell/` (bar, layout), `auth-scene/`, `hero/`, `screenshot-carousel/` |
| `features/` | user scenarios with their logic | `auth/`, `saves/`, `steam-link/`, `play/` (WebRTC session), `touch-gamepad/` |
| `entities/` | domain objects and their state | `viewer/` (who is logged in), `keys/` (device and save keys), `game/` (catalog, Steam state, current play) |
| `shared/` | no domain knowledge: API client, config, UI kit, utilities, gamepad input | `api/`, `config/`, `ui/`, `lib/`, `pad/`, `test/` |

Key paths:

- `frontend/src/app/router.tsx` — SPA route definitions and auth guards (`RequireLogin` from `entities/viewer`)
- `frontend/src/app/lazyPages.tsx` — page chunks, preloading and the one-time reload after a publish
- `frontend/vite.config.ts` — separate route chunks share dependencies outside the initial bundle. WOFF2 subsets load separately when the page uses their character ranges.
- `frontend/src/app/styles/` — the stylesheet in cascade order: `tokens.css` (colours, type, durations, layout sizes), `base.css`, `utilities.css`, `layout.css`, `motion.css`, `inputs.css`
- `frontend/src/shared/api/` — HTTP client wrappers for `gateway` and the JSON types
- `frontend/src/shared/pad/` — Standard Gamepad reading, the on-screen pad state, gamepad navigation of the page and the on-screen keyboard
- `frontend/src/features/auth/` — password login, registration, email codes, logout
- `frontend/src/entities/keys/` — WebCrypto device key management and save key unwrapping
- `frontend/src/features/play/` — WebRTC player: `session/` (signaling, station trust, codec, resume), `rate/` (bitrate controller, frame delay, latency), `input/` (keyboard, mouse cursor, microphone, rumble, text), `model/usePlaySession.ts`
- `frontend/src/features/touch-gamepad/` — on-screen gamepad: visibility, touch engine, layouts, editor, Clean and Pixel skins, layout sync
- `tv-native/` — native Android TV client (see `tv-native/README.md`)
