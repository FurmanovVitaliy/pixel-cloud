import { useQuery } from '@tanstack/react-query'
import { authApi } from '@/shared/api/auth'
import { isUnauthenticated } from '@/shared/api/client'
import type { User } from '@/shared/api/types'

// Whether the last visit ended logged in. The login itself is a cookie a script cannot see, and the home
// page is the player's or a guest's by it: this lets the player's data be asked for beside the login.
const SIGNED_IN = 'pixelcloud.signed-in'

function remember(user: User | null) {
  try {
    if (user) localStorage.setItem(SIGNED_IN, '1')
    else localStorage.removeItem(SIGNED_IN)
  } catch {
    // Without storage the data is asked for after the login, a trip later.
  }
  return user
}

export function wasSignedIn() {
  try {
    return localStorage.getItem(SIGNED_IN) !== null
  } catch {
    return false
  }
}

// useMe answers who is logged in: a user, null for nobody, undefined while asking. A
// failure other than 401 (gateway down, an older gateway without /auth/me) also counts as
// nobody, so that pages do not wait forever; error tells them apart.
export const meQuery = {
  queryKey: ['me'],
  queryFn: () =>
    authApi.me().then(remember, (err: unknown) => {
      if (isUnauthenticated(err)) return remember(null)
      throw err
    }),
  staleTime: 60_000,
}

export function useMe(): { user: User | null | undefined; error: unknown } {
  const { data, error } = useQuery(meQuery)
  return { user: error ? null : data, error }
}
