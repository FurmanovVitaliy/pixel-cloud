import { useQueryClient } from '@tanstack/react-query'
import { FRESH_MS } from '@/shared/api/cache'
import { catalogQuery } from '@/shared/api/queries'
import { preloadPage } from './preload'

// A link to a page: its code once the pointer or the focus is on it, and for the library its
// catalog too, so the covers are there when the page arrives.
export function usePageIntent() {
  const queryClient = useQueryClient()
  return (path: string) => {
    const go = () => {
      preloadPage(path)
      if (path.startsWith('/library')) void queryClient.prefetchQuery({ ...catalogQuery, staleTime: FRESH_MS })
    }
    return { onFocus: go, onPointerEnter: go, onPointerDown: go }
  }
}
