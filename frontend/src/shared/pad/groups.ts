// The groups the pad steps through with its shoulder buttons: the site's sections (LB, RB) and the
// page's tabs (LT, RT). Each group remembers which item the pad opened last.

// A step through a group starts from the item the pad last opened in it for this long, since
// the page marks the open item only once it has drawn the new state.
const STEP_FRESH_MS = 1500

// The item the pad last opened in each group (bar sections, page tabs), and when.
const stepped = new WeakMap<Element, { item: HTMLElement; at: number }>()

export function markStepped(box: Element, item: HTMLElement) {
  stepped.set(box, { item, at: performance.now() })
}

// The pad went round a group's end (RT on the last tab to the first) this long ago. Only that step
// takes the short way round the ring; a pick by a finger, a mouse or A on a tab goes straight
// across the tabs between (segmentMarker.ts).
let wrappedAt = -Infinity

export function markWrapped() {
  wrappedAt = performance.now()
}
const WRAP_FRESH_MS = 600

export function padWrapped(): boolean {
  return performance.now() - wrappedAt < WRAP_FRESH_MS
}

// openIndex is the open item of a group. A link is open when the address already names it (the
// router moves the address at once); else the item the pad opened a moment ago counts, so fast
// presses walk on before the page has drawn; else the one the page marks current or pressed.
export function openIndex(box: Element, items: HTMLElement[]): number {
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
