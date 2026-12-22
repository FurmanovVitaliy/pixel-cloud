import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { inputAfter } from './inputMode'
import { startPadNavigation } from './navigation'

const RB = 5

// A standard pad whose buttons the test presses.
function fakePad() {
  const buttons = Array.from({ length: 17 }, () => ({ pressed: false, touched: false, value: 0 }))
  const pad = {
    id: 'Test pad',
    index: 0,
    connected: true,
    mapping: 'standard',
    timestamp: 0,
    axes: [0, 0, 0, 0],
    buttons,
  }
  Object.defineProperty(navigator, 'getGamepads', { configurable: true, value: () => [pad] })
  return pad
}

// The bar's sections as links. A click moves the address the way the router does, but the page
// never redraws: no section is ever marked current.
function sections(paths: string[]) {
  const opened: string[] = []
  document.body.innerHTML = `<nav data-pad-sections>${paths
    .map((p) => `<a href="${p}" data-pad-item>${p}</a>`)
    .join('')}</nav>`
  for (const a of Array.from(document.querySelectorAll('a'))) {
    // jsdom draws nothing, so the pad's visibility check needs a box.
    a.getClientRects = () => [new DOMRect(0, 0, 10, 10)] as unknown as DOMRectList
    a.addEventListener('click', (e: Event) => {
      e.preventDefault()
      const to = a.getAttribute('href')!
      opened.push(to)
      window.history.pushState(null, '', to)
    })
  }
  return opened
}

let stop = () => {}

beforeEach(() => {
  vi.useFakeTimers()
  // jsdom has neither; the pad scrolls the focused item into view with them.
  window.matchMedia = ((query: string) => ({ matches: false, media: query })) as unknown as typeof window.matchMedia
  HTMLElement.prototype.scrollIntoView = () => {}
  window.history.replaceState(null, '', '/library')
})

afterEach(() => {
  stop()
  vi.useRealTimers()
})

it('takes a press shorter than a frame', () => {
  const pad = fakePad()
  const opened = sections(['/library', '/details', '/account'])
  stop = startPadNavigation()
  vi.advanceTimersByTime(20)

  pad.buttons[RB]!.pressed = true
  vi.advanceTimersByTime(10)
  pad.buttons[RB]!.pressed = false
  vi.advanceTimersByTime(20)

  expect(opened).toEqual(['/details'])
})

it('opens the first section on RB and the last on LB where none is open', () => {
  const pad = fakePad()
  const opened = sections(['/library', '/details', '/account'])
  window.history.replaceState(null, '', '/')
  stop = startPadNavigation()
  vi.advanceTimersByTime(20)

  pad.buttons[RB]!.pressed = true
  vi.advanceTimersByTime(40)
  pad.buttons[RB]!.pressed = false
  vi.advanceTimersByTime(40)
  // Back home, after the pad's memory of that step has gone stale.
  window.history.replaceState(null, '', '/')
  vi.advanceTimersByTime(2000)

  const LB = 4
  pad.buttons[LB]!.pressed = true
  vi.advanceTimersByTime(40)
  pad.buttons[LB]!.pressed = false
  vi.advanceTimersByTime(40)

  expect(opened).toEqual(['/library', '/account'])
})

it('pages on through the sections before the page has drawn the last one', () => {
  const pad = fakePad()
  const opened = sections(['/library', '/details', '/account'])
  stop = startPadNavigation()
  vi.advanceTimersByTime(20)

  for (let i = 0; i < 3; i++) {
    pad.buttons[RB]!.pressed = true
    vi.advanceTimersByTime(40)
    pad.buttons[RB]!.pressed = false
    vi.advanceTimersByTime(40)
  }

  expect(opened).toEqual(['/details', '/account', '/library'])
})

it('pages on through tabs that are buttons, before the page marks them pressed', () => {
  const pad = fakePad()
  const pressed: string[] = []
  document.body.innerHTML = `<div data-pad-tabs>${['mine', 'all', 'new']
    .map((t, i) => `<button data-pad-item aria-pressed="${i === 0}">${t}</button>`)
    .join('')}</div>`
  for (const b of Array.from(document.querySelectorAll('button'))) {
    b.getClientRects = () => [new DOMRect(0, 0, 10, 10)] as unknown as DOMRectList
    b.addEventListener('click', () => pressed.push(b.textContent!))
  }
  stop = startPadNavigation()
  vi.advanceTimersByTime(20)

  const RT = 7
  for (let i = 0; i < 2; i++) {
    pad.buttons[RT]!.pressed = true
    vi.advanceTimersByTime(40)
    pad.buttons[RT]!.pressed = false
    vi.advanceTimersByTime(40)
  }

  expect(pressed).toEqual(['all', 'new'])
})

it('passes over the controls of a group it works by its own buttons', () => {
  const pad = fakePad()
  document.body.innerHTML = `<div data-pad-skip><button>Screenshot 1</button></div><button>Play now</button>`
  for (const b of Array.from(document.querySelectorAll('button'))) {
    b.getClientRects = () => [new DOMRect(0, 0, 10, 10)] as unknown as DOMRectList
  }
  stop = startPadNavigation()
  vi.advanceTimersByTime(20)

  const DOWN = 13
  pad.buttons[DOWN]!.pressed = true
  vi.advanceTimersByTime(40)
  pad.buttons[DOWN]!.pressed = false
  vi.advanceTimersByTime(40)

  expect(document.activeElement?.textContent).toBe('Play now')
})

// An event as the browser sends it: jsdom marks every event it is given as untrusted.
function sent<T extends Event>(proto: T, props: Record<string, unknown>): T {
  const e = Object.create(proto) as T
  for (const [k, v] of Object.entries({ isTrusted: true, ...props })) Object.defineProperty(e, k, { value: v })
  return e
}
const key = (k: string, target: Element | null = null) =>
  sent(KeyboardEvent.prototype, { type: 'keydown', key: k, target })
const pointer = sent(Event.prototype, { type: 'pointerdown' })
const moved = sent(MouseEvent.prototype, { type: 'mousemove', movementX: 3, movementY: 0 })

it('shows the focus ring only after the keyboard or the gamepad walked the page', () => {
  // A finger or a click: no ring, whatever the gamepad or the keyboard did before.
  expect(inputAfter('gamepad', pointer)).toBeUndefined()
  expect(inputAfter('keyboard', pointer)).toBeUndefined()
  // Tab and the arrows walk the page.
  expect(inputAfter(undefined, key('Tab'))).toBe('keyboard')
  expect(inputAfter(undefined, key('ArrowDown'))).toBe('keyboard')
  // Typing in a field does not: the arrows move the caret there, and the letters type.
  const field = document.createElement('input')
  expect(inputAfter(undefined, key('ArrowLeft', field))).toBeUndefined()
  expect(inputAfter(undefined, key('a', field))).toBeUndefined()
  expect(inputAfter(undefined, key('Tab', field))).toBe('keyboard')
  // Typing ends the gamepad's walk but keeps the keyboard's ring on the field.
  expect(inputAfter('gamepad', key('a', field))).toBeUndefined()
  expect(inputAfter('keyboard', key('a', field))).toBe('keyboard')
  // A moved mouse ends the gamepad's walk, not the keyboard's.
  expect(inputAfter('gamepad', moved)).toBeUndefined()
  expect(inputAfter('keyboard', moved)).toBe('keyboard')
  // The pad's own key presses are not the player's.
  expect(inputAfter('gamepad', new KeyboardEvent('keydown', { key: 'Tab' }))).toBe('gamepad')
})
