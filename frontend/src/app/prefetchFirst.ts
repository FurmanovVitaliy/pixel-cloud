import type { QueryClient } from '@tanstack/react-query'
import { FRESH_MS } from '@/shared/api/cache'
import { gamesApi } from '@/shared/api/games'
import { catalogQuery, currentPlayQuery, sessionsQuery, statsQuery } from '@/shared/api/queries'
import { meQuery, wasSignedIn } from '@/entities/viewer'

// The site's first page asks who is logged in and for its data only once its file is here and it
// renders, and its data only once the login is known: three trips to the hub one after another.
// They are asked for at the start instead, beside the file: the page finds them in the cache, or
// on their way. A visitor who is not logged in gets 401s, as the page itself would; the home page, which
// has a guest's side too, asks early only for one who was logged in the last time.
export function prefetchFirst(queryClient: QueryClient, path: string) {
  void queryClient.prefetchQuery(meQuery)
  const fresh = { staleTime: FRESH_MS }
  const home = path === '/' && wasSignedIn()
  const game = /^\/game\/([^/]+)$/.exec(path)?.[1]
  if (home || path === '/library' || path === '/account') void queryClient.prefetchQuery({ ...catalogQuery, ...fresh })
  if (home || path === '/library') void queryClient.prefetchQuery({ ...currentPlayQuery, ...fresh })
  if (path === '/account') void queryClient.prefetchQuery({ ...sessionsQuery, ...fresh })
  if (home || path === '/account') void queryClient.prefetchQuery({ ...statsQuery, ...fresh })
  if (game)
    void queryClient.prefetchQuery({
      queryKey: ['game', decodeURIComponent(game)],
      queryFn: () => gamesApi.get(decodeURIComponent(game)),
      ...fresh,
    })
}
