import { useEffect, useState } from 'react'

// How long the stream's controls stay after the last wake.
export const CHROME_MS = 2500

// useChrome tells whether the stream's controls show while the game streams: they fade out and come
// back when the mouse moves or a finger touches the screen. A tap moves no pointer, so on a phone
// or a tablet the touch itself is what brings them back; a mouse click is the game's, and so is all of
// the mouse while the game holds it. A click the browser gave no mouse for brings them back too: with
// them comes the word on how to give it.
export function useChrome(streaming: boolean): boolean {
  const [chrome, setChrome] = useState(true)
  useEffect(() => {
    if (!streaming) return
    let timer = window.setTimeout(() => setChrome(false), CHROME_MS)
    const wake = () => {
      setChrome(true)
      window.clearTimeout(timer)
      timer = window.setTimeout(() => setChrome(false), CHROME_MS)
    }
    const touched = (e: PointerEvent) => {
      if (e.pointerType !== 'mouse') wake()
    }
    const moved = () => {
      if (!document.pointerLockElement) wake()
    }
    window.addEventListener('pointermove', moved)
    window.addEventListener('pointerdown', touched)
    document.addEventListener('pointerlockerror', wake)
    return () => {
      window.clearTimeout(timer)
      window.removeEventListener('pointermove', moved)
      window.removeEventListener('pointerdown', touched)
      document.removeEventListener('pointerlockerror', wake)
    }
  }, [streaming])
  return chrome
}
