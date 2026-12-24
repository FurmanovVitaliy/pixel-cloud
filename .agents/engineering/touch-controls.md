# Touch gamepad

> Purpose: explain how the browser's on-screen gamepad decides when it shows, how a touch becomes a gamepad input, how the player's layouts are built, edited and kept.
> Scope: `frontend/src/features/touch-gamepad/` and the hub's touch layout store; the gamepad loop and the input data channel belong in `../flows/webrtc-signaling.md` and `streaming.md`.
> Status: CURRENT
> Verified against: `a5dfbff` (2026-12-16), the session's menu — based on `6e0ea5e` (2026-12-24)
> Primary code paths:
>   - `frontend/src/features/touch-gamepad/**`
>   - `frontend/src/shared/api/touch.ts`
>   - `services/hub/internal/domain/touchlayouts/**`
>   - `services/hub/internal/transport/grpcapi/touch_layouts.go`
> Related docs:
>   - `../services/frontend.md`
>   - `../services/hub.md`
>   - `../contracts/http-websocket.md`
>   - `../contracts/persistence.md`
> Update triggers:
>   - `frontend/src/features/touch-gamepad/**`
>   - `services/hub/internal/domain/touchlayouts/**`
>   - `TouchLayouts` / `SetTouchLayouts` in `common/protos/proto/hub/hub.proto`

## Overview

A player on a phone, a tablet or a laptop with a touch screen plays without a gamepad through a
gamepad drawn over the stream. The overlay presses a virtual pad of the Standard Gamepad layout
(`frontend/src/shared/pad/touchPad.ts`), which the gamepad loop (`frontend/src/shared/pad/gamepad.ts`) reads in place of a real pad
and sends to the station like one. The player chooses between three layouts, edits each (place,
size, visibility, look) and keeps them on the server, so they follow the account to every device.

## Responsibilities and boundaries

- **Owns:** when the overlay shows, which control each finger holds, the layouts and their
  editor, the press feedback (vibration), the browser copy of the layouts and its sync.
- **Does not own:** sending input to the station (the gamepad loop does, as for a real pad), the
  station's virtual pad, or what the game does with a button.
- **Calls:** `GET /play/touch-layouts` and `POST /play/touch-layouts` for a logged-in player; a
  guest (`/demo`) keeps the layouts in the browser only.

## How it works

### When the overlay shows (`useTouchGamepad.ts`)

```mermaid
flowchart LR
  cap{touch screen?} -- no --> off[no overlay]
  cap -- yes --> pad{real pad connected?}
  pad -- yes --> off
  pad -- no --> last{last input}
  last -- touch --> shown{player left it shown?}
  last -- keys or mouse --> off
  shown -- yes --> on[overlay drawn]
  shown -- no --> off
```

- A device counts as a touch screen when `navigator.maxTouchPoints > 0` or `(any-pointer: coarse)`
  matches; the TV app never shows it.
- Where touch is the main pointer (`(hover: none), (pointer: coarse)`: phones, tablets) the
  overlay starts shown; on a laptop with a touch screen it shows after the first touch.
- A key press (outside a text field) or a mouse move or click hides it until the next touch; a
  real gamepad hides it while connected.
- It also waits for the game to run (`start === 'running'`) and steps aside while the text panel,
  the session's menu or the layout editor is over the game.
- The menu's Touch gamepad tile puts it away for good (`localStorage` `pixelcloud.touch-gamepad`); the
  Touch layout tile beside it opens the editor.

### From a touch to a pad input (`engine.ts`)

The engine knows the controls only by their geometry (centre and size in px), so its rules are
unit-tested without a page:

| Rule | Value | Why |
|---|---|---|
| Touch area | 1.3 × the drawn half size | a thumb that lands just past the edge still presses |
| Overlapping areas | the nearest centre (in half sizes) wins | a thumb between two buttons gets the one it aimed at |
| Slide | a finger moves from button to button without lifting; it keeps its button within 1.6 × | as a thumb rolls on a real pad's face |
| Two fingers on one button | held until both lift | no release while one finger still holds |
| Floating stick (default) | the centre is where the thumb lands; past the rim the centre follows | turning back answers at once |
| Fixed stick | the centre of the ring | for games that want an absolute position |
| Full tilt | 0.8 × the stick's radius | |
| Dead zone | radial, 0.1 of full tilt, rescaled so the travel past it starts at zero | a resting thumb does not creep |
| D-pad | 135° sectors, so a diagonal holds both directions; the middle holds nothing | |

A press shows by an attribute written on its element, not by a React render. The press is
instant and the release eases out over `--dur-1`. The DOM layer gives each control an invisible
touch area of the same 1.3 × size and forwards the pointer events to the engine. A hidden tab, a
lost window focus or the overlay going away releases every button and stick.

### Feel (`feel.ts`)

- **Tick on press:** `navigator.vibrate(10)` where the Vibration API exists (Android browsers).
  Safari on iOS has no Vibration API; from iOS 18 a click on the label of a hidden
  `<input type="checkbox" switch>` plays the system's switch tick, which the overlay uses there.
- **Game rumble:** the virtual pad has a `vibrationActuator`, so the station's rumble messages
  (`rumble.ts`) play as phone vibration when their strength is at least 0.25.
- Both follow the profile's `haptics` switch.

### Layouts (`layout.ts`)

- 13 controls: both sticks, the d-pad, A B X Y as one cluster, LB RB LT RT, Back, Start, Home and
  the stick clicks L3 R3. Home presses button 16; Back and Start together also mean Home, as the
  gamepad loop maps them.
- A control's place is an anchor on the screen (left, middle or right; top, middle or bottom) and
  an offset from it in **units**. A unit is the short side of the screen over 100, clamped to
  3.4–5.6 px, so a layout stays by the thumbs on a small phone and a large tablet. Sizes are in
  units too, times the control's scale (0.6–1.8).
- Each control has one place for landscape and one for portrait; the editor changes the place of
  the orientation the screen is held in.
- A drop picks the nearest anchor (thirds of the screen) and rounds the offset to half a unit.
- Presets: **Standard** (every input), **Action** (no d-pad; larger sticks and face; L3 and R3
  shown) and **Retro** (a large d-pad, no sticks or triggers). They are checked by tests to keep
  every control on screen and none over another on five reference screens.
- A profile holds exactly three layouts, the active one, and the haptics switch. Each layout has
  a name (up to 24 characters), an opacity at rest (0.2–1; a pressed control is opaque), an icon
  style (`clean` or `pixel`) and a stick mode (`floating` or `fixed`).
- `parseProfile` reads any stored copy: missing or broken fields take the default, numbers are
  clamped, so a profile written by an older or newer page still loads.

### Editor (`LayoutEditor.tsx`, `edit.ts`)

- Opens over the stream; the overlay is off meanwhile and nothing reaches the game.
- Drag moves a control; a second finger pinches it larger or smaller; the panel has a size slider,
  Hide, the list of hidden controls to show again, the layout tabs, the name field, opacity, icon
  style, stick mode, haptics and *Start over from* a preset.
- Controls drawn over another get a red outline, the selected one an amber outline.
- The panel stands in the free band between the controls above and below the middle of the
  screen (`freeBand`), and fades while a control is dragged.
- Nothing is kept until Save; Cancel and Esc discard the draft. Save trims names and names an
  emptied one `Layout N`.

### Skins (`icons.tsx`, `pixel/`)

- **Clean:** see-through vector buttons in the site's font and line icons.
- **Pixel:** two sprite sheets drawn pixel by pixel on a grid. `bases.png` (104×32) holds the
  button shapes: round, d-pad key, pill, stick knob and stick base. `glyphs.png` (224×16) holds
  14 faces of 16×16: A B X Y, an arrow (rotated for the four directions), LB RB LT RT, L3 R3,
  Start, Back, Home. They are scaled with `image-rendering: pixelated`. A wide button keeps the
  pill's own 3:2 shape inside its touch area. A pressed Pixel button moves down 7% and lights.
- The glyphs are generic and carry no console maker's marks.

### Storage and sync (`profile.ts`, `touchlayouts`)

```mermaid
sequenceDiagram
  participant B as Browser (localStorage)
  participant G as gateway
  participant H as hub (disk)
  Note over B: page opens, draws from its own copy
  alt a change the server missed (pending mark)
    B->>G: POST /play/touch-layouts {layouts}
    G->>H: SetTouchLayouts
  else
    B->>G: GET /play/touch-layouts
    G->>H: TouchLayouts
    H-->>B: {layouts} or empty
    Note over B: server copy wins; an empty server takes the browser's copy
  end
  Note over B: Save in the editor: write locally, mark pending, POST, clear the mark on success
```

- The browser keeps `pixelcloud.touch-layouts` (the profile) and
  `pixelcloud.touch-layouts.pending` (set while a change has not reached the server).
- The hub stores the profile as an opaque JSON object, `<saves.dir>/touch-layouts/user_<id>.json`,
  at most 32 KiB, written by a single rename. It never reads the layout fields.

## Invariants

- With a real gamepad connected the gamepad loop never reads the virtual pad.
- When the overlay goes away (hidden, editor, panel, tab hidden), the virtual pad releases every
  button and returns both sticks to zero (see the limit on what the station then hears).
- The hub keeps at most one copy of a player's layouts and never parses it beyond "a JSON object".
- A deleted account's mark (`user_<id>.deleted` in the saves directory) refuses new layouts, and
  deleting a player's saves deletes their layouts.

## Failure modes and limits

- **Held input when the overlay goes away:** the gamepad loop sends only while it has a pad; once
  the virtual pad is gone it sends nothing more, so a button or stick held at that moment stays
  held on the station until the overlay returns (its released state differs from the last one sent)
  or a real pad's state is sent.
- **Server unreachable:** the overlay plays from the browser's copy; the change is sent on the next
  page open. A newer change made on another device meanwhile is overwritten by the pending one.
- **iOS tick:** the switch tick depends on Safari's behaviour and has not been measured on every
  iOS version; without it the press still shows visually.
- **Rumble:** phone vibration has one strength; weak rumble (< 0.25) is skipped.
- **Analog triggers:** LT and RT press fully; there is no partial travel by touch.
- **Layouts per game:** the profile is per account, not per game.

## Code map

- `frontend/src/features/touch-gamepad/model/useTouchGamepad.ts` — `useTouchGamepad`, `inputOf` — when the overlay shows.
- `frontend/src/features/touch-gamepad/model/engine.ts` — `TouchEngine`, `deadZone`, `dpadAt`, `faceAt` — touch to pad input.
- `frontend/src/shared/pad/touchPad.ts` — `touchPad`, `pressTouch`, `moveTouchStick` — the virtual Standard Gamepad.
- `frontend/src/features/touch-gamepad/ui/TouchGamepad.tsx` — `TouchGamepad`, `ControlView` — the overlay and the drawing of a control.
- `frontend/src/features/touch-gamepad/lib/layout.ts` — `geometry`, `placeAt`, `parseProfile`, presets — the layout model.
- `frontend/src/features/touch-gamepad/model/edit.ts`, `ui/LayoutEditor.tsx` — the editor's changes and its UI.
- `frontend/src/shared/pad/feel.ts` — `tick`, `rumble` — vibration.
- `frontend/src/features/touch-gamepad/ui/icons.tsx`, `pixel/sprites.ts` — Clean glyphs and the Pixel sheets.
- `frontend/src/features/touch-gamepad/model/profile.ts`, `frontend/src/shared/api/touch.ts` — `useTouchProfile`, `syncProfile`, `keepProfile` — browser copy and sync.
- `services/hub/internal/domain/touchlayouts/store.go` — `Store` — the hub's disk store.
- `services/hub/internal/transport/grpcapi/touch_layouts.go` — `TouchLayouts`, `SetTouchLayouts`.
