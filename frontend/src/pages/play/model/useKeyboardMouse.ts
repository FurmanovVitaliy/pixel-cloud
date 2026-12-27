import { useEffect, useRef, type RefObject } from 'react'
import { startKeyboardMouse } from '@/features/play'

type Send = Parameters<typeof startKeyboardMouse>[0]['send']

// useKeyboardMouse gives the keys and the mouse to the game while active is true (the game streams
// and nothing is open over it). The menu opening over the game lets go of every held key.
// The returned ref is whether they are the game's now, read between renders.
export function useKeyboardMouse(opts: {
  video: RefObject<HTMLVideoElement | null>
  tv: boolean
  send: Send
  active: boolean
  menu: boolean
}) {
  const { video, tv, send, active, menu } = opts
  const keysToGame = useRef(active)
  useEffect(() => {
    keysToGame.current = active
  }, [active])
  const keysMouse = useRef<ReturnType<typeof startKeyboardMouse> | null>(null)
  useEffect(() => {
    const target = video.current
    if (!target || tv) return
    const km = startKeyboardMouse({ send, target, active: () => keysToGame.current })
    keysMouse.current = km
    return () => {
      km.stop()
      keysMouse.current = null
    }
  }, [send, tv, video])
  useEffect(() => {
    if (menu) keysMouse.current?.release()
  }, [menu])
  return keysToGame
}
