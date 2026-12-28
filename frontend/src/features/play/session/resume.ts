import { RECONNECT_WINDOW_MS } from '@/shared/config'
import { BITRATE } from '../rate/bitrate'
import type { StoredSession } from './session'

const KEY = 'pixelcloud.play'
const DEMO_KEY = 'pixelcloud.demo'
const BITRATE_KEY = 'pixelcloud.bitrate'

interface StoredDemoSession extends StoredSession {
  demoToken: string
  expiresAtMs: number
}

// The session survives a reload in sessionStorage: it is this tab's game.
export const sessionStore = {
  load(): StoredSession | null {
    try {
      const raw = sessionStorage.getItem(KEY)
      return raw ? (JSON.parse(raw) as StoredSession) : null
    } catch {
      return null
    }
  },
  save(s: StoredSession) {
    try {
      sessionStorage.setItem(KEY, JSON.stringify(s))
    } catch {
      // Without storage the session is only lost on reload.
    }
  },
  clear() {
    try {
      sessionStorage.removeItem(KEY)
    } catch {
      // nothing to clear
    }
  },
}

// The anonymous demo session keeps its one-time token and 5-minute expiry in this tab only.
export const demoSessionStore = {
  load(): StoredDemoSession | null {
    try {
      const raw = sessionStorage.getItem(DEMO_KEY)
      return raw ? (JSON.parse(raw) as StoredDemoSession) : null
    } catch {
      return null
    }
  },
  save(s: StoredSession) {
    const prev = demoSessionStore.load()
    const full: StoredDemoSession = {
      ...s,
      demoToken: prev && prev.sessionId === s.sessionId ? prev.demoToken : '',
      expiresAtMs: prev && prev.sessionId === s.sessionId ? prev.expiresAtMs : 0,
    }
    try {
      sessionStorage.setItem(DEMO_KEY, JSON.stringify(full))
    } catch {
      // Without storage the demo session cannot survive a reload.
    }
  },
  saveToken(sessionId: string, gameId: string, demoToken: string, expiresAtMs: number) {
    try {
      const full: StoredDemoSession = { sessionId, gameId, at: Date.now(), demoToken, expiresAtMs }
      sessionStorage.setItem(DEMO_KEY, JSON.stringify(full))
    } catch {
      // ignore storage quota errors
    }
  },
  clear() {
    try {
      sessionStorage.removeItem(DEMO_KEY)
    } catch {
      // nothing to clear
    }
  },
}

// resumable is the stored session the player can still return to, if any.
export function resumable(now = Date.now()): StoredSession | null {
  const s = sessionStore.load()
  return s && now - s.at < RECONNECT_WINDOW_MS ? s : null
}

// lastBitrate is what this tab last asked of the station: a connection soon after, again or
// after a reload, starts no higher.
export const lastBitrate = {
  load(now = Date.now()): number | undefined {
    try {
      const raw = sessionStorage.getItem(BITRATE_KEY)
      const last = raw ? (JSON.parse(raw) as { kbps: number; at: number }) : undefined
      return last && now - last.at < BITRATE.reconnectMemoryMs ? last.kbps : undefined
    } catch {
      return undefined
    }
  },
  save(kbps: number, now = Date.now()) {
    try {
      sessionStorage.setItem(BITRATE_KEY, JSON.stringify({ kbps, at: now }))
    } catch {
      // Without storage a connection starts at the station's start.
    }
  },
}

// PLAY_ASK is the history state of a button that starts the game; the player page takes it off
// the entry, so only the press itself may start a session.
export const PLAY_ASK = { play: true }

export function isPlayAsk(state: unknown): boolean {
  return typeof state === 'object' && state !== null && (state as { play?: unknown }).play === true
}
