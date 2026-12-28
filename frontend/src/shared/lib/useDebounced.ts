import { useEffect, useState } from 'react'

// useDebounced returns value once it has stayed the same for delayMs: a check shown while
// typing waits for a pause instead of flashing at every key.
export function useDebounced<T>(value: T, delayMs: number): T {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delayMs)
    return () => clearTimeout(timer)
  }, [value, delayMs])
  return settled
}
