import { useEffect, useState } from 'react'

const still = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false

// usePresence keeps a closed layer (a menu, a popover, a sheet) on the page for its exit
// animation: `mounted` stays true for exitMs after `open` turns false, with `leaving` set, so the
// layer can play its way out before it goes. Opened again on the way out, it simply stays. Under
// reduced motion it goes at once.
export function usePresence(open: boolean, exitMs: number): { mounted: boolean; leaving: boolean } {
  const [mounted, setMounted] = useState(open)
  if (open && !mounted) setMounted(true)
  const leaving = mounted && !open

  useEffect(() => {
    if (!leaving) return
    const timer = window.setTimeout(() => setMounted(false), still() ? 0 : exitMs)
    return () => window.clearTimeout(timer)
  }, [leaving, exitMs])

  return { mounted: mounted || open, leaving }
}
