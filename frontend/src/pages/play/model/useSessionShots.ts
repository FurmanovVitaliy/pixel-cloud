import { useEffect, type RefObject } from 'react'
import { addShot } from '@/entities/journal'

const FIRST_MS = 30_000
const EVERY_MS = 60_000
const WIDTH = 1280

function drawn(from: CanvasImageSource, width: number, height: number) {
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  const ctx = canvas.getContext('2d')
  ctx?.drawImage(from, 0, 0, width, height)
  return { canvas, ctx }
}

// The frame on the screen as a small JPEG, or null while it is black: loading, or nothing yet. The video is
// drawn once and the check looks at that drawing: as a stream ends the browser turns the video black, and
// that can happen between two drawings of it.
function frameOf(video: HTMLVideoElement): string | null {
  if (!video.videoWidth) return null
  const tall = video.videoHeight / video.videoWidth
  const width = Math.min(WIDTH, video.videoWidth)
  const { canvas } = drawn(video, width, Math.round(width * tall))
  const [w, h] = [32, Math.max(1, Math.round(32 * tall))]
  const small = drawn(canvas, w, h).ctx?.getImageData(0, 0, w, h).data
  if (!small?.some((v, i) => i % 4 < 3 && v > 40)) return null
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
