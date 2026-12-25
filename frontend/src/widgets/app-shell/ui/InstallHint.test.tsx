import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it } from 'vitest'
import { InstallHint } from './InstallHint'

afterEach(cleanup)

beforeEach(() => {
  sessionStorage.clear()
  // A touch screen in a browser tab: the hint shows.
  window.matchMedia = ((query: string) => ({
    matches: query === '(pointer: coarse)',
    media: query,
  })) as unknown as typeof window.matchMedia
})

it('stands over the bar, outside the page layer that isolates its stacking', () => {
  const { container } = render(
    <div className="isolate">
      <InstallHint />
    </div>,
  )

  const dialog = screen.getByRole('dialog', { name: 'Add PixelCloud to your home screen' })
  expect(container.contains(dialog)).toBe(false)
  expect(dialog.parentElement?.parentElement).toBe(document.body)
})

it('stays hidden for the rest of the visit once dismissed, even across route remounts', () => {
  const first = render(<InstallHint />)
  fireEvent.click(screen.getByRole('button', { name: 'Not now' }))
  expect(screen.queryByRole('dialog')).toBeNull()
  first.unmount()

  // Returning from Home or Play remounts Layout: the hint must not reappear in the same visit.
  render(<InstallHint />)
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('keeps the focus in the window and gives the page back when it closes', () => {
  render(
    <div data-testid="shell">
      <div className="app-canvas">
        <InstallHint />
      </div>
    </div>,
  )
  const later = screen.getByRole('button', { name: 'Not now' })
  expect(document.activeElement).toBe(later)
  expect(screen.getByTestId('shell').inert).toBe(true)
  fireEvent.click(later)
  expect(screen.getByTestId('shell').inert).toBe(false)
})
