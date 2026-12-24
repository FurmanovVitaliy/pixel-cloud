import { useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { race } from '../model/race'
import { Swap } from './Swap'

interface Geometry {
  w: number
  h: number
  startY: number
  ends: number[]
}

// One run of the two wires. Each has its own pace, and the point it runs to appears as it gets there.
function Run({ geo: { w, h, startY, ends } }: { geo: Geometry }) {
  const [runners] = useState(race)
  const pace = (i: number) => {
    const { delay, duration, easing } = runners[i % runners.length]!
    return { '--delay': delay + 'ms', '--run': duration + 'ms', '--pace': easing } as CSSProperties
  }
  return (
    <>
      <svg className="home-wires-svg" viewBox={`0 0 ${w} ${h}`}>
        {ends.map((endY, i) => (
          <path
            key={i}
            // A short way together, then the bend.
            d={`M 0 ${startY} H ${w * 0.16} C ${w * 0.68} ${startY}, ${w * 0.44} ${endY}, ${w} ${endY}`}
            pathLength={1}
            className="home-wire-path"
            style={pace(i)}
          />
        ))}
      </svg>
      {ends.map((endY, i) => (
        <span key={i} className="home-wire-node home-wire-target" style={{ top: endY, ...pace(i) }} />
      ))}
    </>
  )
}

// Two decorative connectors from the logo of the chosen game: the upper one to its journal, the lower
// one to its achievements. They start at the edge of the game's column, where no logo reaches, at the
// middle of the logo's height: the point stays where it is whatever the logo. A new game sends them anew.
export function HomeWires({ gameId }: { gameId: string }) {
  const hostRef = useRef<HTMLDivElement>(null)
  const [geo, setGeo] = useState<Geometry | null>(null)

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
      setGeo(
        box.width
          ? {
              w: Math.round(box.width),
              h: Math.round(box.height),
              startY: middle(logoBox),
              ends: [...cards].map(middle),
            }
          : null,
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

  return (
    <div ref={hostRef} className="home-wires" aria-hidden>
      <Swap id={geo ? gameId : undefined} className="home-wire-run">
        {geo && <Run geo={geo} />}
      </Swap>
      {geo && <span className="home-wire-node" style={{ left: 0, top: geo.startY }} />}
    </div>
  )
}
