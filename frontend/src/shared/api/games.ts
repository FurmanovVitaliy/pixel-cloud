import { request } from './client'
import type {
  Catalog,
  CurrentPlay,
  GameAccess,
  IceServerReply,
  Mode,
  PlayerEnv,
  PlayerStats,
  SteamAchievements,
  SteamGamePlaytime,
  SteamLibrary,
} from './types'

// IGDB returns protocol-relative image URLs.
export const absoluteUrl = (url: string) => (url.startsWith('//') ? `https:${url}` : url)

// IGDB image URLs name their size; t_screenshot_huge is 1280×720. Steam keeps each screenshot in two
// sizes, and the small one stands for t_screenshot_med: a tenth of the bytes.
export const sized = (url: string, size: string) => {
  const full = absoluteUrl(url).replace(/\/t_[a-z0-9_]+\//, `/t_${size}/`)
  return size === 'screenshot_med' ? full.replace(/(\/ss_[0-9a-z]+)\.1920x1080\./, '$1.600x338.') : full
}

// grpc-gateway leaves out an enum at its zero value: no mode is the circle mode.
const modeOf = (mode?: Mode): Mode => mode ?? 'MODE_CIRCLE'

function parseSteam(raw?: SteamLibraryReply): SteamLibrary | undefined {
  if (!raw) return undefined
  let playtime: Record<string, SteamGamePlaytime> | undefined
  if (raw.playtime) {
    playtime = {}
    for (const [id, entry] of Object.entries(raw.playtime)) {
      const lastMs = Number(entry.lastPlayedAtMs ?? 0)
      playtime[id] = {
        playedMs: Number(entry.playedMs ?? 0),
        lastPlayedAt: lastMs > 0 ? new Date(lastMs) : null,
      }
    }
  }
  return {
    linked: !!raw.linked,
    visible: !!raw.visible,
    ownedGameIds: raw.ownedGameIds,
    refreshedAt: raw.refreshedAt,
    unavailable: !!raw.unavailable,
    achievementsSupported: raw.achievementsSupported,
    playtime,
  }
}

export const gamesApi = {
  // The library, with the system's mode and, in the steam mode, the player's Steam games.
  list: () =>
    request<CatalogReply>('/games').then((r): Catalog => ({
      games: r.games ?? [],
      mode: modeOf(r.mode),
      steam: parseSteam(r.steam),
    })),
  get: (id: string) =>
    request<GameAccessReply>(`/games/${encodeURIComponent(id)}`).then((r): GameAccess => ({
      game: r.game,
      mode: modeOf(r.mode),
      steam: parseSteam(r.steam),
    })),
  // Only request personal achievements when the player opens that game's achievements.
  achievements: (id: string, signal: AbortSignal) =>
    request<{ achievements?: SteamAchievements }>(`/games/${encodeURIComponent(id)}?includeAchievements=true`, {
      signal,
    }).then((r) => r.achievements ?? null),
  // Asks Steam again which games the player owns.
  refreshSteam: () =>
    request<SteamLibraryReply>('/games/steam/refresh', { method: 'POST', body: {} }).then((r) => parseSteam(r)!),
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
      gamePlayedMs: r.gamePlayedMs
        ? Object.fromEntries(Object.entries(r.gamePlayedMs).map(([id, ms]) => [id, Number(ms ?? 0)]))
        : undefined,
    })),
  iceServers: () => request<{ iceServers?: IceServerReply[] }>('/play/ice-servers').then((r) => r.iceServers ?? []),
}

// The game's page in the Steam store.
export const steamStoreUrl = (appId: number) => `https://store.steampowered.com/app/${appId}/`

type Int = string | number
interface SteamLibraryReply {
  linked?: boolean
  visible?: boolean
  ownedGameIds?: string[]
  refreshedAt?: string
  unavailable?: boolean
  achievementsSupported?: boolean
  playtime?: Record<string, { playedMs?: Int; lastPlayedAtMs?: Int }>
}
interface CatalogReply {
  games?: Catalog['games']
  mode?: Mode
  steam?: SteamLibraryReply
}
interface GameAccessReply {
  game: GameAccess['game']
  mode?: Mode
  steam?: SteamLibraryReply
}
interface StatsReply {
  playedMs?: Int
  hostedMs?: Int
  sessions?: Int
  favoriteGameId?: string
  last?: { gameId?: string; playedMs?: Int; endedAtMs?: Int }
  guests?: Int
  points?: Int
  badges?: { id?: string; progress?: Int; goal?: Int; earned?: boolean; reward?: Int }[]
  gamePlayedMs?: Record<string, Int>
}
