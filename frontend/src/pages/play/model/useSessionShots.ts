import { useEffect, type RefObject } from 'react'
import { addShot } from '@/entities/journal'

const FIRST_MS = 30_000
const EVERY_MS = 60_000
const WIDTH = 1280

// The frame on the screen as a small JPEG, or null while it is black: loading, or nothing yet.
function frameOf(video: HTMLVideoElement): string | null {
  if (!video.videoWidth) return null
  const canvas = document.createElement('canvas')
  const draw = (w: number) => {
    canvas.width = Math.min(w, video.videoWidth)
    canvas.height = Math.round((canvas.width * video.videoHeight) / video.videoWidth)
    const ctx = canvas.getContext('2d')
    ctx?.drawImage(video, 0, 0, canvas.width, canvas.height)
    return ctx
  }
  const small = draw(32)?.getImageData(0, 0, canvas.width, canvas.height).data
  if (!small?.some((v, i) => i % 4 < 3 && v > 40)) return null
  draw(WIDTH)
  return canvas.toDataURL('image/jpeg', 0.8)
}

// Pictures of the session for the game's journal: one a minute, and one as the player leaves.
export function useSessionShots(video: RefObject<HTMLVideoElement | null>, playing: boolean, shelf: string | null) {
  useEffect(() => {
    const el = video.current
    if (!playing || !shelf || !el) return
    const started = Date.now()
    const take = () => {
      try {
        const shot = frameOf(el)
        // A browser that keeps no data has no journal; the game goes on.
        if (shot) addShot(shelf, shot).catch(() => {})
      } catch {
        // No picture this time.
      }
    }
    let timer = window.setTimeout(function next() {
      take()
      timer = window.setTimeout(next, EVERY_MS)
    }, FIRST_MS)
    return () => {
      window.clearTimeout(timer)
      if (Date.now() - started > FIRST_MS) take()
    }
  }, [video, playing, shelf])
}
