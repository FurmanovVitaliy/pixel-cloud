// Shapes of the gateway's JSON, written by hand after the proto files. grpc-gateway sends
// lowerCamelCase fields and enums as strings, and includes empty fields.

type Role = 'USER' | 'ADMIN'

export interface User {
  email: string
  username: string
  avatarUrl: string
  role: Role
  // The linked Steam account (SteamID64); empty when none.
  steamId?: string
  // The email is confirmed. The gateway leaves a false out, so only true counts.
  emailVerified?: boolean
}

export interface LoginResponse {
  user: User
  sessionId: string
  accessTokenExpiresAt: string
  refreshTokenExpiresAt: string
  message: string
}

type SessionStatus = 'SESSION_ACTIVE' | 'SESSION_EXPIRED' | 'SESSION_REVOKED'

export interface AuthSession {
  sessionId: string
  // The country auth resolved when the session was opened; absent when unknown.
  // The address, the user agent and the city are not kept.
  country?: string
  device: string
  appName: string
  status: SessionStatus
  createdAt: string
  lastActivity: string
}

export interface Game {
  id: string
  name: string
  url: string
  posterUrl: string
  platform: string
  rating: number
  summary: string
  trailers: string[]
  screenshots: string[]
  genres: string[]
  // The release year; 0 when unknown.
  releaseDate: number
  ageRating: string
  publisher: string
  developer: string
  // The Steam app id, in the steam mode only.
  steamAppId?: number
  // IGDB estimates. Missing or zero values mean there is no estimate for that play style.
  timeToBeat?: { mainSeconds?: number; extrasSeconds?: number; completeSeconds?: number }
  // Transparent title logo URL (e.g. from SteamGridDB), when populated by the hub.
  logoUrl?: string
}

// The system's one mode, chosen by the owner: circle — every game is open to every
// player; steam — a player plays the games their own Steam account owns.
export type Mode = 'MODE_CIRCLE' | 'MODE_STEAM'

export interface SteamGamePlaytime {
  playedMs: number
  lastPlayedAt: Date | null
}

// What the hub knows of the logged-in player's Steam games, in the steam mode.
export interface SteamLibrary {
  linked: boolean
  // The profile shows its games; when it does not, which ones the player owns is unknown.
  visible: boolean
  ownedGameIds?: string[]
  // Unix seconds as a string (int64); "0" when Steam was never asked.
  refreshedAt?: string
  // Steam did not answer.
  unavailable: boolean
  achievementsSupported?: boolean
  // Steam playtime and last-played time per library game id, when reported.
  playtime?: Record<string, SteamGamePlaytime>
}

export interface SteamAchievements {
  total: number
  unlocked?: number
  items?: SteamAchievement[]
}

export interface SteamAchievement {
  name: string
  // Missing when Steam keeps it secret.
  description?: string
  unlocked?: boolean
  // Unix seconds.
  unlockedAt?: number
  icon?: string
  iconLocked?: string
  // Percent of the game's players who have it.
  rarity?: number
}

export interface Catalog {
  games: Game[]
  mode: Mode
  steam?: SteamLibrary
}

export interface GameAccess {
  game: Game
  mode: Mode
  steam?: SteamLibrary
}

export interface PlayerEnv {
  platform: 'PLATFORM_WEB'
  displayWidth: number
  displayHeight: number
  inputType: 'INPUT_GAMEPAD'
  inputVendor: string
  inputProduct: string
}

export interface OkResponse {
  success: boolean
  message: string
}

// The player's own stats and points. Times are in milliseconds.
export interface PlayerStats {
  playedMs: number
  hostedMs: number
  sessions: number
  favoriteGameId: string
  last: { gameId: string; playedMs: number; endedAt: Date } | null
  // Other players who played on the stations the player installed.
  guests: number
  points: number
  badges: Badge[]
  // Total time connected to each game on PixelCloud, keyed by game id.
  gamePlayedMs?: Record<string, number>
}

export interface Badge {
  id: string
  progress: number
  goal: number
  earned: boolean
  // Pixels the badge gives once earned.
  reward: number
}

// What GET /play/ice-servers gives: STUN servers and, when the hub has one, the VPS's relay
// with a password of the player's own that lasts a day.
export interface IceServerReply {
  urls?: string[]
  username?: string
  credential?: string
}

// The logged-in player's play session (GET /play/current).
export interface CurrentPlay {
  gameId: string
  // A browser of the player is in the session now; otherwise it is paused.
  connected: boolean
  loginSessionId: string
}
