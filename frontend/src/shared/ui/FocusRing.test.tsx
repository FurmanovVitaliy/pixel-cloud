import { act, cleanup, render } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { FocusRing } from './FocusRing'

afterEach(() => {
  cleanup()
  document.body.replaceChildren()
  delete document.documentElement.dataset.input
  vi.restoreAllMocks()
})

// jsdom does not lay out, and it does not match :focus-visible. The ring reads both.
function frame() {
  let tick: FrameRequestCallback | undefined
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
    tick = cb
    return 1
  })
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {})
  return (now = 0) => act(() => tick?.(now))
}

// The line around the control, or null while no ring is drawn.
function ring(): HTMLElement | null {
  const layer = document.querySelector<HTMLElement>('[data-focus-ring]')
  return layer && !layer.hidden ? (layer.firstElementChild as HTMLElement) : null
}

// The keyboard is walking the page unless a test says otherwise: only then does a focused control
// matching :focus-visible get the ring.
function focus(el: HTMLElement, box: { w: number; h: number }, input: string | null = 'keyboard') {
  if (input) document.documentElement.dataset.input = input
  el.getBoundingClientRect = () => new DOMRect(0, 0, box.w, box.h)
  const matches = HTMLElement.prototype.matches
  vi.spyOn(HTMLElement.prototype, 'matches').mockImplementation(function (this: HTMLElement, sel) {
    if (sel === ':focus-visible') return document.activeElement === this
    return matches.call(this, sel)
  })
  act(() => el.focus())
}

it('does not ring the unseen field that holds the game keys', () => {
  const flush = frame()
  render(<FocusRing />)
  const sink = document.createElement('input')
  sink.setAttribute('aria-hidden', 'true')
  sink.style.cssText = 'position:fixed;left:0;top:0;width:1px;height:1px;opacity:0'
  document.body.append(sink)
  focus(sink, { w: 88, h: 36 })
  flush()
  expect(ring()).toBeNull()
})

it('does not grow a ring around a dot even without aria-hidden', () => {
  const flush = frame()
  render(<FocusRing />)
  const sink = document.createElement('input')
  document.body.append(sink)
  focus(sink, { w: 1, h: 1 })
  flush()
  expect(ring()).toBeNull()
})

it('draws no ring for a focus without the keyboard or the gamepad, as a tap on a phone gives', () => {
  const flush = frame()
  render(<FocusRing />)
  const field = document.createElement('input')
  document.body.append(field)
  // Safari on iPhone matches :focus-visible on a tapped field.
  focus(field, { w: 200, h: 48 }, null)
  flush()
  expect(ring()).toBeNull()
})

it('does not ring a control inside a data-pad-skip region under gamepad input', () => {
  const flush = frame()
  render(<FocusRing />)
  const nav = document.createElement('nav')
  nav.setAttribute('data-pad-skip', '')
  const link = document.createElement('a')
  link.href = '/library'
  link.textContent = 'Library'
  nav.append(link)
  document.body.append(nav)
  focus(link, { w: 90, h: 64 }, 'gamepad')
  flush()
  expect(ring()).toBeNull()
})

it('rings a control that has the focus', () => {
  const flush = frame()
  render(<FocusRing />)
  const button = document.createElement('button')
  button.textContent = 'Leave'
  document.body.append(button)
  focus(button, { w: 88, h: 36 })
  flush()
  expect(ring()).not.toBeNull()
})

it('rests on a still page instead of measuring every frame', () => {
  const flush = frame()
  render(<FocusRing />)
  const button = document.createElement('button')
  document.body.append(button)
  focus(button, { w: 88, h: 48 })
  flush()
  const asked = vi.mocked(window.requestAnimationFrame).mock.calls.length
  // A frame long after the last thing that could move the control.
  flush(performance.now() + 10_000)
  expect(vi.mocked(window.requestAnimationFrame).mock.calls.length).toBe(asked)

  // A scroll wakes it again.
  act(() => document.dispatchEvent(new Event('scroll')))
  expect(vi.mocked(window.requestAnimationFrame).mock.calls.length).toBe(asked + 1)
})

it('has the size and the corners of the control, at the distance its frame gives', () => {
  const flush = frame()
  render(<FocusRing />)
  const button = document.createElement('button')
  button.style.cssText = 'outline: none; background: red; border-radius: 9px; --ring-gap: 2px'
  document.body.append(button)
  focus(button, { w: 90, h: 36 })
  flush()
  // 2px of air and the line itself, 2px, on every side.
  expect(ring()?.style.width).toBe('98px')
  expect(ring()?.style.height).toBe('44px')
  expect(ring()?.style.borderTopLeftRadius).toBe('calc(13px)')

  const segment = document.createElement('button')
  segment.style.cssText = 'outline: none; background: red; border-radius: 9px; --ring-gap: -2px'
  document.body.append(segment)
  focus(segment, { w: 110, h: 30 })
  flush(performance.now() + 1000)
  flush(performance.now() + 2000)
  expect(ring()?.style.width).toBe('110px')
  expect(ring()?.style.height).toBe('30px')
})

it('goes around the part that is seen as the control', () => {
  const flush = frame()
  render(<FocusRing />)
  const link = document.createElement('a')
  link.href = '/game/1'
  link.innerHTML =
    '<span data-ring-edge style="outline: none; background: red; border-radius: 10%"></span><b>A game</b>'
  document.body.append(link)
  link.querySelector('span')!.getBoundingClientRect = () => new DOMRect(0, 0, 200, 280)
  focus(link, { w: 200, h: 340 })
  flush()
  // The cover alone, without the name under it: jsdom knows no tokens, so there is only the line.
  expect(ring()?.style.height).toBe('284px')
})

it('rings the whole device row for a gamepad and keeps its action button small', () => {
  const flush = frame()
  render(<FocusRing />)
  const row = document.createElement('div')
  row.dataset.ringRow = ''
  row.style.borderRadius = '8px'
  row.style.setProperty('--ring-gap', '-2px')
  row.getBoundingClientRect = () => new DOMRect(0, 0, 360, 68)
  const button = document.createElement('button')
  row.append(button)
  document.body.append(row)
  focus(button, { w: 50, h: 36 }, 'gamepad')
  flush()
  expect(ring()?.style.width).toBe('360px')
  expect(ring()?.style.height).toBe('68px')
})
