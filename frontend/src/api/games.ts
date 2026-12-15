import type { CurrentPlay } from '../play/currentPlay'
import { request } from './client'
import type { IceServerReply } from '../play/ice'
import type { Catalog, GameAccess, Mode, PlayerEnv, PlayerStats, SteamLibrary } from './types'

// IGDB returns protocol-relative image URLs.
export const absoluteUrl = (url: string) => (url.startsWith('//') ? `https:${url}` : url)

// IGDB image URLs name their size; t_screenshot_huge is 1280×720.
export const sized = (url: string, size: string) => absoluteUrl(url).replace(/\/t_[a-z0-9_]+\//, `/t_${size}/`)

// grpc-gateway leaves out an enum at its zero value: no mode is the circle mode.
const modeOf = (mode?: Mode): Mode => mode ?? 'MODE_CIRCLE'

export const gamesApi = {
  // The library, with the system's mode and, in the steam mode, the player's Steam games.
  list: () =>
    request<Partial<Catalog>>('/games').then((r): Catalog => ({
      games: r.games ?? [],
      mode: modeOf(r.mode),
      steam: r.steam,
    })),
  get: (id: string) =>
    request<Partial<GameAccess> & { game: GameAccess['game'] }>(`/games/${encodeURIComponent(id)}`).then(
      (r): GameAccess => ({ game: r.game, mode: modeOf(r.mode), steam: r.steam }),
    ),
  // Asks Steam again which games the player owns.
  refreshSteam: () => request<SteamLibrary>('/games/steam/refresh', { method: 'POST', body: {} }),
  // The player is identified by the cookies.
  play: (gameId: string, playerEnv: PlayerEnv) =>
    request<{ success: boolean; sessionId: string }>('/play', {
      method: 'POST',
      body: { gameId, playerEnv },
    }),
  // The servers a connection to the station goes through, for the logged-in player.
  // The player's own play session, if any.
  current: () =>
    request<{ active?: boolean; gameId?: string; connected?: boolean; loginSessionId?: string }>('/play/current').then(
      (r): CurrentPlay | null =>
        r.active && r.gameId
          ? { gameId: r.gameId, connected: !!r.connected, loginSessionId: r.loginSessionId ?? '' }
          : null,
    ),
  // Ends the player's own session of the game, so another can start at once.
  endPlay: (gameId: string) => request<object>('/play/end', { method: 'POST', body: { gameId } }),
  // The player's own play and hosting stats. grpc-gateway sends int64 as strings and
  // leaves out zeros.
  stats: () =>
    request<StatsReply>('/play/stats').then((r): PlayerStats => ({
      playedMs: Number(r.playedMs ?? 0),
      hostedMs: Number(r.hostedMs ?? 0),
      sessions: Number(r.sessions ?? 0),
      favoriteGameId: r.favoriteGameId ?? '',
      last: r.last?.gameId
        ? {
            gameId: r.last.gameId,
            playedMs: Number(r.last.playedMs ?? 0),
            endedAt: new Date(Number(r.last.endedAtMs ?? 0)),
          }
        : null,
      guests: Number(r.guests ?? 0),
      points: Number(r.points ?? 0),
      badges: (r.badges ?? []).map((b) => ({
        id: b.id ?? '',
        progress: Number(b.progress ?? 0),
        goal: Number(b.goal ?? 0),
        earned: !!b.earned,
        reward: Number(b.reward ?? 0),
      })),
    })),
  iceServers: () => request<{ iceServers?: IceServerReply[] }>('/play/ice-servers').then((r) => r.iceServers ?? []),
}

// The game's page in the Steam store.
export const steamStoreUrl = (appId: number) => `https://store.steampowered.com/app/${appId}/`

type Int = string | number
interface StatsReply {
  playedMs?: Int
  hostedMs?: Int
  sessions?: Int
  favoriteGameId?: string
  last?: { gameId?: string; playedMs?: Int; endedAtMs?: Int }
  guests?: Int
  points?: Int
  badges?: { id?: string; progress?: Int; goal?: Int; earned?: boolean; reward?: Int }[]
}
