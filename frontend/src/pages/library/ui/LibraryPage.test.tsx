import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { createMemoryRouter, RouterProvider } from 'react-router'
import type { Catalog, Game } from '@/shared/api/types'
import { gamesApi } from '@/shared/api/games'
import { REFRESH_MS } from '@/entities/game/model/currentPlay'
import { pressPad } from '@/shared/test/pressPad'
import { LibraryPage } from './LibraryPage'

const list = vi.hoisted(() => vi.fn())

vi.mock('@/shared/api/games', () => ({
  gamesApi: {
    list,
    current: vi.fn(),
    achievements: vi.fn(),
    refreshSteam: vi.fn(),
    stats: async () => ({
      last: { gameId: 'B', playedMs: 6540000, endedAt: new Date() },
      gamePlayedMs: { B: 7200000 },
    }),
  },
  steamStoreUrl: (id: number) => `https://store.steampowered.com/app/${id}/`,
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
  vi.mocked(gamesApi.achievements).mockReset()
  localStorage.clear()
  vi.unstubAllGlobals()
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
  localStorage.setItem('pixelcloud.ui.view', 'Grid')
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
  const router = createMemoryRouter(
    [
      { path: '/library', element: <LibraryPage /> },
      { path: '/session/:gameId', element: <div>Session</div> },
    ],
    {
      initialEntries: ['/library'],
    },
  )
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return router
}

function click(name: string) {
  fireEvent.click(screen.getByRole('button', { name }))
}

it('wraps the reel and keeps the selected game when switching view', async () => {
  await openWith({ games: [game('A'), game('B'), game('C')], mode: 'MODE_CIRCLE' })
  await screen.findByRole('heading', { name: 'A' })
  click('Previous game')
  expect(screen.getByRole('link', { name: 'Play now' }).getAttribute('href')).toBe('/session/C')
  fireEvent.keyDown(window, { key: 'ArrowRight' })
  expect(screen.getByRole('heading', { name: 'A' })).toBeTruthy()
  click('Next game')
  click('Split')
  expect(screen.getByRole('heading', { name: 'B' })).toBeTruthy()
  expect(screen.getByRole('button', { name: 'B' }).getAttribute('aria-pressed')).toBe('true')
  expect(await screen.findByText(/^2h 00m · No estimates yet$/)).toBeTruthy()
  click('C')
  expect(screen.queryByText(/^2h 00m · No estimates yet$/)).toBeNull()
  click('Reel')
  expect(screen.getByRole('heading', { name: 'C' })).toBeTruthy()
})

it('turns the games with LT and RT, the view with X and the reel with the right stick', async () => {
  await openWith({
    games: ['A', 'B', 'C'].map(game),
    mode: 'MODE_STEAM',
    steam: { linked: true, visible: true, unavailable: false, ownedGameIds: ['A', 'B'] },
  })
  const pressed = (name: RegExp) => screen.getByRole('button', { name }).getAttribute('aria-pressed') === 'true'
  await screen.findByRole('heading', { name: 'A' })
  const reel = screen.getByRole('region', { name: 'Game carousel' })
  expect(Array.from(reel.querySelectorAll('[data-pad-button]'), (el) => el.textContent)).toEqual(['← RS', 'RS →'])
  pressPad('rb')
  expect(screen.getByRole('heading', { name: 'A' })).toBeTruthy()
  pressPad('rsRight')
  expect(screen.getByRole('heading', { name: 'B' })).toBeTruthy()
  pressPad('rsLeft')
  pressPad('rsLeft')
  // Two games are the player's: the reel is a ring.
  expect(screen.getByRole('heading', { name: 'B' })).toBeTruthy()

  expect(pressed(/^My games/)).toBe(true)
  pressPad('rt')
  expect(pressed(/^All games/)).toBe(true)
  pressPad('lt')
  expect(pressed(/^My games/)).toBe(true)

  for (const view of [/^Grid/, /^Split/, /^Reel/]) {
    pressPad('x')
    expect(pressed(view)).toBe(true)
  }
})

it('takes the playtime from Steam alone and names missing facts in Split', async () => {
  localStorage.setItem('pixelcloud.ui.view', 'Split')
  await openWith({
    games: [game('B'), game('C')],
    mode: 'MODE_STEAM',
    steam: {
      linked: true,
      visible: true,
      unavailable: false,
      ownedGameIds: ['B', 'C'],
      playtime: { B: { playedMs: 9900000, lastPlayedAt: new Date() } },
    },
  })
  const fact = (label: string) =>
    screen.getByText(label, { selector: 'dt' }).parentElement!.querySelector('dd')!.textContent
  expect(await screen.findByText(/^2h 45m · No estimates yet$/)).toBeTruthy()
  await waitFor(() => expect(fact('Last played')).toBe('just now'))
  expect(screen.queryByText(/on Steam|Last session/)).toBeNull()
  click('C')
  expect(fact('Last played')).toBe('Never')
  expect(fact('Genre')).toBe('Unknown')
  expect(screen.getByText('No estimates yet')).toBeTruthy()
})

it('remembers the chosen layout, density and pins while changing search results', async () => {
  const games = [game('Hades'), game('Portal')]
  await openWith({ games, mode: 'MODE_CIRCLE' })
  await screen.findByRole('heading', { name: 'Hades' })
  click('Grid')
  click('Customize library')
  const dialog = within(screen.getByRole('dialog'))
  // The view and the order are chosen in the toolbar alone.
  expect(dialog.queryByRole('button', { name: 'Grid' })).toBeNull()
  expect(dialog.queryByText('Sort by')).toBeNull()
  for (const name of ['Compact', 'Vivid', 'Calm', 'Done']) fireEvent.click(dialog.getByRole('button', { name }))
  expect(screen.getByRole('heading', { name: 'Hades' }).closest('[data-density]')?.getAttribute('data-density')).toBe(
    'Compact',
  )
  expect(localStorage.getItem('pixelcloud.ui.light')).toBe('Vivid')
  expect(localStorage.getItem('pixelcloud.ui.grid')).toBe('Calm')
  click('Pin Portal')
  const list = screen.getByRole('list')
  expect(list.firstElementChild?.textContent).toContain('Portal')
  expect(list.children).toHaveLength(2)
  expect(screen.queryByRole('heading', { name: /Pinned/ })).toBeNull()
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'had' } })
  expect(screen.queryByRole('button', { name: 'Unpin Portal' })).toBeNull()
  cleanup()
  await openWith({ games, mode: 'MODE_CIRCLE' })
  const selected = await screen.findByRole('button', { name: 'Unpin Portal' })
  expect(selected.getAttribute('aria-pressed')).toBe('true')
  fireEvent.click(selected)
  expect(screen.getByRole('list').firstElementChild?.textContent).toContain('Hades')
})

it('never offers Play for an unowned Steam game, including after a filter change', async () => {
  await openWith({
    games: [
      { ...game('Other'), steamAppId: 123, genres: ['Puzzle'] },
      { ...game('Zed'), genres: ['Adventure'] },
    ],
    mode: 'MODE_STEAM',
    steam: { linked: true, visible: true, unavailable: false, ownedGameIds: ['Zed'] },
  })
  await screen.findByRole('heading', { name: 'Zed' })
  fireEvent.click(screen.getByRole('button', { name: /All games/ }))
  click('Filters')
  fireEvent.click(screen.getByRole('checkbox', { name: 'Puzzle' }))
  click('Show 1 game')
  // jsdom runs no animation to its end: Play is still dissolving, and cannot be pressed.
  const play = () => screen.queryAllByRole('link', { name: 'Play now' }).filter((link) => !link.closest('[inert]'))
  expect(play()).toEqual([])
  expect(screen.getByRole('link', { name: 'Steam store' }).getAttribute('href')).toContain('/app/123/')
  click('Split')
  expect(screen.getByRole('heading', { name: 'Other' })).toBeTruthy()
  expect(play()).toEqual([])
  expect(screen.queryByRole('heading', { name: /Screenshots/ })).toBeNull()
})

it('search and modal controls never page the reel with arrow keys', async () => {
  await openWith({ games: [game('A'), game('B')], mode: 'MODE_CIRCLE' })
  await screen.findByRole('heading', { name: 'A' })
  fireEvent.keyDown(window, { key: '/' })
  const input = screen.getByRole('searchbox')
  expect(document.activeElement).toBe(input)
  fireEvent.keyDown(input, { key: 'ArrowRight' })
  click('Filters')
  fireEvent.keyDown(screen.getByRole('dialog'), { key: 'ArrowLeft' })
  expect(screen.getByRole('heading', { name: 'A' })).toBeTruthy()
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
    const holder = text.closest('.lib-notices > div')!
    expect(holder.className.split(' ')).toContain('w-full')
    cleanup()
  }
})

it('keeps pins in the same list and moves them ahead of the other games in Grid and Split', async () => {
  localStorage.setItem('pixelcloud.ui.view', 'Grid')
  await openWith({ games: [game('A'), game('B'), game('C'), game('D')], mode: 'MODE_CIRCLE' })
  await screen.findByRole('heading', { name: 'A' })
  const order = () => Array.from(screen.getByRole('list').children, (el) => el.getAttribute('data-flip'))
  click('Pin D')
  click('Pin C')
  expect(order()).toEqual(['C', 'D', 'A', 'B'])
  click('Split')
  expect(order()).toEqual(['C', 'D', 'A', 'B'])
  expect(screen.queryByRole('heading', { name: /Pinned|My games|All games/ })).toBeNull()
  click('Unpin C')
  expect(order()).toEqual(['D', 'A', 'B', 'C'])
})

// The achievements ask Steam only where the styles show them; jsdom lays nothing out.
function giveRoom(height: number) {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      told: ResizeObserverCallback
      constructor(told: ResizeObserverCallback) {
        this.told = told
      }
      observe(el: Element) {
        if (el.classList.contains('lib-earned'))
          this.told([{ contentRect: { height } } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }
      unobserve() {}
      disconnect() {}
    },
  )
}

const ownedB = (): Catalog => ({
  games: [
    {
      ...game('B'),
      developer: 'Campo Santo',
      publisher: 'Panic',
      genres: ['Adventure'],
      steamAppId: 892970,
      timeToBeat: { mainSeconds: 14400, extrasSeconds: 21600, completeSeconds: 43200 },
    },
    { ...game('C'), steamAppId: 123 },
  ],
  mode: 'MODE_STEAM',
  steam: {
    linked: true,
    visible: true,
    unavailable: false,
    achievementsSupported: true,
    ownedGameIds: ['B'],
    playtime: { B: { playedMs: 3600000, lastPlayedAt: null } },
  },
})

it('shows details, one time scale and the achievements of the chosen owned game', async () => {
  giveRoom(200)
  localStorage.setItem('pixelcloud.ui.view', 'Split')
  vi.mocked(gamesApi.achievements).mockResolvedValue({
    total: 77,
    unlocked: 21,
    items: [{ name: 'Explorer', unlocked: true }],
  })
  await openWith(ownedB())
  expect(await screen.findByText('Campo Santo')).toBeTruthy()
  expect(screen.getByText('Panic')).toBeTruthy()
  expect(await screen.findByText(/25% of Main Story/)).toBeTruthy()
  expect(screen.getByRole('progressbar', { name: /playtime/ }).getAttribute('aria-valuenow')).toBe('8')
  expect(await screen.findByText('21/77')).toBeTruthy()
  expect(screen.getByText('Explorer')).toBeTruthy()
  expect(gamesApi.achievements).toHaveBeenCalledWith('B', expect.any(AbortSignal))
  fireEvent.click(screen.getByRole('button', { name: /All games/ }))
  click('C')
  expect(screen.getByText('Not owned')).toBeTruthy()
  expect(screen.getByText('No estimates yet')).toBeTruthy()
  expect(gamesApi.achievements).toHaveBeenCalledTimes(1)
})

it.each([
  ['there is no place for them', 0, null, 0, 'Achievements'],
  ['the profile hides them', 80, null, 1, 'Unknown'],
  ['the game has none', 80, { total: 0 }, 1, 'None'],
])('says so and counts nothing when %s', async (_, height, answer, asked, word) => {
  giveRoom(height)
  localStorage.setItem('pixelcloud.ui.view', 'Split')
  vi.mocked(gamesApi.achievements).mockResolvedValue(answer)
  await openWith(ownedB())
  await screen.findByText('Campo Santo')
  await act(async () => new Promise((done) => setTimeout(done, 450)))
  expect(gamesApi.achievements).toHaveBeenCalledTimes(asked)
  expect(await within(screen.getByRole('region', { name: 'Steam achievements' })).findByText(word)).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Play now' })).toBeTruthy()
})

it('pins and launches the focused Split cover without entering the details pane', async () => {
  localStorage.setItem('pixelcloud.ui.view', 'Split')
  const router = await openWith({ games: [game('A'), game('B')], mode: 'MODE_CIRCLE' })
  const cover = await screen.findByRole('button', { name: 'B' })
  document.documentElement.dataset.input = 'gamepad'
  try {
    act(() => cover.focus())
    pressPad('r3')
    expect(cover.getAttribute('aria-description')).toBe('Pinned')
    expect(document.activeElement).toBe(cover)
    expect(document.querySelector('.lib-info')?.hasAttribute('data-pad-skip')).toBe(true)
    fireEvent.click(cover)
    await waitFor(() => expect(router.state.location.pathname).toBe('/session/B'))
  } finally {
    delete document.documentElement.dataset.input
  }
})

it('opens filters with Y and makes the closest surviving cover current', async () => {
  localStorage.setItem('pixelcloud.ui.view', 'Grid')
  await openWith({
    games: ['A', 'B', 'C', 'D'].map((name) => ({ ...game(name), genres: [name === 'C' ? 'Puzzle' : 'Action'] })),
    mode: 'MODE_CIRCLE',
  })
  const title = await screen.findByRole('heading', { name: 'C' })
  act(() => title.closest('a')!.focus())
  pressPad('y')
  fireEvent.click(screen.getByRole('checkbox', { name: 'Action' }))
  expect(document.querySelector('.lib-covers [data-pad-landing]')?.getAttribute('href')).toBe('/game/D')
  expect(screen.queryByRole('heading', { name: 'C' })).toBeNull()
})
