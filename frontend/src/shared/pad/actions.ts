import { cue as play, type Cue } from './feedback'
import {
  activeElement,
  first,
  focus,
  focusables,
  motion,
  press,
  scrollerOf,
  scrollWithin,
  scrolls,
  usingPad,
} from './dom'
import { markStepped, markWrapped, openIndex } from './groups'
import { openKeyboard, typable } from './keyboard'
import { nearest, type Dir } from './spatial'

// What each button of the pad does on the page: move the focus, press, close, step a group,
// scroll. Each one answers with a cue on the pad that pressed it.

// The right stick's tilt under this is the stick at rest.
export const SCROLL_DEAD = 0.2
// Pixels per frame at full tilt of the right stick.
const SCROLL_SPEED = 22

// The pad read on this poll, for the feedback of what it does.
let current: Gamepad | null = null
// The end of the page buzzes once per push, not on every repeat of a held direction.
let edgeAt = 0
const EDGE_AGAIN_MS = 600

export function setCurrentPad(pad: Gamepad) {
  current = pad
}

export function move(dir: Dir) {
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
export function emit(button: string) {
  usingPad()
  window.dispatchEvent(new CustomEvent('pad:button', { detail: button }))
}

export function activate() {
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

// The control A pressed gives as it would under a finger (the press utility in app/styles/utilities.css): a pad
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
export function step(group: string, by: 1 | -1) {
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
  if (at >= 0 && (at + by < 0 || at + by >= items.length)) markWrapped()
  markStepped(box, next)
  next.click()
  cue('move')
  // A group marked data-pad-keep-focus (the screenshot dots) switches without taking the focus.
  const active = activeElement()
  const inContent = group === '[data-pad-tabs]' && !!active?.closest('main') && !box.contains(active)
  if (!box.hasAttribute('data-pad-keep-focus') && !inContent) focus(next)
}

export function back() {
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
export function library() {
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
export function scroll(y: number) {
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
