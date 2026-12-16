import { touchPad } from './touch/pad'

// Input protocol of the station's data channel `input`:
// btnN is 0/1 for buttons and the analog value for the triggers btn6/btn7; axes0 and axes1
// are the left and right sticks. Buttons follow the browser's Standard Gamepad layout.
export type GamepadState = Record<string, number | { x: number; y: number }>

const TRIGGERS = new Set([6, 7])

export function gamepadState(pad: Pick<Gamepad, 'buttons' | 'axes'>): GamepadState {
  const state: GamepadState = {}
  pad.buttons.forEach((b, i) => {
    state[`btn${i}`] = TRIGGERS.has(i) ? b.value : b.pressed ? 1 : 0
  })
  // Back and Start together are the Home button (Steam's menu): iPadOS keeps Home for itself and
  // opens Game Center, the page never sees it.
  // Always sent: a pad of 16 buttons has no btn16 of its own, and a Home the station never heard
  // let go stayed held.
  state.btn16 ??= 0
  if (state.btn8 === 1 && state.btn9 === 1) {
    state.btn8 = 0
    state.btn9 = 0
    state.btn16 = 1
  }
  state.axes0 = { x: pad.axes[0] ?? 0, y: pad.axes[1] ?? 0 }
  state.axes1 = { x: pad.axes[2] ?? 0, y: pad.axes[3] ?? 0 }
  return state
}

// When the browser runs on the station's machine it also sees the virtual gamepads the
// station creates for its sessions: named "virtual-gamepad-<user>" (station-node
// allocators/al_virtual_input.go). Their USB id is an Xbox 360 pad's in the steam mode,
// so the name tells them; 0045:03bb is the id of older stations. Reading one back would send its
// idle state instead of the player's pad.
function isStationPad(id: string): boolean {
  if (/virtual-gamepad-/i.test(id)) return true
  const { vendor, product } = gamepadIds(id)
  return vendor === '0045' && product === '03bb'
}

// A TV remote or air mouse may also show up as a gamepad, and often under a lower index than the
// player's pad, so a pad with the standard mapping goes first; without one, the first pad.
export function findPlayerPad(pads: readonly (Gamepad | null)[]): Gamepad | null {
  const real = pads.filter((p): p is Gamepad => !!p && p.connected && !isStationPad(p.id))
  return real.find((p) => p.mapping === 'standard') ?? real[0] ?? null
}

// USB ids of the pad, which select the station's controller configuration. Chrome writes
// "… (… Vendor: 045e Product: 028e)", Firefox "045e-028e-…". Unknown ids are empty: the
// station then uses its default configuration.
export function gamepadIds(id: string): { vendor: string; product: string } {
  const chrome = /Vendor:\s*([0-9a-f]{4})\s*Product:\s*([0-9a-f]{4})/i.exec(id)
  const firefox = /^([0-9a-f]{1,4})-([0-9a-f]{1,4})-/i.exec(id)
  const m = chrome ?? firefox
  if (!m || !m[1] || !m[2]) return { vendor: '', product: '' }
  return { vendor: m[1].toLowerCase().padStart(4, '0'), product: m[2].toLowerCase().padStart(4, '0') }
}

// The pad is read this often, not once a screen frame: at 60 Hz a press waited up to 16 ms for
// the next frame. Each message is the whole state, so sending on every change costs no more
// than the pad's own report rate.
const POLL_MS = 4
// The pad channel loses messages: a state that holds still is sent again this often,
// so a lost release does not leave the button held on the station.
const REPEAT_MS = 100

// Start held this long hands the pad from the game to the stream's controls, and back again: the
// game takes every other button, and Home is Steam's menu. Start alone reaches
// the game when it is let go, as a press of START_TAP_MS, so a hold never opens the game's menu.
export const START_HOLD_MS = 1000
const START_TAP_MS = 80
const BACK = 8
const START = 9

// PadHandoff lets the page take the pad from the game: toPage tells whether the page has it now,
// onHold is called once per hold of Start alone (with Back it is Home).
export type PadHandoff = { toPage: () => boolean; onHold: () => void }

// handoffFilter: while the page has the pad the game gets every button let go; once the game has
// it again, a button still held from the page (the B that closed the controls, the held Start)
// stays let go for the game until it is released.
export function handoffFilter() {
  let page = false
  let muted = new Set<string>()
  return (state: GamepadState, toPage: boolean): GamepadState => {
    const out: GamepadState = { ...state }
    if (toPage) {
      page = true
      for (const k of Object.keys(out)) out[k] = typeof out[k] === 'number' ? 0 : { x: 0, y: 0 }
      return out
    }
    if (page) {
      page = false
      muted = new Set(Object.keys(out).filter((k) => typeof out[k] === 'number' && out[k] !== 0))
    }
    for (const k of muted) {
      if (out[k] === 0) muted.delete(k)
      else out[k] = 0
    }
    return out
  }
}

// startGamepadLoop polls the player's pad every POLL_MS and sends its state when it changes, and
// again every REPEAT_MS while it does not. Each message has its number (seq): the channel may
// bring them out of order, and the station drops one older than the last.
// send returns false while the channel is not open; the state is then sent again later.
export function startGamepadLoop(
  send: (data: string) => boolean,
  onPad?: (pad: Gamepad | null) => void,
  handoff?: PadHandoff,
) {
  let last = ''
  let lastAt = 0
  let seq = 0
  let lastPadId: string | null = null
  let startSince: number | undefined
  let startFired = false
  // Start went with Back during this press: it is Home's, not the hold's.
  let startHome = false
  let tapUntil = 0
  const filter = handoffFilter()

  const tick = () => {
    // A real pad first; without one, the on-screen pad of a touch screen while it shows.
    const pad = findPlayerPad(navigator.getGamepads?.() ?? []) ?? touchPad()
    if ((pad?.id ?? null) !== lastPadId) {
      lastPadId = pad?.id ?? null
      onPad?.(pad)
    }
    if (pad) {
      let state = gamepadState(pad)
      if (handoff) {
        const at = performance.now()
        const start = !!pad.buttons[START]?.pressed
        if (start && pad.buttons[BACK]?.pressed) startHome = true
        if (!start) {
          if (startSince !== undefined && !startFired && !startHome) tapUntil = at + START_TAP_MS
          startSince = undefined
          startFired = false
          startHome = false
        } else if (!startHome) {
          startSince ??= at
          if (!startFired && at - startSince >= START_HOLD_MS) {
            startFired = true
            handoff.onHold()
          }
        }
        if (start && !startHome) state.btn9 = 0
        if (at < tapUntil) state.btn9 = 1
        state = filter(state, handoff.toPage())
      }
      const serialized = JSON.stringify(state)
      const now = performance.now()
      if (serialized === last && now - lastAt < REPEAT_MS) return
      if (send(JSON.stringify({ seq: seq + 1, ...state }))) {
        seq++
        last = serialized
        lastAt = now
      }
    }
  }
  const timer = window.setInterval(tick, POLL_MS)

  return {
    stop: () => window.clearInterval(timer),
    // A new channel has not seen any state yet.
    resend: () => {
      last = ''
    },
  }
}
