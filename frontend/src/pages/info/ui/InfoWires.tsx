import { useLayoutEffect, useRef, useState } from 'react'
import { Wires, type WireMap } from '@/shared/ui/Wires'

// How much of a frame has to be seen for its wire to end on it.
const LEAST = 40

// The connectors from the picked tab to the frames of its text, drawn where the tabs stand beside the
// text. A frame scrolls and grows with an open answer: its wire keeps to the middle of what is seen of it.
export function InfoWires({ tab }: { tab: string }) {
  const hostRef = useRef<HTMLDivElement>(null)
  const [map, setMap] = useState<WireMap | null>(null)

  useLayoutEffect(() => {
    const host = hostRef.current
    const page = host?.parentElement
    const track = page?.querySelector('.info-track')
    const pane = page?.querySelector('.info-pane > .info-scroll')
    const body = pane?.querySelector('.info-body')
    if (!host || !track || !pane || !body) return
    const watched = new Set<Element>()
    const watch = (part: Element) => {
      // Once each: a part observed again reports again, without end.
      if (!watched.has(part)) observer.observe(part)
      watched.add(part)
    }
    const measure = () => {
      const box = host.getBoundingClientRect()
      const picked = track.querySelector('[aria-current]')
      if (!box.width || !picked) return setMap(null)
      const seen = pane.getBoundingClientRect()
      // The text slides in from the side: its frames are taken where they come to rest.
      const slide = body.getBoundingClientRect().left - seen.left
      const row = picked.getBoundingClientRect()
      const x = track.getBoundingClientRect().right - box.left
      const lists = body.querySelectorAll('.info-list')
      lists.forEach(watch)
      setMap({
        from: { x, y: row.top + row.height / 2 - box.top },
        bend: seen.left - box.left - x,
        to: [...lists].map((list) => {
          const rect = list.getBoundingClientRect()
          const top = Math.max(rect.top, seen.top)
          const bottom = Math.min(rect.bottom, seen.bottom)
          return { x: rect.left - slide - box.left, y: (top + bottom) / 2 - box.top, out: bottom - top < LEAST }
        }),
      })
    }
    const observer = new ResizeObserver(measure)
    measure()
    ;[host, track, pane, body].forEach(watch)
    pane.addEventListener('scroll', measure, { passive: true })
    return () => {
      observer.disconnect()
      pane.removeEventListener('scroll', measure)
    }
  }, [tab])

  return <Wires ref={hostRef} id={tab} map={map} className="info-wires" />
}
