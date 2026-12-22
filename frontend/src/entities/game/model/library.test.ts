import { expect, it } from 'vitest'
import type { Game } from '@/shared/api/types'
import { filterGames, genresOf, nextYearBounds, starsOf, yearsOf, type Filters } from './library'

const game = (name: string, rating: number, releaseDate: number, genres: string[]): Game => ({
  id: name,
  name,
  url: '',
  posterUrl: '',
  platform: '',
  rating,
  summary: '',
  trailers: [],
  screenshots: [],
  genres,
  releaseDate,
  ageRating: '',
  publisher: '',
  developer: '',
})

const games = [
  game('Witcher', 90, 100, ['RPG']),
  game('Elden Ring', 95, 300, ['RPG', 'Action']),
  game('Hades', 80, 200, ['Action']),
]

const none: Filters = { query: '', genres: [], from: null, to: null, stars: [] }
const names = (f: Partial<Filters>, sort: 'name' | 'rating' | 'release' = 'name') =>
  filterGames(games, { ...none, ...f }, sort).map((g) => g.name)

it('searches, filters by genre and sorts', () => {
  expect(names({ query: 'ring' })).toEqual(['Elden Ring'])
  expect(names({ genres: ['Action'] }, 'rating')).toEqual(['Elden Ring', 'Hades'])
  expect(names({}, 'release')).toEqual(['Elden Ring', 'Hades', 'Witcher'])
})

it('shows a game with any of the picked genres', () => {
  expect(names({ genres: ['RPG', 'Action'] })).toEqual(['Elden Ring', 'Hades', 'Witcher'])
  expect(names({ genres: ['Strategy'] })).toEqual([])
})

it('filters by release year, bounds included, and drops games without one', () => {
  const all = [...games, game('Unknown', 0, 0, ['RPG'])]
  const by = (f: Partial<Filters>) => filterGames(all, { ...none, ...f }, 'name').map((g) => g.name)
  expect(by({ from: 200 })).toEqual(['Elden Ring', 'Hades'])
  expect(by({ to: 200 })).toEqual(['Hades', 'Witcher'])
  expect(by({ from: 200, to: 200 })).toEqual(['Hades'])
  expect(by({})).toContain('Unknown')
})

it('lists the years newest first, without the missing ones', () => {
  expect(yearsOf([...games, game('Unknown', 0, 0, [])])).toEqual([300, 200, 100])
})

it('picks a year, spans to a second tap, and clears on the same year', () => {
  expect(nextYearBounds(null, null, 200)).toEqual({ from: 200, to: 200 })
  expect(nextYearBounds(200, 200, 300)).toEqual({ from: 200, to: 300 })
  expect(nextYearBounds(300, 300, 100)).toEqual({ from: 100, to: 300 })
  expect(nextYearBounds(100, 300, 200)).toEqual({ from: 200, to: 200 })
  expect(nextYearBounds(200, 200, 200)).toEqual({ from: null, to: null })
  expect(nextYearBounds(200, null, 100)).toEqual({ from: 100, to: 200 })
})

it('lists every genre once', () => {
  expect(genresOf(games)).toEqual(['Action', 'RPG'])
})

it('maps the 0–100 rating to five stars, five from 80, none without a rating', () => {
  const s = (r: number) => starsOf(game('x', r, 0, []))
  expect([100, 80, 79, 60, 59, 40, 39, 20, 19, 1, 0].map(s)).toEqual([5, 5, 4, 4, 3, 3, 2, 2, 1, 1, null])
})

it('filters by any of the picked star counts and drops games without a rating', () => {
  const all = [...games, game('Unrated', 0, 0, ['RPG']), game('Okay', 65, 0, [])]
  const pick = (stars: number[]) => filterGames(all, { ...none, stars }, 'name').map((g) => g.name)
  expect(pick([5])).toEqual(['Elden Ring', 'Hades', 'Witcher'])
  expect(pick([4])).toEqual(['Okay'])
  expect(pick([4, 5])).toEqual(['Elden Ring', 'Hades', 'Okay', 'Witcher'])
  expect(pick([])).toHaveLength(5)
})
