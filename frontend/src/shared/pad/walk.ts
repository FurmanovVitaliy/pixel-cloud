import { onTvApp, exitTvApp } from '@/shared/lib/tvApp'
import { answerEdge } from './bindings'
import { cue as play, type Cue } from './feedback'
import { placeIn, stopWaiting } from './focusKeeper'
import { openKeyboard, typable } from './keyboard'
import { controls, current, focusOn, openWindow, scrollOn, start } from './page'
import { isDir, type PadButton } from './reader'
import { nearest, type Dir } from './spatial'

// What the buttons do everywhere: the d-pad moves the focus, A presses, B goes one step back, Home closes
// the TV app. Every other button works only where a page binds it (usePad).

let pad: Gamepad | null = null

export function setPad(next: Gamepad) {
  pad = next
}

export function cue(kind: Cue) {
  if (pad) play(kind, pad)
}

// everywhere is what a button does where nobody has bound it.
export function everywhere(button: PadButton) {
  if (isDir(button)) move(button)
  else if (button === 'a') press()
  else if (button === 'b') back()
  // In the game Home is Steam's menu.
  else if (button === 'home' && onTvApp() && !window.location.pathname.startsWith('/session/')) exitTvApp()
}

// reveal is the first touch of the pad after a mouse or a finger: the ring shows where the focus is, and
// nothing moves or is pressed unseen.
export function reveal() {
  stopWaiting()
  const at = current()
  if (!at || !controls().includes(at)) focusOn(start())
}

function move(dir: Dir) {
  stopWaiting()
  const items = controls()
  const from = current()
  if (!from || !items.includes(from)) {
    focusOn(start())
    cue('move')
    return
  }
  const next = beside(from, dir, items)
  if (next) {
    focusOn(next)
    cue('move')
    return
  }
  // Nothing more that way: a page may have something behind that edge, or more of its text to show.
  if ((dir === 'left' && answerEdge('edgeLeft')) || (dir === 'right' && answerEdge('edgeRight'))) cue('move')
  else if (!((dir === 'up' || dir === 'down') && scrollOn(dir))) atEdge()
}

// beside is the control a push leads to. A part of the page that keeps its place (data-pad-zone) is entered
// where the player left it.
function beside(from: HTMLElement, dir: Dir, items: HTMLElement[]): HTMLElement | undefined {
  const box = (el: Element) => (el.closest('[data-ring-row]') ?? el).getBoundingClientRect()
  const pick = (all: HTMLElement[], loose = false, start: Element = from) =>
    all[nearest(box(start), dir, all.map(box), loose)]
  const enter = (el: HTMLElement | undefined) => {
    const zone = el?.closest('[data-pad-zone]')
    return zone && !zone.contains(from) ? (placeIn(zone) ?? el) : el
  }
  // The page comes before the bar over it, even off the line.
  const page = from.closest('[data-page]')
  // Independent scroll columns keep vertical movement local, even at their edges.
  const pane = from.closest('[data-pad-column][data-pad-scroll]')
  if (pane) {
    if (dir === 'up' || dir === 'down') {
      const rows = items.filter((el) => pane.contains(el))
      return pick(rows) ?? pick(rows, true)
    }
    const panes = Array.from(page?.querySelectorAll<HTMLElement>('[data-pad-column][data-pad-scroll]') ?? [])
    const adjacent = pick(panes, false, pane)
    return adjacent && placeIn(adjacent)
  }
  const near = items.filter((el) => el.closest('[data-page]') === page)
  if (dir === 'up' || dir === 'down') {
    // A link beside a field (such as password recovery) is reached sideways.
    // Vertical presses follow the form fields first.
    if (typable(from) && from.form) {
      const field = pick(near.filter((el) => typable(el) && el.form === from.form))
      if (field) return field
    }
    // Stay in a column while it has a neighbour in that direction. A full-width section
    // touches both columns, and stacking the sections on a phone naturally makes them one.
    const column = from.closest('[data-pad-column]')
    if (column) {
      const row = box(column)
      const same = near.filter((el) => {
        const part = el.closest('[data-pad-column]')
        if (!part) return false
        const rect = box(part)
        return rect.left < row.right && rect.right > row.left
      })
      const vertical = pick(same) ?? pick(same, true)
      if (vertical) return enter(vertical)
    }
    // A column of text that has the focus as a whole: down goes to what can be pressed in it.
    const inside = dir === 'down' ? items.find((el) => el !== from && from.contains(el)) : undefined
    return enter(inside ?? pick(near) ?? pick(near, true) ?? pick(items) ?? pick(items, true))
  }
  if (
    dir === 'right' &&
    from.closest('[data-pad-field]') &&
    !from.closest('[data-pad-aside]') &&
    (!typable(from) || !pick(near))
  ) {
    const aside = from.closest('[data-pad-field]')?.querySelector<HTMLElement>('[data-pad-aside] :is(button,a)')
    if (aside && items.includes(aside)) return aside
  }
  if (dir === 'left' && from.closest('[data-pad-aside]')) {
    const field = from.closest('[data-pad-field]')?.querySelector('input')
    if (field && items.includes(field)) return field
  }
  const inLine = pick(near)
  if (inLine) return enter(inLine)
  // Sideways with nothing in line: the part of the page that lies there, such as the details beside the
  // covers. Out of a part there is no other way, for the end of a row of covers is its end. Elsewhere it is
  // the nearest control off the line.
  const own = from.closest('[data-pad-zone]')
  const parts = Array.from((openWindow() ?? document).querySelectorAll<HTMLElement>('[data-pad-zone]'))
  const others = parts.filter((el) => el !== own)
  const part = pick(others, false, own ?? from)
  const place = part && placeIn(part)
  if (place || own) return place
  return enter(pick(near, true))
}

// The end of the page buzzes once a push, not on every repeat of a held direction.
const EDGE_AGAIN_MS = 600
let edgeAt = 0

function atEdge() {
  const now = performance.now()
  if (now - edgeAt > EDGE_AGAIN_MS) cue('edge')
  edgeAt = now
}

// The pressed control gives as it would under a finger (the press utility): a pad has no :active.
const PRESS_MS = 120

function press() {
  cue('press')
  const at = current()
  if (!at || !controls().includes(at)) focusOn(start())
  else if (typable(at)) openKeyboard(at)
  else {
    at.setAttribute('data-pressed', '')
    window.setTimeout(() => at.removeAttribute('data-pressed'), PRESS_MS)
    at.click()
  }
}

function back() {
  cue('back')
  // A window closes the way it does on Escape.
  const open = openWindow()
  if (open) {
    const at = current()
    const target = at && open.contains(at) ? at : open
    target.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    return
  }
  // react-router numbers its history entries: 0 is where the player came in.
  const idx = (window.history.state as { idx?: number } | null)?.idx ?? 0
  if (idx > 0) window.history.back()
}
