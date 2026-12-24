import { useLayoutEffect, useRef, useState } from 'react'
import { Wires, type WireMap } from '@/shared/ui/Wires'

// Two connectors from the logo of the chosen game: the upper one to its journal, the lower one to its
// achievements. They start at the edge of the game's column, where no logo reaches, at the middle of
// the logo's height: the point stays where it is whatever the logo. A new game sends them anew.
export function HomeWires({ gameId }: { gameId: string }) {
  const hostRef = useRef<HTMLDivElement>(null)
  const [map, setMap] = useState<WireMap | null>(null)

  useLayoutEffect(() => {
    const host = hostRef.current
    const grid = host?.parentElement
    const logoBox = grid?.querySelector('.home-logo-box')
    if (!host || !grid || !logoBox) return
    const cards = grid.querySelectorAll('.home-card')
    const measure = () => {
      const box = host.getBoundingClientRect()
      const middle = (part: Element) => {
        const rect = part.getBoundingClientRect()
        return Math.round(rect.top + rect.height / 2 - box.top)
      }
      const w = Math.round(box.width)
      setMap(
        w ? { from: { x: 0, y: middle(logoBox) }, bend: w, to: [...cards].map((c) => ({ x: w, y: middle(c) })) } : null,
      )
    }
    // The logo keeps its size and moves when a row under it grows, comes or goes, so every row is watched.
    const observer = new ResizeObserver(measure)
    const watch = () => {
      measure()
      for (const part of [...grid.children, ...cards]) observer.observe(part)
    }
    watch()
    const rows = new MutationObserver(watch)
    rows.observe(grid, { childList: true })
    return () => {
      observer.disconnect()
      rows.disconnect()
    }
  }, [])

  return <Wires ref={hostRef} id={gameId} map={map} className="home-wires" />
}
