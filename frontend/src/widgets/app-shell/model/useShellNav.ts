import { useQuery } from '@tanstack/react-query'
import { useSyncExternalStore } from 'react'
import { useCurrentPlay } from '@/entities/game'
import { PLAY_ASK, resumable } from '@/features/play'
import { AHEAD_MS } from '@/shared/api/cache'
import { demoApi } from '@/shared/api/demo'
import { gamesApi } from '@/shared/api/games'
import type { User } from '@/shared/api/types'

const DOCK_QUERY = '(max-width: 639px) and (min-height: 501px)'

function subscribeDock(changed: () => void) {
  if (typeof window.matchMedia !== 'function') return () => {}
  const media = window.matchMedia(DOCK_QUERY)
  media.addEventListener?.('change', changed)
  return () => media.removeEventListener?.('change', changed)
}

function isDock() {
  return typeof window.matchMedia === 'function' && window.matchMedia(DOCK_QUERY).matches
}

// Portrait phone uses the bottom dock; landscape phone, tablet and desktop use the top bar.
export function useDockMode(): boolean {
  return useSyncExternalStore(subscribeDock, isDock, () => false)
}

// The guest showcase is a service of its own, shown only when it answers with at least one game.
export function useShowDemo(user: User | null | undefined): boolean {
  const demo = useQuery({
    queryKey: ['demo-catalog'],
    queryFn: demoApi.list,
    enabled: user === null,
    retry: false,
    staleTime: 60_000,
  })
  return user === null && (demo.data?.games.length ?? 0) > 0
}

export interface ResumeTarget {
  gameId: string
  name: string
  connected: boolean
  local: boolean
}

export function useResumeTarget(user: User | null | undefined): ResumeTarget | null {
  const play = useCurrentPlay()
  const stored = user ? resumable() : null
  const gameId = play?.gameId ?? stored?.gameId
  // Shares the catalog cache with Library/Account so Resume can name the game without extra calls.
  const catalog = useQuery({
    queryKey: ['catalog'],
    queryFn: gamesApi.list,
    enabled: !!gameId,
    staleTime: AHEAD_MS,
  })
  if (!gameId) return null
  const name = catalog.data?.games.find((g) => g.id === gameId)?.name ?? ''
  if (play) {
    return {
      gameId: play.gameId,
      name,
      connected: play.connected,
      local: stored?.gameId === play.gameId,
    }
  }
  return { gameId, name, connected: false, local: true }
}

// Re-tapping the currently open section scrolls its inner scroll area back to the top.
export function scrollActivePaneToTop() {
  const pane = document.querySelector<HTMLElement>('[data-pad-scroll]')
  if (!pane || pane.scrollTop === 0) return
  const reduced =
    typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
  pane.scrollTo({ top: 0, behavior: reduced ? 'auto' : 'smooth' })
}

export { PLAY_ASK }
