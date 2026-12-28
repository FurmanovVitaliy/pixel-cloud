import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useSyncExternalStore, type RefObject } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { useCurrentPlay } from '@/entities/game'
import { PLAY_ASK, resumable } from '@/features/play'
import { AHEAD_MS } from '@/shared/api/cache'
import { catalogQuery, demoCatalogQuery } from '@/shared/api/queries'
import { reducedMotion } from '@/shared/lib/reducedMotion'
import { usePad } from '@/shared/pad/bindings'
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
    ...demoCatalogQuery,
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
}

export function useResumeTarget(user: User | null | undefined): ResumeTarget | null {
  const play = useCurrentPlay()
  const stored = user ? resumable() : null
  const gameId = play?.gameId ?? stored?.gameId
  // Shares the catalog cache with Library/Account so Resume can name the game without extra calls.
  const catalog = useQuery({
    ...catalogQuery,
    enabled: !!gameId,
    staleTime: AHEAD_MS,
  })
  if (!gameId) return null
  const name = catalog.data?.games.find((g) => g.id === gameId)?.name ?? ''
  if (play) {
    return { gameId: play.gameId, name, connected: play.connected }
  }
  return { gameId, name, connected: false }
}

// LB and RB go through the site's sections, round from the last to the first. A page that is no section, such
// as a game, has the first one after it and the last one before it. It says whether there is anywhere to go.
export function useSectionButtons(bar: RefObject<HTMLElement | null>, sections: string[]): boolean {
  const { pathname, search, hash } = useLocation()
  const views = useRef(new Map<string, string>())
  const navigate = useNavigate()
  // The section asked for while its page is still on its way: fast presses go on from there.
  const asked = useRef<string | null>(null)
  useEffect(() => {
    asked.current = null
  }, [pathname])
  const go = (by: 1 | -1) => {
    const at = sections.indexOf(asked.current ?? pathname)
    const next = at < 0 ? (by > 0 ? 0 : sections.length - 1) : (at + by + sections.length) % sections.length
    asked.current = sections[next]!
    if (pathname === '/library' || pathname === '/details') views.current.set(pathname, search + hash)
    const target = sections[next]!
    void navigate(target + (views.current.get(target) ?? ''))
  }
  const elsewhere = sections.some((to) => to !== pathname)
  usePad(bar, elsewhere ? { lb: () => go(-1), rb: () => go(1) } : null)
  return elsewhere
}

// Re-tapping the currently open section scrolls its inner scroll area back to the top.
export function scrollActivePaneToTop() {
  const pane = document.querySelector<HTMLElement>('[data-pad-scroll]')
  if (!pane || pane.scrollTop === 0) return
  pane.scrollTo({ top: 0, behavior: reducedMotion() ? 'auto' : 'smooth' })
}

export { PLAY_ASK }
