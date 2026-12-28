import { expect, it } from 'vitest'
import { inputAfter } from './inputMode'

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

it('ignores a small mouse tremor during controller use', () => {
  const tremor = sent(MouseEvent.prototype, { type: 'mousemove', movementX: 1, movementY: -1 })
  expect(inputAfter('gamepad', tremor)).toBe('gamepad')
})
