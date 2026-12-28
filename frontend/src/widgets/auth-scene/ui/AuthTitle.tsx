import { useLayoutEffect, useRef } from 'react'

// A game name has a fixed space between controls: a single line, or two balanced ones. Resize the type within the slot, never the slot around the type.
// line: a single one, however small it gets.
function fitTitle(node: HTMLElement, line: boolean) {
  const box = node.parentElement!
  const words = node.querySelector('span')!
  const fit = () => {
    if (!box.clientWidth) return
    node.style.removeProperty('font-size')
    words.style.width = 'max-content'
    const natural = words.getBoundingClientRect().width
    words.style.removeProperty('width')
    const max = parseFloat(getComputedStyle(box).fontSize)
    if (natural <= box.clientWidth) return
    // One line shrunk to the width, or two as large as the slot takes: whichever reads larger.
    const one = Math.floor((max * (box.clientWidth - 1)) / natural)
    if (line) {
      node.style.fontSize = Math.max(16, one) + 'px'
      return
    }
    let two = Math.floor(max)
    node.style.fontSize = two + 'px'
    const tails = getComputedStyle(words)
    const height = () => words.scrollHeight - (parseFloat(tails.paddingBottom) || 0)
    while (two > one && height() > box.clientHeight + 1) node.style.fontSize = --two + 'px'
    node.style.fontSize = Math.max(16, one, two) + 'px'
  }
  fit()
  const observer = new ResizeObserver(fit)
  observer.observe(box)
  document.fonts?.addEventListener('loadingdone', fit)
  return () => {
    observer.disconnect()
    document.fonts?.removeEventListener('loadingdone', fit)
  }
}

// A narrow front of loose pixels settles into the actual, selectable heading.
export function AuthTitle({ title, fit = false }: { title: string; fit?: boolean | 'line' }) {
  const duration = fit ? Math.min(820, 260 + title.length * 11) : 440
  const timeline = useRef(0)
  const heading = useRef<HTMLHeadingElement>(null)
  useLayoutEffect(() => {
    if (fit) return fitTitle(heading.current!, fit === 'line')
  }, [fit, title])
  useLayoutEffect(() => {
    const node = heading.current!
    if (!window.CanvasRenderingContext2D || !window.matchMedia) return
    const media = window.matchMedia('(prefers-reduced-motion: reduce)')
    if (media.matches || (!fit && document.documentElement.dataset.nav === 'cut')) return
    const style = getComputedStyle(node)
    const ink = style.color
    const w = node.clientWidth
    const h = node.clientHeight
    const words = node.querySelector('span')!
    if (w < 10 || h < 10 || (!fit && h > parseFloat(style.lineHeight) * 1.5)) return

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
    if (fit && words.firstChild) {
      // Follow the browser's real line breaks and centering, including after a font resize.
      const box = node.getBoundingClientRect()
      const range = document.createRange()
      for (const match of title.matchAll(/\S+/gu)) {
        range.setStart(words.firstChild, match.index)
        range.setEnd(words.firstChild, match.index + match[0].length)
        const r = range.getBoundingClientRect()
        if (r.top < box.bottom) ctx.fillText(match[0], r.left - box.left, r.top - box.top + r.height * 0.53)
      }
    } else ctx.fillText(title, 0, h * 0.53)
    const samples = ctx.getImageData(0, 0, w, h).data
    const size = Math.max(3, Math.round(parseFloat(style.lineHeight) / 14))
    const pixels: { x: number; y: number; drift: number }[] = []
    for (let x = 0; x < w; x += size) {
      for (let y = 0; y < h; y += size) {
        if (samples[(y * w + x) * 4 + 3]! < 96) continue
        pixels.push({ x, y, drift: Math.sin(x * 91 + y * 37) })
      }
    }

    canvas.height = h + 80
    node.appendChild(canvas)
    timeline.current ||= performance.now() + (document.documentElement.dataset.nav === 'morph' ? 110 : 0)
    const start = timeline.current
    let id = 0
    function finish() {
      cancelAnimationFrame(id)
      words.style.removeProperty('clip-path')
      canvas.remove()
    }
    const amber = style.getPropertyValue('--color-ember').trim()
    const draw = (now: number) => {
      const t = Math.max(0, (now - start) / duration)
      if (t >= 1 || media.matches || node.clientWidth !== w || node.clientHeight !== h) return finish()
      const edge = (1 - (1 - t) ** 2.4) * (w + 130) - 130
      words.style.clipPath = `inset(-10px ${w - edge}px -10px -8px)`
      ctx.clearRect(0, 0, w, canvas.height)
      for (const { x, y, drift } of pixels) {
        const d = (x - edge) / 130
        if (d < 0 || d > 1) continue
        ctx.fillStyle = drift > 0.68 ? amber : ink
        ctx.globalAlpha = 1 - d
        ctx.fillRect(Math.round(x + d * d * 32), Math.round(y + 40 + d * d * drift * 38), size - 1, size - 1)
      }
      id = requestAnimationFrame(draw)
    }
    draw(performance.now())
    return finish
  }, [title, duration, fit])

  return (
    <h1 id="auth-title" ref={heading}>
      <span>
        {title}
        <i aria-hidden style={fit ? { animationDelay: duration - 60 + 'ms' } : undefined} />
      </span>
    </h1>
  )
}
