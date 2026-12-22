import { expect, it } from 'vitest'
import { inputOf } from './useTouchGamepad'

const pointer = (type: string, pointerType: string) => Object.assign(new Event(type), { pointerType })

it('tells touch from keys and a mouse by the last input', () => {
  expect(inputOf(pointer('pointerdown', 'touch'))).toBe('touch')
  expect(inputOf(pointer('pointerdown', 'pen'))).toBe('touch')
  expect(inputOf(pointer('pointerdown', 'mouse'))).toBe('keys')
  expect(inputOf(pointer('pointermove', 'mouse'))).toBe('keys')
  expect(inputOf(new KeyboardEvent('keydown', { key: 'w' }))).toBe('keys')
})

it('takes neither a finger moving nor keys typed into a field as a change', () => {
  expect(inputOf(pointer('pointermove', 'touch'))).toBeNull()
  const field = document.createElement('input')
  const typed = new KeyboardEvent('keydown', { key: 'a' })
  Object.defineProperty(typed, 'target', { value: field })
  expect(inputOf(typed)).toBeNull()
})
