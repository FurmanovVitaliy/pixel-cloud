import { useEffect, useState } from 'react'
import { touchApi } from '@/shared/api/touch'
import { setHaptics } from '@/shared/pad/feel'
import { parseProfile, type Layout, type TouchProfile } from '../lib/layout'

// The browser's copy of the player's touch layouts: the overlay draws from it at once, before
// the server answers, and a guest keeps their layouts only here.
const PROFILE_KEY = 'pixelcloud.touch-layouts'
// Set while the browser holds a change the server has not taken (it was away, or the player
// offline): the next page sends it rather than take the server's older copy.
const PENDING_KEY = 'pixelcloud.touch-layouts.pending'

function read(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function write(key: string, value: string | null) {
  try {
    if (value === null) localStorage.removeItem(key)
    else localStorage.setItem(key, value)
  } catch {
    // Without storage the layouts last as long as the page.
  }
}

function loadLocalProfile(): TouchProfile {
  try {
    const raw = read(PROFILE_KEY)
    return parseProfile(raw ? JSON.parse(raw) : null)
  } catch {
    return parseProfile(null)
  }
}

// push sends the profile to the server; a failure leaves it pending for the next page.
async function push(profile: TouchProfile): Promise<void> {
  write(PENDING_KEY, '1')
  try {
    await touchApi.set(JSON.stringify(profile))
    write(PENDING_KEY, null)
  } catch {
    // Kept here and sent again next time.
  }
}

// syncProfile brings the browser's copy and the server's together once a page opens: a change
// the server has not taken goes up, otherwise the server's copy (from another device) comes down.
// A first login sends what the browser kept before it. It gives the profile to draw, or null when
// the browser's copy stands.
export async function syncProfile(): Promise<TouchProfile | null> {
  const local = read(PROFILE_KEY)
  if (read(PENDING_KEY) && local) {
    await push(loadLocalProfile())
    return null
  }
  const remote = await touchApi.get()
  if (!remote) {
    if (local) await push(loadLocalProfile())
    return null
  }
  const profile = parseProfile(JSON.parse(remote))
  write(PROFILE_KEY, JSON.stringify(profile))
  return profile
}

// keepProfile keeps a changed profile in the browser and, for a logged-in player, on the server.
export function keepProfile(profile: TouchProfile, account: boolean): Promise<void> {
  write(PROFILE_KEY, JSON.stringify(profile))
  return account ? push(profile) : Promise.resolve()
}

export type TouchProfileState = {
  profile: TouchProfile
  layout: Layout
  save: (profile: TouchProfile) => void
}

// useTouchProfile: the player's touch layouts and the one in play. A logged-in player's are kept
// on the server too (account), and follow them to every device.
export function useTouchProfile(account: boolean): TouchProfileState {
  const [profile, setProfile] = useState(loadLocalProfile)
  useEffect(() => setHaptics(profile.haptics), [profile.haptics])
  useEffect(() => {
    if (!account) return
    let live = true
    syncProfile().then(
      (p) => live && p && setProfile(p),
      () => {},
    )
    return () => {
      live = false
    }
  }, [account])
  const save = (next: TouchProfile) => {
    setProfile(next)
    void keepProfile(next, account)
  }
  return { profile, layout: profile.layouts[profile.active]!, save }
}
