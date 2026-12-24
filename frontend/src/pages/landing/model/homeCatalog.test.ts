import { expect, it } from 'vitest'
import type { Game, PlayerStats } from '@/shared/api/types'
import { buildHomeShelf } from './homeCatalog'

const games = ['a', 'b', 'c', 'd'].map((id) => ({ id, name: id, genres: [], rating: 0 }) as unknown as Game)
const shelfOf = (options: Partial<Parameters<typeof buildHomeShelf>[2]>) => {
  const { shelf, defaultGame } = buildHomeShelf(games, new Map(), { pinnedIds: [], recentIds: [], ...options })
  return { ids: shelf.map((g) => g.id).join(''), first: defaultGame?.id }
}

it('shows the last played game and the pinned ones, not every recent one', () => {
  expect(shelfOf({ recentIds: ['b', 'c', 'd'] })).toEqual({ ids: 'b', first: 'b' })
  expect(shelfOf({ recentIds: ['b', 'c'], pinnedIds: ['d', 'a'] })).toEqual({
    ids: 'bda',
    first: 'b',
  })
  expect(shelfOf({ pinnedIds: ['d'] })).toEqual({ ids: 'd', first: 'd' })
})

it('puts the running game first and never shows a game twice', () => {
  const stats = { last: { gameId: 'c' } } as unknown as PlayerStats
  expect(shelfOf({ activeGameId: 'a', stats, pinnedIds: ['a', 'c'] }).ids).toBe('ac')
})

it('opens on a game even when there is nothing for the shelf', () => {
  expect(shelfOf({})).toMatchObject({ ids: '', first: 'a' })
})
