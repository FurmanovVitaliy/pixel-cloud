import { useEffect, useState } from 'react'
import './rollText.css'

// As long as the animations in rollText.css.
const ROLL_MS = 420

// Text that changes in place: one line, or with block as many as --lines says: the old words leave upwards as the new ones come from
// below, so the place is never empty in between. The same words again do not move. The leaving
// words are drawn by the stylesheet: the page's own text is only ever the current one.
export function RollText({ text, block = false }: { text: string; block?: boolean }) {
  const [line, setLine] = useState<{ now: string; before?: string; turn: number }>({ now: text, turn: 0 })
  if (line.now !== text) setLine({ now: text, before: line.now, turn: line.turn + 1 })
  const { now, before, turn } = line
  useEffect(() => {
    if (!turn) return
    const timer = window.setTimeout(() => setLine((l) => ({ ...l, before: undefined })), ROLL_MS)
    return () => window.clearTimeout(timer)
  }, [turn])
  return (
    <span className="roll-text" data-block={block || undefined} title={(!block && now) || undefined}>
      {before && <span key={turn - 1} className="roll-out" data-text={before} aria-hidden />}
      <span key={turn} className={turn ? 'roll-in' : undefined}>
        {now || '\u00a0'}
      </span>
    </span>
  )
}
