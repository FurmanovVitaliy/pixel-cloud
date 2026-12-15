import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { cleanup } from '@testing-library/react'
import { Select } from './Select'

afterEach(cleanup)

const options = [
  { value: 'name', label: 'Name' },
  { value: 'rating', label: 'Rating' },
  { value: 'release', label: 'Newest' },
] as const

it('opens a listbox and picks an option with the keyboard', () => {
  const onChange = vi.fn()
  render(<Select label="Sort by" value="name" options={[...options]} onChange={onChange} />)

  const button = screen.getByRole('button', { name: 'Sort by: Name' })
  act(() => fireEvent.click(button))
  const list = screen.getByRole('listbox', { name: 'Sort by' })
  expect(screen.getByRole('option', { name: 'Name' }).getAttribute('aria-selected')).toBe('true')

  act(() => fireEvent.keyDown(list, { key: 'ArrowDown' }))
  act(() => fireEvent.keyDown(list, { key: 'Enter' }))
  expect(onChange).toHaveBeenCalledWith('rating')
  expect(screen.queryByRole('listbox')).toBeNull()
})

it('closes on Escape without changing the value', () => {
  const onChange = vi.fn()
  render(<Select label="Sort by" value="name" options={[...options]} onChange={onChange} />)
  act(() => fireEvent.click(screen.getByRole('button')))
  act(() => fireEvent.keyDown(screen.getByRole('listbox'), { key: 'Escape' }))
  expect(screen.queryByRole('listbox')).toBeNull()
  expect(onChange).not.toHaveBeenCalled()
})

it('keeps the size of its longest label, whichever option is picked', () => {
  render(<Select label="Sort by" value="name" options={[...options]} onChange={() => {}} />)
  // Every label lies in the button, one over another: the widest one sets its width.
  const button = screen.getByRole('button')
  for (const o of options) expect(button.textContent).toContain(o.label)
})

it('plays the list out before it goes, as a picture the keyboard cannot reach', () => {
  vi.useFakeTimers()
  render(<Select label="Sort by" value="name" options={[...options]} onChange={() => {}} />)
  act(() => fireEvent.click(screen.getByRole('button')))
  act(() => fireEvent.keyDown(screen.getByRole('listbox'), { key: 'Escape' }))
  const leaving = document.querySelector('ul')
  expect(leaving?.getAttribute('aria-hidden')).toBe('true')
  act(() => vi.advanceTimersByTime(200))
  expect(document.querySelector('ul')).toBeNull()
  vi.useRealTimers()
})
