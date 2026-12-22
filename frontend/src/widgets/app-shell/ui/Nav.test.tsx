import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { useCurrentPlay } from '@/entities/game'
import { demoApi } from '@/shared/api/demo'
import type { Catalog, Game, User } from '@/shared/api/types'
import { useGamepad } from '@/shared/pad/useGamepad'
import { Nav } from './Nav'

vi.mock('@/entities/game', () => ({ useCurrentPlay: vi.fn(() => null) }))
vi.mock('@/shared/pad/useGamepad', () => ({ useGamepad: vi.fn(() => null) }))

const player: User = {
  email: 'alice@example.com',
  username: 'alice',
  avatarUrl: '',
  role: 'USER',
  emailVerified: true,
}

const sampleGame = (id: string, name: string): Game => ({
  id,
  name,
  url: '',
  posterUrl: '',
  platform: 'PC',
  rating: 90,
  summary: '',
  trailers: [],
  screenshots: [],
  genres: [],
  releaseDate: 2024,
  ageRating: '',
  publisher: '',
  developer: '',
})

function setViewport(dock: boolean) {
  window.matchMedia = ((query: string) => ({
    matches: dock && query.includes('max-width: 639px'),
    media: query,
    addEventListener() {},
    removeEventListener() {},
  })) as unknown as typeof window.matchMedia
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.mocked(useCurrentPlay).mockReturnValue(null)
  vi.mocked(useGamepad).mockReturnValue(null)
  sessionStorage.clear()
})

function open(path: string, user: User | null, dock = false, games: Game[] = []) {
  setViewport(dock)
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  client.setQueryData(['me'], user)
  if (games.length > 0) {
    client.setQueryData<Catalog>(['catalog'], { games, mode: 'MODE_CIRCLE' })
  }
  const router = createMemoryRouter(
    [
      { path: '/', element: <Nav /> },
      { path: '/library', element: <Nav /> },
      { path: '/details', element: <Nav /> },
      { path: '/demo', element: <Nav /> },
      { path: '/account', element: <Nav /> },
    ],
    { initialEntries: [path] },
  )
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
}

it('shows Home, Library, Details and Account on desktop and stays quiet without a gamepad', () => {
  open('/library', player)
  expect(screen.getByRole('link', { name: 'Home' }).getAttribute('href')).toBe('/')
  expect(screen.getByRole('link', { name: 'Library' }).getAttribute('aria-current')).toBe('page')
  expect(screen.getByRole('link', { name: 'Details' })).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Account (alice)' })).toBeTruthy()
  expect(screen.queryByText(/No gamepad/i)).toBeNull()
})

it('shows connected gamepad name and live Resume pill when a session is active', () => {
  vi.mocked(useGamepad).mockReturnValue({ id: '8BitDo Ultimate Wireless (Vendor: 2dc8)' } as Gamepad)
  vi.mocked(useCurrentPlay).mockReturnValue({
    gameId: '42',
    connected: false,
    loginSessionId: 's1',
    label: 'Paused here',
  })
  open('/library', player, false, [sampleGame('42', 'Valheim')])

  expect(screen.getByText('8BitDo Ultimate')).toBeTruthy()
  const resume = screen.getByRole('link', { name: 'Resume Valheim' })
  expect(resume.getAttribute('href')).toBe('/session/42')
})

it('shows Demo and Log in for guests away from the home page', async () => {
  vi.spyOn(demoApi, 'list').mockResolvedValueOnce({ games: [sampleGame('1', 'Demo')], sessionSeconds: 300 })
  open('/details', null)
  expect(await screen.findByRole('link', { name: 'Demo' })).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Log in' })).toBeTruthy()
  expect(screen.queryByRole('link', { name: 'Home' })).toBeNull()
})

it('renders the bottom dock with equal tabs and floating Resume on portrait phones', async () => {
  vi.mocked(useCurrentPlay).mockReturnValue({
    gameId: '7',
    connected: true,
    loginSessionId: 's1',
    label: 'Playing here',
  })
  open('/library', player, true, [sampleGame('7', 'Hades')])

  const nav = screen.getByRole('navigation', { name: 'Main' })
  expect(nav.className).toContain('site-dock')
  expect(nav.hasAttribute('data-pad-skip')).toBe(true)
  expect(nav.hasAttribute('data-pad-keep-focus')).toBe(true)
  expect(screen.getByRole('link', { name: 'Home' })).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Library' }).getAttribute('aria-current')).toBe('page')
  expect(screen.getByRole('link', { name: 'Details' })).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Account' })).toBeTruthy()
  await waitFor(() => expect(screen.getByRole('link', { name: 'Resume Hades' })).toBeTruthy())
})
