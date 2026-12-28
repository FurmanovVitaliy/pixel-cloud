import { useEffect, useRef, type RefObject } from 'react'
import { cursorPlace, type CursorMessage } from './cursor'

// The player's cursor over the game: a pixel arrow, ember
// with a spark edge and a ground outline, seen on any picture. Its tip is the game's cursor.
const ARROW = [
  'O',
  'OO',
  'OSO',
  'OSEO',
  'OSEEO',
  'OSEEEO',
  'OSEEEEO',
  'OSEEEEEO',
  'OSEEEEEEO',
  'OSEEEEEEEO',
  'OSEEEEOOOOO',
  'OSEOEEO',
  'OSO OEEO',
  'OO  OEEO',
  'O    OEEO',
  '     OEEO',
  '      OO',
]
const PIXEL = 1 // CSS px per pixel of the arrow: the size of a system cursor
const WIDTH = Math.max(...ARROW.map((row) => row.length))

// pixels is the arrow's path of one kind of pixel.
const pixels = (kind: string) =>
  ARROW.flatMap((row, y) => [...row].map((c, x) => (c === kind ? `M${x} ${y}h1v1h-1z` : ''))).join('')

const PATHS = { O: pixels('O'), E: pixels('E'), S: pixels('S') }

export interface GameCursorProps {
  cursor: RefObject<CursorMessage | null>
  video: RefObject<HTMLVideoElement | null>
  // visible: the mouse is the game's now (pointer lock on the picture, no panel open).
  visible: () => boolean
}

// GameCursor follows the station's cursor once a frame; it is hidden when the game hides its own.
export function GameCursor({ cursor, video, visible }: GameCursorProps) {
  const el = useRef<SVGSVGElement>(null)
  const visibleRef = useRef(visible)
  useEffect(() => {
    visibleRef.current = visible
  })

  useEffect(() => {
    let frame = 0
    let shown = false
    let transform = ''
    const draw = () => {
      frame = requestAnimationFrame(draw)
      const svg = el.current
      const v = video.current
      const msg = cursor.current
      const place =
        svg && v && msg?.shown && visibleRef.current()
          ? cursorPlace(
              msg,
              { width: v.clientWidth, height: v.clientHeight },
              { width: v.videoWidth, height: v.videoHeight },
            )
          : null
      if (!svg) return
      if (!place) {
        if (shown) svg.style.visibility = 'hidden'
        shown = false
        return
      }
      const next = `translate(${Math.round(place.left)}px, ${Math.round(place.top)}px)`
      if (next !== transform) svg.style.transform = transform = next
      if (!shown) svg.style.visibility = 'visible'
      shown = true
    }
    frame = requestAnimationFrame(draw)
    return () => cancelAnimationFrame(frame)
  }, [cursor, video])

  return (
    <svg
      ref={el}
      aria-hidden
      data-game-cursor
      width={WIDTH * PIXEL}
      height={ARROW.length * PIXEL}
      viewBox={`0 0 ${WIDTH} ${ARROW.length}`}
      shapeRendering="crispEdges"
      className="pointer-events-none absolute top-0 left-0"
      style={{ visibility: 'hidden' }}
    >
      <path d={PATHS.O} fill="var(--color-ground)" />
      <path d={PATHS.E} fill="var(--color-ember)" />
      <path d={PATHS.S} fill="var(--color-spark)" />
    </svg>
  )
}
