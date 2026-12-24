import { canPlay, completionHours, type GameActivity, type playState } from '@/entities/game'
import type { Game, PlayerStats, SteamLibrary } from '@/shared/api/types'

export type GamePlayState = ReturnType<typeof playState>

export { activityFor, type GameActivity } from '@/entities/game'

export interface HomeShelfData {
  defaultGame: Game | null
  shelf: Game[]
  recentIds: Set<string>
}

export function buildHomeShelf(
  games: Game[],
  states: Map<string, GamePlayState>,
  options: {
    activeGameId?: string
    stats?: PlayerStats
    steam?: SteamLibrary
    pinnedIds: string[]
    recentIds: string[]
  },
): HomeShelfData {
  const byId = new Map(games.map((g) => [g.id, g]))
  const playable = (g: Game) => canPlay(states.get(g.id) ?? 'open') || g.id === options.activeGameId

  // Games with Steam playtime/last-played data sorted by most recently played, then most played.
  const steamRecent = options.steam?.playtime
    ? Object.entries(options.steam.playtime)
        .filter(([id, entry]) => byId.has(id) && (entry.playedMs > 0 || entry.lastPlayedAt !== null))
        .sort(([, a], [, b]) => {
          const ta = a.lastPlayedAt?.getTime() ?? 0
          const tb = b.lastPlayedAt?.getTime() ?? 0
          if (tb !== ta) return tb - ta
          return b.playedMs - a.playedMs
        })
        .map(([id]) => id)
    : []

  const cloudRecent = options.stats?.gamePlayedMs
    ? Object.entries(options.stats.gamePlayedMs)
        .filter(([id, ms]) => byId.has(id) && ms > 0)
        .sort(([, a], [, b]) => b - a)
        .map(([id]) => id)
    : []

  const recentOrder = [
    options.activeGameId,
    options.stats?.last?.gameId,
    ...options.recentIds,
    ...steamRecent,
    options.stats?.favoriteGameId,
    ...cloudRecent,
  ].filter((id): id is string => Boolean(id && byId.has(id)))
  const recentSet = new Set(recentOrder)

  const pinnedGames = options.pinnedIds.map((id) => byId.get(id)).filter((g): g is Game => Boolean(g))
  const orderedCatalog = [...games].sort((a, b) => {
    const pa = playable(a) ? 0 : 1
    const pb = playable(b) ? 0 : 1
    if (pa !== pb) return pa - pb
    if (b.rating !== a.rating) return b.rating - a.rating
    return a.name.localeCompare(b.name)
  })

  // The shelf holds the game played last (or running now) and the pinned ones, nothing else: the rest
  // is in the library.
  const last = recentOrder[0] ? byId.get(recentOrder[0]) : undefined
  const pinnedOnly = pinnedGames.filter((g) => g !== last)
  const shelf = last ? [last, ...pinnedOnly] : pinnedOnly
  const defaultGame = shelf[0] ?? orderedCatalog[0] ?? null
  return { defaultGame, shelf, recentIds: recentSet }
}

function estimateHours(game: Game): readonly [number, number, number] {
  const times = completionHours(game)
  if (times?.every((n) => n > 0)) return times
  const genres = game.genres.join(' ').toLowerCase()
  if (/role-playing|rpg|strategy|simulator/.test(genres)) return [34, 62, 118]
  if (/adventure|survival|open world/.test(genres)) return [20, 36, 68]
  if (/racing|sport/.test(genres)) return [14, 38, 96]
  return [12, 22, 42]
}

export function progressFor(game: Game, activity: GameActivity) {
  return { hours: estimateHours(game), playedMs: activity.playedMs }
}
