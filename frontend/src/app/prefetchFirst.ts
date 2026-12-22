import type { QueryClient } from '@tanstack/react-query'
import { authApi } from '@/shared/api/auth'
import { FRESH_MS } from '@/shared/api/cache'
import { gamesApi } from '@/shared/api/games'
import { meQuery } from '@/entities/viewer'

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
