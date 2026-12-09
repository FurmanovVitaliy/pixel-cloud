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
