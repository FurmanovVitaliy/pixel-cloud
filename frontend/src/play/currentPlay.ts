import { useQuery } from '@tanstack/react-query'
import { authApi } from '../api/auth'
import { gamesApi } from '../api/games'
import type { AuthSession } from '../api/types'
import { thisDevice } from '../auth/thisDevice'
import { useMe } from '../auth/useMe'
import { AHEAD_MS } from '../nav/prefetch'

// How often an open page asks again, while its tab is in sight.
export const REFRESH_MS = 30_000

export interface CurrentPlay {
  gameId: string
  // A browser of the player is in the session now; otherwise it is paused.
  connected: boolean
  loginSessionId: string
}

// playLabel is how the site names the player's session: whether it runs and on which device —
// this one, or the device auth knows the login by.
export function playLabel(play: CurrentPlay, sessions: AuthSession[] | undefined, current: string | null): string {
  const state = play.connected ? 'Playing' : 'Paused'
  if (play.loginSessionId && play.loginSessionId === current) return `${state} here`
  const device = sessions?.find((s) => s.sessionId === play.loginSessionId)?.device
  return device ? `${state} · ${device}` : state
}

// useCurrentPlay is the logged-in player's play session and its label, asked again every
// REFRESH_MS while the tab is in sight and when the player comes back to it.
export function useCurrentPlay() {
  const { user } = useMe()
  const play = useQuery({
    queryKey: ['currentPlay'],
    queryFn: gamesApi.current,
    staleTime: AHEAD_MS,
    enabled: !!user,
    refetchInterval: REFRESH_MS,
    refetchOnWindowFocus: true,
  })
  const sessions = useQuery({ queryKey: ['sessions'], queryFn: authApi.sessions, enabled: !!play.data })
  const data = play.data ?? null
  return data ? { ...data, label: playLabel(data, sessions.data, thisDevice.get()) } : null
}
