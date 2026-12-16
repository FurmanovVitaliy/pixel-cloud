import { useEffect, useState } from 'react'
import { setHaptics } from './feel'
import { parseProfile, type Layout, type TouchProfile } from './layout'

// The browser's copy of the player's touch layouts: the overlay draws from it at once, before
// the server answers, and a guest keeps their layouts only here.
const PROFILE_KEY = 'pixelcloud.touch-layouts'

export function loadLocalProfile(): TouchProfile {
  try {
    const raw = localStorage.getItem(PROFILE_KEY)
    return parseProfile(raw ? JSON.parse(raw) : null)
  } catch {
    return parseProfile(null)
  }
}

export function saveLocalProfile(profile: TouchProfile) {
  try {
    localStorage.setItem(PROFILE_KEY, JSON.stringify(profile))
  } catch {
    // Without storage the layouts last as long as the page.
  }
}

export type TouchProfileState = {
  profile: TouchProfile
  layout: Layout
  save: (profile: TouchProfile) => void
}

// useTouchProfile: the player's touch layouts and the one in play.
export function useTouchProfile(): TouchProfileState {
  const [profile, setProfile] = useState(loadLocalProfile)
  useEffect(() => setHaptics(profile.haptics), [profile.haptics])
  const save = (next: TouchProfile) => {
    setProfile(next)
    saveLocalProfile(next)
  }
  return { profile, layout: profile.layouts[profile.active]!, save }
}
