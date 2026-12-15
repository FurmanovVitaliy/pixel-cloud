import type { IceServerReply } from '../play/ice'
import { request } from './client'
import type { Game, PlayerEnv } from './types'

interface DemoCatalog {
  games: Game[]
  sessionSeconds: number
}

interface DemoBindReply {
  success?: boolean
  sessionId: string
  demoToken: string
  expiresAtMs?: string | number
}

// The guest showcase is a service of its own behind the site (/demo/api): no account, no
// cookies; the session's token is the visitor's only proof.
export const demoApi = {
  list: () =>
    request<{ games?: Game[]; sessionSeconds?: string | number }>('/demo/api/catalog').then((r): DemoCatalog => ({
      games: r.games ?? [],
      sessionSeconds: Number(r.sessionSeconds ?? 300),
    })),
  play: (gameId: string, playerEnv: PlayerEnv) =>
    request<DemoBindReply>('/demo/api/play', {
      method: 'POST',
      body: { gameId, playerEnv },
    }).then((r) => ({
      sessionId: r.sessionId,
      demoToken: r.demoToken,
      expiresAtMs: Number(r.expiresAtMs ?? 0),
    })),
  endPlay: (sessionId: string, demoToken: string) =>
    request<object>('/demo/api/end', {
      method: 'POST',
      body: { sessionId, demoToken },
    }),
  iceServers: () => request<{ iceServers?: IceServerReply[] }>('/demo/api/ice-servers').then((r) => r.iceServers ?? []),
}
