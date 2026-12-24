const MOST_RECENT = 5
const MOST_NEXT = 3

// How many achievements of each kind stand in the height there is, by the heights of a row and of a
// heading. Side by side each kind has the whole height; one above the other they share it, and a
// kind that has few or none leaves its place to the other.
export function fitRows(
  height: number,
  unlocked: number,
  locked: number,
  { row, heading, split = false }: { row: number; heading: number; split?: boolean },
) {
  const rowsIn = (headings: number) => Math.max(0, Math.floor((height - headings * heading) / row))
  if (split && unlocked > 0 && locked > 0) {
    const rows = Math.min(MOST_RECENT, rowsIn(1))
    return { recent: Math.min(rows, unlocked), next: Math.min(rows, locked) }
  }
  const most = MOST_RECENT + MOST_NEXT
  if (!unlocked) return { recent: 0, next: Math.min(rowsIn(1), locked, most) }
  if (!locked || height < 2 * (heading + row)) return { recent: Math.min(rowsIn(1), unlocked, most), next: 0 }
  const rows = rowsIn(2)
  const next = Math.min(MOST_NEXT, locked, Math.max(1, Math.floor(rows * 0.4), rows - unlocked))
  return { recent: Math.min(MOST_RECENT, unlocked, rows - next), next }
}
