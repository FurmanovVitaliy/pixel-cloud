import { useMutation } from '@tanstack/react-query'
import { authApi } from '@/shared/api/auth'

// Steam's OpenID sign-in, where the gateway sends the player to link their account.
const STEAM_SIGN_IN = 'https://steamcommunity.com/openid/'

// steamSignIn passes on only an address on Steam's sign-in: whatever the gateway answers, the page
// never sends the player elsewhere (another site, a javascript: address).
export function steamSignIn(url: string): string {
  let parsed: URL
  try {
    parsed = new URL(url)
  } catch {
    throw new Error('the Steam sign-in address is not one')
  }
  if (!parsed.href.startsWith(STEAM_SIGN_IN)) throw new Error('the Steam sign-in address is not on Steam')
  return parsed.href
}

// useSteamLink sends the browser to Steam's sign-in page; Steam brings it back to the account
// page.
export function useSteamLink() {
  return useMutation({
    mutationFn: () => authApi.steamLink().then(steamSignIn),
    onSuccess: (url) => window.location.assign(url),
  })
}
