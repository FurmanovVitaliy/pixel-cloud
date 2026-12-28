import { useRef, type PointerEvent } from 'react'

// A horizontal move this far, after which the gesture is a swipe and not a tap or a scroll.
const SLOP_PX = 8
// The speed of the last stretch counts only if the finger was still moving when it lifted.
const STILL_MS = 80

// useSwipe follows a finger or a pen across an element sideways. The element keeps the page's
// vertical scroll (touch-action: pan-y on it); a sideways move past the slop becomes the swipe,
// and from then on every move reports its offset (onMove) with no React render in between, and
// the lift reports the offset and the speed in px/ms (onEnd). A mouse is left alone: it has the
// arrows.
export function useSwipe({
  onStart,
  onMove,
  onEnd,
}: {
  onStart?: () => void
  onMove: (dx: number) => void
  onEnd: (dx: number, v: number) => void
}) {
  const s = useRef<{ x: number; y: number; id: number; on: boolean; last: number; lastT: number; v: number } | null>(
    null,
  )

  const end = (e: PointerEvent) => {
    const g = s.current
    s.current = null
    if (!g?.on) return
    const v = e.timeStamp - g.lastT > STILL_MS ? 0 : g.v
    onEnd(g.last - g.x, v)
  }

  return {
    onPointerDown: (e: PointerEvent) => {
      if (e.pointerType === 'mouse') return
      s.current = { x: e.clientX, y: e.clientY, id: e.pointerId, on: false, last: e.clientX, lastT: e.timeStamp, v: 0 }
    },
    onPointerMove: (e: PointerEvent) => {
      const g = s.current
      if (!g || g.id !== e.pointerId) return
      const dx = e.clientX - g.x
      if (!g.on) {
        // Up or down first: it is the page's scroll, not a swipe.
        if (Math.abs(e.clientY - g.y) > SLOP_PX && Math.abs(e.clientY - g.y) > Math.abs(dx)) {
          s.current = null
          return
        }
        if (Math.abs(dx) < SLOP_PX) return
        g.on = true
        e.currentTarget.setPointerCapture(e.pointerId)
        onStart?.()
      }
      const dt = e.timeStamp - g.lastT
      if (dt > 0) g.v = (e.clientX - g.last) / dt
      g.last = e.clientX
      g.lastT = e.timeStamp
      onMove(dx)
    },
    onPointerUp: end,
    onPointerCancel: end,
  }
}
