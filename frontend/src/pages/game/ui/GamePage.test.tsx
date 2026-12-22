import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { ApiError } from '@/shared/api/client'
import { GamePage } from './GamePage'
import css from '@/app/styles/layout.css?raw'

const get = vi.hoisted(() => vi.fn())

vi.mock('@/shared/api/games', () => ({
  gamesApi: { get, current: vi.fn(async () => null) },
  absoluteUrl: (url: string) => url,
  sized: (url: string) => url,
  steamStoreUrl: () => '',
}))

vi.mock('@/shared/api/auth', () => ({
  authApi: { me: vi.fn(async () => null) },
}))

afterEach(() => {
  cleanup()
  get.mockReset()
})

function open() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const router = createMemoryRouter([{ path: '/game/:id', element: <GamePage /> }], {
    initialEntries: ['/game/g1'],
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
}

it('says a game the hub does not know is gone from the library', async () => {
  get.mockRejectedValue(new ApiError(404, { message: 'not found' }))
  open()
  expect(await screen.findByText('This game is not in the library any more.')).toBeTruthy()
})

// A hub that is down does not mean the game was removed: the player is asked to try again.
it('offers another try when the hub fails', async () => {
  get.mockRejectedValue(new ApiError(500, { message: 'internal' }))
  open()
  expect(await screen.findByText('The game did not load. The hub may be down — try again.')).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  expect(screen.queryByText('This game is not in the library any more.')).toBeNull()
})

const game = {
  id: 'g1',
  name: 'Valheim',
  url: '',
  posterUrl: '',
  platform: 'Windows',
  rating: 87.1,
  summary: 'A survival game.',
  trailers: [],
  screenshots: [],
  genres: ['Action', 'Adventure', 'Indie'],
  releaseDate: 2026,
  ageRating: '12+',
  publisher: '',
  developer: '',
}

// The facts under the name wrap on a narrow screen. Their dots are drawn by each fact in the gap
// before it, inside a row that starts a dot's width left of a clipping box: a wrapped line never
// starts with a dot, and no dot is a fact of its own. A phone keeps two genres.
it('lays the facts under the name out so a wrapped line starts with a fact', async () => {
  get.mockResolvedValue({ game, mode: 'MODE_CIRCLE' })
  // The screenshots' carousel asks whether motion is reduced.
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
    }),
  })
  open()
  const row = (await screen.findByText('Indie')).closest('[data-meta]') as HTMLElement
  expect(row.parentElement!.className).toContain('overflow-hidden')
  expect(row.className).toContain('-ml-4')
  const facts = [...row.children] as HTMLElement[]
  expect(facts.map((f) => f.textContent)).toEqual(['8.7 out of 10', 'Action', 'Adventure', 'Indie', '12+', '2026'])
  expect(row.textContent).not.toContain('·')
  for (const f of facts) expect(f.className).toContain("before:content-['·']")
  expect(facts.filter((f) => f.className.includes('max-sm:hidden')).map((f) => f.textContent)).toEqual(['Indie'])
})

// The page's words stood 32px right of the logo (an inner padding over the page's own); on a
// tablet or a laptop on its side the screenshot took 5 parts of 11 and was about 420px wide; on a
// phone on its side the screenshot ended under the screen. The words now start on the page's
// edge, the screenshot takes 7 parts of 12, and a phone on its side lays the two side by side.
it('lays the words on the page edge beside a larger screenshot, a phone on its side too', async () => {
  get.mockResolvedValue({ game, mode: 'MODE_CIRCLE' })
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
    }),
  })
  open()
  const title = await screen.findByRole('heading', { name: 'Valheim' })
  const grid = title.parentElement!.parentElement!
  const cls = grid.className.split(' ')
  expect(cls).toContain('beside:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]')
  for (const el of [grid, screen.getByRole('link', { name: /Leave/ }).parentElement!])
    expect(el.className.split(' ').filter((c) => /^(sm:)?px-/.test(c))).toEqual([])
  expect(css).toMatch(
    /@custom-variant beside {[^}]*min-width: 1024px[^}]*}[^}]*max-height: 500px\) and \(min-aspect-ratio: 1\/1\)/,
  )
})
