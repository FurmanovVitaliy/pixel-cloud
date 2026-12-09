import { findPlayerPad } from '../play/gamepad'
import { openKeyboard, typable } from './padKeyboard'
import { nearest, type Dir } from './spatial'
import { exitTvApp, onTvApp } from '../tvApp'
import { cue as play, type Cue } from './feedback'

// The site is walked with the gamepad as well as with a mouse or a finger: the d-pad or the left
// stick moves the focus, A presses, B closes what is open or goes back, Y opens the library, the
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
const HOME = 16
const DPAD: [number, Dir][] = [
  [12, 'up'],
  [13, 'down'],
  [14, 'left'],
  [15, 'right'],
]
const STICK = 0.5
const SCROLL_DEAD = 0.2
// Pixels per frame at full tilt of the right stick.
const SCROLL_SPEED = 22
// A held direction moves once, then again after a pause, then steadily.
const REPEAT_FIRST_MS = 400
const REPEAT_NEXT_MS = 120

const FOCUSABLE = 'a[href], button, input:not([type="hidden"]), select, textarea, [tabindex]'

let suspended = 0
// The pad read on this frame, for the feedback of what it does.
let current: Gamepad | null = null
// The end of the page buzzes once per push, not on every repeat of a held direction.
let edgeAt = 0
const EDGE_AGAIN_MS = 600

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
  let frame = 0
  let fresh = true
  let held: Dir | null = null
  let nextAt = 0
  let prevA = false
  let prevB = false
  const prevShoulder = [false, false, false, false]
  const prevFace = [false, false, false]
  let prevHome = false

  const tick = (now: number) => {
    const pad = findPlayerPad(navigator.getGamepads())
    if (!pad) {
      frame = 0
      fresh = true
      return
    }
    current = pad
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
    if (live) scroll(pad.axes[3] ?? 0)
    const typing = !!document.querySelector('[aria-modal="true"]')
    const shoulderNames = ['lb', 'rb', 'lt', 'rt'] as const
    ;[LB, RB, LT, RT].forEach((button, i) => {
      const on = !!pad.buttons[button]?.pressed
      if (live && on && !prevShoulder[i]) {
        const name = shoulderNames[i]
        if (typing && name) emit(name)
        else if (!typing) step(i < 2 ? '[data-pad-sections]' : '[data-pad-tabs]', i % 2 ? 1 : -1)
      }
      prevShoulder[i] = on
    })
    const faceNames = ['x', 'y', 'start'] as const
    ;[X, Y, START].forEach((button, i) => {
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
    frame = requestAnimationFrame(tick)
  }

  const wake = () => {
    if (!frame) frame = requestAnimationFrame(tick)
  }
  // Any mouse, touch or key hides the gamepad's focus ring again.
  const leave = (e: Event) => {
    if (e.isTrusted) delete document.documentElement.dataset.input
  }

  window.addEventListener('gamepadconnected', wake)
  window.addEventListener('pointerdown', leave, true)
  window.addEventListener('mousemove', leave, true)
  window.addEventListener('keydown', leave, true)
  if (navigator.getGamepads && findPlayerPad(navigator.getGamepads())) wake()

  return () => {
    cancelAnimationFrame(frame)
    frame = 0
    window.removeEventListener('gamepadconnected', wake)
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

function move(dir: Dir) {
  usingPad()
  const active = activeElement()
  // An open list (Select) walks its own options.
  if (active?.getAttribute('role') === 'listbox') {
    if (dir === 'up' || dir === 'down') {
      press(active, dir === 'up' ? 'ArrowUp' : 'ArrowDown')
      cue('move')
    }
    return
  }
  const items = focusables()
  if (!active || !items.includes(active)) {
    focus(first(items))
    cue('move')
    return
  }
  const i = nearest(
    active.getBoundingClientRect(),
    dir,
    items.map((el) => el.getBoundingClientRect()),
  )
  if (i >= 0) {
    focus(items[i])
    cue('move')
    return
  }
  // Nothing more to focus that way: a page may open something from that edge (the TV library's
  // filters from the left), else the rest of the page shows, its text for one.
  const edge = new CustomEvent<Dir>('pad:edge', { detail: dir, cancelable: true })
  if (!window.dispatchEvent(edge)) {
    cue('move')
    return
  }
  const scrolled =
    (dir === 'up' || dir === 'down') &&
    scrollWithin(scrollerOf(active), (dir === 'up' ? -0.4 : 0.4) * window.innerHeight, motion())
  if (!scrolled && performance.now() - edgeAt > EDGE_AGAIN_MS) {
    edgeAt = performance.now()
    cue('edge')
  }
}

function cue(kind: Cue) {
  if (current) play(kind, current)
}

// emit hands a button to whoever listens (the on-screen keyboard).
function emit(button: string) {
  usingPad()
  window.dispatchEvent(new CustomEvent('pad:button', { detail: button }))
}

function activate() {
  usingPad()
  cue('press')
  const active = activeElement()
  if (!active) {
    focus(first(focusables()))
    return
  }
  if (typable(active)) {
    openKeyboard(active)
    return
  }
  if (active.getAttribute('role') === 'listbox') {
    closeList(active, 'Enter')
    return
  }
  active.click()
}

// step moves to the previous or next item of a group the page marks with the attribute — the
// site's sections or the page's tabs — round from the last to the first, and keeps the focus on
// it. The open item is the one marked current or pressed.
function step(group: string, by: 1 | -1) {
  usingPad()
  const box = document.querySelector(group)
  if (!box) return
  const items = Array.from(box.querySelectorAll<HTMLElement>('[data-pad-item]')).filter(
    (el) => el.getClientRects().length > 0,
  )
  if (items.length < 2) return
  const at = items.findIndex((el) => el.matches('[aria-current]:not([aria-current="false"]), [aria-pressed="true"]'))
  const next = items[(Math.max(at, 0) + by + items.length) % items.length]
  if (!next) return
  next.click()
  cue('move')
  // A group marked data-pad-keep-focus (the screenshot dots) switches without taking the focus.
  if (!box.hasAttribute('data-pad-keep-focus')) focus(next)
}

function back() {
  usingPad()
  cue('back')
  const active = activeElement()
  if (active?.getAttribute('role') === 'listbox') {
    closeList(active, 'Escape')
    return
  }
  // An open window closes by its own close button, or by Escape when it has none.
  const dismiss = document.querySelector<HTMLElement>('[aria-modal="true"] [data-pad-close]')
  if (dismiss) {
    dismiss.click()
    return
  }
  const modal = document.querySelector<HTMLElement>('[aria-modal="true"]')
  if (modal) {
    press(modal, 'Escape')
    return
  }
  // An open list or panel closes by its own button first.
  const open = document.querySelector<HTMLElement>('[aria-expanded="true"]')
  if (open) {
    open.click()
    open.focus({ preventScroll: true })
    return
  }
  // react-router numbers its history entries: 0 is where the player came in.
  const idx = (window.history.state as { idx?: number } | null)?.idx ?? 0
  if (idx > 0) window.history.back()
}

// library follows the header's link to the library, as a click on it would.
function library() {
  usingPad()
  if (window.location.pathname === '/library') return
  document.querySelector<HTMLElement>('a[href="/library"]')?.click()
}

// closeList sends the key to an open Select and leaves the focus on its button, which the list
// would otherwise take away with it.
function closeList(list: HTMLElement, key: 'Enter' | 'Escape') {
  const button = list.parentElement?.querySelector<HTMLElement>('[aria-haspopup="listbox"]')
  press(list, key)
  button?.focus({ preventScroll: true })
}

// The right stick scrolls what holds the focus, or else the page's own scroller ([data-pad-scroll]):
// on the Info page the focus stays on the tabs beside the text, on the account page on the sessions
// beside the longer column.
function scroll(y: number) {
  if (Math.abs(y) < SCROLL_DEAD) return
  const scroller =
    scrollerOf(activeElement() ?? document.querySelector('main')) ??
    Array.from(document.querySelectorAll<HTMLElement>('[data-pad-scroll]')).find(
      (el) => el.scrollHeight > el.clientHeight,
    )
  // Every frame: no reading of the scroller's position here, which costs Safari a layout a frame.
  scroller?.scrollBy({ top: y * SCROLL_SPEED })
}

// scrollWithin scrolls only while there is room that way: Safari on iPad bounces the page at its
// end on every scroll past it, and a held d-pad or left stick asks again every repeat.
function scrollWithin(scroller: HTMLElement | null, by: number, behavior: ScrollBehavior): boolean {
  if (!scroller) return false
  const room = by > 0 ? scroller.scrollHeight - scroller.clientHeight - scroller.scrollTop : scroller.scrollTop
  if (room < 1) return false
  scroller.scrollBy({ top: Math.sign(by) * Math.min(Math.abs(by), room), behavior })
  return true
}

function press(el: HTMLElement, key: string) {
  el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
}

function usingPad() {
  document.documentElement.dataset.input = 'gamepad'
}

function activeElement(): HTMLElement | null {
  const el = document.activeElement
  return el instanceof HTMLElement && el !== document.body && el.isConnected ? el : null
}

// focusables are the controls the pad can reach: inside an open modal dialog only, visible,
// not disabled and not taken out of the tab order.
function focusables(): HTMLElement[] {
  const scope = document.querySelector('[aria-modal="true"]') ?? document
  return Array.from(scope.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
    (el) =>
      el.tabIndex >= 0 &&
      !(el as HTMLButtonElement).disabled &&
      !el.closest('[inert], [aria-hidden="true"]') &&
      el.getClientRects().length > 0 &&
      getComputedStyle(el).visibility !== 'hidden',
  )
}

// first is where the pad starts on a page: the first field of the page's content in sight, else
// its first control, so a form opens on its first field and a page on its own buttons rather
// than on the navigation bar.
function first(items: HTMLElement[]): HTMLElement | undefined {
  const inSight = (el: HTMLElement) => {
    const r = el.getBoundingClientRect()
    return r.bottom > 0 && r.top < window.innerHeight
  }
  const content = items.filter((el) => el.closest('main') && inSight(el))
  return content.find((el) => el instanceof HTMLInputElement) ?? content[0] ?? items.find(inSight) ?? items[0]
}

function focus(el: HTMLElement | undefined) {
  if (!el) return
  el.focus({ preventScroll: true })
  el.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: motion() })
}

// scrollerOf is the nearest box around el that scrolls up and down.
function scrollerOf(el: Element | null): HTMLElement | null {
  for (let node = el?.parentElement ?? null; node; node = node.parentElement) {
    const { overflowY } = getComputedStyle(node)
    if ((overflowY === 'auto' || overflowY === 'scroll') && node.scrollHeight > node.clientHeight) return node
  }
  return null
}

function motion(): ScrollBehavior {
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'
}
