import { findPlayerPad } from '../play/gamepad'
import { openKeyboard, typable } from './padKeyboard'
import { nearest, type Dir } from './spatial'
import { exitTvApp, onTvApp } from '../tvApp'
import { cue as play, type Cue } from './feedback'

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
const SCROLL_DEAD = 0.2
// The pad is read on a timer, not once a frame: a frame that runs long (a page transition, a
// heavy page on a TV) would otherwise swallow a press shorter than itself.
const POLL_MS = 8
// A step through a group starts from the item the pad last opened in it for this long, since
// the page marks the open item only once it has drawn the new state.
const STEP_FRESH_MS = 1500
// Pixels per frame at full tilt of the right stick.
const SCROLL_SPEED = 22
// A held direction moves once, then again after a pause, then steadily.
const REPEAT_FIRST_MS = 400
const REPEAT_NEXT_MS = 120

const FOCUSABLE = 'a[href], button, input:not([type="hidden"]), select, textarea, [tabindex]'

let suspended = 0
// The item the pad last opened in each group (bar sections, page tabs), and when.
const stepped = new WeakMap<Element, { item: HTMLElement; at: number }>()
// The pad read on this poll, for the feedback of what it does.
let current: Gamepad | null = null
// The end of the page buzzes once per push, not on every repeat of a held direction.
let edgeAt = 0
const EDGE_AGAIN_MS = 600

// Where the focus goes on a page. Each page remembers the link the player was on when they left
// it (the cover they opened, say), and the focus comes back to it on the way back, with the page
// scrolled to it. A page without one starts on its landing place ([data-pad-landing]: the
// library's first cover). A page drawn after its data arrives is waited for this long.
const ARRIVE_MS = 1500
const remembered = new Map<string, string>()
let lastPath = ''
let arriving: { path: string; until: number } | null = null
// The control the pad's focus was last on: when the page takes it away (a tab switched, a cover
// filtered out, a list folded), the focus lands again instead of falling to the page's body.
let padFocused: HTMLElement | null = null

// remember notes where the focus is. Only a link to another page inside the page's landing place
// counts (the library's covers): elsewhere a page opens on its landing place every time (the
// Details tab it shows, the account's Log out), not on a download link or a tab seen before.
function remember(el: HTMLElement) {
  if (document.documentElement.dataset.input === 'gamepad') padFocused = el
  const href = el instanceof HTMLAnchorElement ? el.getAttribute('href') : null
  if (href?.startsWith('/') && el.closest('main [data-pad-landing]'))
    remembered.set(window.location.pathname, `a[href="${CSS.escape(href)}"]`)
}

const onFocusIn = (e: FocusEvent) => {
  if (e.target instanceof HTMLElement) remember(e.target)
}

// The focused control as the pad last saw it. A browser window that is not the active one (a
// window manager whose focus follows the pointer) moves document.activeElement on focus(), but
// fires no focus events and matches no :focus. So the pad watches the focus itself: it marks the
// control (data-pad-focus, which the styles read instead of :focus), remembers it, and tells the
// focus ring (pad:focus).
let seen: HTMLElement | null = null

function syncFocus() {
  const el = activeElement()
  if (el === seen) return
  seen?.removeAttribute('data-pad-focus')
  seen = el
  if (!el) return
  el.setAttribute('data-pad-focus', '')
  remember(el)
  document.dispatchEvent(new Event('pad:focus'))
}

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
    current = pad
    syncFocus()
    follow(now)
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
    const typing = !!document.querySelector('[aria-modal="true"]')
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

// follow keeps the focus where the player expects it as pages come and go: on arrival at a page
// it goes to the remembered link or the page's landing place, and when the page takes the
// focused control away it lands again.
function follow(now: number) {
  const path = window.location.pathname
  if (path !== lastPath) {
    lastPath = path
    arriving = { path, until: now + ARRIVE_MS }
  }
  // An arrival is the moment the page appears: a pad picked up later does not jump back to it.
  if (arriving && now > arriving.until) arriving = null
  if (document.documentElement.dataset.input !== 'gamepad' || suspended > 0) return
  if (arriving) {
    arrive()
    return
  }
  const active = activeElement()
  if (active || !padFocused || (padFocused.isConnected && shownBox(padFocused))) return
  padFocused = null
  focus(landing() ?? openTab() ?? first(focusables()))
}

function arrive() {
  if (!arriving) return
  // Until the new page is drawn the old one is still on the screen.
  const page = document.querySelector(`[data-page="${CSS.escape(arriving.path)}"]`)
  if (!page) return
  const memory = remembered.get(arriving.path)
  const target = (memory ? page.querySelector<HTMLElement>(`main ${memory}`) : null) ?? landing(page)
  if (target && shownBox(target)) {
    arriving = null
    target.focus({ preventScroll: true })
    target.scrollIntoView({ block: 'center', inline: 'nearest' })
    return
  }
  // A page with neither waits for nothing; one whose covers are still loading waits a while.
  if (!memory && !page.querySelector('[data-pad-landing]')) arriving = null
}

// landing is the first control in the page's landing place.
function landing(scope: ParentNode = document): HTMLElement | null {
  const box = scope.querySelector<HTMLElement>('main [data-pad-landing]')
  if (!box) return null
  return focusables().find((el) => box.contains(el)) ?? null
}

// openTab is the page's open tab (Details), for a focus lost from the text the tabs switched.
function openTab(): HTMLElement | undefined {
  const box = document.querySelector('[data-pad-tabs]')
  if (!box) return undefined
  const items = Array.from(box.querySelectorAll<HTMLElement>('[data-pad-item]')).filter(shownBox)
  return items[openIndex(box, items)]
}

function shownBox(el: HTMLElement): boolean {
  return el.getClientRects().length > 0 && !el.closest('[inert]')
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
    scrollWithin(
      scrolls(active) ? active : scrollerOf(active),
      (dir === 'up' ? -0.4 : 0.4) * window.innerHeight,
      motion(),
    )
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
  pressed(active)
  active.click()
}

// The control A pressed gives as it would under a finger (the press utility in index.css): a pad
// has no :active.
const PRESS_MS = 120

function pressed(el: HTMLElement) {
  el.setAttribute('data-pressed', '')
  window.setTimeout(() => el.removeAttribute('data-pressed'), PRESS_MS)
}

// step moves to the previous or next item of a group the page marks with the attribute — the
// site's sections or the page's tabs — round from the last to the first, and keeps the focus on
// it. The open item is the one marked current or pressed; with none open (the home page) the step
// goes to the first item, or back to the last. The page's tabs (LT, RT) leave the focus
// where it is when it is in the page's content: on a cover, the switch to All games keeps the
// player on that cover.
function step(group: string, by: 1 | -1) {
  usingPad()
  const box = document.querySelector(group)
  if (!box) return
  const items = Array.from(box.querySelectorAll<HTMLElement>('[data-pad-item]')).filter(
    (el) => el.getClientRects().length > 0,
  )
  if (items.length < 2) return
  const at = openIndex(box, items)
  const next = at < 0 ? items[by > 0 ? 0 : items.length - 1] : items[(at + by + items.length) % items.length]
  if (!next) return
  if (at >= 0 && (at + by < 0 || at + by >= items.length)) wrappedAt = performance.now()
  stepped.set(box, { item: next, at: performance.now() })
  next.click()
  cue('move')
  // A group marked data-pad-keep-focus (the screenshot dots) switches without taking the focus.
  const active = activeElement()
  const inContent = group === '[data-pad-tabs]' && !!active?.closest('main') && !box.contains(active)
  if (!box.hasAttribute('data-pad-keep-focus') && !inContent) focus(next)
}

// The pad went round a group's end (RT on the last tab to the first) this long ago. Only that step
// takes the short way round the ring; a pick by a finger, a mouse or A on a tab goes straight
// across the tabs between (segmentMarker.ts).
let wrappedAt = -Infinity
const WRAP_FRESH_MS = 600

export function padWrapped(): boolean {
  return performance.now() - wrappedAt < WRAP_FRESH_MS
}

// openIndex is the open item of a group. A link is open when the address already names it (the
// router moves the address at once); else the item the pad opened a moment ago counts, so fast
// presses walk on before the page has drawn; else the one the page marks current or pressed.
function openIndex(box: Element, items: HTMLElement[]): number {
  const linked = items.findIndex((el) => el instanceof HTMLAnchorElement && opens(el))
  if (linked >= 0) return linked
  const last = stepped.get(box)
  if (last && performance.now() - last.at < STEP_FRESH_MS) {
    const i = items.indexOf(last.item)
    if (i >= 0) return i
  }
  return items.findIndex((el) => el.matches('[aria-current]:not([aria-current="false"]), [aria-pressed="true"]'))
}

function opens(link: HTMLAnchorElement): boolean {
  const href = link.getAttribute('href')
  if (!href) return false
  if (href.startsWith('#')) return href === window.location.hash
  return new URL(href, window.location.href).pathname === window.location.pathname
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
  // A page's own back control is an in-app link, so the return animates. The browser's
  // Back button is a separate cut and does not come through here.
  const leave = document.querySelector<HTMLElement>('[data-pad-back]')
  if (leave) {
    leave.click()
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

// The right stick scrolls what holds the focus (a focused scroll box itself, or the box around
// it), or else the page's own scroller ([data-pad-scroll]), wherever the focus is: on the bar, on
// the Details tabs beside the text, on the sessions beside the account's longer column.
function scroll(y: number) {
  if (Math.abs(y) < SCROLL_DEAD) return
  const active = activeElement()
  const scroller =
    (active && scrolls(active) ? active : null) ??
    scrollerOf(active ?? document.querySelector('main')) ??
    Array.from(document.querySelectorAll<HTMLElement>('[data-pad-scroll]')).find(scrolls)
  // Every frame: no reading of the scroller's position here, which costs Safari a layout a frame.
  scroller?.scrollBy({ top: y * SCROLL_SPEED })
  // The focus ring redraws in this frame, not the next: a ring a frame behind its control drags.
  if (scroller) document.dispatchEvent(new Event('pad:scrolled'))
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

// Keys that walk the page rather than type: after one of them the focus ring shows where the
// keyboard is. In a text field the arrows move the caret, so only Tab walks out of it.
const WALK_KEYS = new Set([
  'Tab',
  'ArrowUp',
  'ArrowDown',
  'ArrowLeft',
  'ArrowRight',
  'Home',
  'End',
  'PageUp',
  'PageDown',
])

// inputAfter is the input mode (the document's data-input) after an event: 'gamepad' while the pad
// walks the page, 'keyboard' once a key walks it, none for a finger or a mouse. The focus ring is
// drawn only in the first two. A finger on a phone focuses a field without any ring; a browser
// that matches :focus-visible on such a focus (Safari on iPhone does for a tapped field and for a
// focus a page moves on its own) no longer draws one.
export function inputAfter(mode: string | undefined, e: Event): string | undefined {
  if (!e.isTrusted) return mode
  if (e instanceof KeyboardEvent) {
    if (WALK_KEYS.has(e.key) && (e.key === 'Tab' || !typable(e.target as Element | null))) return 'keyboard'
    // Typing keeps the keyboard's ring where it is; it ends the gamepad's walk.
    return mode === 'gamepad' ? undefined : mode
  }
  // Chrome sends a mousemove of its own when the page changes under a still pointer (a new page,
  // a scroll); only a pointer that really moved counts. A moved mouse ends the gamepad's walk but
  // not the keyboard's: a hand brushing the mouse while tabbing must not lose the ring.
  if (e.type === 'mousemove') {
    const m = e as MouseEvent
    if (m.movementX === 0 && m.movementY === 0) return mode
    return mode === 'gamepad' ? undefined : mode
  }
  // A press with a finger, a pen or a mouse.
  return undefined
}

function activeElement(): HTMLElement | null {
  const el = document.activeElement
  return el instanceof HTMLElement && el !== document.body && el.isConnected ? el : null
}

// focusables are the controls the pad can reach: inside an open modal dialog only, visible,
// not disabled, not taken out of the tab order, and not in a group the pad works by its own
// buttons (data-pad-skip: the screenshot dots and arrows, which LT and RT turn).
function focusables(): HTMLElement[] {
  const scope = document.querySelector('[aria-modal="true"]') ?? document
  return Array.from(scope.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
    (el) =>
      el.tabIndex >= 0 &&
      !(el as HTMLButtonElement).disabled &&
      !el.closest('[inert], [aria-hidden="true"], [data-pad-skip]') &&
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
  for (let node = el?.parentElement ?? null; node; node = node.parentElement) if (scrolls(node)) return node
  return null
}

// scrolls tells a box that scrolls up and down: a focused one (a Details column) scrolls itself.
function scrolls(el: HTMLElement): boolean {
  const { overflowY } = getComputedStyle(el)
  return (overflowY === 'auto' || overflowY === 'scroll') && el.scrollHeight > el.clientHeight
}

function motion(): ScrollBehavior {
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'
}
