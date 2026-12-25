import { activate, back, emit, library, move, SCROLL_DEAD, scroll, setCurrentPad, step } from './actions'
import { follow, onFocusIn, syncFocus } from './focusMemory'
import { findPlayerPad } from './gamepad'
import { inputAfter } from './inputMode'
import type { Dir } from './spatial'
import { exitTvApp, onTvApp } from '@/shared/lib/tvApp'
import { modalOpen } from '@/shared/lib/overlay'

// The site is walked with the gamepad as well as with a mouse or a finger: the d-pad or the left
// stick moves the focus, A presses, B closes what is open or follows the page's back control, Y opens the library, the
// right stick scrolls, Home closes the TV app. Buttons follow the browser's Standard Gamepad layout.
const A = 0
const B = 1
const LB = 4
const RB = 5
const LT = 6
const RT = 7
const X = 2
const Y = 3
const START = 9
const L3 = 10
const HOME = 16
const DPAD: [number, Dir][] = [
  [12, 'up'],
  [13, 'down'],
  [14, 'left'],
  [15, 'right'],
]
const STICK = 0.5
// The pad is read on a timer, not once a frame: a frame that runs long (a page transition, a
// heavy page on a TV) would otherwise swallow a press shorter than itself.
const POLL_MS = 8
// A held direction moves once, then again after a pause, then steadily.
const REPEAT_FIRST_MS = 400
const REPEAT_NEXT_MS = 120

let suspended = 0

// suspendPadNavigation hands the pad to someone else (the game while it streams) until the
// returned function is called.
export function suspendPadNavigation(): () => void {
  suspended++
  let done = false
  return () => {
    if (done) return
    done = true
    suspended--
  }
}

// startPadNavigation polls the player's pad while one is connected. Browsers reveal a pad only
// after one of its buttons is pressed on the page; that press only wakes the navigation.
export function startPadNavigation(): () => void {
  let timer = 0
  let fresh = true
  let held: Dir | null = null
  let nextAt = 0
  let prevA = false
  let prevB = false
  const prevShoulder = [false, false, false, false]
  const prevFace = [false, false, false, false]
  let prevHome = false

  const tick = (now: number) => {
    const pad = findPlayerPad(navigator.getGamepads())
    if (!pad) {
      window.clearInterval(timer)
      timer = 0
      fresh = true
      return
    }
    setCurrentPad(pad)
    syncFocus()
    follow(now, suspended > 0)
    const dir = padDir(pad)
    const a = !!pad.buttons[A]?.pressed
    const b = !!pad.buttons[B]?.pressed
    const live = !fresh && suspended === 0 && !document.hidden

    if (!dir) held = null
    else if (dir !== held) {
      held = dir
      nextAt = now + REPEAT_FIRST_MS
      if (live) move(dir)
    } else if (now >= nextAt) {
      nextAt = now + REPEAT_NEXT_MS
      if (live) move(dir)
    }
    if (live && a && !prevA) activate()
    if (live && b && !prevB) back()
    stick = live ? (pad.axes[3] ?? 0) : 0
    if (Math.abs(stick) >= SCROLL_DEAD && !scrolling) scrolling = requestAnimationFrame(scrollFrame)
    const typing = modalOpen()
    const shoulderNames = ['lb', 'rb', 'lt', 'rt'] as const
    ;[LB, RB, LT, RT].forEach((button, i) => {
      const on = !!pad.buttons[button]?.pressed
      const name = shoulderNames[i]
      if (live && on && !prevShoulder[i]) {
        if (typing && name) emit(name)
        else if (!typing) step(i < 2 ? '[data-pad-sections]' : '[data-pad-tabs]', i % 2 ? 1 : -1)
      }
      // The keyboard's Shift is held on LT, so it hears the release too.
      if (live && !on && prevShoulder[i] && typing && name) emit(`${name}:up`)
      prevShoulder[i] = on
    })
    const faceNames = ['x', 'y', 'start', 'l3'] as const
    ;[X, Y, START, L3].forEach((button, i) => {
      const on = !!pad.buttons[button]?.pressed
      if (live && on && !prevFace[i]) {
        const name = faceNames[i]
        // Y goes to the library, unless a window takes the buttons (the keyboard types a space).
        if (button === Y && !typing) library()
        else if (name) emit(name)
      }
      prevFace[i] = on
    })

    // Home closes the TV app anywhere but the game, where it is Steam's menu.
    const home = !!pad.buttons[HOME]?.pressed
    if (live && home && !prevHome && onTvApp() && !window.location.pathname.startsWith('/session/')) exitTvApp()
    prevHome = home

    prevA = a
    prevB = b
    fresh = false
  }

  // The right stick scrolls once a frame, and only while it is held off centre.
  let stick = 0
  let scrolling = 0
  const scrollFrame = () => {
    if (Math.abs(stick) < SCROLL_DEAD) {
      scrolling = 0
      return
    }
    scroll(stick)
    scrolling = requestAnimationFrame(scrollFrame)
  }

  const wake = () => {
    if (!timer) timer = window.setInterval(() => tick(performance.now()), POLL_MS)
  }
  // The input in use decides whether the focus ring shows (inputAfter).
  const leave = (e: Event) => {
    const root = document.documentElement
    const next = inputAfter(root.dataset.input, e)
    if (next === root.dataset.input) return
    if (next) root.dataset.input = next
    else delete root.dataset.input
  }

  window.addEventListener('gamepadconnected', wake)
  document.addEventListener('focusin', onFocusIn)
  window.addEventListener('pointerdown', leave, true)
  window.addEventListener('mousemove', leave, true)
  window.addEventListener('keydown', leave, true)
  if (navigator.getGamepads && findPlayerPad(navigator.getGamepads())) wake()

  return () => {
    window.clearInterval(timer)
    timer = 0
    cancelAnimationFrame(scrolling)
    scrolling = 0
    window.removeEventListener('gamepadconnected', wake)
    document.removeEventListener('focusin', onFocusIn)
    window.removeEventListener('pointerdown', leave, true)
    window.removeEventListener('mousemove', leave, true)
    window.removeEventListener('keydown', leave, true)
  }
}

function padDir(pad: Gamepad): Dir | null {
  for (const [button, dir] of DPAD) if (pad.buttons[button]?.pressed) return dir
  const x = pad.axes[0] ?? 0
  const y = pad.axes[1] ?? 0
  if (Math.max(Math.abs(x), Math.abs(y)) < STICK) return null
  if (Math.abs(x) > Math.abs(y)) return x > 0 ? 'right' : 'left'
  return y > 0 ? 'down' : 'up'
}
