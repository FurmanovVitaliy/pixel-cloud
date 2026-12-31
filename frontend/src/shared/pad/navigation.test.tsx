import { act, cleanup, render, screen } from '@testing-library/react'
import { useRef, type ReactNode } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PadCommands } from './PadCommands'
import { usePad, type PadHandlers } from './bindings'
import * as feedback from './feedback'
import { startPadNavigation, suspendPadNavigation } from './navigation'

const A = 0
const B = 1
const X = 2
const RB = 5
const RT = 7
const UP = 12
const DOWN = 13
const RIGHT = 15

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
  return {
    press(button: number, ms = 40) {
      buttons[button]!.pressed = true
      act(() => void vi.advanceTimersByTime(ms))
      buttons[button]!.pressed = false
      act(() => void vi.advanceTimersByTime(40))
    },
  }
}

// jsdom lays nothing out: data-at="left,top,width,height" is the place of an element.
function boxOf(el: Element): DOMRect {
  const [x, y, w, h] = (el.getAttribute('data-at') ?? '0,0,10,10').split(',').map(Number)
  return new DOMRect(x, y, w, h)
}

function Bound({ on, hold, children }: { on: PadHandlers; hold?: boolean; children?: ReactNode }) {
  const box = useRef<HTMLDivElement>(null)
  usePad(box, on, { hold })
  return <div ref={box}>{children}</div>
}

let pad: ReturnType<typeof fakePad>
let stop = () => {}

function start(page: ReactNode) {
  const view = render(page)
  stop = startPadNavigation()
  act(() => void vi.advanceTimersByTime(20))
  // The player has the pad in hand: the first press would only show where the focus is.
  document.documentElement.dataset.input = 'gamepad'
  return view
}
const focused = () => document.activeElement?.textContent

beforeEach(() => {
  vi.useFakeTimers()
  window.matchMedia = ((query: string) => ({ matches: false, media: query })) as unknown as typeof window.matchMedia
  HTMLElement.prototype.scrollIntoView = () => {}
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    return boxOf(this)
  })
  vi.spyOn(Element.prototype, 'getClientRects').mockImplementation(function (this: Element) {
    return [boxOf(this)] as unknown as DOMRectList
  })
  window.history.replaceState(null, '', '/library')
  pad = fakePad()
})

afterEach(() => {
  stop()
  cleanup()
  delete document.documentElement.dataset.input
  vi.restoreAllMocks()
  vi.useRealTimers()
})

it('takes a press shorter than a frame', () => {
  const x = vi.fn()
  start(<Bound on={{ x }} />)
  pad.press(X, 10)
  expect(x).toHaveBeenCalledTimes(1)
})

it('only shows the focus on the first press after a mouse or a finger', () => {
  const click = vi.fn()
  start(<button onClick={click}>Play</button>)
  delete document.documentElement.dataset.input
  pad.press(A)
  expect(focused()).toBe('Play')
  expect(click).not.toHaveBeenCalled()
  pad.press(A)
  expect(click).toHaveBeenCalledTimes(1)
})

it('starts inside the account while devices are still loading', () => {
  window.history.replaceState(null, '', '/account')
  start(
    <main data-page="/account">
      <button>Log out</button>
      <section data-pad-column data-pad-landing>
        <div role="status">Loading</div>
      </section>
      <section data-pad-column>
        <button>Manage Steam</button>
      </section>
    </main>,
  )
  delete document.documentElement.dataset.input
  pad.press(A)
  expect(focused()).toBe('Manage Steam')
})

it('does not press the next action or close the next window on a held A or B', () => {
  const play = vi.fn()
  const escape = vi.fn()
  const { rerender } = start(
    <>
      <button onClick={() => screen.getByText('Play').focus()}>Cover</button>
      <button onClick={play}>Play</button>
    </>,
  )
  screen.getByText('Cover').focus()
  pad.press(A, 1100)
  expect(focused()).toBe('Play')
  expect(play).not.toHaveBeenCalled()
  rerender(
    <section aria-modal="true" onKeyDown={(e) => e.key === 'Escape' && escape()}>
      <button>Close</button>
    </section>,
  )
  pad.press(B, 1100)
  expect(escape).toHaveBeenCalledTimes(1)
})

it('plays one movement sound per navigation or typing shortcut', () => {
  const played = vi.spyOn(feedback, 'cue')
  start(
    <Bound on={{ rt: () => screen.getByText('Play').focus(), rb: vi.fn() }}>
      <button>Play</button>
      <div data-pad-keyboard>
        <button>Next field</button>
      </div>
    </Bound>,
  )
  delete document.documentElement.dataset.input
  pad.press(RB)
  pad.press(RT)
  screen.getByText('Next field').focus()
  pad.press(RT)
  expect(focused()).toBe('Play')
  expect(played.mock.calls.map(([kind]) => kind)).toEqual(['move', 'move', 'move'])
})

it('repeats a held button only for who asks for it', () => {
  const x = vi.fn()
  const rt = vi.fn()
  start(
    <>
      <Bound on={{ x }} />
      <Bound on={{ rt }} hold />
    </>,
  )
  pad.press(X, 1000)
  pad.press(RT, 1000)
  expect(x).toHaveBeenCalledTimes(1)
  expect(rt.mock.calls.length).toBeGreaterThan(3)
})

it('gives the buttons to the open window alone', () => {
  const page = vi.fn()
  const panel = vi.fn()
  const { rerender } = start(<Bound on={{ x: page, y: page }} />)
  rerender(
    <>
      <Bound on={{ x: page, y: page }} />
      <section aria-modal="true">
        <Bound on={{ x: panel }} />
      </section>
    </>,
  )
  pad.press(X)
  pad.press(3)
  expect(panel).toHaveBeenCalledTimes(1)
  expect(page).not.toHaveBeenCalled()
})

it('does not press on in the page with a button that closed the window', () => {
  const under = vi.fn()
  const { rerender } = start(<Bound on={{ x: under }} hold />)
  const show = (open: boolean) =>
    rerender(
      <>
        <Bound on={{ x: under }} hold />
        {open && (
          <section aria-modal="true">
            <Bound on={{ x: () => show(false) }} hold />
          </section>
        )}
      </>,
    )
  show(true)
  pad.press(X, 1500)
  expect(under).not.toHaveBeenCalled()
  pad.press(X)
  expect(under).toHaveBeenCalledTimes(1)
})

it('closes a window with B as Escape does, and does nothing where none is open', () => {
  const escape = vi.fn()
  const played = vi.spyOn(feedback, 'cue')
  const back = vi.spyOn(window.history, 'back').mockImplementation(() => {})
  window.history.replaceState({ idx: 2 }, '', '/game/1')
  const { rerender } = start(
    <section aria-modal="true" onKeyDown={(e) => e.key === 'Escape' && escape()}>
      <button>Close</button>
    </section>,
  )
  pad.press(B)
  expect(escape).toHaveBeenCalledTimes(1)
  expect(back).not.toHaveBeenCalled()
  played.mockClear()
  rerender(
    <>
      <button>Play</button>
      <PadCommands />
    </>,
  )
  pad.press(B)
  expect(back).not.toHaveBeenCalled()
  expect(played).not.toHaveBeenCalled()
  expect(screen.queryByText('Back')).toBeNull()
})

it('passes over the controls a button of the pad works', () => {
  start(
    <>
      <div data-pad-skip>
        <button>Next game</button>
      </div>
      <button>Play</button>
    </>,
  )
  pad.press(DOWN)
  expect(focused()).toBe('Play')
})

it('comes back to a part of the page where it was left', () => {
  start(
    <>
      <button data-at="0,0,300,20">Search</button>
      <div data-pad-zone data-at="0,40,300,50">
        {['One', 'Two', 'Three'].map((name, i) => (
          <button key={name} data-at={`${i * 100},40,90,50`}>
            {name}
          </button>
        ))}
      </div>
    </>,
  )
  screen.getByText('One').focus()
  pad.press(RIGHT)
  pad.press(RIGHT)
  expect(focused()).toBe('Three')
  // The end of the row is its end.
  pad.press(RIGHT)
  expect(focused()).toBe('Three')
  pad.press(UP)
  expect(focused()).toBe('Search')
  pad.press(DOWN)
  expect(focused()).toBe('Three')
})

it('lands on the page it opens, and on the link it was left by when it comes back', () => {
  const library = (
    <main data-page="/library">
      <a href="/game/1" data-pad-landing="">
        First
      </a>
      <a href="/game/2">Second</a>
    </main>
  )
  const { rerender } = start(library)
  screen.getByText('Second').focus()
  act(() => void vi.advanceTimersByTime(20))
  window.history.pushState(null, '', '/game/2')
  rerender(
    <main data-page="/game/2" key="game">
      <button>Pin</button>
      <button data-pad-landing="">Play</button>
    </main>,
  )
  act(() => void vi.advanceTimersByTime(20))
  expect(focused()).toBe('Play')
  window.history.pushState(null, '', '/library')
  rerender(library)
  act(() => void vi.advanceTimersByTime(20))
  expect(focused()).toBe('Second')
})

it('lands again when the page takes the focused control away, but leaves a closed window its own return', () => {
  const page = (extra: ReactNode) => (
    <main data-page="/library">
      <button data-pad-landing="">Play</button>
      <button>Filters</button>
      {extra}
    </main>
  )
  const { rerender } = start(page(<button>Gone</button>))
  act(() => void vi.advanceTimersByTime(20))
  screen.getByText('Gone').focus()
  act(() => void vi.advanceTimersByTime(20))
  rerender(page(null))
  act(() => void vi.advanceTimersByTime(20))
  expect(focused()).toBe('Play')

  const shell = screen.getByRole('main')
  rerender(page(<button>Gone</button>))
  screen.getByText('Gone').focus()
  act(() => void vi.advanceTimersByTime(20))
  // A window on its way out: what was focused is gone, and the page under it is not yet given back.
  shell.setAttribute('inert', '')
  rerender(page(null))
  act(() => void vi.advanceTimersByTime(20))
  shell.removeAttribute('inert')
  screen.getByText('Filters').focus()
  act(() => void vi.advanceTimersByTime(40))
  expect(focused()).toBe('Filters')
})

it('leaves the pad to the game while it streams', () => {
  const x = vi.fn()
  start(<Bound on={{ x }} />)
  const resume = suspendPadNavigation()
  pad.press(X)
  expect(x).not.toHaveBeenCalled()
  resume()
  pad.press(X)
  expect(x).toHaveBeenCalledTimes(1)
})

it('restores a keyed control and its scroll position after a section change', () => {
  const page = (
    <main data-page="/library" data-pad-scroll>
      <button data-pad-landing>First</button>
      <button data-pad-key="two">Two</button>
    </main>
  )
  const { rerender } = start(page)
  screen.getByText('Two').focus()
  const main = screen.getByRole('main')
  main.scrollTop = 350
  main.dispatchEvent(new Event('scroll'))
  window.history.pushState(null, '', '/account')
  rerender(
    <main data-page="/account" key="account">
      <button data-pad-landing>Steam</button>
    </main>,
  )
  act(() => void vi.advanceTimersByTime(20))
  expect(focused()).toBe('Steam')
  window.history.pushState(null, '', '/library')
  rerender(page)
  act(() => void vi.advanceTimersByTime(20))
  expect(focused()).toBe('Two')
  expect(screen.getByRole('main').scrollTop).toBe(350)
})

it('only advertises the commands that can answer in the focused part or open panel', () => {
  const pin = vi.fn()
  function Covers() {
    const box = useRef<HTMLDivElement>(null)
    usePad(box, { r3: pin }, { focused: true, hints: { r3: 'Pin' } })
    return (
      <div ref={box}>
        <button data-pad-action="Open game">One</button>
      </div>
    )
  }
  function Panel() {
    const box = useRef<HTMLDivElement>(null)
    usePad(box, { x: vi.fn() }, { hints: { x: 'Clear' } })
    return (
      <div ref={box} aria-modal="true">
        <button>Filter</button>
      </div>
    )
  }
  const page = (
    <>
      <Covers />
      <button>Search</button>
      <PadCommands />
    </>
  )
  const { rerender } = start(page)
  const bar = () => document.querySelector('.pad-commands')?.textContent
  const settle = () => act(() => void vi.advanceTimersByTime(40))
  screen.getByText('Search').focus()
  settle()
  expect(bar()).not.toContain('Pin')
  pad.press(11)
  expect(pin).not.toHaveBeenCalled()
  screen.getByText('One').focus()
  settle()
  expect(bar()).toContain('Open game')
  expect(bar()).toContain('R3Pin')
  pad.press(11)
  expect(pin).toHaveBeenCalledOnce()
  rerender(
    <>
      {page}
      <Panel />
    </>,
  )
  screen.getByText('Filter').focus()
  settle()
  expect(bar()).toContain('XClear')
  expect(bar()).toContain('BClose')
  expect(bar()).not.toContain('Pin')
  const resume = suspendPadNavigation()
  document.dispatchEvent(new Event('pad:commands'))
  settle()
  expect(bar()).toBeUndefined()
  resume()
})

it('leaves a confirmation only through its own buttons or Back', () => {
  start(
    <section aria-modal="true">
      <button data-at="0,0,50,20">Stats</button>
      <div data-pad-scope>
        <button data-at="0,40,50,20">Keep</button>
        <button data-at="60,40,50,20">End</button>
      </div>
    </section>,
  )
  screen.getByText('Keep').focus()
  pad.press(UP)
  expect(focused()).toBe('Keep')
  pad.press(RIGHT)
  expect(focused()).toBe('End')
})

it('keeps focus and scrolling inside the selected information column', () => {
  start(
    <main data-page="/details">
      <section data-pad-column data-pad-scroll data-pad-zone data-at="0,0,100,100" style={{ overflowY: 'auto' }}>
        <button data-at="0,0,80,10">First</button>
        <button data-at="0,20,80,10">Second</button>
      </section>
      <section data-pad-column data-pad-scroll data-pad-zone data-at="120,0,100,100">
        <button data-at="120,0,80,10">About</button>
      </section>
    </main>,
  )
  const faq = screen.getByText('First').parentElement!
  Object.defineProperty(faq, 'scrollHeight', { value: 500 })
  faq.scrollBy = vi.fn()
  screen.getByText('First').focus()
  pad.press(DOWN)
  expect(focused()).toBe('Second')
  pad.press(RIGHT)
  pad.press(DOWN)
  expect(focused()).toBe('About')
  expect(faq.scrollBy).not.toHaveBeenCalled()
  pad.press(14)
  expect(focused()).toBe('Second')
  pad.press(DOWN)
  expect(faq.scrollBy).toHaveBeenCalled()
})
