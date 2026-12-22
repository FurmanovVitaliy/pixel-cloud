import { useLayoutEffect, useRef } from 'react'

// Sample just the heading, never the form. A narrow front of loose pixels settles into
// the real, selectable text. Multi-line headings and reduced motion use plain text.
export function AuthTitle({ title }: { title: string }) {
  const timeline = useRef(0)
  const heading = useRef<HTMLHeadingElement>(null)
  useLayoutEffect(() => {
    const node = heading.current!
    if (!window.CanvasRenderingContext2D || !window.matchMedia) return
    const media = window.matchMedia('(prefers-reduced-motion: reduce)')
    if (media.matches || document.documentElement.dataset.nav === 'cut') return
    const style = getComputedStyle(node)
    const accent = style.getPropertyValue('--accent').trim()
    const ink = style.color
    const w = node.clientWidth
    const h = node.clientHeight
    if (w < 10 || h < 10 || h > parseFloat(style.lineHeight) * 1.5) return

    const canvas = document.createElement('canvas')
    canvas.setAttribute('aria-hidden', 'true')
    const ctx = canvas.getContext('2d', { willReadFrequently: true })
    if (!ctx) return
    canvas.width = w
    canvas.height = h
    ctx.font = `${style.fontWeight} ${style.fontSize} ${style.fontFamily}`
    ctx.letterSpacing = style.letterSpacing
    ctx.wordSpacing = style.wordSpacing
    ctx.textBaseline = 'middle'
    ctx.fillText(title, 0, h * 0.53)
    const samples = ctx.getImageData(0, 0, w, h).data
    const size = Math.max(3, Math.round(h / 14))
    const pixels: { x: number; y: number; drift: number }[] = []
    for (let x = 0; x < w; x += size) {
      for (let y = 0; y < h; y += size) {
        if (samples[(y * w + x) * 4 + 3]! < 96) continue
        pixels.push({ x, y, drift: Math.sin(x * 91 + y * 37) })
      }
    }

    canvas.height = h + 80
    node.appendChild(canvas)
    const words = node.querySelector('span')!
    timeline.current ||= performance.now() + (document.documentElement.dataset.nav === 'morph' ? 110 : 0)
    const start = timeline.current
    let id = 0
    function finish() {
      cancelAnimationFrame(id)
      words.style.removeProperty('clip-path')
      canvas.remove()
    }
    const draw = (now: number) => {
      const t = Math.max(0, (now - start) / 440)
      if (t >= 1 || media.matches || node.clientWidth !== w) return finish()
      const edge = (1 - (1 - t) ** 2.4) * (w + 130) - 130
      words.style.clipPath = `inset(-10px ${w - edge}px -10px -8px)`
      ctx.clearRect(0, 0, w, canvas.height)
      for (const { x, y, drift } of pixels) {
        const d = (x - edge) / 130
        if (d < 0 || d > 1) continue
        ctx.fillStyle = drift > 0.68 ? accent : ink
        ctx.globalAlpha = 1 - d
        ctx.fillRect(Math.round(x + d * d * 32), Math.round(y + 40 + d * d * drift * 38), size - 1, size - 1)
      }
      id = requestAnimationFrame(draw)
    }
    draw(performance.now())
    return finish
  }, [title])

  return (
    <h1 id="auth-title" ref={heading}>
      <span>
        {title}
        <i aria-hidden />
      </span>
    </h1>
  )
}
