import { cleanup, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it } from 'vitest'
import { AuthFrame } from './AuthFrame'

afterEach(cleanup)

// The login, the registration and the password's recovery centred each form by its own height,
// so the mark and the title stood at a different height on each screen and jumped on the way
// between them. Every form now starts at the same height, whatever its length.
it('starts every form at one height, whatever its length', () => {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({ matches: false, media: query, addEventListener() {}, removeEventListener() {} }),
  })
  const column = (title: string, rows: number) => {
    render(
      <MemoryRouter>
        <AuthFrame title={title}>
          {Array.from({ length: rows }, (_, i) => (
            <p key={i}>row {i}</p>
          ))}
        </AuthFrame>
      </MemoryRouter>,
    )
    const el = screen.getByRole('heading', { name: title }).closest('main')!.firstElementChild as HTMLElement
    const placed = { cls: el.className, style: el.getAttribute('style') }
    cleanup()
    return placed
  }
  const short = column('Log in', 2)
  const long = column('Create an account', 12)
  expect(short).toEqual(long)
  expect(short.style).toBeNull()
  expect(short.cls).toContain('pt-[max(0px,calc(14dvh-2rem))]')
  expect(short.cls).toContain('max-sm:pt-[max(0px,calc(6dvh-2rem))]')
})
