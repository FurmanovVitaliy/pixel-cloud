import { useQueryClient } from '@tanstack/react-query'
import { useRef } from 'react'
import { FRESH_MS } from '@/shared/api/cache'
import { gamesApi, sized } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { preloadPage } from '@/shared/lib/preload'

// Fetching a game page ahead of the press: its code, its data and the first screenshot, so the
// cover lands on a page that is already whole. A focus has to stay a moment (the pad walks
// past covers fast) and a hover too; a press starts at once.
const DWELL_MS = 150

const pictures = new Set<string>()

function preloadPicture(url: string) {
  if (pictures.has(url)) return
  pictures.add(url)
  const img = new Image()
  img.decoding = 'async'
  img.src = url
  void img.decode().catch(() => {})
}

export function useGameIntent(game: Game) {
  const queryClient = useQueryClient()
  const timer = useRef(0)
  const go = () => {
    window.clearTimeout(timer.current)
    preloadPage('/game/')
    void queryClient.prefetchQuery({
      queryKey: ['game', game.id],
      queryFn: () => gamesApi.get(game.id),
      staleTime: FRESH_MS,
    })
    const shot = game.screenshots?.[0]
    if (shot) preloadPicture(sized(shot, 'screenshot_huge'))
  }
  const soon = () => {
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(go, DWELL_MS)
  }
  const never = () => window.clearTimeout(timer.current)
  return { onFocus: soon, onPointerEnter: soon, onBlur: never, onPointerLeave: never, onPointerDown: go }
}
