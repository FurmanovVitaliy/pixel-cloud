import type { Game, Mode, SteamLibrary } from '@/shared/api/types'

// Whether the player may start a game, and if not, why. In the circle mode every
// game is open. In the steam mode a game is the player's when their linked Steam account owns
// it; when Steam did not answer, the Steam client decides at the start.
export type PlayState = 'open' | 'owned' | 'not-owned' | 'unlinked' | 'hidden' | 'unknown'

export function playState(game: Game, mode: Mode, steam?: SteamLibrary): PlayState {
  if (mode !== 'MODE_STEAM') return 'open'
  if (!steam?.linked) return 'unlinked'
  if (steam.unavailable) return 'unknown'
  if (!steam.visible) return 'hidden'
  return (steam.ownedGameIds ?? []).includes(game.id) ? 'owned' : 'not-owned'
}

// A game the player can press Play on; an unknown one too, for Steam checks it itself.
export const canPlay = (state: PlayState) => state === 'open' || state === 'owned' || state === 'unknown'

// Whether Steam tells which games are the player's.
export const steamTells = (steam?: SteamLibrary) => !!steam?.linked && steam.visible && !steam.unavailable

// When Steam was last asked, or null.
export function refreshedAt(steam?: SteamLibrary): Date | null {
  const seconds = Number(steam?.refreshedAt ?? 0)
  return seconds > 0 ? new Date(seconds * 1000) : null
}

// "5 min ago" and the like, for the line under the library.
export function ago(when: Date, now: Date = new Date()): string {
  const minutes = Math.max(0, Math.round((now.getTime() - when.getTime()) / 60000))
  if (minutes < 1) return 'just now'
  if (minutes < 60) return `${minutes} min ago`
  const hours = Math.round(minutes / 60)
  return hours < 24 ? `${hours} h ago` : when.toLocaleDateString()
}
