import { useEffect, useRef } from 'react'
import { pageMoving, afterPageMotion } from '@/shared/lib/pageMotion'
import { reducedMotion } from '@/shared/lib/reducedMotion'

// The focus ring: one line over the page around whatever has the keyboard's or the gamepad's focus, so no
// scroll box cuts it. It has the shape of the control itself: its box, each of its corners and their curve,
// at one distance everywhere. Two things may be told about it:
//   --ring-gap (tokens.css)  the distance; a frame whose controls touch each other or its edge sets it to
//                            minus the line, and the ring lies on the control's own edge;
//   data-ring-edge           the part of a control that is seen as the control: the cover in a link that has
//                            a name under it, the frame around a field.

const LINE = 2
// A link that is only words has no edge of its own: the ring is drawn around the letters, with some air.
const WORDS = { side: 6, top: 3 }
// The ring's corner where the control has none of its own.
const CORNER = 8
// How long the ring takes to a new control. From further than half the screen it does not travel.
const TRAVEL_MS = 110
// After something that can move the control (a focus change, a scroll, an animation) the ring is drawn again
// on every frame for this long, then it rests: a still page costs nothing.
const FOLLOW_MS = 450

const CORNERS = ['top-left', 'top-right', 'bottom-right', 'bottom-left'] as const

type Rect = { x: number; y: number; w: number; h: number }

// The focused control, when its ring is to be drawn: only while the player walks with the gamepad or the
// keyboard (shared/pad/inputMode.ts). Safari on iPhone matches :focus-visible on a tapped field too.
function ringed(): HTMLElement | null {
  const el = document.activeElement
  if (!(el instanceof HTMLElement) || el === document.body) return null
  // Hidden on purpose, such as the field that holds the game's keys.
  if (el.getAttribute('aria-hidden') === 'true') return null
  const mode = document.documentElement.dataset.input
  if (mode === 'gamepad') return el.closest('[data-pad-skip]') ? null : el
  return mode === 'keyboard' && el.matches(':focus-visible') ? el : null
}

function edgeOf(el: HTMLElement): HTMLElement {
  const row = el.closest<HTMLElement>('[data-ring-row]')
  if (row && document.documentElement.dataset.input === 'gamepad') return row
  if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement)
    return el.closest<HTMLElement>('[data-ring-edge]') ?? el
  return el.querySelector<HTMLElement>('[data-ring-edge]') ?? el
}

function onlyWords(el: HTMLElement, cs: CSSStyleDeclaration): boolean {
  const clear = cs.backgroundColor === 'rgba(0, 0, 0, 0)' || cs.backgroundColor === 'transparent'
  const edged = parseFloat(cs.borderTopLeftRadius) > 0 || parseFloat(cs.borderLeftWidth) > 0
  if (!clear || edged || parseFloat(cs.paddingLeft) >= WORDS.side) return false
  return !!el.textContent?.trim() && !el.querySelector('img, video')
}

// The place the words take, without the unseen height a finger presses.
function boxOfWords(el: HTMLElement): DOMRect {
  const box = el.getBoundingClientRect()
  const range = document.createRange()
  range.selectNodeContents(el)
  const words = range.getBoundingClientRect()
  const left = Math.max(box.left, words.left)
  const top = Math.max(box.top, words.top)
  return new DOMRect(left, top, Math.min(box.right, words.right) - left, Math.min(box.bottom, words.bottom) - top)
}

// A corner of the control, carried out to the ring. It may be written in per cent or as min(), and may have
// two radii: the sum is left to the browser.
function widen(corner: string, by: number): string {
  const radii = (corner || '0px').match(/[\w-]*\((?:[^()]|\([^()]*\))*\)|\S+/g) ?? ['0px']
  return radii.map((r) => `calc(${r} + ${by}px)`).join(' ')
}

// What the boxes around the control hide of it: the ring is cut there and nowhere else. null: all of it.
function cutOf(el: HTMLElement, b: DOMRect): string | null {
  let [top, right, bottom, left] = [-Infinity, Infinity, Infinity, -Infinity]
  for (let n = el.parentElement; n && n !== document.body; n = n.parentElement) {
    const o = getComputedStyle(n)
    if (o.overflowX === 'visible' && o.overflowY === 'visible') continue
    const s = n.getBoundingClientRect()
    if (b.bottom <= s.top || b.top >= s.bottom || b.right <= s.left || b.left >= s.right) return null
    if (b.top < s.top - 1) top = Math.max(top, s.top)
    if (b.bottom > s.bottom + 1) bottom = Math.min(bottom, s.bottom)
    if (b.left < s.left - 1) left = Math.max(left, s.left)
    if (b.right > s.right + 1) right = Math.min(right, s.right)
  }
  if (top === -Infinity && left === -Infinity && bottom === Infinity && right === Infinity) return 'none'
  const { innerWidth: w, innerHeight: h } = window
  return `inset(${Math.max(0, top)}px ${Math.max(0, w - right)}px ${Math.max(0, h - bottom)}px ${Math.max(0, left)}px)`
}

// startRing draws the ring into its two elements until the returned function is called. It writes the styles
// itself: a render of React on every frame of a scroll would cost more than the ring.
function startRing(layer: HTMLElement, line: HTMLElement): () => void {
  let frame = 0
  let until = 0
  let on: HTMLElement | null = null
  let drawn: Rect | null = null
  // The way left to the new control: it shrinks to nothing over TRAVEL_MS, while the ring keeps to wherever
  // the control is now, so a scroll in the middle of a travel does not make it lag.
  let travel: (Rect & { since: number }) | null = null

  const hide = () => {
    layer.hidden = true
    on = drawn = travel = null
  }

  const draw = (now: number) => {
    const el = ringed()
    // A page that slides in is a picture of itself: its controls are not where they are seen.
    if (!el || pageMoving()) return hide()
    const edge = edgeOf(el)
    const cs = getComputedStyle(edge)
    const words = onlyWords(edge, cs)
    const b = words ? boxOfWords(edge) : edge.getBoundingClientRect()
    const cut = b.width < 8 && b.height < 8 ? null : cutOf(edge, b)
    if (cut === null) return hide()
    // A picked cover has a line of its own: the ring stands outside it.
    const own =
      cs.outlineStyle === 'none' ? 0 : (parseFloat(cs.outlineWidth) || 0) + (parseFloat(cs.outlineOffset) || 0)
    const out = (parseFloat(cs.getPropertyValue('--ring-gap')) || 0) + LINE + Math.max(0, own)
    const side = out + (words ? WORDS.side : 0)
    const top = out + (words ? WORDS.top : 0)
    const to = { x: b.left - side, y: b.top - top, w: b.width + 2 * side, h: b.height + 2 * top }

    if (el !== on) {
      const far = drawn && Math.hypot(to.x - drawn.x, to.y - drawn.y) > Math.max(innerWidth, innerHeight) / 2
      travel =
        drawn && !far && !reducedMotion()
          ? { x: drawn.x - to.x, y: drawn.y - to.y, w: drawn.w - to.w, h: drawn.h - to.h, since: now }
          : null
      on = el
      for (const c of CORNERS) {
        const corner = cs.getPropertyValue(`border-${c}-radius`)
        line.style.setProperty(`border-${c}-radius`, parseFloat(corner) === 0 ? CORNER + 'px' : widen(corner, out))
      }
      line.style.setProperty('corner-shape', cs.getPropertyValue('corner-shape') || 'round')
    }
    const t = travel ? Math.min(1, Math.max(0, (now - travel.since) / TRAVEL_MS)) : 1
    if (t === 1) travel = null
    const rest = (1 - t) ** 4
    drawn = {
      x: to.x + (travel?.x ?? 0) * rest,
      y: to.y + (travel?.y ?? 0) * rest,
      w: to.w + (travel?.w ?? 0) * rest,
      h: to.h + (travel?.h ?? 0) * rest,
    }
    layer.hidden = false
    layer.style.clipPath = cut
    line.style.transform = `translate3d(${drawn.x}px, ${drawn.y}px, 0)`
    line.style.width = drawn.w + 'px'
    line.style.height = drawn.h + 'px'
  }

  const step = (now: number) => {
    draw(now)
    frame = now < until ? requestAnimationFrame(step) : 0
  }
  const follow = () => {
    if (layer.hidden && !document.documentElement.dataset.input) return
    until = performance.now() + FOLLOW_MS
    if (!frame) frame = requestAnimationFrame(step)
    if (pageMoving()) afterPageMotion(follow)
  }
  // The control changing its size moves the ring too.
  const sized = new ResizeObserver(follow)
  const focused = () => {
    sized.disconnect()
    if (document.activeElement) sized.observe(document.activeElement)
    follow()
  }
  // The pad scrolled the page: the ring goes with it in the same frame.
  const scrolled = () => draw(performance.now())
  const mode = new MutationObserver(follow)
  mode.observe(document.documentElement, { attributes: true, attributeFilter: ['data-input'] })

  const moves = ['scroll', 'transitionrun', 'transitionend', 'animationstart', 'animationend', 'focusout'] as const
  const passive = { capture: true, passive: true }
  for (const e of moves) document.addEventListener(e, follow, passive)
  document.addEventListener('focusin', focused)
  // The pad's own word that the focus moved: a browser window that is not the active one fires no focusin.
  document.addEventListener('pad:focus', focused)
  document.addEventListener('pad:scrolled', scrolled)
  window.addEventListener('resize', follow)
  focused()
  return () => {
    cancelAnimationFrame(frame)
    sized.disconnect()
    mode.disconnect()
    for (const e of moves) document.removeEventListener(e, follow, { capture: true })
    document.removeEventListener('focusin', focused)
    document.removeEventListener('pad:focus', focused)
    document.removeEventListener('pad:scrolled', scrolled)
    window.removeEventListener('resize', follow)
  }
}

export function FocusRing() {
  const layer = useRef<HTMLDivElement>(null)
  const line = useRef<HTMLDivElement>(null)
  useEffect(() => startRing(layer.current!, line.current!), [])
  return (
    <div
      ref={layer}
      hidden
      aria-hidden
      data-focus-ring
      className="pointer-events-none fixed inset-0 z-[100] [animation:fade-in_var(--dur-2)]"
    >
      <div
        ref={line}
        className="absolute top-0 left-0 border-focus [will-change:transform]"
        style={{ borderWidth: LINE }}
      />
    </div>
  )
}
