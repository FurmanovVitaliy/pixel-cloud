import { PadHint } from '@/shared/pad/PadHint'
import { Chip } from '@/shared/ui'

// ActiveFilters is the row of the filters picked, each with its own remove, and Clear all.
export function ActiveFilters({
  picked,
  pickedStars,
  from,
  to,
  onToggleGenre,
  onToggleStars,
  onYears,
  onClear,
}: {
  picked: string[]
  pickedStars: number[]
  from: number | null
  to: number | null
  onToggleGenre: (g: string) => void
  onToggleStars: (n: number) => void
  onYears: (from: number | null, to: number | null) => void
  onClear: () => void
}) {
  const yearLabel =
    from !== null && to !== null
      ? from === to
        ? `${from}`
        : `${from}–${to}`
      : from !== null
        ? `From ${from}`
        : `Until ${to}`
  return (
    <div
      className="mt-5 flex shrink-0 flex-wrap items-center gap-2 ultra:col-span-3 ultra:row-start-2"
      aria-label="Active filters"
    >
      {picked.map((g) => (
        <Chip key={g} label={g} onRemove={() => onToggleGenre(g)} />
      ))}
      {pickedStars.map((n) => (
        <Chip key={`stars-${n}`} label={`${n} ★`} onRemove={() => onToggleStars(n)} />
      ))}
      {(from !== null || to !== null) && <Chip label={yearLabel} onRemove={() => onYears(null, null)} />}
      <button
        type="button"
        onClick={onClear}
        className="tap-44 flex h-9 items-center gap-2 px-2 text-[13px] font-semibold text-muted transition-colors hover:text-ink"
      >
        Clear all
        <PadHint label="X" />
      </button>
    </div>
  )
}
