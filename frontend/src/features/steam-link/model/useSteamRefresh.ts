import { useMutation, useQueryClient } from '@tanstack/react-query'
import { gamesApi } from '@/shared/api/games'
import type { Catalog } from '@/shared/api/types'

// Asks Steam for the player's games again and puts the answer into the catalog.
export function useSteamRefresh() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: gamesApi.refreshSteam,
    onSuccess: (lib) => queryClient.setQueryData<Catalog>(['catalog'], (c) => (c ? { ...c, steam: lib } : c)),
  })
}
