// The pictures drawn of pixels (the coin, the badges): one path per colour.
const pathsOf = new WeakMap<string[], { fill: string; cut: string }>()

// pixelPaths draws each run of one colour along a row as one rectangle of the path.
export function pixelPaths(grid: string[]): { fill: string; cut: string } {
  const known = pathsOf.get(grid)
  if (known) return known
  const runs = (want: string) => {
    let d = ''
    grid.forEach((row, y) => {
      for (let x = 0; x < row.length;) {
        if (row[x] !== want) {
          x++
          continue
        }
        let w = 1
        while (row[x + w] === want) w++
        d += `M${x} ${y}h${w}v1h-${w}z`
        x += w
      }
    })
    return d
  }
  const paths = { fill: runs('#'), cut: runs('c') }
  pathsOf.set(grid, paths)
  return paths
}
