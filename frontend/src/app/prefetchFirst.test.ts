import { QueryClient } from '@tanstack/react-query'
import { beforeEach, expect, it, vi } from 'vitest'
import { authApi } from '@/shared/api/auth'
import { gamesApi } from '@/shared/api/games'
import type { User } from '@/shared/api/types'
import { meQuery } from '@/entities/viewer'
import { prefetchFirst } from './prefetchFirst'

vi.mock('@/shared/api/games', () => ({
  gamesApi: {
    list: vi.fn(async () => ({})),
    current: vi.fn(async () => null),
    stats: vi.fn(async () => ({})),
    get: vi.fn(async () => ({})),
  },
  sized: (url: string) => url,
}))
vi.mock('@/shared/api/auth', () => ({
  authApi: { me: vi.fn(async () => null), sessions: vi.fn(async () => []) },
}))

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
})

const asked = () => ({
  me: vi.mocked(authApi.me).mock.calls.length,
  catalog: vi.mocked(gamesApi.list).mock.calls.length,
  current: vi.mocked(gamesApi.current).mock.calls.length,
  sessions: vi.mocked(authApi.sessions).mock.calls.length,
  stats: vi.mocked(gamesApi.stats).mock.calls.length,
  game: vi.mocked(gamesApi.get).mock.calls.map((c) => c[0]),
})

// The first page's data leaves with the login, not after it: each address asks for what its page shows.
it('asks for the login and the first page data at once', () => {
  prefetchFirst(new QueryClient(), '/account')
  expect(asked()).toEqual({ me: 1, catalog: 1, current: 0, sessions: 1, stats: 1, game: [] })
  vi.clearAllMocks()
  prefetchFirst(new QueryClient(), '/library')
  expect(asked()).toEqual({ me: 1, catalog: 1, current: 1, sessions: 0, stats: 0, game: [] })
  vi.clearAllMocks()
  prefetchFirst(new QueryClient(), '/game/a%20b')
  expect(asked()).toEqual({ me: 1, catalog: 0, current: 0, sessions: 0, stats: 0, game: ['a b'] })
})

it('asks only for the login on a page without data of the player', () => {
  prefetchFirst(new QueryClient(), '/details')
  expect(asked()).toEqual({ me: 1, catalog: 0, current: 0, sessions: 0, stats: 0, game: [] })
})

it('asks for the data of the home page early only when the last visit was logged in', async () => {
  const data = { catalog: 1, current: 1, stats: 1 }
  const none = { catalog: 0, current: 0, stats: 0 }
  prefetchFirst(new QueryClient(), '/')
  expect(asked()).toMatchObject({ me: 1, ...none })

  vi.mocked(authApi.me).mockResolvedValueOnce({ username: 'neo' } as User)
  await new QueryClient().fetchQuery(meQuery)
  vi.clearAllMocks()
  prefetchFirst(new QueryClient(), '/')
  expect(asked()).toMatchObject({ me: 1, ...data })

  // The hub answers that nobody is logged in: the next visit is a guest's again.
  await new QueryClient().fetchQuery(meQuery)
  vi.clearAllMocks()
  prefetchFirst(new QueryClient(), '/')
  expect(asked()).toMatchObject({ me: 1, ...none })
})
