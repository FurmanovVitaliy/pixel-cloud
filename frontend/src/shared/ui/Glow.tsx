import { useCallback, useEffect, useRef } from 'react'
import { applyMask, type MaskName } from '@/shared/lib/canvasMask'
import { tint } from '@/shared/lib/tones'
import './glow.css'

// The light a picture spills around itself: the picture shrunk to a few pixels and stretched
// over the layer. The browser's own smoothing of the stretch does the blurring, so no filter
// runs on the page — a blur filter over a playing clip redrew the whole screen on every frame.
// The first picture brings the light up from nothing (glow.css), a new one fades in over the old one;
// a playing clip is sampled a few times a second.

// The layer is drawn this many pixels wide; its height follows the box's shape.
const WIDTH = 24
// The picture is first shrunk to this, then stretched back to WIDTH: two smoothings in a row
// leave no blocks where one would.
const SEED = 6
// How much of each new sample of a clip shows: its light follows the clip without flicker.
const CLIP_STEP = 0.25
const CLIP_MS = 120
// A masked light is drawn larger, for the soft edge to stay smooth.
const MASKED_WIDTH = 128

type Source = HTMLImageElement | HTMLVideoElement

const sizeOf = (s: Source) =>
  s instanceof HTMLVideoElement ? { w: s.videoWidth, h: s.videoHeight } : { w: s.naturalWidth, h: s.naturalHeight }

// One seed serves every layer: it is filled and drawn from in one go.
let seed: HTMLCanvasElement | null = null

// blend lays a sample of the source over what the layer shows, cropped the way object-fit:
// cover crops it. toned: in the site's tones instead of the picture's own colours.
function blend(c: HTMLCanvasElement | null, source: Source, alpha: number, saturate: number, toned: boolean) {
  const ctx = c?.getContext('2d')
  const { w, h } = sizeOf(source)
  if (!c || !ctx || !w || !h) return
  const s = (seed ??= document.createElement('canvas'))
  s.width = SEED
  s.height = Math.max(2, Math.round((SEED * c.height) / c.width))
  const scale = Math.max(s.width / w, s.height / h)
  const sw = s.width / scale
  const sh = s.height / scale
  const small = s.getContext('2d')
  small?.drawImage(source, (w - sw) / 2, (h - sh) / 2, sw, sh, 0, 0, s.width, s.height)
  if (toned && small) {
    const pixels = small.getImageData(0, 0, s.width, s.height)
    tint(pixels.data, saturate)
    small.putImageData(pixels, 0, 0)
  }
  // Browsers without canvas filters skip the saturation and keep the rest.
  ctx.filter = toned ? 'none' : `saturate(${saturate})`
  ctx.imageSmoothingQuality = 'high'
  ctx.globalAlpha = alpha
  ctx.drawImage(s, 0, 0, c.width, c.height)
}

// Says whether the canvas had another size: a new one empties it.
function resize(c: HTMLCanvasElement, width: number, height: number) {
  if (c.width === width && c.height === height) return false
  c.width = width
  c.height = height
  return true
}

function copyOf(c: HTMLCanvasElement) {
  const copy = document.createElement('canvas')
  copy.width = c.width
  copy.height = c.height
  copy.getContext('2d')?.drawImage(c, 0, 0)
  return copy
}

export function Glow({
  src,
  video,
  className = '',
  width = WIDTH,
  saturate = 1.4,
  fade = 400,
  mask,
  dim = 1,
  toned = false,
}: {
  // The picture the light comes from.
  src?: string
  // A playing clip that takes over from the picture while it has a frame to show.
  video?: HTMLVideoElement | null
  className?: string
  // Fewer pixels across blur the light more; the saturation sets how strong its colours are.
  width?: number
  saturate?: number
  // How long a new picture takes to replace the old one, in milliseconds.
  fade?: number
  // The light's soft edge, and its brightness from 0 to 1: drawn in, so that no mask and no filter
  // of the whole screen runs on the page.
  mask?: MaskName
  dim?: number
  // The light keeps to the site's palette. Its picture is asked for with leave to read the pixels, so the
  // server has to give it.
  toned?: boolean
}) {
  const canvas = useRef<HTMLCanvasElement>(null)
  // Where the light of a masked layer is mixed; without a mask it is mixed in the layer itself.
  const mixed = useRef<HTMLCanvasElement | null>(null)
  // The picture last drawn, to draw again when the box changes shape.
  const shown = useRef<Source | null>(null)
  // Puts the mixed light on the layer, with its edge and its brightness.
  const show = useCallback(() => {
    const c = canvas.current
    const ctx = c?.getContext('2d')
    if (!mask || !c || !ctx || !mixed.current) return
    ctx.clearRect(0, 0, c.width, c.height)
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(mixed.current, 0, 0, c.width, c.height)
    ctx.fillStyle = `rgba(0,0,0,${1 - dim})`
    ctx.fillRect(0, 0, c.width, c.height)
    applyMask(ctx, mask, c.width, c.height)
  }, [mask, dim])

  // The layer keeps the shape of its box, so the light is not squeezed.
  useEffect(() => {
    const c = canvas.current
    if (!c) return
    const light = mask ? (mixed.current ??= document.createElement('canvas')) : (mixed.current = c)
    const fit = () => {
      const r = c.getBoundingClientRect()
      if (!r.width || !r.height) return
      const height = (w: number) => Math.max(4, Math.round((w * r.height) / r.width))
      if (resize(light, width, height(width)) && shown.current) blend(light, shown.current, 1, saturate, toned)
      if (light !== c) resize(c, MASKED_WIDTH, height(MASKED_WIDTH))
      show()
    }
    fit()
    const resized = new ResizeObserver(fit)
    resized.observe(c)
    return () => resized.disconnect()
  }, [width, saturate, mask, toned, show])

  // A new picture fades in over the old one.
  useEffect(() => {
    if (!src) return
    let frame = 0
    const img = new Image()
    img.decoding = 'async'
    if (toned) img.crossOrigin = 'anonymous'
    img.src = src
    img.onload = () => {
      const c = mixed.current
      const first = !shown.current
      shown.current = img
      // The first picture is drawn whole and the layer comes up with it; later ones are mixed in.
      if (!c || first) {
        blend(c, img, 1, saturate, toned)
        show()
        if (canvas.current) canvas.current.dataset.lit = ''
        return
      }
      // Both ends are kept, and each frame mixes them by the clock: the fade takes the same time on
      // any display. One cut short by the next picture goes on from the colours it had reached.
      const from = copyOf(c)
      const to = copyOf(c)
      blend(to, img, 1, saturate, toned)
      const start = performance.now()
      const step = (now: number) => {
        const t = Math.min(1, Math.max(0, (now - start) / fade))
        const ctx = c.getContext('2d')
        if (!ctx) return
        ctx.filter = 'none'
        ctx.globalAlpha = 1
        ctx.drawImage(from, 0, 0, c.width, c.height)
        ctx.globalAlpha = t * t * (3 - 2 * t)
        ctx.drawImage(to, 0, 0, c.width, c.height)
        show()
        if (t < 1) frame = requestAnimationFrame(step)
      }
      frame = requestAnimationFrame(step)
    }
    return () => {
      img.onload = null
      cancelAnimationFrame(frame)
    }
  }, [src, saturate, fade, toned, show])

  // A playing clip is sampled while the page is in sight.
  useEffect(() => {
    if (!video) return
    const timer = window.setInterval(() => {
      if (document.hidden || video.paused || video.readyState < 2) return
      shown.current = video
      blend(mixed.current, video, CLIP_STEP, saturate, false)
      show()
    }, CLIP_MS)
    return () => window.clearInterval(timer)
  }, [video, saturate, show])

  return <canvas ref={canvas} aria-hidden className={`glow absolute inset-0 size-full ${className}`} />
}
