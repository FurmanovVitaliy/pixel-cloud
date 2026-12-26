import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { gamesApi } from '@/shared/api/games'
import type { Game, PlayerStats } from '@/shared/api/types'
import { PlayerHome } from './PlayerHome'

afterEach(() => vi.unstubAllGlobals())

const game = (id: string, steamAppId: number) =>
  ({ id, name: id, genres: [], screenshots: [], rating: steamAppId, steamAppId }) as unknown as Game

it('loads pictures only once it knows which game was played last', async () => {
  const asked: string[] = []
  vi.stubGlobal(
    'Image',
    class {
      set src(url: string) {
        asked.push(url)
      }
    },
  )
  let answer: (stats: PlayerStats) => void = () => {}
  const catalog = { games: [game('best', 20), game('last', 10)], mode: 'MODE_CIRCLE' as const }
  vi.spyOn(gamesApi, 'list').mockResolvedValue(catalog as Awaited<ReturnType<typeof gamesApi.list>>)
  vi.spyOn(gamesApi, 'current').mockResolvedValue(null as unknown as Awaited<ReturnType<typeof gamesApi.current>>)
  vi.spyOn(gamesApi, 'stats').mockReturnValue(new Promise((done) => (answer = done)))

  const client = new QueryClient()
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <PlayerHome />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  await waitFor(() => expect(client.getQueryData(['catalog'])).toBeTruthy())
  await act(async () => {})
  expect(asked).toEqual([])

  await act(async () => answer({ last: { gameId: 'last' }, gamePlayedMs: {} } as unknown as PlayerStats))
  expect(await screen.findByRole('heading', { name: 'last' })).toBeTruthy()
  expect(asked.filter((url) => url.includes('/20/'))).toEqual([])
  expect(asked.some((url) => url.includes('/10/library_hero'))).toBe(true)
})
