import { activeElement, first, focus, focusables, shownBox } from './dom'
import { openIndex } from './groups'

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

export const onFocusIn = (e: FocusEvent) => {
  if (e.target instanceof HTMLElement) remember(e.target)
}

// The focused control as the pad last saw it. A browser window that is not the active one (a
// window manager whose focus follows the pointer) moves document.activeElement on focus(), but
// fires no focus events and matches no :focus. So the pad watches the focus itself: it marks the
// control (data-pad-focus, which the styles read instead of :focus), remembers it, and tells the
// focus ring (pad:focus).
let seen: HTMLElement | null = null

export function syncFocus() {
  const el = activeElement()
  if (el === seen) return
  seen?.removeAttribute('data-pad-focus')
  seen = el
  if (!el) return
  el.setAttribute('data-pad-focus', '')
  remember(el)
  document.dispatchEvent(new Event('pad:focus'))
}

// follow keeps the focus where the player expects it as pages come and go: on arrival at a page
// it goes to the remembered link or the page's landing place, and when the page takes the
// focused control away it lands again.
export function follow(now: number, suspended: boolean) {
  const path = window.location.pathname
  if (path !== lastPath) {
    lastPath = path
    arriving = { path, until: now + ARRIVE_MS }
  }
  // An arrival is the moment the page appears: a pad picked up later does not jump back to it.
  if (arriving && now > arriving.until) arriving = null
  if (document.documentElement.dataset.input !== 'gamepad' || suspended) return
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
