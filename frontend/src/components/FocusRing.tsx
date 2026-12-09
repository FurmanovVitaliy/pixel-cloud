import { useEffect, useState } from 'react'

// The focus ring: one layer over the page draws it
// around whatever has the keyboard or gamepad focus, so every control gets the same ring and
// no scroll box clips it. Two solid ember lines, rounded to the control's corners.

const OFFSET = 5 // outer line's distance from the control
const LINE = 1.5
const BETWEEN = 3 // from the outer line to the inner one
const SIDE = 6 // side margin for a control with no box of its own

type Ring = { x: number; y: number; w: number; h: number; r: number; clip: string }

// Snaps a control's height to one of the two ring sizes; larger things keep their own.
function snap(h: number) {
  return h <= 36 ? 36 : h <= 48 ? 48 : h
}

// A control with no fill, border or side padding: a text link.
function bare(el: Element, cs: CSSStyleDeclaration) {
  const fill = cs.backgroundColor !== 'rgba(0, 0, 0, 0)' && cs.backgroundColor !== 'transparent'
  const border = parseFloat(cs.borderLeftWidth) > 0
  return !fill && !border && parseFloat(cs.paddingLeft) < 8 && !(el instanceof HTMLInputElement)
}

function measure(el: HTMLElement): Ring | null {
  const b = el.getBoundingClientRect()
  if (b.width === 0 && b.height === 0) return null
  const cs = getComputedStyle(el)
  // A cover marked data-ring-flush (a game card) is ringed on its own edge, no gap around it.
  const offset = el.hasAttribute('data-ring-flush') ? 0 : OFFSET
  const h = snap(b.height)
  const dy = (h - b.height) / 2 + offset
  // Only a line of text gets the side margin.
  const dx = (b.height <= 48 && bare(el, cs) ? SIDE : 0) + offset
  const hh = b.height + 2 * dy
  const radius = Math.max(parseFloat(cs.borderTopLeftRadius) || 0, 6) + offset

  // Inside a scroll box the ring is cut to that box, with room for itself.
  let clip = 'none'
  for (let n = el.parentElement; n && n !== document.body; n = n.parentElement) {
    const o = getComputedStyle(n)
    if (o.overflowY !== 'visible' || o.overflowX !== 'visible') {
      const s = n.getBoundingClientRect()
      const room = OFFSET + 4
      if (b.bottom < s.top || b.top > s.bottom || b.right < s.left || b.left > s.right) return null
      clip = `inset(${s.top - room}px ${window.innerWidth - s.right - room}px ${window.innerHeight - s.bottom - room}px ${s.left - room}px)`
      break
    }
  }
  return { x: b.left - dx, y: b.top - dy, w: b.width + 2 * dx, h: hh, r: Math.min(radius, hh / 2), clip }
}

function shown(el: Element | null): el is HTMLElement {
  if (!(el instanceof HTMLElement) || el === document.body) return false
  return document.documentElement.dataset.input === 'gamepad' || el.matches(':focus-visible')
}

export function FocusRing() {
  const [ring, setRing] = useState<Ring | null>(null)

  useEffect(() => {
    let frame = 0
    const tick = () => {
      const el = document.activeElement
      const next = shown(el) ? measure(el) : null
      setRing((prev) =>
        prev &&
        next &&
        prev.x === next.x &&
        prev.y === next.y &&
        prev.w === next.w &&
        prev.h === next.h &&
        prev.clip === next.clip
          ? prev
          : next,
      )
      frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [])

  if (!ring) return null
  const inner = LINE / 2 + BETWEEN
  return (
    // A layer of its own, moved by transform: WebKit on iPad left the old ring's edges on the
    // page when the ring was moved by left/top and drew outside its box.
    <div
      aria-hidden
      className="pointer-events-none fixed inset-0 z-[100] [will-change:transform]"
      style={ring.clip === 'none' ? undefined : { clipPath: ring.clip }}
    >
      <svg
        className="absolute top-0 left-0 [will-change:transform]"
        style={{ transform: `translate3d(${ring.x}px, ${ring.y}px, 0)` }}
        width={ring.w}
        height={ring.h}
      >
        <rect
          x={LINE / 2}
          y={LINE / 2}
          width={ring.w - LINE}
          height={ring.h - LINE}
          rx={ring.r}
          fill="none"
          stroke="var(--color-ember)"
          strokeWidth={LINE}
        />
        <rect
          x={inner}
          y={inner}
          width={ring.w - 2 * inner}
          height={ring.h - 2 * inner}
          rx={Math.max(0, ring.r - BETWEEN)}
          fill="none"
          stroke="var(--color-ember)"
          strokeWidth={LINE}
        />
      </svg>
    </div>
  )
}
