import { useEffect, useState, type CSSProperties } from 'react'

// The light marker of a switch (My games / All games, the Details tabs): one layer over the whole
// track, shown only through a window on the picked segment. The window's edges are registered
// properties (app/styles/layout.css): --seg-l / --seg-r for a row, --seg-t / --seg-b for a column. Each edge
// travels on its own, the leading one first, so the marker stretches toward the pick before it
// settles there. The pick happens at once; the marker catches up.
//
// The tabs are a ring for the gamepad (LT on the first, RT on the last): its step round the end
// does not sweep across the tabs between. The marker leaves past the track's end, comes back in
// from the other end and lands on the pick. Any other pick (a finger, a mouse, A on a tab) is a
// straight move: from the last tab to the first the marker travels back across the ones between.
const EDGE_MS = 340
const EDGE_LAG_MS = 90
const EDGE_EASE = 'cubic-bezier(0.65, 0, 0.35, 1)'
const WRAP_MS = 170
const WRAP_OUT = 'cubic-bezier(0.55, 0, 1, 0.45)'
const WRAP_IN = 'cubic-bezier(0.16, 1, 0.3, 1)'

const EDGES = ['--seg-l', '--seg-t', '--seg-r', '--seg-b'] as const

// rest: on the pick; out: gone past the end it leaves by; in: waiting past the end it comes in by.
type Phase = 'rest' | 'out' | 'in'

// The gamepad went round the end this long ago (goRound): only that step takes the short way.
const ROUND_MS = 600
let roundAt = -Infinity

export function goRound() {
  roundAt = performance.now()
}

const wentRound = () => performance.now() - roundAt < ROUND_MS

// ringStep is the way from tab `from` to tab `to` of `count`: forward (to the right, down) or back,
// and whether it goes round the ring's end. Only the gamepad's step round the end wraps.
export function ringStep(from: number, to: number, count: number, wrapped = wentRound()) {
  const wrap = wrapped && count > 2 && Math.abs(to - from) > 1
  // Round the ring the short way: from the last tab on to the first is forward.
  return { forward: wrap ? (to - from + count) % count <= count / 2 : to > from, wrap }
}

const at = (before: string, after: string): CSSProperties =>
  ({ '--seg-l': before, '--seg-t': before, '--seg-r': after, '--seg-b': after }) as CSSProperties

// useSegmentMarker is the marker's style for segment index of count. It remembers the last one to
// know which way the marker goes.
export function useSegmentMarker(index: number, count: number): CSSProperties {
  const [last, setLast] = useState(index)
  const [forward, setForward] = useState(true)
  const [phase, setPhase] = useState<Phase>('rest')
  const [wrapped, setWrapped] = useState(false)
  if (index !== last) {
    const { forward, wrap } = ringStep(last, index, count)
    setForward(forward)
    setLast(index)
    setWrapped(wrap)
    setPhase(wrap ? 'out' : 'rest')
  }

  useEffect(() => {
    if (phase === 'out') {
      const timer = window.setTimeout(() => setPhase('in'), WRAP_MS + 30)
      return () => window.clearTimeout(timer)
    }
    if (phase === 'in') {
      // Two frames: the marker is drawn past the far end before it travels in.
      let frame = requestAnimationFrame(() => (frame = requestAnimationFrame(() => setPhase('rest'))))
      return () => cancelAnimationFrame(frame)
    }
  }, [phase])

  if (phase === 'out') {
    // Forward it leaves by the far end (right, bottom); back, by the near one.
    const edges = forward ? at('100%', '0%') : at('0%', '100%')
    return { ...edges, transition: EDGES.map((p) => `${p} ${WRAP_MS}ms ${WRAP_OUT}`).join(', ') }
  }
  if (phase === 'in') return { ...(forward ? at('0%', '100%') : at('100%', '0%')), transition: 'none' }

  const edges = at(`${(index / count) * 100}%`, `${((count - 1 - index) / count) * 100}%`)
  if (wrapped) return { ...edges, transition: EDGES.map((p) => `${p} ${WRAP_MS}ms ${WRAP_IN}`).join(', ') }
  const [lead, lag] = forward
    ? [
        ['--seg-r', '--seg-b'],
        ['--seg-l', '--seg-t'],
      ]
    : [
        ['--seg-l', '--seg-t'],
        ['--seg-r', '--seg-b'],
      ]
  return {
    ...edges,
    transition: [
      ...lead.map((p) => `${p} ${EDGE_MS}ms ${EDGE_EASE}`),
      ...lag.map((p) => `${p} ${EDGE_MS}ms ${EDGE_EASE} ${EDGE_LAG_MS}ms`),
    ].join(', '),
  }
}
