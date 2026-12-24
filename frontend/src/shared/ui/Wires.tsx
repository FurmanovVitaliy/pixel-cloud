import { useState, type CSSProperties, type ReactNode, type Ref } from 'react'
import { race } from '@/shared/lib/race'
import { Swap } from './Swap'
import './wires.css'

// Where the wires run, in the pixels of their box: from one point, through a bend of this width, to
// the edge of each frame. A frame out of sight keeps its wire, unseen.
export interface WireMap {
  from: { x: number; y: number }
  bend: number
  to: { x: number; y: number; out?: boolean }[]
}

// One run of the wires. Each has its own pace, and the point it runs to appears as it gets there.
function Run({ map: { from, bend, to } }: { map: WireMap }) {
  const [runners] = useState(race)
  const pace = (i: number) => {
    const { delay, duration, easing } = runners[i % runners.length]!
    return { '--delay': delay + 'ms', '--run': duration + 'ms', '--pace': easing } as CSSProperties
  }
  const at = (share: number) => from.x + bend * share
  return (
    <>
      <svg className="wires-svg">
        {to.map(({ x, y, out }, i) => (
          <path
            key={i}
            // A short way together, then the bend, then straight on to a frame further away.
            d={`M ${from.x} ${from.y} H ${at(0.16)} C ${at(0.68)} ${from.y}, ${at(0.44)} ${y}, ${at(1)} ${y} H ${x}`}
            pathLength={1}
            className="wires-path"
            data-out={out || undefined}
            style={pace(i)}
          />
        ))}
      </svg>
      {to.map(({ x, y, out }, i) => (
        <span
          key={i}
          className="wires-node wires-target"
          data-out={out || undefined}
          style={{ left: x, top: y, ...pace(i) }}
        />
      ))}
    </>
  )
}

// Decorative connectors from what is chosen to the frames that tell of it. Another choice (id) sends
// them anew: the old ones fade, the new ones race. The box measures itself, and gives no map while it
// has no place on the screen.
export function Wires({
  id,
  map,
  className = '',
  ref,
}: {
  id: string
  map: WireMap | null
  className?: string
  ref: Ref<HTMLDivElement>
}): ReactNode {
  return (
    <div ref={ref} className={`wires ${className}`} aria-hidden>
      <Swap id={map ? id : undefined} className="wires-run">
        {map && <Run map={map} />}
      </Swap>
      {map && <span className="wires-node" style={{ left: map.from.x, top: map.from.y }} />}
    </div>
  )
}
