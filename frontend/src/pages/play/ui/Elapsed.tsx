import { useEffect, useState } from 'react'

// A time that goes on, read each second; the words round it stand still.
export function Elapsed({ read, format }: { read: () => number; format: (ms: number) => string }) {
  const [ms, setMs] = useState(read)
  useEffect(() => {
    const timer = window.setInterval(() => setMs(read()), 1000)
    return () => window.clearInterval(timer)
  }, [read])
  return <span className="tabular">{format(ms)}</span>
}
