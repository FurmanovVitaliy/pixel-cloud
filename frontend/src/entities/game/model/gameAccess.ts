import { useQuery, useQueryClient } from '@tanstack/react-query'
import { AHEAD_MS } from '@/shared/api/cache'
import { gamesApi } from '@/shared/api/games'
import type { Catalog } from '@/shared/api/types'

// useGameAccess is one game and whether the player may play it. The library already has the game: it
// is painted on the first frame instead of waiting on the detail request and landing on a spinner.
export function useGameAccess(id: string, enabled = true) {
  const queryClient = useQueryClient()
  return useQuery({
    queryKey: ['game', id],
    queryFn: () => gamesApi.get(id),
    staleTime: AHEAD_MS,
    enabled,
    placeholderData: () => {
      const catalog = queryClient.getQueryData<Catalog>(['catalog'])
      const listed = catalog?.games.find((item) => item.id === id)
      return listed && catalog ? { game: listed, mode: catalog.mode, steam: catalog.steam } : undefined
    },
  })
}
