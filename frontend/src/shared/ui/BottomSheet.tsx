import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

// How the sheet comes and goes: the iOS sheet curve, steep at the start, so a long move still feels
// quick and lands softly. It leaves on the same curve, a little faster.
const IN = 'transform var(--dur-sheet) var(--ease-nav)'
const OUT_MS = 280
const OUT = 'transform var(--dur-sheet-out) var(--ease-nav)'
// A drag down this share of the sheet's height, or a flick this fast, closes it.
const CLOSE_SHARE = 0.3
const FLICK_PX_PER_MS = 0.5
// Pulled up past its height, the sheet gives a little and no more.
const RUBBER = 0.15

export { OUT_MS as SHEET_OUT_MS }

// BottomSheet: a panel that rises from the foot of the screen over a scrim and is put away by a
// drag down on its head, a flick, the scrim, Escape or its own buttons. While the finger is down
// the sheet is the finger: its transform is written straight on it, no React render, no easing;
// the scrim fades by the same distance. Let go, it finishes the move on the sheet curve, carried on
// by a flick. Each move is a transition, never a keyframe, so a finger can catch it on its way.
//
// `leaving` comes from usePresence: the parent keeps the sheet for SHEET_OUT_MS after it closed.
export function BottomSheet({
  leaving,
  onClose,
  label,
  head,
  footer,
  children,
  className = '',
  id,
}: {
  leaving: boolean
  onClose: () => void
  label: string
  head: ReactNode
  footer?: ReactNode
  children: ReactNode
  className?: string
  id?: string
}) {
  const sheet = useRef<HTMLElement>(null)
  const scrim = useRef<HTMLDivElement>(null)
  const grab = useRef<{ y: number; t: number; last: number; lastT: number; v: number } | null>(null)
  const [held, setHeld] = useState(false)

  const move = (y: number, transition: string) => place(sheet.current, scrim.current, y, transition)

  // In from below the screen's edge, once it has been drawn there.
  useLayoutEffect(() => {
    const s = sheet.current
    const sc = scrim.current
    if (!s) return
    place(s, sc, s.offsetHeight, 'none')
    const frame = requestAnimationFrame(() => place(s, sc, 0, IN))
    return () => cancelAnimationFrame(frame)
  }, [])

  // Out the way it came: down past the edge, from wherever a finger left it.
  useEffect(() => {
    const s = sheet.current
    if (leaving && s) place(s, scrim.current, s.offsetHeight, OUT)
  }, [leaving])

  useEffect(() => {
    if (leaving) return
    const escape = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    document.addEventListener('keydown', escape)
    return () => document.removeEventListener('keydown', escape)
  }, [leaving, onClose])

  const onDown = (e: PointerEvent) => {
    if (leaving || (e.pointerType === 'mouse' && e.button !== 0)) return
    const now = e.timeStamp
    grab.current = { y: e.clientY, t: now, last: e.clientY, lastT: now, v: 0 }
    e.currentTarget.setPointerCapture(e.pointerId)
    setHeld(true)
  }
  const onMove = (e: PointerEvent) => {
    const g = grab.current
    if (!g) return
    const dy = e.clientY - g.y
    // The speed of the last stretch of the drag, for the flick at the end.
    const dt = e.timeStamp - g.lastT
    if (dt > 0) g.v = (e.clientY - g.last) / dt
    g.last = e.clientY
    g.lastT = e.timeStamp
    move(dy > 0 ? dy : dy * RUBBER, 'none')
  }
  const onUp = (e: PointerEvent) => {
    const g = grab.current
    if (!g) return
    grab.current = null
    setHeld(false)
    const dy = e.clientY - g.y
    // A finger that stopped before it lifted has no flick left.
    const v = e.timeStamp - g.lastT > 80 ? 0 : g.v
    const h = sheet.current?.offsetHeight ?? 1
    if (dy > h * CLOSE_SHARE || v > FLICK_PX_PER_MS) {
      // A flick goes the rest of the way at about its own speed.
      const ms = v > FLICK_PX_PER_MS ? Math.min(OUT_MS, Math.max(120, (h - dy) / v)) : OUT_MS
      move(h, `transform ${ms}ms var(--ease-nav)`)
      onClose()
    } else move(0, IN)
  }

  return createPortal(
    <>
      <div ref={scrim} aria-hidden onClick={onClose} className="fixed inset-0 z-40 bg-black/60 opacity-0" />
      <section
        ref={sheet}
        id={id}
        role="dialog"
        aria-modal="true"
        aria-label={label}
        inert={leaving}
        className={`fixed inset-x-0 bottom-0 z-50 mx-auto flex max-h-[85dvh] max-w-[640px] flex-col rounded-t-[24px] border-t border-line bg-surface shadow-[0_0_60px_-20px_rgba(0,0,0,0.8)] [will-change:transform] ${className}`}
      >
        {/* The head is the handle: a drag anywhere on it moves the sheet. Its buttons stop the drag. */}
        <div
          onPointerDown={onDown}
          onPointerMove={onMove}
          onPointerUp={onUp}
          onPointerCancel={onUp}
          className="relative shrink-0 cursor-grab touch-none pt-6 active:cursor-grabbing"
        >
          <span
            aria-hidden
            className={`absolute top-2.5 left-1/2 h-1.5 w-14 -translate-x-1/2 rounded-full transition-[background-color,transform] duration-(--dur-2) ${held ? 'scale-x-110 bg-ink' : 'bg-white/25'}`}
          />
          {head}
        </div>
        {children}
        {footer}
      </section>
    </>,
    document.body,
  )
}

// place puts the sheet `y` pixels below its rest, and fades the scrim by the same share of the way.
function place(sheet: HTMLElement | null, scrim: HTMLElement | null, y: number, transition: string) {
  if (!sheet) return
  sheet.style.transition = transition
  sheet.style.transform = `translate3d(0, ${y}px, 0)`
  if (scrim) {
    scrim.style.transition = transition.replace('transform', 'opacity')
    scrim.style.opacity = String(Math.max(0, 1 - y / Math.max(1, sheet.offsetHeight)))
  }
}
