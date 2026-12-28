import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { Game, User } from '@/shared/api/types'
import { demoApi } from '@/shared/api/demo'
import { Nav } from '@/widgets/app-shell/ui/Nav'
import { DemoPage } from './DemoPage'

beforeEach(() => {
  // The layout of a desk: jsdom knows no media.
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: false, media: query }))
  vi.stubGlobal('innerWidth', 1440)
  vi.stubGlobal('innerHeight', 900)
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const freedoom: Game = {
  id: '11111111-1111-1111-1111-111111111111',
  name: 'Freedoom + Chocolate Doom',
  url: 'https://www.chocolate-doom.org/Chocolate_Doom.html',
  posterUrl: 'https://images.igdb.com/igdb/image/upload/t_cover_big/co3922.jpg',
  platform: 'linux',
  rating: 84,
  summary: 'Open-source FPS showcase.',
  trailers: [],
  screenshots: ['https://images.igdb.com/igdb/image/upload/t_screenshot_huge/hbhatubqxmtogu4ztvz4.jpg'],
  genres: ['Shooter'],
  releaseDate: 2024,
  ageRating: '16+',
  publisher: 'Freedoom Project',
  developer: 'Freedoom & Chocolate Doom',
}

function renderWithState(user: User | null, initialEntry = '/demo', games: Game[] | null = [freedoom]) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  qc.setQueryData(['me'], user)
  if (games) qc.setQueryData(['demo-catalog'], { games, sessionSeconds: 300 })

  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <Nav />
        <Routes>
          <Route path="/demo" element={<DemoPage />} />
          <Route path="/library" element={<div>Player Library</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

it('shows DEMO in navigation and opens on the game itself for logged-out visitors', () => {
  renderWithState(null)

  expect(screen.getByRole('link', { name: 'Demo' })).toBeTruthy()
  expect(screen.queryByRole('link', { name: 'Library' })).toBeNull()
  expect(screen.getByRole('heading', { name: 'Freedoom + Chocolate Doom' })).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Play demo' }).getAttribute('href')).toBe('/demo/session/' + freedoom.id)
  expect(screen.getByText('5 minutes')).toBeTruthy()
  expect(screen.getByRole('link', { name: /^Chocolate Doom$/i }).getAttribute('href')).toBe(
    'https://www.chocolate-doom.org/Chocolate_Doom.html',
  )
})

it('hides DEMO and redirects /demo to /library for logged-in players', () => {
  renderWithState({
    email: 'player@example.com',
    username: 'player',
    avatarUrl: '',
    role: 'USER',
  })

  expect(screen.queryByRole('link', { name: 'Demo' })).toBeNull()
  expect(screen.getByRole('link', { name: 'Library' })).toBeTruthy()
  expect(screen.getByText('Player Library')).toBeTruthy()
})

it('hides DEMO where the showcase does not run or has no game', async () => {
  vi.spyOn(demoApi, 'list').mockRejectedValue(new Error('502'))
  renderWithState(null, '/elsewhere', null)
  await screen.findByRole('link', { name: 'About' })
  expect(screen.queryByRole('link', { name: 'Demo' })).toBeNull()
  cleanup()

  renderWithState(null, '/elsewhere', [])
  expect(screen.queryByRole('link', { name: 'Demo' })).toBeNull()
})

it('asks the showcase service under /demo/api', async () => {
  const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
    new Response(JSON.stringify({ games: [freedoom], sessionSeconds: 300 }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
  )

  expect(await demoApi.list()).toEqual({ games: [freedoom], sessionSeconds: 300 })
  expect(String(fetchMock.mock.calls[0]?.[0])).toContain('/demo/api/catalog')
})
