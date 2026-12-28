// tileSpans lays the menu's tiles out on six columns, three or two in a row, so that every row is full.
export function tileSpans(count: number): number[] {
  if (count < 2) return Array.from({ length: count }, () => 6)
  // The rows of two that make up for what is left of the rows of three.
  const pairs = (3 - (count % 3)) % 3
  return Array.from({ length: count }, (_, i) => (i < count - pairs * 2 ? 2 : 3))
}
