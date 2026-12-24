import { useEffect, useState } from 'react'
import type { StreamStatus } from './useStreamRate'

const EVERY_MS = 1000

// useStreamStatus is what the page knows of the stream, looked at once a second while it is shown.
export function useStreamStatus(read: () => StreamStatus, on: boolean): StreamStatus {
  const [status, setStatus] = useState<StreamStatus>({})
  useEffect(() => {
    if (!on) return
    // A copy: the session fills one and the same object.
    const look = () => setStatus({ ...read() })
    const first = window.setTimeout(look, 0)
    const timer = window.setInterval(look, EVERY_MS)
    return () => {
      window.clearTimeout(first)
      window.clearInterval(timer)
    }
  }, [read, on])
  return status
}
