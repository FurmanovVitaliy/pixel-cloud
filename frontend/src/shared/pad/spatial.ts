// Which control a push of the d-pad leads to: the nearest one on that side, the way a TV menu does it.
export type Dir = 'up' | 'down' | 'left' | 'right'

export interface Box {
  left: number
  top: number
  right: number
  bottom: number
}

// The box as the push sees it: near and far along the way, lo and hi across it.
type Ahead = { near: number; far: number; lo: number; hi: number }

function turn(b: Box, dir: Dir): Ahead {
  switch (dir) {
    case 'right':
      return { near: b.left, far: b.right, lo: b.top, hi: b.bottom }
    case 'left':
      return { near: -b.right, far: -b.left, lo: b.top, hi: b.bottom }
    case 'down':
      return { near: b.top, far: b.bottom, lo: b.left, hi: b.right }
    case 'up':
      return { near: -b.bottom, far: -b.top, lo: b.left, hi: b.right }
  }
}

// Boxes that share less than this part of the smaller one across the way are not in line.
const IN_LINE = 0.2

// nearest is the index of the box a push from `from` leads to, or -1. A box is on that side when its middle
// lies past the middle of `from` by a quarter of the smaller one: a neighbour lifted a few pixels is not, a
// button inside a field is. Of the boxes in line with `from` the closest wins, and of equally close ones the
// first that lies within its width, or it within theirs: down from a wide field leads to the first card under
// it. loose: with none in line, the closest one off the line; sideways it has to lie more ahead than aside, so
// the end of a row is an end and not a way to the next one.
export function nearest(from: Box, dir: Dir, boxes: readonly Box[], loose = false): number {
  const f = turn(from, dir)
  const sideways = dir === 'left' || dir === 'right'
  let best = -1
  let least = Infinity
  boxes.forEach((box, i) => {
    const b = turn(box, dir)
    const past = (b.near + b.far - f.near - f.far) / 2
    if (past <= Math.min(b.far - b.near, f.far - f.near) / 4) return
    const ahead = Math.max(0, b.near - f.far)
    const shared = Math.min(b.hi, f.hi) - Math.max(b.lo, f.lo)
    const inLine = shared > IN_LINE * Math.min(b.hi - b.lo, f.hi - f.lo)
    if (loose ? inLine : !inLine) return
    const aside = Math.max(0, -shared)
    if (loose && sideways && aside > ahead) return
    const cost = ahead + 2 * aside + Math.min(outside(b, f), outside(f, b)) / 10
    if (cost < least) {
      best = i
      least = cost
    }
  })
  return best
}

// How far the middle of a lies outside the width of b, across the way.
function outside(a: Ahead, b: Ahead): number {
  const middle = (a.lo + a.hi) / 2
  return Math.max(0, b.lo - middle, middle - b.hi)
}
