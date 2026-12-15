import { useEffect, useState } from 'react'
import { flushSync } from 'react-dom'

// The focus ring: one layer over the page draws it
// around whatever has the keyboard or gamepad focus, so every control gets the same ring and
// no scroll box clips it. Two solid ember lines, rounded to the control's corners.

const OFFSET = 5 // outer line's distance from the control
const LINE = 1.5
const BETWEEN = 3 // from the outer line to the inner one
const SIDE = 6 // side margin for a control with no box of its own

type Ring = {
  x: number
  y: number
  w: number
  h: number
  r: number
  clip: string
  el: Element
  move: string
  jump: number
}

// The ring travels to a new control instead of jumping there. On a switch's segment it moves with
// the switch's marker (LibraryPage, InfoPage), so it never runs ahead of it; elsewhere it is quick.
// Further than half the screen, or the same control moved by a scroll, it is put in place at once.
const SEGMENT_MOVE =
  'transform 340ms cubic-bezier(0.65, 0, 0.35, 1), width 340ms cubic-bezier(0.65, 0, 0.35, 1), height 340ms cubic-bezier(0.65, 0, 0.35, 1)'
const MOVE =
  'transform 160ms cubic-bezier(0.16, 1, 0.3, 1), width 160ms cubic-bezier(0.16, 1, 0.3, 1), height 160ms cubic-bezier(0.16, 1, 0.3, 1)'

// A switch's tabs are a ring: from the last tab to the first the marker goes out at one end and
// in at the other (segmentMarker.ts), and the ring does not travel back across the tabs between:
// it leaves, and shows again on the new tab once the marker is there.
function wraps(prev: Element, next: Element): boolean {
  const group = next.closest('[data-pad-tabs]')
  if (!group || prev.closest('[data-pad-tabs]') !== group) return false
  const items = Array.from(group.querySelectorAll('[data-pad-item]'))
  return Math.abs(items.indexOf(prev) - items.indexOf(next)) > 1
}

// A scroll moves the focused control under the ring: the ring keeps to it exactly, without a travel.
let scrolledAt = 0
const SCROLL_STILL_MS = 150

function moveOf(prev: Ring | null, next: Omit<Ring, 'move' | 'jump'>): string {
  if (!prev || prev.el === next.el) return 'none'
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return 'none'
  if (wraps(prev.el, next.el)) return 'none'
  const far = Math.hypot(next.x - prev.x, next.y - prev.y) > Math.max(window.innerWidth, window.innerHeight) / 2
  if (far) return 'none'
  return next.el.closest('[data-pad-tabs]') ? SEGMENT_MOVE : MOVE
}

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

function measure(el: HTMLElement): Omit<Ring, 'move' | 'jump'> | null {
  const b = el.getBoundingClientRect()
  // Nothing to draw around. A dot is not a control either: the play page parks the keyboard on a
  // 1px field, and snapping that dot would leave a curve in the corner of the picture.
  if (b.width < 8 && b.height < 8) return null
  const cs = getComputedStyle(el)
  // A control marked data-ring-flush (a game card, a segment of a switch) is ringed on its own
  // edge, at its own height, no gap around it: a ring past a segment would stand over the track.
  const flush = el.hasAttribute('data-ring-flush')
  const offset = flush ? 0 : OFFSET
  const h = flush ? b.height : snap(b.height)
  const dy = (h - b.height) / 2 + offset
  // Only a line of text gets the side margin.
  const dx = (!flush && b.height <= 48 && bare(el, cs) ? SIDE : 0) + offset
  const hh = b.height + 2 * dy
  // The roundest corner: a button rounded on one side only (in a field) is not ringed square.
  const corner = Math.max(
    ...[cs.borderTopLeftRadius, cs.borderTopRightRadius, cs.borderBottomLeftRadius, cs.borderBottomRightRadius].map(
      (v) => parseFloat(v) || 0,
    ),
  )
  const radius = Math.max(corner, 6) + offset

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
  return { x: b.left - dx, y: b.top - dy, w: b.width + 2 * dx, h: hh, r: Math.min(radius, hh / 2), clip, el }
}

function shown(el: Element | null): el is HTMLElement {
  if (!(el instanceof HTMLElement) || el === document.body) return false
  // Hidden on purpose, such as the field that holds the game's keys. A text field matches
  // :focus-visible whenever it is focused, so the ring would draw around something unseen.
  if (el.getAttribute('aria-hidden') === 'true') return false
  // Only an explicit walk with the gamepad or the keyboard draws the ring (inputAfter): Safari on
  // iPhone matches :focus-visible on a tapped field and on a focus the page moves itself.
  const mode = document.documentElement.dataset.input
  return mode === 'gamepad' || (mode === 'keyboard' && el.matches(':focus-visible'))
}

// After something that can move the focused control (a focus change, a scroll, an animation
// ending), the ring follows it frame by frame this long, then rests: layout settles over a few
// frames (a smooth scroll, a picture loading in), and a still page costs no work at all.
const FOLLOW_MS = 400

export function FocusRing() {
  const [ring, setRing] = useState<Ring | null>(null)

  useEffect(() => {
    let frame = 0
    let until = 0
    const place = (now: number) => {
      const el = document.activeElement
      const next = shown(el) ? measure(el) : null
      setRing((prev) =>
        !next
          ? null
          : prev &&
              prev.el === next.el &&
              prev.x === next.x &&
              prev.y === next.y &&
              prev.w === next.w &&
              prev.h === next.h &&
              prev.clip === next.clip
            ? prev
            : prev && prev.el === next.el
              ? // The same control keeps the travel it started with until it arrives, unless a
                // scroll is what moves it.
                { ...next, move: now - scrolledAt < SCROLL_STILL_MS ? 'none' : prev.move, jump: prev.jump }
              : {
                  ...next,
                  move: moveOf(prev, next),
                  jump: prev && wraps(prev.el, next.el) ? prev.jump + 1 : (prev?.jump ?? 0),
                },
      )
    }
    const tick = (now: number) => {
      place(now)
      frame = now < until ? requestAnimationFrame(tick) : 0
    }
    const follow = () => {
      until = performance.now() + FOLLOW_MS
      if (!frame) frame = requestAnimationFrame(tick)
    }
    // The focused control changing size moves the ring too.
    const resized = new ResizeObserver(follow)
    const focused = () => {
      resized.disconnect()
      if (document.activeElement instanceof HTMLElement) resized.observe(document.activeElement)
      follow()
    }
    // The gamepad mode turns the ring on and off.
    const mode = new MutationObserver(follow)
    mode.observe(document.documentElement, { attributes: true, attributeFilter: ['data-input'] })
    const events = ['transitionend', 'animationend'] as const
    const scrolled = () => {
      scrolledAt = performance.now()
      follow()
    }
    // The pad scrolled the page: the ring moves with the page in the same frame.
    const padScrolled = () => {
      scrolledAt = performance.now()
      flushSync(() => place(scrolledAt))
    }
    document.addEventListener('focusin', focused)
    // The pad's own word that the focus moved: an inactive window fires no focusin.
    document.addEventListener('pad:focus', focused)
    document.addEventListener('scroll', scrolled, { capture: true, passive: true })
    document.addEventListener('pad:scrolled', padScrolled)
    document.addEventListener('focusout', follow)
    for (const e of events) document.addEventListener(e, follow, { capture: true, passive: true })
    window.addEventListener('resize', follow)
    focused()
    return () => {
      cancelAnimationFrame(frame)
      resized.disconnect()
      mode.disconnect()
      document.removeEventListener('focusin', focused)
      document.removeEventListener('pad:focus', focused)
      document.removeEventListener('scroll', scrolled, { capture: true })
      document.removeEventListener('pad:scrolled', padScrolled)
      document.removeEventListener('focusout', follow)
      for (const e of events) document.removeEventListener(e, follow, { capture: true })
      window.removeEventListener('resize', follow)
    }
  }, [])

  if (!ring) return null
  return (
    // A layer of its own, moved by transform: WebKit on iPad left the old ring's edges on the
    // page when the ring was moved by left/top and drew outside its box. Two lines, drawn as
    // borders so the ring can change size as it travels.
    <div
      aria-hidden
      data-focus-ring
      className="pointer-events-none fixed inset-0 z-[100] [will-change:transform]"
      style={ring.clip === 'none' ? undefined : { clipPath: ring.clip }}
    >
      <div
        // A wrap round a switch's tabs shows the ring anew, after the marker's travel.
        key={ring.jump}
        className="absolute top-0 left-0 border-ember [will-change:transform]"
        style={{
          animation: ring.jump > 0 ? 'fade-in 160ms ease-out 300ms both' : undefined,
          transform: `translate3d(${ring.x}px, ${ring.y}px, 0)`,
          width: ring.w,
          height: ring.h,
          borderWidth: LINE,
          borderRadius: ring.r,
          transition: ring.move,
        }}
      >
        <div
          className="absolute border-ember"
          style={{ inset: BETWEEN - LINE, borderWidth: LINE, borderRadius: Math.max(0, ring.r - BETWEEN) }}
        />
      </div>
    </div>
  )
}
