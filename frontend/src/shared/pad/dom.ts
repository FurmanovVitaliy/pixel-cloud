import { reducedMotion } from '@/shared/lib/reducedMotion'

// The DOM side of the pad's walk: which controls it can reach, where it starts, and how it
// scrolls. The pad works by focus, so these read the focus and the boxes around it.

const FOCUSABLE = 'a[href], button, input:not([type="hidden"]), select, textarea, [tabindex]'

export function activeElement(): HTMLElement | null {
  const el = document.activeElement
  return el instanceof HTMLElement && el !== document.body && el.isConnected ? el : null
}

// focusables are the controls the pad can reach: inside an open modal dialog only, visible,
// not disabled, not taken out of the tab order, and not in a group the pad works by its own
// buttons (data-pad-skip: the screenshot dots and arrows, which LT and RT turn).
export function focusables(): HTMLElement[] {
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
export function first(items: HTMLElement[]): HTMLElement | undefined {
  const inSight = (el: HTMLElement) => {
    const r = el.getBoundingClientRect()
    return r.bottom > 0 && r.top < window.innerHeight
  }
  const content = items.filter((el) => el.closest('main') && inSight(el))
  return content.find((el) => el instanceof HTMLInputElement) ?? content[0] ?? items.find(inSight) ?? items[0]
}

export function focus(el: HTMLElement | undefined) {
  if (!el) return
  el.focus({ preventScroll: true })
  el.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: motion() })
}

// scrollerOf is the nearest box around el that scrolls up and down.
export function scrollerOf(el: Element | null): HTMLElement | null {
  for (let node = el?.parentElement ?? null; node; node = node.parentElement) if (scrolls(node)) return node
  return null
}

// scrolls tells a box that scrolls up and down: a focused one (a Details column) scrolls itself.
export function scrolls(el: HTMLElement): boolean {
  const { overflowY } = getComputedStyle(el)
  return (overflowY === 'auto' || overflowY === 'scroll') && el.scrollHeight > el.clientHeight
}

export function motion(): ScrollBehavior {
  return reducedMotion() ? 'auto' : 'smooth'
}

export function shownBox(el: HTMLElement): boolean {
  return el.getClientRects().length > 0 && !el.closest('[inert]')
}

// scrollWithin scrolls only while there is room that way: Safari on iPad bounces the page at its
// end on every scroll past it, and a held d-pad or left stick asks again every repeat.
export function scrollWithin(scroller: HTMLElement | null, by: number, behavior: ScrollBehavior): boolean {
  if (!scroller) return false
  const room = by > 0 ? scroller.scrollHeight - scroller.clientHeight - scroller.scrollTop : scroller.scrollTop
  if (room < 1) return false
  scroller.scrollBy({ top: Math.sign(by) * Math.min(Math.abs(by), room), behavior })
  return true
}

export function press(el: HTMLElement, key: string) {
  el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
}

export function usingPad() {
  document.documentElement.dataset.input = 'gamepad'
}
