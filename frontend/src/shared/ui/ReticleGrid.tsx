import { useEffect, useRef } from 'react'
import { applyMask, type MaskName } from '@/shared/lib/canvasMask'
import { usePreference } from '@/shared/lib/interfacePrefs'
import { reducedMotion } from '@/shared/lib/reducedMotion'

// A field of faint crosses behind the account forms.
// Under a mouse the crosses near the pointer give way: they part from it and light up, and settle
// back as it leaves, the pointer followed with a little lag. Drawn on a canvas, and only while
// something moves: a still pointer costs no frames. A touch screen and reduced motion get the still
// crosses, drawn once.
const STEP = 32 // px between crosses
const ARM = 3.5 // px from a cross's middle to the end of an arm
const REACH = 170 // px round the pointer where the crosses give way
const PUSH = 9 // px the nearest crosses part by
const FOLLOW = 0.14 // share of the way to the pointer covered each frame
// How strong a cross is at rest and right under the pointer.
const REST = 0.15
const LIT = 0.78

// Fills its positioned parent.
export function ReticleGrid({ mask, className = '' }: { mask?: MaskName; className?: string }) {
  const [mode] = usePreference('grid')
  const ref = useRef<HTMLCanvasElement>(null)

  useEffect(() => {
    const canvas = ref.current
    if (!window.CanvasRenderingContext2D) return
    const ctx = canvas?.getContext('2d')
    if (!canvas || !ctx) return
    const live = mode === 'Reactive' && matchMedia('(hover: hover) and (pointer: fine)').matches && !reducedMotion()
    const palette = getComputedStyle(document.documentElement)
    const resting = palette.getPropertyValue('--color-muted')
    const lit = palette.getPropertyValue('--color-focus')
    let w = 0
    let h = 0
    // The pointer as drawn (x, y) chasing the real one (tx, ty); off the canvas at first.
    let x = -1e4
    let y = -1e4
    let tx = x
    let ty = y
    // How strongly the pointer acts (s), easing to its aim (aim): 1 over the page, 0 once it left,
    // so the light dies where it stood instead of flying off.
    let s = 0
    let aim = 0
    let frame = 0

    const draw = () => {
      ctx.clearRect(0, 0, w, h)
      // Crosses sit on whole pixels plus a half, so a one-pixel arm stays sharp; centred like a tile.
      const ox = ((w / 2) % STEP) + 0.5
      const oy = ((h / 2) % STEP) + 0.5
      const near: [number, number, number][] = []
      ctx.beginPath()
      for (let cy = oy - STEP; cy < h + STEP; cy += STEP) {
        for (let cx = ox - STEP; cx < w + STEP; cx += STEP) {
          const dx = cx - x
          const dy = cy - y
          const d = Math.hypot(dx, dy)
          if (d < REACH) {
            near.push([cx, cy, d])
            continue
          }
          ctx.moveTo(cx - ARM, cy)
          ctx.lineTo(cx + ARM, cy)
          ctx.moveTo(cx, cy - ARM)
          ctx.lineTo(cx, cy + ARM)
        }
      }
      ctx.strokeStyle = resting
      ctx.globalAlpha = REST
      ctx.stroke()
      ctx.strokeStyle = lit
      for (const [cx, cy, d] of near) {
        const f = s * (1 - d / REACH) ** 2
        const k = d ? (PUSH * f) / d : 0
        const px = Math.round(cx - 0.5 + (cx - x) * k) + 0.5
        const py = Math.round(cy - 0.5 + (cy - y) * k) + 0.5
        ctx.globalAlpha = REST + (LIT - REST) * f
        ctx.beginPath()
        ctx.moveTo(px - ARM, py)
        ctx.lineTo(px + ARM, py)
        ctx.moveTo(px, py - ARM)
        ctx.lineTo(px, py + ARM)
        ctx.stroke()
      }
      if (mask) applyMask(ctx, mask, w, h)
    }

    const tick = () => {
      x += (tx - x) * FOLLOW
      y += (ty - y) * FOLLOW
      s += (aim - s) * FOLLOW
      if (Math.abs(tx - x) < 0.3 && Math.abs(ty - y) < 0.3 && Math.abs(aim - s) < 0.005) {
        x = tx
        y = ty
        s = aim
        frame = 0
      } else frame = requestAnimationFrame(tick)
      draw()
    }
    const wake = () => {
      if (!frame) frame = requestAnimationFrame(tick)
    }

    const size = () => {
      const dpr = Math.min(devicePixelRatio || 1, 2)
      w = canvas.clientWidth
      h = canvas.clientHeight
      canvas.width = Math.round(w * dpr)
      canvas.height = Math.round(h * dpr)
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
      ctx.lineWidth = 1
      draw()
    }
    const resize = new ResizeObserver(size)
    resize.observe(canvas)

    const move = (e: PointerEvent) => {
      if (e.pointerType !== 'mouse') return
      const box = canvas.getBoundingClientRect()
      tx = e.clientX - box.left
      ty = e.clientY - box.top
      // The first move after the pointer came in starts from it, not from where it left.
      if (s < 0.01) {
        x = tx
        y = ty
      }
      aim = 1
      wake()
    }
    const leave = () => {
      aim = 0
      wake()
    }
    if (live) {
      window.addEventListener('pointermove', move, { passive: true })
      document.documentElement.addEventListener('pointerleave', leave)
    }
    return () => {
      cancelAnimationFrame(frame)
      resize.disconnect()
      window.removeEventListener('pointermove', move)
      document.documentElement.removeEventListener('pointerleave', leave)
    }
  }, [mode, mask])

  if (mode === 'Off') return null
  return <canvas ref={ref} aria-hidden className={`pointer-events-none absolute inset-0 size-full ${className}`} />
}
