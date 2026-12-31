import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { ApiError } from '@/shared/api/client'
import { gamesApi } from '@/shared/api/games'
import { PadCommands } from '@/shared/pad/PadCommands'
import { pressPad } from '@/shared/test/pressPad'
import { GamePage } from './GamePage'

const get = vi.hoisted(() => vi.fn())

vi.mock('@/shared/api/games', () => ({
  gamesApi: {
    get,
    current: vi.fn(async () => null),
    stats: vi.fn(async () => null),
    achievements: vi.fn(async () => null),
  },
  absoluteUrl: (url: string) => url,
  sized: (url: string) => url,
  steamStoreUrl: (app: number) => '/store/' + app,
}))

vi.mock('@/shared/api/auth', () => ({
  authApi: { me: vi.fn(async () => ({ username: 'player' })) },
}))

beforeEach(() => {
  // The layout of a desk: jsdom knows no media and scrolls nothing.
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: false, media: query }))
  vi.stubGlobal('innerWidth', 1440)
  vi.stubGlobal('innerHeight', 900)
  Element.prototype.scrollTo = () => {}
})

afterEach(() => {
  vi.unstubAllGlobals()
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
  expect(await screen.findByText('This game is gone')).toBeTruthy()
})

// A hub that is down does not mean the game was removed: the player is asked to try again.
it('offers another try when the hub fails', async () => {
  get.mockRejectedValue(new ApiError(500, { message: 'internal' }))
  open()
  expect(await screen.findByText('The game did not load')).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  expect(screen.queryByText('This game is gone')).toBeNull()
})

const game = {
  id: 'g1',
  name: 'Valheim',
  url: '',
  posterUrl: '',
  platform: 'Windows',
  rating: 87.1,
  summary: 'A survival game.',
  trailers: ['https://www.youtube.com/watch?v=abcdef12345'],
  screenshots: ['/one.jpg', '/two.jpg', '/three.jpg'],
  genres: ['Action', 'Adventure', 'Indie'],
  releaseDate: 2026,
  ageRating: '12+',
  publisher: 'Coffee Stain',
  developer: 'Iron Gate',
}
const steam = { linked: true, visible: true, unavailable: false, ownedGameIds: [] }

it('puts the year and the store before the genres, which a narrow line cuts', async () => {
  get.mockResolvedValue({ game, mode: 'MODE_CIRCLE' })
  open()
  expect(await screen.findByText('2026 · 12+ · Windows · Action, Adventure, Indie')).toBeTruthy()
  expect(screen.getByRole('heading', { level: 1, name: 'Valheim' })).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Play now' }).getAttribute('href')).toBe('/session/g1')
})

it('shows the first picture behind the page while the carousel turns', async () => {
  get.mockResolvedValue({ game, mode: 'MODE_CIRCLE' })
  open()
  const second = await screen.findByRole('button', { name: 'Screenshot 2' })
  const behind = () => document.querySelector('.game-back-picture img:last-child')?.getAttribute('src')
  expect(behind()).toBe('/one.jpg')
  fireEvent.click(second)
  expect(second.getAttribute('aria-current')).toBe('true')
  expect(screen.getByRole('img', { name: 'Valheim, screenshot 2 of 2' }).getAttribute('src')).toBe('/three.jpg')
  expect(behind()).toBe('/one.jpg')
})

// A game the player does not own has nothing to tell about their progress, and Play would only fail.
it('leads to the store from a game that is not owned, and shows no progress', async () => {
  get.mockResolvedValue({ game: { ...game, steamAppId: 892970 }, mode: 'MODE_STEAM', steam })
  open()
  expect((await screen.findByRole('link', { name: 'Steam store' })).getAttribute('href')).toBe('/store/892970')
  expect(screen.getByText('This game is not in your Steam library.')).toBeTruthy()
  expect(screen.queryByRole('link', { name: 'Play now' })).toBeNull()
  expect(screen.queryByRole('region', { name: 'Your progress' })).toBeNull()
})

// The trailer plays where the screenshots are, with nothing laid over the page.
it('plays the trailer in the place of the carousel and gives the same shot back', async () => {
  get.mockResolvedValue({ game, mode: 'MODE_CIRCLE' })
  open()
  fireEvent.click(await screen.findByRole('button', { name: 'Screenshot 2' }))
  expect(document.querySelector('iframe')).toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Watch the trailer' }))
  const player = document.querySelector('.scene-shots iframe')
  expect(player?.getAttribute('src')).toContain('youtube-nocookie.com/embed/abcdef12345')
  expect(screen.queryByRole('region', { name: 'Valheim screenshots' })).toBeNull()
  expect(screen.queryByRole('dialog')).toBeNull()

  fireEvent.click(screen.getByRole('button', { name: 'Close the trailer' }))
  expect(document.querySelector('iframe')).toBeNull()
  expect(screen.getByRole('button', { name: 'Screenshot 2' }).getAttribute('aria-current')).toBe('true')
})

// A step back in history is drawn at once: the page vanished, where the Library link slides it away.
it('goes to the library on B as its link does, with the search the player left', async () => {
  get.mockResolvedValue({ game, mode: 'MODE_CIRCLE' })
  const router = createMemoryRouter(
    [
      { path: '/library', element: <p>All games</p> },
      { path: '/game/:id', element: <GamePage /> },
    ],
    { initialEntries: ['/library?q=val', { pathname: '/game/g1', state: { library: '?q=val' } }] },
  )
  const moves: string[] = []
  router.subscribe(({ historyAction, location }) =>
    moves.push(historyAction + ' ' + location.pathname + location.search),
  )
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  const link = await screen.findByRole('link', { name: 'Library' })
  expect(link.getAttribute('href')).toBe('/library?q=val')

  // The first B closes the trailer, and only the next one the page.
  fireEvent.click(screen.getByRole('button', { name: 'Watch the trailer' }))
  pressPad('b')
  expect(document.querySelector('iframe')).toBeNull()
  expect(moves).toEqual([])
  pressPad('b')
  expect(link.hasAttribute('data-pressed')).toBe(true)
  expect(await screen.findByText('All games')).toBeTruthy()
  expect(moves.at(-1)).toBe('REPLACE /library?q=val')
})

it('pins on R3 as the library does and opens the achievements on X and the journal on Y', async () => {
  vi.mocked(gamesApi.achievements).mockResolvedValueOnce({ total: 53, unlocked: 2, items: [] })
  get.mockResolvedValue({
    game: { ...game, steamAppId: 892970 },
    mode: 'MODE_STEAM',
    steam: { ...steam, ownedGameIds: ['g1'], achievementsSupported: true },
  })
  open()
  await screen.findByRole('button', { name: 'View all achievements' })
  const window = () => screen.queryByRole('dialog')?.getAttribute('aria-label')
  const play = screen.getByRole('link', { name: 'Play now' })
  play.focus()

  pressPad('r3')
  expect(screen.getByRole('button', { name: 'Unpin Valheim' })).toBeTruthy()
  expect(window()).toBeUndefined()

  for (const [button, title] of [
    ['x', 'Valheim: achievements'],
    ['y', 'Journal'],
  ] as const) {
    pressPad(button)
    expect(window()).toBe(title)
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    await vi.waitFor(() => expect(window()).toBeUndefined())
    expect(document.activeElement).toBe(play)
  }
})

it('turns the filter of the achievements on LB and RB and their order on LT and RT, and says so', async () => {
  document.documentElement.dataset.input = 'gamepad'
  vi.mocked(gamesApi.achievements).mockResolvedValueOnce({ total: 53, unlocked: 2, items: [] })
  get.mockResolvedValue({
    game: { ...game, steamAppId: 892970 },
    mode: 'MODE_STEAM',
    steam: { ...steam, ownedGameIds: ['g1'], achievementsSupported: true },
  })
  render(<PadCommands />)
  open()
  fireEvent.click(await screen.findByRole('button', { name: 'View all achievements' }))
  const picked = () =>
    ['Show', 'Order'].map((name) =>
      screen.getByRole('group', { name }).querySelector('[aria-pressed=true]')?.textContent?.trim(),
    )
  expect(picked()).toEqual(['All 53', 'Recent first'])
  pressPad('rb')
  expect(picked()).toEqual(['Unlocked 2', 'Recent first'])
  pressPad('lb')
  pressPad('lb')
  expect(picked()).toEqual(['Locked 51', 'Recent first'])
  pressPad('rt')
  expect(picked()).toEqual(['Locked 51', 'Rarest first'])
  pressPad('lt')
  expect(picked()).toEqual(['Locked 51', 'Recent first'])

  const bar = () => Array.from(document.querySelectorAll('.pad-commands > span'), (el) => el.textContent)
  await vi.waitFor(() => expect(bar()).toEqual(expect.arrayContaining(['LBRBFilter', 'LTRTSort', 'BClose'])))
  delete document.documentElement.dataset.input
})
