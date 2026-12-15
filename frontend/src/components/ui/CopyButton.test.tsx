import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { CopyButton } from './CopyButton'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

it('copies the text, says so, and goes back to idle', async () => {
  vi.useFakeTimers()
  const writeText = vi.fn().mockResolvedValue(undefined)
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
  render(<CopyButton text="sudo ./install" label="Copy the command" />)
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Copy the command' })))
  expect(writeText).toHaveBeenCalledWith('sudo ./install')
  expect(screen.getByText('Copied')).toBeTruthy()
  act(() => vi.advanceTimersByTime(2000))
  expect(screen.queryByText('Copied')).toBeNull()
})

it('says when the clipboard is refused', async () => {
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText: vi.fn().mockRejectedValue(new Error('denied')) },
  })
  render(<CopyButton text="x" />)
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Copy' })))
  expect(screen.getByText(/Could not copy/)).toBeTruthy()
})
