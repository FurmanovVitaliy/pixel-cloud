import { useEffect, useRef, type RefObject } from 'react'
import { startKeyboardMouse } from '@/features/play'

type Send = Parameters<typeof startKeyboardMouse>[0]['send']

// useKeyboardMouse gives the keys and the mouse to the game while active is true (the game streams
// and no panel is open over it). A panel opening over the game (typing, the pad's menu) lets go of
// every held key.
// The returned ref is whether they are the game's now, read between renders.
export function useKeyboardMouse(opts: {
  video: RefObject<HTMLVideoElement | null>
  tv: boolean
  send: Send
  active: boolean
  typing: boolean
  menu: boolean
}) {
  const { video, tv, send, active, typing, menu } = opts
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
    if (typing || menu) keysMouse.current?.release()
  }, [typing, menu])
  return keysToGame
}
