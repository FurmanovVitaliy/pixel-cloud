# Frontend and TV clients

> Purpose: explain what the browser client (`frontend`) and Android TV client (`tv-native`) own, how they talk to the control plane and stations, and where their code lives.
> Scope: `frontend/` and `tv-native/`; server-side APIs belong in `gateway.md` and `../contracts/`.
> Status: CURRENT
> Verified against: `d394cdd` (2026-12-10), page chunks and prefetch — `b518c09` (2026-12-11), touch gamepad — `a5dfbff` (2026-12-16), code layout — `3e46d6e`, account and navigation — `5f19d3a`, library and shared settings — `frontend/` tree `e5ed8683ac03` based on `676c34a` (2026-12-23), game session and state screens — based on `6e0ea5e` (2026-12-24), logos and cost of effects — based on `0556de2` (2026-12-25), first page, navigation, Split and game page — based on `6f00fb2` (2026-12-26), buttons — based on `48668cd` (2026-12-28), background light — based on `fc6c4ed` (2026-12-28), account layout and session controls — `frontend/` tree `f3f57986f9c0` based on `c037e59` (2026-12-28), controller navigation and sounds — `frontend/` tree `ac4c36193e63` based on `a8652df` (2026-12-28), ultrawide About navigation — working tree based on `d2a1b30` (2026-12-28), what B does and the buttons of the game page — based on `67d6416` (2026-12-31)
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
- **Router routes (`frontend/src/app/router.tsx`):** `/`, `/demo`, `/demo/session/:gameId`, `/login`, `/tv`, `/register`, `/forgot-password`, `/verify-email`, `/library`, `/game/:id`, `/session/:gameId`, `/account`, `/details` (with legacy redirects `/demo/game/:id`, `/reset`, `/faq`, `/about`, `/legal`, `/downloads`, `/info`). `/` is the first page of a visitor without an account; a signed-in player is sent on to `/library`. Visitors without an account see the `Demo` tab instead of `Library` while the optional guest showcase (`../services/demo.md`) answers with a game.

## Main flows

- `../flows/authentication.md`
- `../flows/play-session.md`
- `../flows/webrtc-signaling.md`
- `../flows/game-library.md`

### Browser account forms

The router keeps one [AuthStage](../../frontend/src/widgets/auth-scene/ui/AuthStage.tsx)
mounted across `/login`, `/register`, `/forgot-password`, `/verify-email` and `/tv`. Each
page owns its form and requests. The [auth-scene widget](../../frontend/src/widgets/auth-scene/)
owns the shared backdrop, heading, fields, action, loading state and validation feedback.
The graphite/amber palette, Manrope Variable typeface and continuous focus ring
([FocusRing](../../frontend/src/shared/ui/FocusRing.tsx)) live in `app/styles/` and
`shared/ui/`. A button with words has them in its middle and no arrow; a plain chevron stands only
where it is the meaning: a row that opens, a step to the previous or the next.
Every button is drawn `36px` high for a mouse and a finger alike (`--btn` and `--btn-corner` in
`app/styles/tokens.css`); on the game's page and in the session it grows with the page. On a touch screen an
unseen `::before` (`--reach`, the `tap-44` utility) brings its target to 44px. The buttons of a form are as high
as its fields.

The stage follows the visual viewport as the software keyboard opens. When space runs
out, [FieldPager](../../frontend/src/widgets/auth-scene/ui/FieldPager.tsx) shows the
focused row and keeps the inputs mounted in one form. Check keyboard navigation, validation
and autofill together when changing the order of the fields. Login passes the entered
email to recovery in router state. Registration and `/verify-email` share
[ConfirmEmail](../../frontend/src/widgets/auth-scene/ui/ConfirmEmail.tsx) and
[email code handling](../../frontend/src/features/auth/model/useEmailCode.ts). `/tv` reads
a QR code from `?code=` or switches to manual 8-character entry and unlocks saves with the
account password when needed.

### Player account

[AccountPage](../../frontend/src/pages/account/ui/AccountPage.tsx) combines the signed-in profile,
play statistics, badges, connected services, device preferences and library shortcuts.
[SessionsSection](../../frontend/src/pages/account/ui/SessionsSection.tsx) shows as many active
sign-ins as fit beside the other column, so that both columns end at one line, and three on a narrow
screen: this device first when identified, then the most recently active devices.
View all, the last row of the card, tells how many are left out and opens the full list and the
option to log out everywhere. Ending one session or logging out everywhere requires confirmation.
[SteamAccount](../../frontend/src/pages/account/ui/SteamAccount.tsx) offers Link Steam or
Manage and shows the result when Steam redirects back to the account.
[AccountPanel](../../frontend/src/pages/account/ui/AccountPanel.tsx) opens these tasks above
the page and restores focus on dismissal.

[Your play](../../frontend/src/pages/account/ui/PlayerStats.tsx) links to the favourite and
last played games, combining them when they match. A new player can go straight to the library.
On a screen with height to spare the section grows into it: the games get their banners, and the
badges their names, goals and progress. The steps are container queries in
[accountPlay.css](../../frontend/src/pages/account/ui/accountPlay.css).
Selecting a PixelCloud badge shows its goal, progress or unlocked state and any reward.

The account keeps a newly generated recovery file available across panel dismissals until
the player finishes the download flow or leaves the page.

[Preferences](../../frontend/src/pages/account/ui/Preferences.tsx) opens the same library
settings as the catalog toolbar. The browser stores gamepad navigation sounds, menu vibration
and the shared background grid mode under `pixelcloud.ui.sounds`, `pixelcloud.ui.haptics`
and `pixelcloud.ui.grid` in local storage. In-game rumble and touch controls keep their
own behavior. The grid supports Reactive, Calm and Off. Touch and reduced motion keep
the visible grid still.

### Game session

[PlayPage](../../frontend/src/pages/play/ui/PlayPage.tsx) opens the player's saved games and hands the
session to [PlayScreen](../../frontend/src/pages/play/ui/PlayScreen.tsx), which stacks the picture behind
the start, the video, the touch gamepad and one stage with everything of the page. The start, its
questions, a lost connection and the end are one screen,
[SessionStage](../../frontend/src/pages/play/ui/SessionStage.tsx): the pure function
[sessionView](../../frontend/src/pages/play/model/sessionView.ts) picks which of them it is from the
state of the session, so a new state gets its words and actions there. A game that has already run shows
one wait whatever phase its connection is in.

[PlayMenu](../../frontend/src/pages/play/ui/PlayMenu.tsx) opens over the running game with Ctrl+M, the
Menu button or a held Start. Its tiles are the switches this device has; the controllers and the shortcuts
stand under them. Leave keeps the game on the server for the five minutes of a lost player, End session closes it
after a question and waits until the server has it no more. While the menu or any screen of the page is
up, the gamepad drives the page and not the game.

[StreamHud](../../frontend/src/features/play/ui/StreamHud.tsx) has three levels, short, full and
diagnostics, switched with Ctrl+H or the menu; `?stats=1` starts with diagnostics. Ctrl+N is not used:
browsers keep it for a new window.

[StateScreen](../../frontend/src/shared/ui/StateScreen.tsx) is the one screen of an empty, failed or
missing page.

### Player library

[LibraryPage](../../frontend/src/pages/library/ui/LibraryPage.tsx) uses one catalog for all
three views. Reel cycles covers with previous and next buttons, arrow keys or a horizontal
swipe. Grid groups pinned games first. Split keeps the covers beside the selected game's
details, moving them above the details on a narrow portrait screen. The views share a
selection, search, filters, order and Steam ownership scope. The search shortcut is `/`.

Reel and Split offer a direct launch through the existing session confirmation flow.
The current game offers Resume. [Steam access](../../frontend/src/entities/game/model/steam.ts)
determines which other games can be launched. Playtime is Steam's own total when Steam reports it,
otherwise PixelCloud's count; the day a game was last played is the later of the two.

The details of Split start with the name and, at the right edge, the pin and the main action. The name
keeps to one line: a long one gets smaller type
([AuthTitle](../../frontend/src/widgets/auth-scene/ui/AuthTitle.tsx) with `fit="line"`). The details never
scroll, except on the lowest phone screens, and end above the foot of the screen: the
[Gallery](../../frontend/src/pages/library/ui/Gallery.tsx) takes the height the other rows leave and
arranges its shots by the shape of that place. Every fact keeps its place for every game, and one that
no catalog knows is said to be unknown.

The controls keep the site's colours for every game. A picture gives a page only its light: the poster behind the
library and the screenshot behind the carousel of the game's page ([Glow](../../frontend/src/shared/ui/Glow.tsx)
with `toned`), where each colour becomes the nearest of eight hues ([tones](../../frontend/src/shared/lib/tones.ts)).
The light comes up from nothing once the page has come in and the light's first picture has loaded; with reduced
motion it is there at once.
Split and the game's page draw completion estimates with the same
[ProgressScale](../../frontend/src/entities/game/ui/ProgressScale.tsx).
[Achievements](../../frontend/src/pages/library/ui/Achievements.tsx) stand beside that scale in Split, or
under it in a narrow pane. A narrow and low pane leaves them out, and the client does not request them
there.

[LibrarySettings](../../frontend/src/features/library-settings/ui/LibrarySettings.tsx)
opens from the toolbar and from the account and sets grid density, cover lighting and the background grid.
The view and the order are chosen in the toolbar alone. The view, the density and the lighting are kept under
`pixelcloud.ui.view`, `pixelcloud.ui.density` and `pixelcloud.ui.light` in local storage. The defaults are
Reel, Balanced and Soft.
The sort preference uses `pixelcloud.library.sort`. [Pins](../../frontend/src/pages/library/model/useCollection.ts)
are local to the browser and keyed by username under `pixelcloud.library.pins.<username>`.
The search, active filters, sort and My/All selection can also be supplied in the URL.

### The game page

[Scene](../../frontend/src/pages/game/ui/Scene.tsx) is `/game/:id`: the words and the one main action beside
the [carousel](../../frontend/src/widgets/screenshot-carousel/ui/ScreenshotCarousel.tsx), and the player's
progress in one line at the foot. On a screen held upright the carousel stands at the foot, under them all. The game's
first art is the still picture behind the page, and the carousel shows screenshots only, since art often has a
logo on it ([gamePictures](../../frontend/src/entities/game/model/shots.ts)); the Split gallery of the library
chooses the same way; the light around the carousel is that of
the shown screenshot ([Backdrop](../../frontend/src/widgets/game-scene/ui/Backdrop.tsx)). The trailer plays in the
place of the carousel, which then comes back to the same screenshot.

The page is a stage: [layoutFor](../../frontend/src/shared/lib/stageLayout.ts) picks one of five layouts from
the size of the window, and both the markup and the styles follow it. Sizes are multiples of `--u` from
[stage.css](../../frontend/src/shared/ui/stage.css). The layout is held while the software keyboard is open,
so a note being written is not unmounted. On a wide screen the height left over is shared out equally above
the words and the carousel, between them and the progress line, and under that line.

The main action follows Steam access:
Play now, Resume, Link Steam, the Steam store or Steam's privacy settings. A game that cannot be launched
shows no progress. The journal and the achievements open over the page through
[Openers](../../frontend/src/widgets/game-log/ui/Openers.tsx), and the trailer is loaded only when it is asked
for. Estimates are shown only for a game that has them.

What does not depend on the player is the
[game-scene widget](../../frontend/src/widgets/game-scene/ui/GameScene.tsx), and `/demo` is built on it too
([DemoScene](../../frontend/src/pages/demo/ui/DemoScene.tsx)): the showcase is one game, so its page opens at
once, with the terms of the demo in the place of the progress. The site carries the Freedoom logo itself,
because the showcase's catalog names none.

The title logos come from SteamGridDB through the site's own `/game-logo/` and `/game-logo_thumb/` addresses,
because SteamGridDB does not let a page read its pictures. The originals run to 8000 px and ten megabytes, so
[logoWorker](../../frontend/src/entities/game/model/logoWorker.ts) decodes, trims and shrinks them off the
page's thread, one at a time. [logo](../../frontend/src/entities/game/model/logo.ts) shows the small copy
first, asks for the original only where the logo is drawn larger than that copy looks right, and keeps the
finished logo in Cache Storage for the next visit.

### About

[InfoPage](../../frontend/src/pages/info/ui/InfoPage.tsx) is `/details`, named About in the navigation and
open to visitors without an account. The tab is in the hash (`#faq`, `#about`, `#legal`); an ultrawide screen shows every tab side
by side instead. The questions and the parts of the legal text are lists with one text open at a time
([AskList](../../frontend/src/pages/info/ui/AskList.tsx)); the page keeps what is open on each tab until
the player leaves it. The Steam questions are shown when the catalog reports the Steam mode.
Where the tabs stand beside the text, their list and the frames of every tab start on one line, and
[Wires](../../frontend/src/shared/ui/Wires.tsx) connects the picked one to the frames of the text.

### Keeping weak devices smooth

Tablets and old computers are the usual clients, so the cost of an effect is part of its design:

- A soft edge or a tint of a full-screen layer is drawn into its canvas
  ([canvasMask](../../frontend/src/shared/lib/canvasMask.ts)), not added as a CSS `mask-image` or `filter`:
  those are blended again in every frame in which anything over the layer moves.
- A custom property written on every scroll or drag is registered with `inherits: false` and read by the
  element that carries it. An inherited one restyles everything inside.
- A page asks for a picture of the size it shows it at ([shots](../../frontend/src/entities/game/model/shots.ts)).
  The game page asks for the Steam banner only when the game has no picture of its own.
- [prefetchFirst](../../frontend/src/app/prefetchFirst.ts) asks for the first page's data beside the login. At
  `/` it asks for the library's when the last visit was logged in (`pixelcloud.signed-in` in `localStorage`).

### Navigation shell

[AppShell](../../frontend/src/widgets/app-shell/ui/AppShell.tsx) keeps navigation mounted
over all non-auth, non-play routes with `view-transition-name: site-nav`:

- **Desktop, tablet and landscape phones (`h <= 500px`):** [Nav](../../frontend/src/widgets/app-shell/ui/Nav.tsx)
  renders a top bar (`--nav-h`: `72px`, lowered to `56px` on landscape phones) aligned to
  the shared column (`1600px`, `--col-ultra` on ultrawide). Logged-in players see uppercase
  `LIBRARY`, `ABOUT` tabs (with a 5px amber active pixel; `::view-transition-old(site-nav)`
  is hidden so it never ghosts through the translucent bar) and their account chip; guests see
  `DEMO` (when active), `ABOUT` and `Log in`. Every top-bar item shares one control height
  (`36px`) so [FocusRing](../../frontend/src/shared/ui/FocusRing.tsx) stays level across the bar.
  When a play session is active or paused, [ResumePill](../../frontend/src/widgets/app-shell/ui/ResumePill.tsx)
  links straight back to `/session/:gameId`. The gamepad chip ([PadIndicator](../../frontend/src/shared/pad/PadIndicator.tsx))
  appears only while a gamepad is connected. [SteamChip](../../frontend/src/widgets/app-shell/ui/SteamChip.tsx)
  tells a player with a linked Steam account when Steam was last asked for their games and asks again on a press;
  below `1024px` it is a sign alone. What is wrong with Steam is said in the library
  ([SteamBar](../../frontend/src/features/steam-link/ui/SteamBar.tsx)), which also has the quiet line for upright
  phones, where there is no bar.
- **Portrait phones (`w < 640px`, `h > 500px`):** [DockNav](../../frontend/src/widgets/app-shell/ui/DockNav.tsx)
  docks equal-width tabs (`--dock-h`: `64px + safe-area-inset-bottom`, no gamepad focus ring
  via `data-pad-skip`) at the bottom edge while `--nav-h` collapses
  to `0px`. [Layout](../../frontend/src/widgets/app-shell/ui/Layout.tsx) pads both
  `pt-(--nav-h)` and `pb-(--dock-h)`, [Panel](../../frontend/src/shared/ui/Panel.tsx)
  portals to `document.body` so sheets open above the dock, and [InstallHint](../../frontend/src/widgets/app-shell/ui/InstallHint.tsx)
  remembers dismissal per tab visit in `sessionStorage`.

### Gamepad navigation in the browser

[Navigation](../../frontend/src/shared/pad/navigation.ts) reads the controller while the site
has input. The first direction or A after pointer use reveals focus. The D-pad and left stick
move between available controls, the right stick scrolls, A activates and B closes the open window.
With no window open, B works only where the page binds it: a game page returns to the library
and a session screen is left. It never steps back in the browser history.
Holding A or B cannot activate the next control or dismiss another layer. LB and RB cycle
through site sections. LT and RT switch between My games and All games when available,
change screenshots in a carousel or switch tabs in About.
On ultrawide screens, left and right switch About columns and restore the last focused item.
Up and down move within that column. The right stick scrolls only that column.

- In the library, X changes the view and Y opens filters. Tilt the right stick horizontally
  to turn the Reel. Press the right stick (R3) to pin or unpin the selected game.
  In Split, the gamepad skips the details pane. A on a playable cover starts or resumes
  the game directly. On a game page R3 pins or unpins the game too, X opens its achievements
  and Y its journal; the D-pad passes over what these buttons work. In the window of achievements
  LB and RB turn the filter, LT and RT the order.
- The account starts at Link Steam for an unlinked player or Active sessions for a linked
  player. A device is highlighted as one row. Session confirmations start on Cancel.
- [Focus memory](../../frontend/src/shared/pad/focusKeeper.ts) restores a control by stable
  key or local link and restores its scroll position when returning to a page.
  [The command bar](../../frontend/src/shared/pad/PadCommands.tsx) uses the same
  [bindings](../../frontend/src/shared/pad/bindings.ts) as the controller. The library places
  LT/RT beside My games and All games and Y beside Filters when the toolbar has spare room.
  Each hint stays in the command bar when it cannot fit beside its control. An open dialog
  owns input. The on-screen keyboard shows its own shortcuts. While the stream has input,
  site navigation and its prompts are suspended.
- [Gamepad sounds](../../frontend/src/shared/pad/feedback.ts) use four synthesized tones
  for movement, confirmation, back and the end of a list. Navigation sounds and vibration
  have separate switches in the account.

## Failure modes and limits

- **Unverified station:** if `StationCert` fails signature or DTLS fingerprint verification against the owner's public key, the client refuses the WebRTC session.
- **Stale SPA bundle:** Caddy sets `Cache-Control: no-cache` on HTML pages so browsers pick up new hashed `/assets/*` bundles after a publish. Routes beyond the home page and login form use lazy chunks (`frontend/src/app/lazyPages.tsx`), fetched on navigation, when the browser is idle, or when a link or game card gets focus or hover. A tab opened before a publish that asks for a chunk the publish removed reloads once onto the new release.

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
| `widgets/` | composite blocks used by several pages | `app-shell/` (bar, layout), `auth-scene/`, `hero/`, `screenshot-carousel/`, `game-scene/` (the page of a game), `game-log/` (journal, achievements) |
| `features/` | user scenarios with their logic | `auth/`, `saves/`, `steam-link/`, `play/` (WebRTC session), `touch-gamepad/` |
| `entities/` | domain objects and their state | `viewer/` (who is logged in), `keys/` (device and save keys), `game/` (catalog, Steam state, current play) |
| `shared/` | no domain knowledge: API client, config, UI kit, utilities, gamepad input | `api/`, `config/`, `ui/`, `lib/`, `pad/`, `test/` |

Key paths:

- `frontend/src/app/router.tsx` — SPA route definitions and auth guards (`RequireLogin` from `entities/viewer`)
- `frontend/src/app/lazyPages.tsx` — page chunks, preloading and the one-time reload after a publish
- `frontend/vite.config.ts` — lazy route chunks share dependencies outside the initial bundle. Account and library share the `collection` chunk. All routes use a single stylesheet. WOFF2 subsets load separately when the page uses their character ranges.
- `frontend/src/app/styles/` — the stylesheet in cascade order: `tokens.css` (the only place with colours: `app/guards/palette.test.ts`; type, durations, layout sizes), `base.css`, `utilities.css`, `layout.css`, `motion.css`, `inputs.css`
- `frontend/src/shared/api/` — HTTP client wrappers for `gateway` and the JSON types
- `frontend/src/shared/pad/` — Standard Gamepad reading, the on-screen pad state, gamepad navigation of the page and the on-screen keyboard
- `frontend/src/features/auth/` — password login, registration, email codes, logout
- `frontend/src/entities/keys/` — WebCrypto device key management and save key unwrapping
- `frontend/src/features/play/` — WebRTC player: `session/` (signaling, station trust, codec, resume), `rate/` (bitrate controller, frame delay, latency), `input/` (keyboard, mouse cursor, microphone, rumble, text), `model/usePlaySession.ts`
- `frontend/src/features/touch-gamepad/` — on-screen gamepad: visibility, touch engine, layouts, editor, Clean and Pixel skins, layout sync
- `tv-native/` — native Android TV client (see `tv-native/README.md`)
