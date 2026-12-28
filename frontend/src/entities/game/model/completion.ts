import type { Game, PlayerStats, SteamLibrary } from '@/shared/api/types'

// Fallback for older catalogs. These are estimates for specific Steam apps, in hours.
// A genre alone is not enough to give a game a completion time.
const REFERENCE_HLTB: Record<number, readonly [number, number, number]> = {
  20920: [24, 35, 56], // The Witcher 2
  105600: [51, 96, 215], // Terraria
  108600: [38, 89, 190], // Project Zomboid
  242760: [16.5, 26.5, 49], // The Forest
  292030: [51.5, 103.5, 173], // The Witcher 3
  367520: [27, 42, 64.5], // Hollow Knight
  870780: [12, 18.5, 27], // Control
  892970: [77, 121, 172], // Valheim
  990080: [26.5, 46.5, 69.5], // Hogwarts Legacy
  1145360: [22.5, 49, 95.5], // Hades
  1172620: [35, 88, 245], // Sea of Thieves
  1293830: [12.5, 44, 126], // Forza Horizon 4
  1326470: [16, 25.5, 40.5], // Sons Of The Forest
  1551360: [19.5, 54, 138], // Forza Horizon 5
  1643320: [35, 64, 110], // S.T.A.L.K.E.R. 2
  2215430: [25, 46, 62], // Ghost of Tsushima
  2683150: [9, 14, 22], // Ale & Tale Tavern
  2827200: [5, 9, 15], // MIMESIS
  3527290: [4, 9, 18], // PEAK
  3949040: [4, 7, 12], // RV There Yet?
}

export function completionHours(game: Game): readonly [number, number, number] | undefined {
  const times = game.timeToBeat
  if (times && (times.mainSeconds || times.extrasSeconds || times.completeSeconds)) {
    return [(times.mainSeconds ?? 0) / 3600, (times.extrasSeconds ?? 0) / 3600, (times.completeSeconds ?? 0) / 3600]
  }
  return game.steamAppId ? REFERENCE_HLTB[game.steamAppId] : undefined
}

export interface GameActivity {
  playedMs: number
  lastPlayedAt: Date | null
}

// Steam's playtime is the player's total: it counts the hours played through PixelCloud too.
// PixelCloud's own count stands in only when Steam reports none.
export function activityFor(game: Game, stats?: PlayerStats, steam?: SteamLibrary): GameActivity {
  const steamEntry = steam?.playtime?.[game.id]
  const cloudMs = stats?.gamePlayedMs?.[game.id] ?? (stats?.last?.gameId === game.id ? stats.last.playedMs : 0)
  const playedMs = steamEntry?.playedMs || cloudMs

  const cloudLast = stats?.last?.gameId === game.id ? stats.last.endedAt : null
  const steamLast = steamEntry?.lastPlayedAt ?? null
  let lastPlayedAt: Date | null = null
  if (cloudLast && steamLast) {
    lastPlayedAt = cloudLast.getTime() >= steamLast.getTime() ? cloudLast : steamLast
  } else {
    lastPlayedAt = cloudLast ?? steamLast
  }

  return { playedMs, lastPlayedAt }
}

// When the game was last played, as one says it.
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

export function formatPlaytime(ms: number): string {
  const totalMinutes = Math.floor(ms / 60_000)
  if (totalMinutes < 1) return ms > 0 ? '< 1m' : '0m'
  const h = Math.floor(totalMinutes / 60)
  const m = totalMinutes % 60
  if (h === 0) return `${m}m`
  return `${h}h ${String(m).padStart(2, '0')}m`
}

const labels = ['Main Story', 'Main + Extras', 'Completionist']

// Each segment represents the interval between two time estimates. Never treat the clock
// as evidence that the player actually finished a quest or earned an achievement.
// Without estimates every label stands with no time (0) and no one of them is the current one.
export function timeScale(hours: readonly number[] | undefined, playedMs: number) {
  const tiers = (hours ?? []).flatMap((end, i) => (end > 0 ? [{ end, label: labels[i] }] : []))
  if (!tiers.length)
    return {
      tiers: labels.map((label) => ({ end: 0, label })),
      active: -1,
      percent: 0,
      summary: (playedMs > 0 ? formatPlaytime(playedMs) + ' · ' : '') + 'No estimates yet',
    }
  const played = playedMs / 3_600_000
  const next = tiers.findIndex((t) => played <= t.end)
  const active = next < 0 ? tiers.length - 1 : next
  const target = tiers[active]!
  const start = tiers[active - 1]?.end ?? 0
  const ratio = next < 0 ? 1 : (played - start) / (target.end - start)
  const percent = ((active + ratio) / tiers.length) * 100
  const pct = Math.floor((100 * played) / target.end)
  const summary =
    playedMs > 0 ? formatPlaytime(playedMs) + ' · ' + (pct || '< 1') + '% of ' + target.label : 'Not started'
  return { tiers, active, percent, summary }
}
