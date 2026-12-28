import { useMutation, useQueryClient } from '@tanstack/react-query'
import { authApi } from '@/shared/api/auth'
import { forgetKeys } from '@/entities/keys'

export function useLogout() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => authApi.logout().catch(() => undefined),
    onSettled: () => {
      queryClient.setQueryData(['me'], null)
      queryClient.removeQueries({ queryKey: ['sessions'] })
      // The keys opened in this tab are the player's who leaves.
      forgetKeys()
    },
  })
}
