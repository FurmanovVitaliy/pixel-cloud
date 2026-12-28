// The player's keyboard and mouse: keys go by their place on the keyboard
// (KeyboardEvent.code), so the game's layout decides the letter, as on a PC; the station presses
// them in the game's X display with XTest by their evdev code. The mouse is the page's while
// pointer lock holds it: its moves add up and go once a frame.

// EVDEV is the evdev code (linux/input-event-codes.h) of each key the page sends.
export const EVDEV: Readonly<Record<string, number>> = {
  Escape: 1,
  Digit1: 2,
  Digit2: 3,
  Digit3: 4,
  Digit4: 5,
  Digit5: 6,
  Digit6: 7,
  Digit7: 8,
  Digit8: 9,
  Digit9: 10,
  Digit0: 11,
  Minus: 12,
  Equal: 13,
  Backspace: 14,
  Tab: 15,
  KeyQ: 16,
  KeyW: 17,
  KeyE: 18,
  KeyR: 19,
  KeyT: 20,
  KeyY: 21,
  KeyU: 22,
  KeyI: 23,
  KeyO: 24,
  KeyP: 25,
  BracketLeft: 26,
  BracketRight: 27,
  Enter: 28,
  ControlLeft: 29,
  KeyA: 30,
  KeyS: 31,
  KeyD: 32,
  KeyF: 33,
  KeyG: 34,
  KeyH: 35,
  KeyJ: 36,
  KeyK: 37,
  KeyL: 38,
  Semicolon: 39,
  Quote: 40,
  Backquote: 41,
  ShiftLeft: 42,
  Backslash: 43,
  KeyZ: 44,
  KeyX: 45,
  KeyC: 46,
  KeyV: 47,
  KeyB: 48,
  KeyN: 49,
  KeyM: 50,
  Comma: 51,
  Period: 52,
  Slash: 53,
  ShiftRight: 54,
  NumpadMultiply: 55,
  AltLeft: 56,
  Space: 57,
  CapsLock: 58,
  F1: 59,
  F2: 60,
  F3: 61,
  F4: 62,
  F5: 63,
  F6: 64,
  F7: 65,
  F8: 66,
  F9: 67,
  F10: 68,
  NumLock: 69,
  ScrollLock: 70,
  Numpad7: 71,
  Numpad8: 72,
  Numpad9: 73,
  NumpadSubtract: 74,
  Numpad4: 75,
  Numpad5: 76,
  Numpad6: 77,
  NumpadAdd: 78,
  Numpad1: 79,
  Numpad2: 80,
  Numpad3: 81,
  Numpad0: 82,
  NumpadDecimal: 83,
  IntlBackslash: 86,
  F11: 87,
  F12: 88,
  NumpadEnter: 96,
  ControlRight: 97,
  NumpadDivide: 98,
  PrintScreen: 99,
  AltRight: 100,
  Home: 102,
  ArrowUp: 103,
  PageUp: 104,
  ArrowLeft: 105,
  ArrowRight: 106,
  End: 107,
  ArrowDown: 108,
  PageDown: 109,
  Insert: 110,
  Delete: 111,
  Pause: 119,
  MetaLeft: 125,
  MetaRight: 126,
  ContextMenu: 127,
}

// BUTTONS: MouseEvent.button → X's button: left, middle, right, back, forward.
const BUTTONS: Readonly<Record<number, number>> = { 0: 1, 1: 2, 2: 3, 3: 8, 4: 9 }

// The station takes a move of 4000 at most and 20 wheel steps (text_input.go).
const MAX_MOVE = 4000
const MAX_WHEEL = 20
// WHEEL_STEP: a wheel's notch is 100 px in Chromium and Firefox; a line, 40.
const WHEEL_STEP = 100
const LINE_PX = 40

const keyMessage = (code: number, down: boolean) => JSON.stringify({ type: 'key', code, down })
const buttonMessage = (button: number, down: boolean) => JSON.stringify({ type: 'button', button, down })

const clamp = (v: number, most: number) => Math.max(-most, Math.min(most, Math.round(v)))

// Moves adds the mouse's moves up between frames and gives them as one.
export class Moves {
  private dx = 0
  private dy = 0

  add(dx: number, dy: number) {
    this.dx += dx
    this.dy += dy
  }

  // take gives the message of the moves so far and starts over; null when the mouse did not move.
  take(): string | null {
    const dx = clamp(this.dx, MAX_MOVE)
    const dy = clamp(this.dy, MAX_MOVE)
    this.dx = this.dy = 0
    return dx === 0 && dy === 0 ? null : JSON.stringify({ type: 'mouse', dx, dy })
  }
}

// Wheel turns the wheel's pixels into steps, up positive, keeping what is less than one.
export class Wheel {
  private px = 0

  add(deltaY: number, deltaMode: number): string | null {
    this.px += deltaMode === 1 ? deltaY * LINE_PX : deltaY
    const steps = Math.trunc(this.px / WHEEL_STEP)
    if (steps === 0) return null
    this.px -= steps * WHEEL_STEP
    return JSON.stringify({ type: 'wheel', dy: clamp(-steps, MAX_WHEEL) })
  }
}

// typingInPage: the key belongs to a field of the page, not to the game.
function typingInPage(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement) || target.dataset.gameKeys !== undefined) return false
  return target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)
}

export interface KeyboardMouseOptions {
  // send gives the station a message; false while the channel is not open.
  send: (data: string) => boolean
  // target is what pointer lock holds: the game's picture.
  target: HTMLElement
  // active: the keys and the mouse are the game's now (the stream runs, no panel is open).
  active: () => boolean
}

// startKeyboardMouse sends the player's keys, and the mouse while pointer lock holds it; stop
// releases whatever is held.
export function startKeyboardMouse({ send, target, active }: KeyboardMouseOptions) {
  const keys = new Set<number>()
  const buttons = new Set<number>()
  const moves = new Moves()
  const wheel = new Wheel()
  const locked = () => document.pointerLockElement === target
  // Extensions that take single keys (Vimium's d, a Shortkeys' Shift+W) leave alone a page whose
  // field has the focus: while the keys are the game's, an unseen field of the page holds it.
  const sink = document.createElement('input')
  sink.dataset.gameKeys = ''
  sink.tabIndex = -1
  sink.inputMode = 'none'
  sink.autocomplete = 'off'
  sink.setAttribute('aria-hidden', 'true')
  sink.style.cssText = 'position:fixed;left:0;top:0;width:1px;height:1px;opacity:0;pointer-events:none'
  sink.addEventListener('input', () => (sink.value = ''))
  document.body.append(sink)
  // claimed: the player took the mouse once, so the keys are the game's until it stops.
  let claimed = false

  const releaseAll = () => {
    for (const code of keys) send(keyMessage(code, false))
    for (const b of buttons) send(buttonMessage(b, false))
    keys.clear()
    buttons.clear()
  }

  const onKey = (e: KeyboardEvent) => {
    if (!active() || typingInPage(e.target)) return
    const code = EVDEV[e.code]
    if (code === undefined) return
    e.preventDefault()
    const down = e.type === 'keydown'
    // The browser repeats a held key; the game sees it held.
    if (down && (e.repeat || keys.has(code))) return
    if (!down && !keys.has(code)) return
    if (send(keyMessage(code, down))) {
      if (down) keys.add(code)
      else keys.delete(code)
    }
  }

  // grab asks for the mouse. The browser may refuse (Chromium does for a moment after Esc): the page
  // hears of it as pointerlockerror (useChrome.ts), so the promise has nothing to add.
  const grab = () => {
    if (active() && !locked()) Promise.resolve(target.requestPointerLock?.()).catch(() => {})
  }
  const onMove = (e: MouseEvent) => {
    if (locked() && active()) moves.add(e.movementX, e.movementY)
  }
  const onButton = (e: MouseEvent) => {
    const button = BUTTONS[e.button]
    if (!locked() || !active() || button === undefined) return
    e.preventDefault()
    const down = e.type === 'mousedown'
    if (down === buttons.has(button)) return
    if (send(buttonMessage(button, down))) {
      if (down) buttons.add(button)
      else buttons.delete(button)
    }
  }
  const onWheel = (e: WheelEvent) => {
    if (!locked() || !active()) return
    e.preventDefault()
    const msg = wheel.add(e.deltaY, e.deltaMode)
    if (msg) send(msg)
  }
  const onMenu = (e: Event) => {
    if (locked()) e.preventDefault()
  }
  // Leaving the window or the lock: nothing stays pressed in the game.
  const onLeave = () => releaseAll()
  const onLock = () => {
    if (locked()) {
      claimed = true
      sink.focus({ preventScroll: true })
    } else for (const b of buttons) if (send(buttonMessage(b, false))) buttons.delete(b)
  }

  let frame = 0
  const flush = () => {
    const msg = moves.take()
    if (msg) send(msg)
    if (!active()) {
      // The stream ended or a panel opened: the mouse and the focus go back to the page.
      if (locked()) document.exitPointerLock()
      if (document.activeElement === sink) sink.blur()
    } else if (claimed && document.activeElement !== sink && !typingInPage(document.activeElement)) {
      sink.focus({ preventScroll: true })
    }
    frame = requestAnimationFrame(flush)
  }
  frame = requestAnimationFrame(flush)

  window.addEventListener('keydown', onKey)
  window.addEventListener('keyup', onKey)
  window.addEventListener('blur', onLeave)
  document.addEventListener('visibilitychange', onLeave)
  document.addEventListener('pointerlockchange', onLock)
  target.addEventListener('click', grab)
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mousedown', onButton)
  document.addEventListener('mouseup', onButton)
  document.addEventListener('wheel', onWheel, { passive: false })
  document.addEventListener('contextmenu', onMenu)

  return {
    // release lets go of everything held: a panel opened over the game.
    release: releaseAll,
    // resume gives the mouse back to a game that had it: the panel over the game closed.
    resume() {
      if (claimed) grab()
    },
    stop() {
      cancelAnimationFrame(frame)
      releaseAll()
      if (locked()) document.exitPointerLock()
      sink.remove()
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('keyup', onKey)
      window.removeEventListener('blur', onLeave)
      document.removeEventListener('visibilitychange', onLeave)
      document.removeEventListener('pointerlockchange', onLock)
      target.removeEventListener('click', grab)
      document.removeEventListener('mousemove', onMove)
      document.removeEventListener('mousedown', onButton)
      document.removeEventListener('mouseup', onButton)
      document.removeEventListener('wheel', onWheel)
      document.removeEventListener('contextmenu', onMenu)
    },
  }
}
