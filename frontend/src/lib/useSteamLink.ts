import { useMutation } from '@tanstack/react-query'
import { authApi } from '../api/auth'

// useSteamLink sends the browser to Steam's sign-in page; Steam brings it back to the account
// page.
export function useSteamLink() {
  return useMutation({
    mutationFn: authApi.steamLink,
    onSuccess: (url) => window.location.assign(url),
  })
}
