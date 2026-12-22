import type { Game } from '@/shared/api/types'

export type SortKey = 'name' | 'rating' | 'release'

export const SORTS: { key: SortKey; label: string }[] = [
  { key: 'name', label: 'Name' },
  { key: 'rating', label: 'Rating' },
  { key: 'release', label: 'Newest' },
]

export function genresOf(games: Game[]): string[] {
  return [...new Set(games.flatMap((g) => g.genres ?? []))].sort((a, b) => a.localeCompare(b))
}

// The release years the library spans, newest first.
export function yearsOf(games: Game[]): number[] {
  return [...new Set(games.map((g) => g.releaseDate).filter((y) => y > 0))].sort((a, b) => b - a)
}

// nextYearBounds is what one tap on a year chip does. Nothing picked, or a span already
// picked: the tap starts again at that one year. The same year tapped once more clears.
// One year and a different year become the inclusive span between them.
export function nextYearBounds(
  from: number | null,
  to: number | null,
  year: number,
): { from: number | null; to: number | null } {
  const single = from !== null && to !== null && from === to
  if (from === null && to === null) return { from: year, to: year }
  if (single && from === year) return { from: null, to: null }
  const bound = from ?? to
  if (bound !== null && (single || from === null || to === null)) {
    return { from: Math.min(bound, year), to: Math.max(bound, year) }
  }
  return { from: year, to: year }
}

export interface Filters {
  query: string
  // A game shows when it has any of the genres; none picked shows every genre.
  genres: string[]
  // Inclusive bounds of the release year; a game without a year drops out once either is set.
  from: number | null
  to: number | null
  // A game shows when its star count is any of these; a game without a rating drops out once
  // any is picked.
  stars: number[]
}

// The star counts a game can have, best first, as the filter lists them.
export const STAR_COUNTS = [5, 4, 3, 2, 1]

// starsOf turns the 0–100 rating into one to five stars: five from 80, one
// more every 20 below; null when the game has no rating.
export const starsOf = (g: Game): number | null => (g.rating > 0 ? Math.min(5, Math.floor(g.rating / 20) + 1) : null)

// filterGames applies the library's search, filters and sort; the list is small, so the
// client does it.
export function filterGames(games: Game[], f: Filters, sort: SortKey): Game[] {
  const q = f.query.trim().toLowerCase()
  const found = games.filter((g) => {
    const year = g.releaseDate || 0
    return (
      (!q || g.name.toLowerCase().includes(q)) &&
      (f.genres.length === 0 || (g.genres ?? []).some((x) => f.genres.includes(x))) &&
      (f.from === null || (year > 0 && year >= f.from)) &&
      (f.to === null || (year > 0 && year <= f.to)) &&
      (f.stars.length === 0 || f.stars.includes(starsOf(g) ?? 0))
    )
  })
  const by: Record<SortKey, (a: Game, b: Game) => number> = {
    name: (a, b) => a.name.localeCompare(b.name),
    rating: (a, b) => (b.rating || 0) - (a.rating || 0),
    release: (a, b) => (b.releaseDate || 0) - (a.releaseDate || 0),
  }
  return found.sort(by[sort])
}

export const releaseYear = (g: Game) => g.releaseDate || null

// IGDB age ratings come as "unknown" when absent.
export const ageTag = (g: Game) => (g.ageRating && g.ageRating !== 'unknown' ? g.ageRating : null)
