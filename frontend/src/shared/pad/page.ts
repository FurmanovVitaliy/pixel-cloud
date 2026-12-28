import { reducedMotion } from '@/shared/lib/reducedMotion'

// What the pad sees of the page. A page tells it three things in its markup:
//   data-pad-landing  where the focus stands when the page opens (a control, or a box of them);
//   data-pad-zone     a part of the page that keeps its place: the focus comes back to where it was in it;
//   data-pad-skip     controls the d-pad passes over, for a button of the pad works them (usePad).
const CONTROL = 'a[href], button, summary, input:not([type="hidden"]), select, textarea, [tabindex]'

export function current(): HTMLElement | null {
  const el = document.activeElement
  return el instanceof HTMLElement && el !== document.body && el.isConnected ? el : null
}

// The window that has the pad. The keyboard stands over the window whose field it fills.
export function openWindow(): HTMLElement | null {
  const open = Array.from(document.querySelectorAll<HTMLElement>('[aria-modal="true"]')).filter(
    (el) => !el.closest('[inert]'),
  )
  return open.find((el) => el.hasAttribute('data-pad-keyboard')) ?? open[open.length - 1] ?? null
}

export function drawn(el: HTMLElement): boolean {
  return el.getClientRects().length > 0 && !el.closest('[inert]')
}

export const isControl = (el: HTMLElement) => el.matches(CONTROL)

function reachable(el: HTMLElement): boolean {
  return (
    el.tabIndex >= 0 &&
    !(el as HTMLButtonElement).disabled &&
    !el.closest('[aria-hidden="true"], [data-pad-skip]') &&
    drawn(el) &&
    getComputedStyle(el).visibility !== 'hidden'
  )
}

// controls are all the pad can stand on now: in the open window alone while there is one.
export function controls(scope: ParentNode = openWindow() ?? document): HTMLElement[] {
  const active = scope.querySelector('[data-pad-scope]:not([inert] *)') ?? scope
  return Array.from(active.querySelectorAll<HTMLElement>(CONTROL)).filter(reachable)
}

// landing is the control a page or a part of it opens on.
export function landing(scope: ParentNode): HTMLElement | null {
  for (const box of scope.querySelectorAll<HTMLElement>('[data-pad-landing]')) {
    const at = isControl(box) && reachable(box) ? box : controls(box)[0]
    if (at) return at
  }
  return null
}

// start is where the pad begins when nothing has the focus: the landing, the first field in sight, the
// first control in sight. The page comes before the bar over it.
export function start(): HTMLElement | null {
  const scope = openWindow() ?? document.querySelector('[data-page]') ?? document
  const inSight = (el: HTMLElement) => {
    const r = el.getBoundingClientRect()
    return r.bottom > 0 && r.top < window.innerHeight
  }
  const items = controls(scope).filter(inSight)
  // While devices load, start in the account columns before considering Log out in the profile.
  return (
    landing(scope) ??
    items.find((el) => el instanceof HTMLInputElement) ??
    items.find((el) => el.closest('[data-pad-column]')) ??
    items[0] ??
    controls()[0] ??
    null
  )
}

// enter puts the pad on the first control of a window's content: its Close, where the keyboard starts, is what
// B does.
export function enter(content: HTMLElement | null) {
  if (!content || document.documentElement.dataset.input !== 'gamepad') return
  ;(landing(content) ?? controls(content)[0])?.focus({ preventScroll: true })
}

export function focusOn(el: HTMLElement | null | undefined, block: ScrollLogicalPosition = 'nearest') {
  if (!el) return
  el.focus({ preventScroll: true })
  el.scrollIntoView({ block, inline: 'nearest', behavior: block === 'nearest' ? motion() : 'auto' })
}

function motion(): ScrollBehavior {
  return reducedMotion() ? 'auto' : 'smooth'
}

function scrolls(el: HTMLElement): boolean {
  const { overflowY } = getComputedStyle(el)
  return (overflowY === 'auto' || overflowY === 'scroll') && el.scrollHeight > el.clientHeight
}

// scroller is the box a scroll moves: the one that holds the focus, or else the one the page marks
// (data-pad-scroll), wherever the focus is: on the bar, or on the tabs beside the text.
function scroller(): HTMLElement | null {
  for (let el = current(); el; el = el.parentElement) {
    if (scrolls(el)) return el
    if (el.matches('[data-pad-column][data-pad-scroll]')) return null
  }
  const scope = openWindow() ?? document
  return Array.from(scope.querySelectorAll<HTMLElement>('[data-pad-scroll]')).find(scrolls) ?? null
}

// scrollOn shows the next part of a text the d-pad has nothing more to stand on in. It says whether there
// was any: Safari on iPad bounces the page at its end on every scroll past it.
export function scrollOn(dir: 'up' | 'down'): boolean {
  const box = scroller()
  if (!box) return false
  const room = dir === 'down' ? box.scrollHeight - box.clientHeight - box.scrollTop : box.scrollTop
  if (room < 1) return false
  const by = Math.min(0.4 * window.innerHeight, room)
  box.scrollBy({ top: dir === 'down' ? by : -by, behavior: motion() })
  return true
}

// scrollBy moves it by so many pixels, once a frame while the stick is held.
export function scrollBy(px: number) {
  const box = scroller()
  if (!box) return
  box.scrollBy({ top: px })
  // The ring is drawn again in this frame, not in the next one.
  document.dispatchEvent(new Event('pad:scrolled'))
}
