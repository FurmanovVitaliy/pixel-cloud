import { controls, current, focusOn, drawn, isControl, landing, openWindow } from './page'

// Where the focus stands as pages come and go. A page opens on its landing, or on the link the player left
// it by when they come back to it. When the page takes the focused control away (a filter hid the cover, a
// view was changed), the focus lands again. It never falls to the bar on its own: while a page is still
// loading there is no ring, and the first push of the d-pad starts where start() says.

// Save only stable keys and local destinations. A label, an input value or a live DOM node
// should not survive a route change. Keep the viewport of the list with the control in it.
type Place = { key?: string; href?: string; top?: number; left?: number }
const places = new Map<string, Place>()

function remember(el: HTMLElement) {
  const page = el.closest<HTMLElement>('[data-page]')?.dataset.page
  if (!page || !padInUse()) return
  const key = el.dataset.padKey
  const href = el.getAttribute('href')
  places.delete(page)
  if (!key && !href?.startsWith('/')) return
  const area = el.closest<HTMLElement>('[data-pad-scroll]')
  places.set(page, {
    key,
    href: href?.startsWith('/') ? href : undefined,
    top: area?.scrollTop,
    left: area?.scrollLeft,
  })
  if (places.size > 24) places.delete(places.keys().next().value!)
}

export function noteScroll(e: Event) {
  const el = current()
  if (el && el.closest('[data-pad-scroll]') === e.target) remember(el)
}

export function resetFocus() {
  places.clear()
  last = seen = null
  path = ''
  waiting = null
}

// The control last focused in each part of the page that keeps its place (data-pad-zone).
const lastIn = new WeakMap<Element, HTMLElement>()

// How long a page is waited for, and how much of that the link it was left by is preferred to its landing:
// the link may never come, since a game leaves the library too.
const WAIT_MS = 5000
const LINK_MS = 1200

// The focus as it was on the last read, and the last control that had it.
let last: HTMLElement | null = null
let seen: HTMLElement | null = null
let path = ''
// lost: the focus fell out of the page, which has not changed.
let waiting: { path: string; since: number; place?: Place; lost?: boolean } | null = null

const padInUse = () => document.documentElement.dataset.input === 'gamepad'

// noteFocus is called on every read of the pad, as well as on the browser's own word that the focus moved: a
// browser window that is not the active one (a desktop whose focus follows the pointer) moves
// document.activeElement but fires no focus events and matches no :focus. The control is marked
// (data-pad-focus) for the styles, and the ring is told.
export function noteFocus() {
  const el = current()
  if (el === last) return
  last?.removeAttribute('data-pad-focus')
  last = el
  if (el) {
    el.setAttribute('data-pad-focus', '')
    const zone = el.closest('[data-pad-zone]')
    if (zone) lastIn.set(zone, el)
    remember(el)
    seen = el
  }
  document.dispatchEvent(new Event('pad:focus'))
}

// placeIn is where the focus goes in a zone it comes to: the control the page marks in it, such as the tab
// it shows, or where the focus was, or the first one.
export function placeIn(zone: Element): HTMLElement | undefined {
  const marked = landing(zone)
  if (marked && isControl(marked) && marked.hasAttribute('data-pad-landing')) return marked
  const items = controls(zone)
  const was = lastIn.get(zone)
  return was && items.includes(was) ? was : (marked ?? items[0])
}

// keepFocus follows the address and the page on every read of the pad.
export function keepFocus(now: number, walking: boolean) {
  const at = window.location.pathname
  if (at !== path) {
    if (at === '/login' || at === '/') places.clear()
    path = at
    waiting = walking && padInUse() ? { path: at, since: now, place: places.get(at) } : null
  }
  if (!walking || !padInUse()) return
  if (seen && !current() && !(seen.isConnected && drawn(seen))) {
    waiting ??= { path: at, since: now, lost: true }
    seen = null
  }
  // A closed window gives the focus back itself.
  if (waiting?.lost && current()) waiting = null
  if (waiting) land(now)
}

function land(now: number) {
  if (!waiting) return
  const { since, place } = waiting
  if (now - since > WAIT_MS) {
    waiting = null
    return
  }
  // A window has a focus of its own. Until the new page is drawn the old one is still on the screen.
  const page = document.querySelector<HTMLElement>(`[data-page="${CSS.escape(waiting.path)}"]`)
  if (!page || openWindow()) return
  if (place) {
    const back = place.key
      ? page.querySelector<HTMLElement>(`[data-pad-key="${CSS.escape(place.key)}"]`)
      : page.querySelector<HTMLElement>(`a[href="${CSS.escape(place.href!)}"]`)
    if (back && back.tabIndex >= 0 && !back.closest('[data-pad-skip], :disabled') && drawn(back)) {
      waiting = null
      const area = back.closest<HTMLElement>('[data-pad-scroll]')
      if (area && place.top !== undefined) {
        area.scrollTop = place.top
        area.scrollLeft = place.left ?? 0
      }
      focusOn(back)
      return
    }
    if (now - since < LINK_MS && page.querySelector('[role=status], .skeleton')) return
  }
  const at = landing(page)
  if (!at) return
  waiting = null
  focusOn(at)
}

// The player walks on their own: nothing is waited for any more.
export function stopWaiting() {
  waiting = null
}
