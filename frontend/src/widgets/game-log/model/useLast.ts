import { useState } from 'react'

// A value that is on its way keeps the one before it: the numbers and the bar have something to run
// from.
export function useLast<T>(value: T | undefined): T | undefined {
  const [last, setLast] = useState(value)
  if (value !== undefined && value !== last) setLast(value)
  return value ?? last
}
