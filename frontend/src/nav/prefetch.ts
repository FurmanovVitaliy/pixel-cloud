import { useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useRef } from 'react'
import { authApi } from '../api/auth'
import { gamesApi, sized } from '../api/games'
import { meQuery } from '../auth/useMe'
import type { Game } from '../api/types'
import { preloadPage } from './pages'

// Fetching a game page ahead of the press: its code, its data and the first screenshot, so the
// cover lands on a page that is already whole. A focus has to stay a moment (the pad walks
// past covers fast) and a hover too; a press starts at once.
const DWELL_MS = 150
// Fetched game data counts as fresh this long: the page's own request does not repeat it.
const FRESH_MS = 30_000
// A page takes the data asked for ahead of it (prefetchFirst) as it is for this long, rather than
// asking again the moment it mounts.
export const AHEAD_MS = 5_000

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

// A link to a page: its code once the pointer or the focus is on it, and for the library its
// catalog too, so the covers are there when the page arrives.
export function usePageIntent() {
  const queryClient = useQueryClient()
  return (path: string) => {
    const go = () => {
      preloadPage(path)
      if (path.startsWith('/library'))
        void queryClient.prefetchQuery({ queryKey: ['catalog'], queryFn: gamesApi.list, staleTime: FRESH_MS })
    }
    return { onFocus: go, onPointerEnter: go, onPointerDown: go }
  }
}

// The site's first page asks who is logged in and for its data only once its file is here and it
// renders, and its data only once the login is known: three trips to the hub one after another.
// They are asked for at the start instead, beside the file: the page finds them in the cache, or
// on their way. A visitor who is not logged in gets 401s, as the page itself would.
export function prefetchFirst(queryClient: QueryClient, path: string) {
  void queryClient.prefetchQuery(meQuery)
  const fresh = { staleTime: FRESH_MS }
  const game = /^\/game\/([^/]+)$/.exec(path)?.[1]
  if (path === '/library' || path === '/account')
    void queryClient.prefetchQuery({ queryKey: ['catalog'], queryFn: gamesApi.list, ...fresh })
  if (path === '/library')
    void queryClient.prefetchQuery({ queryKey: ['currentPlay'], queryFn: gamesApi.current, ...fresh })
  if (path === '/account') {
    void queryClient.prefetchQuery({ queryKey: ['sessions'], queryFn: authApi.sessions, ...fresh })
    void queryClient.prefetchQuery({ queryKey: ['stats'], queryFn: gamesApi.stats, ...fresh })
  }
  if (game)
    void queryClient.prefetchQuery({
      queryKey: ['game', decodeURIComponent(game)],
      queryFn: () => gamesApi.get(decodeURIComponent(game)),
      ...fresh,
    })
}
