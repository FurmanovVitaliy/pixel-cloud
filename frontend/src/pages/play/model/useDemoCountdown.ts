import { useEffect, useState } from 'react'
import { demoSessionStore } from '@/features/play'

// useDemoCountdown is how long the streaming demo session has left, ticking each second; null
// outside a streaming demo.
export function useDemoCountdown(demo: boolean, phase: string): number | null {
  const [demoNow, setDemoNow] = useState(() => Date.now())
  useEffect(() => {
    if (!demo || phase !== 'streaming') return
    const id = window.setInterval(() => setDemoNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [demo, phase])
  const demoExpiresAt = demo && phase === 'streaming' ? (demoSessionStore.load()?.expiresAtMs ?? 0) : 0
  return demoExpiresAt > 0 ? Math.max(0, demoExpiresAt - demoNow) : null
}
