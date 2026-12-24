export interface Runner {
  delay: number
  duration: number
  easing: string
}

const between = (from: number, to: number) => from + Math.random() * (to - from)

// Two runners of one length whose order nobody can guess: each has its own start, pace and way of
// speeding up, so one may lead and still come second. They never arrive together.
export function race(): Runner[] {
  const first = between(450, 700)
  const runners = [first, first + between(140, 380)].map((arrival) => {
    const delay = between(0, 160)
    const [x1, y1, x2, y2] = [between(0.2, 0.7), between(0, 0.35), between(0.3, 0.8), between(0.6, 0.95)]
    return {
      delay,
      duration: arrival - delay,
      easing: `cubic-bezier(${[x1, y1, x2, y2].map((n) => n.toFixed(2)).join(', ')})`,
    }
  })
  return Math.random() < 0.5 ? runners : runners.reverse()
}
