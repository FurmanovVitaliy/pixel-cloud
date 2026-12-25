import { useEffect, useRef, useState } from 'react'
import { reducedMotion } from './reducedMotion'

const COUNT_MS = 600

// Numbers that run over to their next values, each straight to its own.
export function useCounting(next: readonly number[]) {
  const [shown, setShown] = useState(next)
  const [counting, setCounting] = useState(false)
  const at = useRef(shown)
  const target = next.join()
  useEffect(() => {
    const from = at.current
    if (from.join() === target) return
    const to = target.split(',').map(Number)
    const still = reducedMotion()
    const start = performance.now()
    let frame = requestAnimationFrame(function step(now) {
      const t = still ? 1 : Math.min(1, Math.max(0, (now - start) / COUNT_MS))
      const eased = 1 - (1 - t) ** 3
      at.current = to.map((end, i) => Math.round(from[i]! + (end - from[i]!) * eased))
      setShown(at.current)
      setCounting(t < 1)
      if (t < 1) frame = requestAnimationFrame(step)
    })
    return () => cancelAnimationFrame(frame)
  }, [target])
  return { shown, counting }
}
