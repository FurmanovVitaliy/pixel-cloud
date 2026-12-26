import { useState } from 'react'
import { useSegmentMarker } from './segmentMarker'

// Segmented: equal segments on a track, and a light marker under the picked one
// (useSegmentMarker). The labels lie twice: light on the track, and dark on the marker, which shows
// them through its window — no label changes colour, so none is ever dark on the dark track.
const SEGMENT = 'grid h-9 min-w-0 place-items-center whitespace-nowrap px-4 text-[13px] font-semibold'

export function Segmented<T extends string>({
  label,
  items,
  value,
  onPick,
  className = '',
}: {
  label: string
  items: readonly { value: T; label: string }[]
  value: T
  onPick: (value: T) => void
  className?: string
}) {
  // A pick may go through the address, which the router applies in a transition; the marker
  // moves on the press, and follows the value again once it has caught up.
  const [pressed, setPressed] = useState<T | null>(null)
  if (pressed !== null && pressed === value) setPressed(null)
  const on = pressed ?? value
  const marker = useSegmentMarker(
    Math.max(
      0,
      items.findIndex((s) => s.value === on),
    ),
    items.length,
  )
  return (
    <div
      role="group"
      aria-label={label}
      data-pad-tabs
      className={`relative grid rounded-[10px] bg-surface p-1 ${className}`}
      style={{ gridTemplateColumns: `repeat(${items.length}, minmax(0, 1fr))` }}
    >
      {items.map((s) => (
        <button
          key={s.value}
          type="button"
          aria-pressed={s.value === on}
          data-pad-item
          data-ring-flush
          onClick={() => {
            setPressed(s.value)
            onPick(s.value)
          }}
          // The segment not picked lights on hover as the buttons beside it do (Filters, the sort): a
          // raised fill and a lighter edge, drawn inside so the segment keeps its size.
          className={`${SEGMENT} press tap-44 rounded-[8px] text-ink/80 transition-[color,background-color,box-shadow,transform] duration-(--dur-2) ease-out-expo hover:text-ink aria-[pressed=false]:hover:bg-raised aria-[pressed=false]:hover:shadow-[inset_0_0_0_1px_var(--color-line-hover)] aria-[pressed=false]:active:bg-raised`}
        >
          {s.label}
        </button>
      ))}
      <span
        aria-hidden
        className="pointer-events-none absolute inset-1 grid bg-ink [clip-path:inset(0_var(--seg-r)_0_var(--seg-l)_round_8px)] motion-reduce:transition-none!"
        style={{ ...marker, gridTemplateColumns: `repeat(${items.length}, minmax(0, 1fr))` }}
      >
        {items.map((s) => (
          <span key={s.value} className={`${SEGMENT} text-ground`}>
            {s.label}
          </span>
        ))}
      </span>
    </div>
  )
}
