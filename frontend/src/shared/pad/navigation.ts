import { answer, forget } from './bindings'
import { keepFocus, noteFocus, noteScroll, resetFocus } from './focusKeeper'
import { findPlayerPad } from './gamepad'
import { inputAfter } from './inputMode'
import { scrollBy } from './page'
import { createReader, isDir, type PadButton, type Press } from './reader'
import { cue, everywhere, reveal, setPad } from './walk'

// The site is walked with a gamepad as well as with a mouse or a finger. The pad is read here; a press goes
// to the part of the page that bound the button (bindings.ts), or does what the button does everywhere
// (walk.ts); the focus is kept as pages come and go (focusKeeper.ts).

// The pad is read on a timer, not once a frame: a frame that runs long (a page transition, a heavy page on a
// TV) would otherwise swallow a press shorter than itself.
const POLL_MS = 8
// The right stick scrolls past this tilt, by so many pixels a frame when it is pushed all the way.
const SCROLL_TILT = 0.2
const SCROLL_PX = 22

let suspended = 0

// suspendPadNavigation hands the pad to someone else (the game while it streams) until the
// returned function is called.
export function suspendPadNavigation(): () => void {
  suspended++
  document.documentElement.dataset.padSuspended = ''
  let done = false
  return () => {
    if (done) return
    done = true
    suspended--
    if (!suspended) delete document.documentElement.dataset.padSuspended
  }
}

function cueOf(button: PadButton) {
  if (button === 'a') return 'press'
  if (button === 'b') return 'back'
  return 'move'
}

function flash(button: PadButton) {
  for (const glyph of document.querySelectorAll<HTMLElement>(`[data-pad-button="${button}"]`)) {
    glyph.setAttribute('data-lit', '')
    window.setTimeout(() => glyph.removeAttribute('data-lit'), 140)
  }
}

function onPress(press: Press) {
  const root = document.documentElement
  if (press.phase === 'down') {
    const seen = root.dataset.input === 'gamepad'
    if (!seen) root.dataset.input = 'gamepad'
    flash(press.button)
    if (!seen) {
      reveal()
      if (isDir(press.button) || press.button === 'a') return cue('move')
    }
  }
  if (answer(press, everywhere) === 'bound') cue(cueOf(press.button))
}

// startPadNavigation reads the player's pad while one is connected.
export function startPadNavigation(): () => void {
  let timer = 0
  let read = createReader()
  let stick = 0
  let scrolling = 0

  // Once a frame, and only while the stick is held off its middle.
  const scroll = () => {
    scrolling = 0
    if (Math.abs(stick) < SCROLL_TILT) return
    scrollBy(stick * SCROLL_PX)
    scrolling = requestAnimationFrame(scroll)
  }

  const poll = () => {
    const pad = findPlayerPad(navigator.getGamepads())
    if (!pad) {
      window.clearInterval(timer)
      timer = 0
      stick = 0
      read = createReader()
      forget()
      const root = document.documentElement
      delete root.dataset.padConnected
      if (root.dataset.input === 'gamepad') delete root.dataset.input
      return
    }
    const now = performance.now()
    const walking = suspended === 0 && !document.hidden
    setPad(pad)
    noteFocus()
    keepFocus(now, walking)
    const presses = read(pad, now)
    if (walking) for (const press of presses) onPress(press)
    else forget()
    const vertical = pad.axes[3] ?? 0
    stick = walking && Math.abs(vertical) >= Math.abs(pad.axes[2] ?? 0) ? vertical : 0
    if (Math.abs(stick) >= SCROLL_TILT) document.documentElement.dataset.input = 'gamepad'
    if (Math.abs(stick) >= SCROLL_TILT && !scrolling) scrolling = requestAnimationFrame(scroll)
  }

  const wake = () => {
    document.documentElement.dataset.padConnected = ''
    if (!timer) timer = window.setInterval(poll, POLL_MS)
  }
  // The input in use decides whether the focus ring shows (inputAfter).
  let driftX = 0
  let driftY = 0
  const used = (e: Event) => {
    const root = document.documentElement
    let next = inputAfter(root.dataset.input, e)
    if (next === 'gamepad' && e instanceof MouseEvent && e.isTrusted) {
      driftX += e.movementX
      driftY += e.movementY
      if (Math.hypot(driftX, driftY) >= 5) next = undefined
    }
    if (next === root.dataset.input) return
    driftX = driftY = 0
    if (next) root.dataset.input = next
    else delete root.dataset.input
  }

  window.addEventListener('gamepadconnected', wake)
  document.addEventListener('focusin', noteFocus)
  document.addEventListener('scroll', noteScroll, true)
  for (const e of ['pointerdown', 'mousemove', 'keydown']) window.addEventListener(e, used, true)
  if (navigator.getGamepads && findPlayerPad(navigator.getGamepads())) wake()

  return () => {
    window.clearInterval(timer)
    timer = 0
    cancelAnimationFrame(scrolling)
    window.removeEventListener('gamepadconnected', wake)
    document.removeEventListener('focusin', noteFocus)
    document.removeEventListener('scroll', noteScroll, true)
    resetFocus()
    delete document.documentElement.dataset.padConnected
    for (const e of ['pointerdown', 'mousemove', 'keydown']) window.removeEventListener(e, used, true)
  }
}
