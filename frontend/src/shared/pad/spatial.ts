// Spatial focus for the gamepad: the d-pad moves the focus to the nearest control on that side,
// the way a TV menu does.
export type Dir = 'up' | 'down' | 'left' | 'right'

export interface Box {
  left: number
  top: number
  right: number
  bottom: number
}

// nearest returns the index of the box closest to from on the dir side, or -1. A box is on that
// side when its centre lies past from's centre by a quarter of the smaller box, so a neighbour
// a few pixels out of line (a card lifted on hover) does not count. Boxes in line with from
// (their spans across the move overlap from's) win over the rest, so a grid moves along its rows
// and columns; among equals the shorter jump wins, a sideways offset costs double, and of boxes
// equally placed the first wins: down from a wide field lands on the first card under it.
export function nearest(from: Box, dir: Dir, boxes: readonly Box[]): number {
  const horizontal = dir === 'left' || dir === 'right'
  const sign = dir === 'right' || dir === 'down' ? 1 : -1
  const along = (b: Box) => (horizontal ? b.left + b.right : b.top + b.bottom) / 2
  const size = (b: Box) => (horizontal ? b.right - b.left : b.bottom - b.top)
  const span = (b: Box): [number, number] => (horizontal ? [b.top, b.bottom] : [b.left, b.right])
  const [fromLo, fromHi] = span(from)
  // How far b's centre lies outside from's span across the move.
  const offset = (b: Box) => {
    const [lo, hi] = span(b)
    const c = (lo + hi) / 2
    return Math.max(0, fromLo - c, c - fromHi)
  }

  let best = -1
  let bestInLine = false
  let bestScore = Infinity
  boxes.forEach((b, i) => {
    if ((along(b) - along(from)) * sign <= Math.min(size(b), size(from)) / 4) return
    const gap = Math.max(
      0,
      horizontal
        ? sign > 0
          ? b.left - from.right
          : from.left - b.right
        : sign > 0
          ? b.top - from.bottom
          : from.top - b.bottom,
    )
    const [lo, hi] = span(b)
    const sideGap = Math.max(0, lo - fromHi, fromLo - hi)
    const inLine = sideGap === 0
    const score = gap + 2 * sideGap + 0.1 * offset(b)
    if ((inLine && !bestInLine) || (inLine === bestInLine && score < bestScore)) {
      best = i
      bestInLine = inLine
      bestScore = score
    }
  })
  return best
}
