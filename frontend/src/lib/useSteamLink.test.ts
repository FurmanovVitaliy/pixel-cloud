import { expect, it } from 'vitest'
import { steamSignIn } from './useSteamLink'

it('passes on the address of Steam sign-in', () => {
  const url =
    'https://steamcommunity.com/openid/login?openid.mode=checkid_setup&openid.return_to=https%3A%2F%2Fexample.com'
  expect(steamSignIn(url)).toBe(url)
})

// The page goes wherever the answer says: only Steam's sign-in may be that place.
it('refuses any other address', () => {
  for (const url of [
    'javascript:alert(1)',
    'https://evil.example/openid/login',
    'https://steamcommunity.com.evil.example/openid/login',
    'http://steamcommunity.com/openid/login',
    'https://steamcommunity.com/profiles/1',
    'not a url',
  ])
    expect(() => steamSignIn(url), url).toThrow()
})
