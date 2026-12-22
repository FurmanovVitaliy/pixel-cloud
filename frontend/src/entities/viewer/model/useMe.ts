import { useQuery } from '@tanstack/react-query'
import { authApi } from '@/shared/api/auth'
import { isUnauthenticated } from '@/shared/api/client'
import type { User } from '@/shared/api/types'

// useMe answers who is logged in: a user, null for nobody, undefined while asking. A
// failure other than 401 (gateway down, an older gateway without /auth/me) also counts as
// nobody, so that pages do not wait forever; error tells them apart.
export const meQuery = {
  queryKey: ['me'],
  queryFn: () =>
    authApi.me().catch((err: unknown) => {
      if (isUnauthenticated(err)) return null
      throw err
    }),
  staleTime: 60_000,
}

export function useMe(): { user: User | null | undefined; error: unknown } {
  const { data, error } = useQuery(meQuery)
  return { user: error ? null : data, error }
}
