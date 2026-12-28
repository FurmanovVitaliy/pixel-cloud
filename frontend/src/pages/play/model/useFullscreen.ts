import { useEffect, useState } from 'react'

type KeyboardLock = { lock?: () => Promise<void>; unlock?: () => void }

// useFullscreen tells whether the page is full screen. Full screen takes Esc, Tab and the like from
// the browser for the game where it can (Keyboard Lock, Chromium): the player leaves by holding Esc.
export function useFullscreen(): boolean {
  const [fullscreen, setFullscreen] = useState(false)
  useEffect(() => {
    const keyboardLock = (navigator as Navigator & { keyboard?: KeyboardLock }).keyboard
    const onChange = () => {
      const on = !!document.fullscreenElement
      setFullscreen(on)
      if (on) void keyboardLock?.lock?.().catch(() => {})
      else keyboardLock?.unlock?.()
    }
    document.addEventListener('fullscreenchange', onChange)
    return () => document.removeEventListener('fullscreenchange', onChange)
  }, [])
  return fullscreen
}

// An iPhone has no full screen for a page.
export const canFullscreen = () => document.fullscreenEnabled === true

export const toggleFullscreen = () =>
  document.fullscreenElement ? void document.exitFullscreen() : void document.documentElement.requestFullscreen()
