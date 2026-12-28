import { useEffect, useState } from 'react'

// The hover hints: one layer over the page shows any element's title in the site's own bubble
// instead of the browser's. The title moves to data-tip while the pointer is on the element, so the
// browser's own hint never shows; a control named only by its title keeps it as its aria-label.

const DELAY_MS = 450
const GAP = 8 // from the element to the bubble
const EDGE = 8 // from the window's edge

type Tip = { text: string; x: number; y: number; below: boolean }

function take(el: HTMLElement): string {
  const title = el.getAttribute('title')
  if (title) {
    el.dataset.tip = title
    el.removeAttribute('title')
    if (!el.hasAttribute('aria-label') && !el.hasAttribute('aria-labelledby') && !el.textContent?.trim()) {
      el.setAttribute('aria-label', title)
    }
  }
  return el.dataset.tip ?? ''
}

export function Tooltip() {
  const [tip, setTip] = useState<Tip | null>(null)

  useEffect(() => {
    let timer = 0
    let target: HTMLElement | null = null
    const hide = () => {
      window.clearTimeout(timer)
      target = null
      setTip(null)
    }
    const over = (e: PointerEvent) => {
      if (e.pointerType !== 'mouse') return
      const el = (e.target as Element | null)?.closest<HTMLElement>('[title], [data-tip]')
      if (el === target) return
      hide()
      if (!el) return
      const text = take(el)
      if (!text) return
      target = el
      timer = window.setTimeout(() => {
        if (!target?.isConnected) return
        const r = target.getBoundingClientRect()
        const below = r.top < 48
        setTip({ text, x: r.left + r.width / 2, y: below ? r.bottom + GAP : r.top - GAP, below })
      }, DELAY_MS)
    }
    document.addEventListener('pointerover', over)
    document.addEventListener('pointerdown', hide)
    document.addEventListener('keydown', hide)
    window.addEventListener('scroll', hide, true)
    return () => {
      hide()
      document.removeEventListener('pointerover', over)
      document.removeEventListener('pointerdown', hide)
      document.removeEventListener('keydown', hide)
      window.removeEventListener('scroll', hide, true)
    }
  }, [])

  if (!tip) return null
  return (
    <div
      key={`${tip.text}@${tip.x},${tip.y}`}
      role="tooltip"
      ref={keepInWindow}
      className="pointer-events-none fixed z-[110] max-w-[280px] animate-[fade-in_120ms_ease-out] rounded-[6px] border border-line bg-raised px-2.5 py-1.5 text-[12px] leading-snug font-medium text-ink shadow-[0_10px_30px_-10px_rgba(0,0,0,0.8)]"
      style={{ left: tip.x, top: tip.y, translate: `-50% ${tip.below ? '0' : '-100%'}` }}
    >
      {tip.text}
    </div>
  )
}

// Centred over the element, the bubble is moved back inside the window where it would leave it.
function keepInWindow(el: HTMLDivElement | null) {
  if (!el) return
  const r = el.getBoundingClientRect()
  const shift =
    r.left < EDGE ? EDGE - r.left : r.right > window.innerWidth - EDGE ? window.innerWidth - EDGE - r.right : 0
  if (shift) el.style.marginLeft = `${shift}px`
}
