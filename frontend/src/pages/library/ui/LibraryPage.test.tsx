import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { createMemoryRouter, RouterProvider } from 'react-router'
import type { Catalog, Game } from '@/shared/api/types'
import { gamesApi } from '@/shared/api/games'
import { REFRESH_MS } from '@/entities/game/model/currentPlay'
import { LibraryPage } from './LibraryPage'

const list = vi.hoisted(() => vi.fn())

vi.mock('@/shared/api/games', () => ({
  gamesApi: { list, current: vi.fn(), refreshSteam: vi.fn() },
  absoluteUrl: (url: string) => url,
  sized: (url: string) => url,
}))

vi.mock('@/shared/api/auth', () => ({
  authApi: {
    me: vi.fn(async () => null),
    sessions: vi.fn(async () => []),
  },
}))

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  list.mockReset()
})

const game = (name: string): Game => ({
  id: name,
  name,
  url: '',
  posterUrl: '',
  platform: '',
  rating: 80,
  summary: '',
  trailers: [],
  screenshots: [],
  genres: [],
  releaseDate: 2020,
  ageRating: '',
  publisher: '',
  developer: '',
})

const catalog = (name: string): Catalog => ({ games: [game(name)], mode: 'MODE_CIRCLE' })

// While the library is open, a newer hub catalog replaces the list without a reload.
it('replaces the list when a newer catalog arrives', async () => {
  vi.useFakeTimers()
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
    }),
  })
  list.mockResolvedValueOnce(catalog('Hollow Knight')).mockResolvedValue(catalog('Silksong'))
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const router = createMemoryRouter([{ path: '/library', element: <LibraryPage /> }], {
    initialEntries: ['/library'],
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )

  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })
  expect(screen.getByRole('heading', { name: 'Hollow Knight' })).toBeTruthy()
  const before = list.mock.calls.length

  await act(async () => {
    await vi.advanceTimersByTimeAsync(REFRESH_MS)
  })
  expect(list.mock.calls.length, `fetches before the interval: ${before}`).toBe(before + 1)
  // The new catalog reaches the page through react-query's notify timer and React's render.
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1000)
  })
  expect(screen.getByRole('heading', { name: 'Silksong' })).toBeTruthy()
  expect(screen.queryByRole('heading', { name: 'Hollow Knight' })).toBeNull()
  expect(gamesApi.list).toHaveBeenCalledTimes(2)
})

// The way back from a game opens /library bare; the tab the player picked must still be open.
it('opens on the games tab the player picked last time', async () => {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({ matches: false, media: query, addEventListener() {}, removeEventListener() {} }),
  })
  list.mockResolvedValue({
    games: [game('Owned'), game('Other')],
    mode: 'MODE_STEAM',
    steam: { linked: true, visible: true, unavailable: false, ownedGameIds: ['Owned'] },
  } satisfies Catalog)
  const open = async () => {
    const router = createMemoryRouter([{ path: '/library', element: <LibraryPage /> }], {
      initialEntries: ['/library'],
    })
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    )
    await screen.findByRole('heading', { name: 'Owned' })
  }

  localStorage.clear()
  await open()
  // The player's own games first, until they pick otherwise.
  expect(screen.queryByRole('heading', { name: 'Other' })).toBeNull()
  act(() => screen.getByRole('button', { name: /All games/ }).click())
  expect(screen.getByRole('heading', { name: 'Other' })).toBeTruthy()
  cleanup()

  await open()
  expect(screen.getByRole('heading', { name: 'Other' })).toBeTruthy()
  localStorage.clear()
})

async function openWith(c: Catalog) {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({ matches: false, media: query, addEventListener() {}, removeEventListener() {} }),
  })
  list.mockResolvedValue(c)
  const router = createMemoryRouter([{ path: '/library', element: <LibraryPage /> }], {
    initialEntries: ['/library'],
  })
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
}

// Four covers across an iPad mini held upright were narrower than a phone's two (157 px against
// 162), and most names broke onto two lines: a tablet upright keeps three columns.
it('lays a tablet held upright out in three columns', async () => {
  await openWith(catalog('Hades'))
  const grid = (await screen.findByRole('heading', { name: 'Hades' })).closest('ul')!
  expect(grid.className.split(' ')).toContain('tablet-portrait:grid-cols-3')
  expect(grid.className.split(' ')).toContain('md:grid-cols-4')
})

// An empty library shows its empty state alone: "My games (0) / All games (0)" above it split
// nothing.
it('offers no My/All switch over an empty library', async () => {
  await openWith({
    games: [],
    mode: 'MODE_STEAM',
    steam: { linked: true, visible: true, unavailable: false, ownedGameIds: [] },
  })
  expect(await screen.findByText('No games yet')).toBeTruthy()
  expect(screen.queryByRole('button', { name: /All games/ })).toBeNull()
})

// The catalog's skeleton had no row for the My/All switch and the Steam line: when they came, the
// covers jumped down (108px on an iPhone, 68px on a laptop). The library remembers whether it had
// the switch and keeps its row while the next catalog loads.
it('keeps the switch row in the skeleton when the last visit had it', async () => {
  localStorage.setItem('pixelcloud.library.switch', '1')
  let answer: (c: Catalog) => void = () => {}
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: (query: string) => ({ matches: false, media: query, addEventListener() {}, removeEventListener() {} }),
  })
  list.mockReturnValue(new Promise<Catalog>((res) => (answer = res)))
  const router = createMemoryRouter([{ path: '/library', element: <LibraryPage /> }], { initialEntries: ['/library'] })
  const { container } = render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  expect(container.querySelector('[data-switch-placeholder]')).not.toBeNull()
  await act(async () => answer({ games: [game('Hades')], mode: 'MODE_CIRCLE' }))
  await screen.findByRole('heading', { name: 'Hades' })
  expect(container.querySelector('[data-switch-placeholder]')).toBeNull()
  // A library without the switch tells the next visit not to keep its row.
  expect(localStorage.getItem('pixelcloud.library.switch')).toBe('0')
  localStorage.clear()
})

// A linked Steam library is a quiet line at the row's right end. Its notices (a hidden profile,
// Steam silent) are linked too, and took the same right-hand place at the width of their words:
// a notice takes the whole row, as the one asking to link Steam does.
it('lays a Steam notice across the whole row', async () => {
  for (const steam of [
    { linked: true, visible: false, unavailable: false, ownedGameIds: [] },
    { linked: true, visible: true, unavailable: true, ownedGameIds: [] },
  ]) {
    await openWith({ games: [game('Hades')], mode: 'MODE_STEAM', steam })
    const text = await screen.findByText(/Steam profile hides|Steam did not tell us/)
    const holder = text.closest('div.rounded-\\[10px\\]')!.parentElement!
    expect(holder.className.split(' ')).toContain('w-full')
    expect(holder.className.split(' ')).not.toContain('ml-auto')
    cleanup()
  }
})
