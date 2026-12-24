import { useCallback, useEffect, useRef, useState } from 'react'

const two = (n: number) => String(n).padStart(2, '0')

// 0:06, 13:27, 1:02:05
export function formatClock(ms: number): string {
  const seconds = Math.max(0, Math.floor(ms / 1000))
  const h = Math.floor(seconds / 3600)
  const m = Math.floor(seconds / 60) % 60
  return (h ? `${h}:${two(m)}` : String(m)) + ':' + two(seconds % 60)
}

// What is left: the last second counts until it is over.
export const formatCountdown = (ms: number) => formatClock(Math.ceil(Math.max(0, ms) / 1000) * 1000)

// useSessionClock counts the time the game is on the screen: a lost connection and the menu's waiting
// screens stop it, a new start (attempt) begins it anew. ran: the game was on the screen at all.
export function useSessionClock(running: boolean, attempt: number) {
  const clock = useRef({ before: 0, since: 0 })
  const [ranIn, setRanIn] = useState(-1)
  if (running && ranIn !== attempt) setRanIn(attempt)
  useEffect(() => {
    clock.current = { before: 0, since: 0 }
  }, [attempt])
  useEffect(() => {
    if (!running) return
    const now = clock.current
    now.since = Date.now()
    return () => {
      now.before += Date.now() - now.since
      now.since = 0
    }
  }, [running, attempt])
  const played = useCallback(() => {
    const { before, since } = clock.current
    return before + (since ? Date.now() - since : 0)
  }, [])
  return { ran: ranIn === attempt, played }
}
