import type { ReactNode } from 'react'
import { ReticleGrid } from './ReticleGrid'
import './stateScreen.css'

// Drawn on a grid of whole pixels, as the mark is.
const SIGNS = {
  empty: { box: '0 0 8 8', path: 'M0 0H8V3H6V2H2V6H6V5H8V8H0Z' },
  error: { box: '0 0 8 8', path: 'M3 0H5V5H3ZM3 6H5V8H3Z' },
  missing: { box: '0 0 22 8', path: 'M0 0H2V3H4V0H6V8H4V5H0ZM16 0H18V3H20V0H22V8H20V5H16Z' },
}
const ZERO = 'M8 0H14V8H8ZM10 2V6H12V2Z'

// StateScreen: one outcome alone in the middle of the space it is given. A wire comes from the left to its
// sign and, past it, does not go on: broken after an error, at an open end where there is nothing yet.
// Under it a title, a line of explanation and, when there is a way on, the way (state-go, state-other).
// page: it is the page itself, not a part of one.
export function StateScreen({
  kind,
  title,
  text,
  action,
  page = false,
}: {
  kind: keyof typeof SIGNS
  title: string
  text: string
  action?: ReactNode
  page?: boolean
}) {
  const Title = page ? 'h1' : 'h2'
  const { box, path } = SIGNS[kind]
  return (
    <div role={kind === 'error' ? 'alert' : 'status'} className="state" data-kind={kind}>
      {page && <ReticleGrid mask="state" className="state-field" />}
      <div className="state-sign" aria-hidden>
        <b />
        <span>
          <svg viewBox={box} fill="currentColor" shapeRendering="crispEdges">
            <path d={path} />
            {kind === 'missing' && <path d={ZERO} fillRule="evenodd" className="state-zero" />}
          </svg>
        </span>
        <b />
      </div>
      <Title>{title}</Title>
      <p>{text}</p>
      {action && <div className="state-ways">{action}</div>}
    </div>
  )
}
