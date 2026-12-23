import { useCallback, useMemo, useSyncExternalStore } from 'react'
import { canPlay, completionHours, type GameActivity, type playState } from '@/entities/game'
import type { Game, PlayerStats, SteamLibrary } from '@/shared/api/types'

export type GamePlayState = ReturnType<typeof playState>

const PIN_PREFIX = 'pixelcloud.library.pins.'
const RECENT_PREFIX = 'pixelcloud.home.recent.'
const MAX_RECENT = 12

const listeners = new Set<() => void>()
const listCache = new Map<string, { raw: string | null; value: string[] }>()
const EMPTY_LIST: string[] = []

function subscribe(update: () => void) {
  listeners.add(update)
  window.addEventListener('storage', update)
  return () => {
    listeners.delete(update)
    window.removeEventListener('storage', update)
  }
}

function notify() {
  for (const update of listeners) update()
}

function readIdList(key: string): string[] {
  let raw: string | null = null
  try {
    raw = localStorage.getItem(key)
  } catch {
    return EMPTY_LIST
  }
  const hit = listCache.get(key)
  if (hit && hit.raw === raw) return hit.value
  let parsed: string[] = EMPTY_LIST
  if (raw) {
    try {
      const ids: unknown = JSON.parse(raw)
      if (Array.isArray(ids)) parsed = ids.filter((id): id is string => typeof id === 'string')
    } catch {
      parsed = EMPTY_LIST
    }
  }
  listCache.set(key, { raw, value: parsed })
  return parsed
}

function writeIdList(key: string, ids: string[]) {
  const raw = JSON.stringify(ids)
  listCache.set(key, { raw, value: ids })
  try {
    localStorage.setItem(key, raw)
  } catch {
    // Keep memory snapshot when storage is unavailable.
  }
  notify()
}

// Shares the exact localStorage key used by Library so pinned games stay in sync.
export function useHomePins(username?: string) {
  const key = PIN_PREFIX + username
  const ids = useSyncExternalStore(
    subscribe,
    () => (username ? readIdList(key) : EMPTY_LIST),
    () => EMPTY_LIST,
  )
  const toggle = useCallback(
    (id: string) => {
      if (!username) return
      const current = readIdList(key)
      const next = current.includes(id) ? current.filter((item) => item !== id) : [...current, id]
      writeIdList(key, next)
    },
    [key, username],
  )
  const set = useMemo(() => new Set(ids), [ids])
  return { ids, set, toggle }
}

// Local launch history so recently started titles surface immediately on Home.
export function useRecentGames(username?: string) {
  const key = RECENT_PREFIX + username
  const ids = useSyncExternalStore(
    subscribe,
    () => (username ? readIdList(key) : EMPTY_LIST),
    () => EMPTY_LIST,
  )
  const record = useCallback(
    (id: string) => {
      if (!username) return
      const current = readIdList(key)
      const next = [id, ...current.filter((item) => item !== id)].slice(0, MAX_RECENT)
      writeIdList(key, next)
    },
    [key, username],
  )
  return { ids, record }
}

export { activityFor, formatPlaytime, type GameActivity } from '@/entities/game'

export type ShelfKind = 'pinned-recent' | 'pinned' | 'recent'

export interface HomeShelfData {
  defaultGame: Game | null
  shelf: Game[]
  kind: ShelfKind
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
  const recentGames = [...recentSet].map((id) => byId.get(id)).filter((g): g is Game => Boolean(g))

  const orderedCatalog = [...games].sort((a, b) => {
    const pa = playable(a) ? 0 : 1
    const pb = playable(b) ? 0 : 1
    if (pa !== pb) return pa - pb
    if (b.rating !== a.rating) return b.rating - a.rating
    return a.name.localeCompare(b.name)
  })

  // Spotlight priority: active session -> last played -> most recent Steam -> first pinned -> favorite -> top playable.
  const defaultGame =
    (options.activeGameId ? byId.get(options.activeGameId) : undefined) ??
    (options.stats?.last?.gameId ? byId.get(options.stats.last.gameId) : undefined) ??
    (steamRecent[0] ? byId.get(steamRecent[0]) : undefined) ??
    pinnedGames[0] ??
    (options.stats?.favoriteGameId ? byId.get(options.stats.favoriteGameId) : undefined) ??
    orderedCatalog[0] ??
    null

  const seen = new Set<string>()
  const shelf: Game[] = []
  const push = (list: Game[]) => {
    for (const g of list) {
      if (seen.has(g.id)) continue
      seen.add(g.id)
      shelf.push(g)
    }
  }

  // Only pinned and genuinely played/recent games belong in the bottom shelf — never random
  // unplayed catalog filler.
  push(pinnedGames)
  push(recentGames)

  const hasPinned = pinnedGames.length > 0
  const hasOtherRecent = recentGames.some((g) => !options.pinnedIds.includes(g.id))
  const kind: ShelfKind = hasPinned && hasOtherRecent ? 'pinned-recent' : hasPinned ? 'pinned' : 'recent'
  return { defaultGame, shelf, kind, recentIds: recentSet }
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

export function formatRelativeDate(date: Date, now: Date = new Date()): string {
  const diffMs = Math.max(0, now.getTime() - date.getTime())
  const mins = Math.round(diffMs / 60_000)
  if (mins < 2) return 'just now'
  if (mins < 60) return `${mins}m ago`
  const hours = Math.round(mins / 60)
  if (hours < 24) return `${hours}h ago`
  const days = Math.round(hours / 24)
  if (days === 1) return 'yesterday'
  if (days < 7) return `${days} days ago`
  const weeks = Math.round(days / 7)
  if (weeks === 1) return 'last week'
  if (weeks < 5) return `${weeks} weeks ago`
  const months = Math.round(days / 30)
  return months === 1 ? 'last month' : `${months} months ago`
}

export function progressFor(game: Game, activity: GameActivity) {
  return { hours: estimateHours(game), playedMs: activity.playedMs }
}
