import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it } from 'vitest'
import { InstallHint } from './InstallHint'

afterEach(cleanup)

beforeEach(() => {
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
