import { useEffect, useRef, useState, type RefObject } from 'react'

interface HomeWiresProps {
  coversRef: RefObject<HTMLDivElement | null>
  pulseKey?: string
}

interface Geometry {
  w: number
  h: number
  originX: number
  originY: number
  upperY: number
  lowerY: number
}

// Two decorative curved connectors leaving the right midpoint of the last visible cover in the
// pinned/recent shelf toward the upper and lower right-hand stage anchors.
export function HomeWires({ coversRef, pulseKey }: HomeWiresProps) {
  const hostRef = useRef<HTMLDivElement>(null)
  const [geo, setGeo] = useState<Geometry | null>(null)

  useEffect(() => {
    const host = hostRef.current
    if (!host) return

    const measure = () => {
      const box = host.getBoundingClientRect()
      const covers = coversRef.current
      if (box.width <= 0 || box.height <= 0 || !covers) {
        setGeo(null)
        return
      }
      const items = covers.querySelectorAll<HTMLElement>('.home-cover')
      const last = items[items.length - 1]
      if (!last) {
        setGeo(null)
        return
      }
      const lastRect = last.getBoundingClientRect()
      const originX = Math.round(lastRect.right - box.left)
      const originY = Math.round(Math.max(24, Math.min(box.height - 24, lastRect.top + lastRect.height / 2 - box.top)))
      const upperY = Math.round(box.height * 0.27)
      const drop = Math.max(44, lastRect.height * 0.36)
      const lowerY = Math.round(Math.min(box.height - 10, originY + drop))
      setGeo({
        w: Math.round(box.width),
        h: Math.round(box.height),
        originX,
        originY,
        upperY,
        lowerY,
      })
    }

    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(host)
    if (coversRef.current) observer.observe(coversRef.current)
    window.addEventListener('resize', measure, { passive: true })
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', measure)
    }
  }, [coversRef, pulseKey])

  const span = geo ? Math.max(36, geo.w - geo.originX) : 0
  const paths = geo
    ? {
        upper: `M ${geo.originX} ${geo.originY} C ${geo.originX + span * 0.62} ${geo.originY}, ${geo.originX + span * 0.34} ${geo.upperY}, ${geo.w} ${geo.upperY}`,
        lower: `M ${geo.originX} ${geo.originY} C ${geo.originX + span * 0.62} ${geo.originY}, ${geo.originX + span * 0.34} ${geo.lowerY}, ${geo.w} ${geo.lowerY}`,
      }
    : null

  return (
    <div ref={hostRef} className="home-wires" aria-hidden>
      {geo && paths && (
        <>
          <svg
            className="home-wires-svg"
            viewBox={`0 0 ${geo.w} ${geo.h}`}
            width={geo.w}
            height={geo.h}
            preserveAspectRatio="none"
          >
            <path d={paths.upper} pathLength={1} className="home-wire-path" />
            <path d={paths.lower} pathLength={1} className="home-wire-path" />
          </svg>
          <span className="home-wire-node" style={{ left: geo.originX, top: geo.originY }} />
          <span className="home-wire-node home-wire-target" style={{ top: geo.upperY }} />
          <span className="home-wire-node home-wire-target" style={{ top: geo.lowerY }} />
        </>
      )}
    </div>
  )
}
